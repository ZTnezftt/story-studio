# 02　追溯依据

先定位受影响的镜头，再对比当时采用的台词和现稿。

```sh
bin/studio "$P" impact '{"collection":"shots","locate":true}'
bin/studio "$P" refs '{"id":"SHOT_ID","direction":"out","kind":"audio"}'
bin/studio "$P" basis '{"from":"SHOT_ID","to":"BLOCK_ID","kind":"audio"}'
bin/studio "$P" get '{"id":"BLOCK_ID"}'
```

- `refs` 查来源用 `out`，反查使用者用 `in`。按 `data.items[].via` 的每条边填写 `from`、`to`、`kind`。一镜多句要逐句核对。
- `basis` 的 `data.data` 是采用版，`get` 的 `data` 是现稿。对比 `version` 和 `text`。`data.reference.status=changed` 表示来源已有变化。

## 追到采用版所用的原著

把两处 2 换成上一步 `basis` 的 `data.data.commit`。

```sh
bin/studio "$P" refs '{"id":"BLOCK_ID","direction":"out","at":2}'
bin/studio "$P" basis '{"from":"BLOCK_ID","to":"PARAGRAPH_ID","kind":"adapted_from","at":2}'
```

先确认有 `adapted_from` 再查第二条。用段落和父章的 `position` 定位章段。没有引用时，相似文字只能作为线索。仅查指定修订的来源和使用者用 `refs '{"target":"ID","version":1}'`。

## 按原文选区核对

`locate` 接受同一次完整检出的 `basisFile`。一般查短名传 `keys`，核对整份检出。只核对小说段落时，改传 `sourceKeys`，如 `{"basisFile":"/私有目录/book.json","sourceKeys":["p1","p3"]}`。二者互斥，每次 1 至 1000 个互异短名。同一份检出可以分批查询。

所选段落、父章和书根须保持原身份、版本及顺序，且无待同步修改。项目和原保存历史仍须一致。`otherChangeCount` 与 `otherChanges` 给出这次选区外的数量和短名示例。必要时对照原版与现行版。若其他段实际影响改编，先重新检出并修订对应草稿。分批查到的示例可能属于同一次创作的其他批次。
