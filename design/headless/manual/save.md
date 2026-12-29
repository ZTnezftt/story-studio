# 05　局部修改与写锁

`get → save` 适合已有对象的字段更新。[批量交稿](submit.md)另用 `edits`。只读、试算无需锁。

## 领锁并重读

获准保存时在同一 Shell 执行。领锁失败就停止写入。已有自己的有效会话可沿用。凭据勿写入文件或日志。

```sh
bin/studio "$P" lock-status
STUDIO_SESSION=$(bin/studio "$P" lock '{"actor":"agent/editor"}' --raw)
export STUDIO_SESSION
bin/studio "$P" get '{"id":"SHOT_ID"}'
```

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

## 释放自己的锁

长任务到期前 `renew`。正常结束或中途放弃都需解锁。[练习](practice.md)演示自动清理。

```sh
bin/studio "$P" unlock
unset STUDIO_SESSION
bin/studio "$P" lock-status
```
