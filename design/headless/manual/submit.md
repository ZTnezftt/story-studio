# 06　交稿与候选

已有对象少量字段用 [`save`](save.md)，资产用 [`asset plan`](asset-plan.md)。以下三种请求都先 `preview`，按授权[领锁](save.md)、重读、复核后 `submit`。

对照预览和提交的[本次写入摘要](save.md#本次写入摘要)。只需交换两镜时用[分镜根的 swap](save.md#两镜换序)。整批 `edits` 换序要给分镜根的 `order` 传全部镜头对象 ID。给单镜填写顺序会报错。

## 按 ID 批改

`bin/studio "$P" read '{"target":"SHOT_ID"}'` 返回 `data.object.version` 和 `data.hash`，分别填入 `base` 和 `baseHash`。每项使用自己的凭据。已有对象通过 ID 编辑时，`validate`、`preview` 和 `submit` 都核验这两个值，候选也一样。用 `base:0` 新建不填摘要。保存到 `$T/request.json`。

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

提交候选后，用 `proposal '{"target":"CANDIDATE_ID","workspace":"both"}'` 核对 `data.candidate` 对应的保护项与冲突。同批新类型和卡片可一起试算，只有采用才发布。`hiddenReferences` 表示默认视图隐藏了笔记引用，不能据此清空原稿。候选不会自动取代正文。采用或拒绝需明确授权。

候选中的 `refs`、`noteRefs` 未写版本时，以提候选时的已保存版本为准。管理方用 `workspace:"both"` 核对 `referenceInputs`。例如参考笔记从第 1 版改成第 2 版，采用会返回 `INPUT_CHANGED`。核实后重新提案。若原本明确选了第 1 版，采用仍引用第 1 版。同批互引跟随同批结果。`inputPolicy` 只控制检出依据，不能替代对笔记的核对。

## 直引小说选段

`bin/studio --skill episode DIR` 和 `bin/studio --skill prepare` 生成的剧本包可带 `sourceKeys`。保留整个包和配套 `basisFile`，提交方不要手拼或删减选区。提交与候选采用会重新核验[选区及上级](sources.md#按原文选区核对)。新剧本的 `sourceBasis` 与实际输入必须一致，取材关系和原文记录只能指向这些段落。直接写内部草稿时也能随 `mode=edit` 使用该范围。它不能缩小按短名编辑已有正文的检查范围，也不能与 `inputPolicy=pinned` 同用。需要引用整章或原著全本时沿用完整检出。

`productFile` 可放标准产物，也可放以 `product` 为主体的交稿包。包外层只另收 `links`、`records`、`noteRefs`、`sourceBasis` 和 `sourceKeys`。例如 `noteRefs` 放在包里与直接传入等效，不能两处重复。`basisFile`、模式和请求号写在提交请求。重复的 JSON 键或不能原样表示的数字应先修正，准备脚本不会替你选值或舍入。

## 新交一份分镜

剧本入库后重新检出该集。`productFile` 指向完整 `storyboard/2` 产物。以下仅用于新稿。导演可先交 `scene` 与 `shots`，多场用 `scenes`，由 [bin/studio --skill prepare](../../../.agents/skills/story-project/references/creative.md#开始独立的分镜任务) 封装。场镜短名可省略。预览和提交时检查[场次提示](save.md#本次写入摘要) `summary.sceneWarnings`，按绑定剧本复核，勿按候选顺序猜测关联。按实际回执 `data.scenes` 和 `data.shots` 核对身份、顺序、镜号及版本，预览生成的短名和 ID 不用于后续编辑。

```json
{
  "mode":"create","requestId":"NEW_ID",
  "basisFile":"/实际目录/episode.json","productFile":"/实际目录/storyboard.json"
}
```

提交后用 `asset boards` 和 `checkout` 回读，释放自己的锁。

bin/studio --skill prepare 校验失败时标准错误输出 JSON，error.code 为 INVALID_REQUEST，文件系统错误为 PREPARE_IO。按 error.path 定位场、镜、声音项或手工关联。成功时按[声音复核](../../../.agents/skills/story-project/references/storyboard.md#声音复核)逐镜试读、逐场对照。`--target-ms` 只和填齐的镜长合计比较。
