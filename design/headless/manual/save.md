# 05　局部修改与写锁

`get → save` 适合已有对象的字段更新。[批量交稿](submit.md)另用 `edits`。只读、试算无需锁。

## 已审查的单次保存

已有 `get` 的 `ifMatch` 并核对预览后，若本次只写一笔且尚未领锁，可以使用短锁。已持锁时沿用原会话，直接跳过下面这个例子。保存命令的 `preview` 必须去掉，保留版本前提和本次请求号。

```sh
bin/studio "$P" save "@$T/edit.json" --with-lock agent/editor --format agent --json-out "$T/"
```

`--with-lock` 也适用于单笔 `submit`、`import` 和[媒体上传与选用](../media-assets.md)的确认请求。本次操作独占最多 120 秒，成功或失败后立即释放，不抢占已有会话。中断后先核对 `lock-status` 和原请求回执，按当前版本决定是否重试。输出目录须在作品外且已存在，结尾加 `/` 表示生成新名，路径见标准错误。`--full-out` 也接受目录。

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

`set` 只接受当前对象可编辑的字段。可选字段填 `null` 表示清除，未知字段即使填 `null` 也报错。`refs` 放在 `set` 外，与 `submit` 的单项编辑同义。省略保留，`[]` 清除可改的引用，`null` 无效。要替换时提交完整列表，保留不希望改变的版本。只改引用时可以省略 `set` 或传 `{}`，不能只传空的 `set`。

## 本次写入摘要

`save`、`submit`、`import`、`adopt`、`reject` 以及有改动的 `sync`、`restore` 在成功回执的 `data.summary` 给出本次结果。`preview`、`validate` 和相应试算在相同位置给预计结果，仍以 `data.preview=true` 区分。下例在 Agent 会话中显示标签，同时留存完整 JSON，执行前确保目标文件不存在。

```sh
export STUDIO_FORMAT=agent
bin/studio "$P" save "@$T/edit.json" --json-out "$T/saved.json"
```

- 成功保存后，核实外层 `commit`、摘要的 `requestId` 和对应的目标及版本。局部修改的明细在 `written`。`status` 为 `changed`、`notesOnly`、`metadataOnly`、`candidate` 或 `noRevision`。后四者分别表示只写内部笔记、字段顺序及引用均未变、仅存候选、未生成对象修订。采用候选后另看采用回执。
- `objectCount` 统计本次修订的对象，含 `created` 和 `metadataOnly`。`referencesChanged` 按既有对象计，更换依据或固定引用版本也计入。`orderChanged` 表示已有容器的顺序确实重排。插入内容另算。
- 涉及分镜时查看 `boardCount`，仅一稿时含 `episodeNumber`。`shotsCreated` 与 `shotsChanged` 分别为新镜和发生变化的原有镜头数。`durationChanged`、`pictureChanged` 按镜分别统计时长和画面变更，同镜可同时命中。`shotsMoved` 数移位的镜头，互换两镜会得到 2，单改时长为 0。检查画面是否合意仍要看正文。
- 分镜有未能确定核对范围的场次时，另给 `sceneWarningCount` 和 `sceneWarnings`。提示按场计，不阻止提交，也不计入结构缺项 `reviewCount`。预览、提交和候选都检查本次涉及的整稿，按分镜绑定的剧本版本核对。Agent 视图在摘要旁展示提示。
- `sceneWarnings` 最多列十场，按 `sceneNumber`（从 1 起）和 `scene` 定位，多稿附 `board`。`issue` 为 `unmatchedScene` 表示未命中，`ambiguousScene` 表示有多个候选。有候选时附 `candidateCount` 和最多十个 `sceneCandidates` 短名。仅地点相似也可能只有一个候选。保存后可用 [shot-context](shot-context.md) 逐镜查看全部候选和实际范围。
- 显式 `scriptScenes`（含空数组）、场头唯一匹配、空场，或每镜均已单独指定场次或声明整镜新增、无关联时，不提示场次缺失。自动匹配不会写入引用。显式指定无效场次仍会被拒绝。
- 回执描述这次保存。重发同一请求仍得原结果。结果不明用 `receipt` 找回，跨轮交接或确认是否已被覆盖用 `change-summary` 加 `requestIds`。输入有误或提交失败时先核对错误，不把预览当成完成。

## 释放自己的锁

长任务到期前 `renew`。正常结束或中途放弃都需解锁。[练习](practice.md)演示自动清理。

```sh
bin/studio "$P" unlock
unset STUDIO_SESSION
bin/studio "$P" lock-status
```

## 分镜局部修改

