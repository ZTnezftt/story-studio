# 07　历史与恢复

恢复新增修订，保留历史。示例只恢复镜头时长。获准写入时[领锁](save.md)后重读。

```sh
bin/studio "$P" history '{"target":"SHOT_ID","limit":5}'
bin/studio "$P" get '{"id":"SHOT_ID"}'
bin/studio "$P" restore '{"target":"SHOT_ID","version":1,"base":2,"field":"durationMs"}'
```

- `version` 取历史目标修订，`base` 取当前 `get` 的 `data.version`。历史选择可改用保存号 `at` 或定稿号 `formalVersion`，三选一。定稿整体恢复。
- 通用资产恢复 `data` 的指定顶层字段，`field` 与 `assets` 筛选同样按完整键名查找。中文、连字符和点号原样保留。核对预览的 `before.fields.data` 和 `source.fields.data`，其他字段及引用保持当前版本。
- 省略 `field` 默认恢复该对象。整树用 `"scope":"tree"`，与 `field` 互斥。
- 默认先预览。核对 `data.plan.written[]` 的 `id` 和下列值。单字段恢复看目标字段，历史保存点看 `data.plan.at`。

| 操作 | 当前时长 | 预览结果 |
|---|---|---|
| `save` | `before.durationMs` | `after.durationMs` |
| `restore` | `before.fields.durationMs` | `source.fields.durationMs` |

确认时保留全部原参数，附 `confirm:true`、本次 `data.previewId` 和新请求号。预览失效先重读并重新预览。

```sh
bin/studio "$P" restore '{"target":"SHOT_ID","version":1,"base":2,"field":"durationMs","confirm":true,"previewId":"PREVIEW_ID","requestId":"NEW_ID"}'
bin/studio "$P" get '{"id":"SHOT_ID"}'
bin/studio "$P" diff '{"target":"SHOT_ID","from":2,"to":3}'
```

按实际修订号比对，确认只改了授权字段，再解锁。
