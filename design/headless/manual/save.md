# 05　局部修改与写锁

`get → save` 适合已有对象的字段更新。[批量交稿](submit.md)另用 `edits`。只读、试算无需锁。

## 已审查的单次保存

已有 `get` 的 `ifMatch` 并核对预览后，若本次只写一笔且尚未领锁，可以使用短锁。已持锁时沿用原会话，直接跳过下面这个例子。保存命令的 `preview` 必须去掉，保留版本前提和本次请求号。

```sh
bin/studio "$P" save "@$T/edit.json" --with-lock agent/editor --format agent --json-out "$T/"
```

`--with-lock` 也适用于单笔 `submit` 和 `import`。本次操作独占最多 120 秒，成功或失败后立即释放，不抢占已有会话。中断后先核对 `lock-status` 和原请求回执，按当前版本决定是否重试。输出目录须在作品外且已存在，结尾加 `/` 表示生成新名，路径见标准错误。`--full-out` 也接受目录。

## 领锁并重读

获准保存时在同一 Shell 执行。领锁失败就停止写入。已有自己的有效会话可沿用。凭据勿写入文件或日志。

```sh
bin/studio "$P" lock-status
STUDIO_SESSION=$(bin/studio "$P" lock '{"actor":"agent/editor"}' --raw)
export STUDIO_SESSION
bin/studio "$P" get '{"id":"SHOT_ID"}'
```

只有领锁时用 `--raw` 提取会话值。续期和解锁沿用原会话，不加 `--raw`，分别核对 `expiresAt` 和 `locked=false`。

长任务在 expiresAt 前执行 `bin/studio "$P" renew '{"ttl":3600}'`，仍用原来的 STUDIO_SESSION。上限一小时。暂停前解锁，恢复后重新核对。会话已过期时先查状态和回执，不要凭空重发写入。

核对目标、`data.version` 和 `durationMs`。把 `data.ifMatch` 原样填入请求。缺失时检查读取版本、可编辑性和待同步手改。

## 预览与保存

```sh
bin/studio "$P" save '{"preview":true,"ops":[{"op":"update","id":"SHOT_ID","ifMatch":"MATCH_TOKEN","set":{"durationMs":2700}}]}'
```

核对 `data.plan.written[]` 的 `id`、`before.durationMs` 和 `after.durationMs`。确认后复用 `ops`，去掉 `preview` 并加唯一 `requestId`。回读验证新修订和时长。

```sh
bin/studio "$P" save '{"requestId":"NEW_ID","ops":[{"op":"update","id":"SHOT_ID","ifMatch":"MATCH_TOKEN","set":{"durationMs":2700}}]}'
bin/studio "$P" get '{"id":"SHOT_ID"}'
```

回执丢失先查 `receipt '{"requestId":"NEW_ID"}'`。冲突时重读并比较，勿直接替换凭据重试。需要撤回时用[历史恢复](restore.md)。

## 本次写入摘要

`save`、`submit`、`import`、`adopt`、`reject` 以及有改动的 `sync`、`restore` 在成功回执的 `data.summary` 给出本次结果。`preview`、`validate` 和相应试算在相同位置给预计结果，仍以 `data.preview=true` 区分。下例在 Agent 会话中显示标签，同时留存完整 JSON，执行前确保目标文件不存在。

```sh
export STUDIO_FORMAT=agent
bin/studio "$P" save "@$T/edit.json" --json-out "$T/saved.json"
```

- 成功保存后，核实外层 `commit`、摘要的 `requestId` 和对应的目标及版本。局部修改的明细在 `written`。`status` 为 `changed`、`notesOnly`、`metadataOnly`、`candidate` 或 `noRevision`。后四者分别表示只写内部笔记、字段顺序及引用均未变、仅存候选、未生成对象修订。采用候选后另看采用回执。
- `objectCount` 统计本次修订的对象，含 `created` 和 `metadataOnly`。`referencesChanged` 按既有对象计，更换依据或固定引用版本也计入。`orderChanged` 表示已有容器的顺序确实重排。插入内容另算。
- 涉及分镜时查看 `boardCount`，仅一稿时含 `episodeNumber`。`shotsCreated` 与 `shotsChanged` 分别为新镜和发生变化的原有镜头数。`durationChanged`、`pictureChanged` 按镜分别统计时长和画面变更，同镜可同时命中。`shotsMoved` 数移位的镜头，互换两镜会得到 2，单改时长为 0。检查画面是否合意仍要看正文。
- 回执描述这次保存。重发同一请求仍得原结果。结果不明用 `receipt` 找回，跨轮交接或确认是否已被覆盖用 `change-summary` 加 `requestIds`。输入有误或提交失败时先核对错误，不把预览当成完成。

## 释放自己的锁

长任务到期前 `renew`。正常结束或中途放弃都需解锁。[练习](practice.md)演示自动清理。

```sh
bin/studio "$P" unlock
unset STUDIO_SESSION
bin/studio "$P" lock-status
```

## 两镜换序

本地 CLI 先用 `shot-context` 的 `outline:true` 看短名和当前顺序。从 `get` 读取**分镜根**的 `ifMatch`。`swap` 填同稿两个不同的镜头短名，等价于对根对象提交全部子对象 ID 的 `order`，两者二选一。HTTP 沿用完整 order。

```sh
bin/studio "$P" get '{"id":"BOARD_ID"}'
bin/studio "$P" save '{"preview":true,"ops":[{"op":"update","id":"BOARD_ID","ifMatch":"FROM_GET","swap":["m2","m3"]}]}'
```

核对 before.order、after.order、接戏和声音。获准写入后保留同一 ops，去掉 preview，加新 requestId，持锁执行。用 `shot-context` 传换序前的 `after` 查看 orderChanges，再核对总时长和 CSV。换序不会自动改写镜头引用或调整时长。

申请锁返回 PROJECT_LOCKED 时查看 error.details.owner 与 expiresAt，等待到期或由持有人解锁。状态可能变化，用 lock-status 重新确认。