`get`、`read` 和 `find` 返回本镜现有字段，时长为整数毫秒 `durationMs`。`set` 也可用与交换稿一致的秒数 `duration`，同次只选一种。省略保留原值，`null` 清空可选字段。例如 `"set":{"duration":null,"notes":"镜长待试读"}`。清空画面或时长允许保存，回执提示待补。`audio` 和 `links` 各按整数组替换，先读原件再局部修改。每条台词的 `text` 必填。改声音内容或发声者后，相应下标的人工决定会解除，单改 `note` 则保留。也可在同次更新中明确给出校对后的 `links`。

- 人工确认本镜首句用 `"set":{"links":[{"kind":"audio","cue":0,"target":"b7"}]}`。修正时替换 `target`，取消手工决定用 `"links":[]`，允许查询时自动定位。明确不关联这一句用 `"links":[{"kind":"unlinked","cue":0}]`。整镜新增用 `"links":[{"kind":"added"}]`，不能与局部决定混用。参见[手工关联](../formats.md#手工关联)。
- 整稿回读用 `shot-context`。`summary` 中单稿 `timing` 汇总含台词镜数和已填镜长，`reviewCount` 是空场、缺画面、缺镜长和发声者未明的总数，`review` 最多给十项。多稿批量保存时样本附 `board`，按稿分别查看 `shot-context` 的时长。新建场次和镜头省略短名时，预览与提交会分别生成短名。预览时按场次和镜号核对提示，后续操作以提交或采用回执中的正式身份为准。

## 插镜、复制和场次边界

先读分镜根 `get` 和来源镜 `get`。`scene` 指分镜根 `scenes` 中的场次短名，`before` 指本场现有镜头短名。省略锚点时追加在该场末尾，空场也可用。下面插入占位镜和副本。

```json
{"preview":true,"ops":[{"op":"update","id":"BOARD_ID","ifMatch":"BOARD_TOKEN",
  "set":{"insert":{"scene":"SCENE_KEY","before":"SHOT_KEY","shots":[{},
    {"copy":{"key":"SOURCE_KEY","ifMatch":"SOURCE_TOKEN"}}]}}}]}
```

按上文预览、提交和核对 `data.written[].inserted` 的正式 ID、短名、显示镜号和版本。副本沿用该镜正文和手工来源，创建新身份，原有批注和逐镜选用留在原镜上。先按新画面复核来源与资产。普通插镜按[交换稿](../formats.md#4-文字分镜-storyboard2)写，`duration` 用秒。可同时给 `order` 和 `set.insert`。先排原镜，再按原场次边界找锚点插入。单纯插镜造成的编号顺延不计入 `shotsMoved`。调整场次边界仍和插镜分开办理。剧本场次内也可先给原块的 `order`，再在 `set.blocks` 的完整新顺序中插入新块，保留原块内容和短名。

根的 `set.scenes` 使用完整场次清单。每项传原 `key`、标题 `scene`、非负整数 `count` 和可选的 `scriptScenes`。`count` 按顺序划分镜头，合计等于根下全部镜头数。保留原场次短名，新增场可省略短名自动生成。移动镜头跨场时可同时传完整 `order` 和调整后的 `scenes`。只改顺序会沿用原边界。

拆镜或合镜有多对多关系时，保留现稿，按同一集检出另建备选分镜。为新镜指定稿内短名，随稿交私有 `records`，按一次拆合一条登记。`uses` 填旧镜 `read` 返回的 ID、版本和哈希，`outputs` 填本次新镜短名。记录取舍，核对依据和资产后用 `boardByEpisode` 选稿。例为一拆二，合镜时改用多条 `uses` 和一个输出。

```json
{"path":"workspace/cuts/e1-split.md","text":"门开后切到屋内灯光，复核布景与声音。",
 "uses":[{"target":"OLD_SHOT_ID","version":1,"hash":"HASH_FROM_READ"}],"outputs":["door","lamp"]}
```

## 两镜换序

本地 CLI 先用 `shot-context` 的 `outline:true` 看短名和当前顺序。从 `get` 读取**分镜根**的 `ifMatch`。`swap` 填同稿两个不同的镜头短名，等价于对根对象提交全部子对象 ID 的 `order`，两者二选一。HTTP 沿用完整 order。

```sh
bin/studio "$P" get '{"id":"BOARD_ID"}'
bin/studio "$P" save '{"preview":true,"ops":[{"op":"update","id":"BOARD_ID","ifMatch":"FROM_GET","swap":["m2","m3"]}]}'
```

核对 before.order、after.order、接戏和声音。获准写入后保留同一 ops，去掉 preview，加新 requestId，持锁执行。用 `shot-context` 传换序前的 `after` 查看 orderChanges，再核对总时长和 CSV。换序不会自动改写镜头引用或调整时长。

申请锁返回 PROJECT_LOCKED 时查看 error.details.owner 与 expiresAt，等待到期或由持有人解锁。状态可能变化，用 lock-status 重新确认。
