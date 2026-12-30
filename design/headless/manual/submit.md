# 06　交稿与候选

已有对象少量字段用 [`save`](save.md)，资产用 [`asset plan`](asset-plan.md)。以下三种请求都先 `preview`，按授权[领锁](save.md)、重读、复核后 `submit`。

对照预览和提交的[本次写入摘要](save.md#本次写入摘要)。只需交换两镜时用[分镜根的 swap](save.md#两镜换序)。整批 `edits` 换序要给分镜根的 `order` 传全部镜头对象 ID。给单镜填写顺序会报错。

## 按 ID 批改

`bin/studio "$P" read '{"target":"SHOT_ID"}'` 返回 `data.object.version` 和 `data.hash`，分别填入 `base` 和 `baseHash`。每项使用自己的凭据。保存到 `$T/request.json`。

```json
{
  "mode":"edit","requestId":"NEW_ID",
  "edits":[{"target":"SHOT_ID","base":1,"baseHash":"FROM_READ","set":{"durationMs":2700}}]
}
```

```sh
bin/studio "$P" preview "@$T/request.json"
```

`bin/studio "$P" validate "@$T/request.json"` 也可预检同一份交稿请求。两种预检都不保存。检查 `data.plan.written` 中的目标、正文和引用。确认后执行 `bin/studio "$P" submit "@$T/request.json"`，再 `read` 回查。

## 用短名提候选

```sh
bin/studio "$P" checkout '{"target":"EPISODE_ID"}' --compact --full-out "$T/episode.json"
bin/studio "$P" locate "{\"basisFile\":\"$T/episode.json\",\"keys\":[\"b4\"]}"
```

`basisFile` 需要完整检出文件。替换实际路径与稿内短名。按 `key` 编辑时由检出依据定位，省略 `target`。

```json
{
  "mode":"candidate","requestId":"NEW_ID","basisFile":"/实际目录/episode.json",
  "edits":[{"key":"b4","set":{"text":"他把工牌留给你了。"}}]
}
```

提交候选后，用 `proposal '{"target":"CANDIDATE_ID","workspace":"both"}'` 核对 `data.candidate` 对应的保护项与冲突。候选不会自动取代正文。采用或拒绝需明确授权。

## 新交一份分镜

剧本入库后重新检出该集。`productFile` 指向完整 `storyboard/1` 产物。以下仅用于新稿。

```json
{
  "mode":"create","requestId":"NEW_ID",
  "basisFile":"/实际目录/episode.json","productFile":"/实际目录/storyboard.json"
}
```

提交后用 `asset boards` 和 `checkout` 回读，释放自己的锁。

prepare.py 校验失败时标准错误输出 JSON，error.code 为 INVALID_REQUEST，文件系统错误为 PREPARE_IO。错误的声音或字幕引用可按 error.path 找到对应的 use，再检查 message 中的镜号。按语速估时的 overrunShots 列出 key 与 excessMs，局部超时可跨镜使用连续 span，整集超时先核对台词量。
