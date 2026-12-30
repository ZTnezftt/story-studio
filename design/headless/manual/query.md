# 01　接手与查询

```sh
bin/studio "$P" handoff
bin/studio "$P" asset boards
bin/studio "$P" describe '{"collection":"shots"}'
```

核对 `data.title`、`project`、`through`、`pendingCount` 和 `changedReferences`。有待同步手改先核实。Git 差异也可能来自已保存的业务修改。按 `episode` 和 `title` 从 `asset boards` 的 `data[]` 选 `board`，同集可能有多稿。`describe` 的 `data.fields` 是按字段名索引的对象。按[分镜对照](shot-context.md)用 `change-summary` 核实范围，再用 `shot-context` 取材。

## 查内部笔记

接手时如需核对修订说明，先列出获准查看的笔记，再按需取正文。

```sh
bin/studio "$P" describe '{"workspace":"internal","collection":"notes"}'
bin/studio "$P" find '{"workspace":"internal","collection":"notes","select":["id","commit"],"limit":20}'
```

Markdown 笔记用 `id` 定位。集合 `notes` 没有镜头的 `key` 或剧集的 `title`。取正文可按同一 `at` 筛选目标 `id`，在 `select` 中加入 `text`。遇到 `UNKNOWN_FIELD` 时，用相同的 `workspace`、`collection` 和读取时点查 `describe`，按 `data.fields` 的键修正。笔记里的时间和范围还需与保存记录核对。

## 哪些镜头超过 3 秒？全稿多长？

```sh
bin/studio "$P" find '{"collection":"shots","parent":"BOARD_ID","where":{"durationMs":{">":3000}},"select":["position","key","durationMs"]}'
bin/studio "$P" aggregate '{"collection":"shots","parent":"BOARD_ID","metrics":{"n":{"count":true},"ms":{"sum":"durationMs"}}}'
```

- `data.items[]` 中 `position` 是当前镜号，`key` 是稿内短名，`id` 用于跨次定位。全稿统计不加筛选，读 `data.items[0].metrics`，时长单位为毫秒。
- 跨次查询固定响应顶层 `at`。`find` 续页保留原条件，把 `data.next` 传给 `cursor`。目录和历史用 `nextOffset` 续传 `offset`。
- 补读上次保存号之后的变更用 `bin/studio "$P" changes '{"workspace":"both","after":5}'`，替换 5。将 `data.next` 整个对象传回，读完再记 `through`。内部资料不对外交付。

## 一次找齐位置和重复组

```sh
bin/studio "$P" search '{"q":"钥匙","kind":"block","root":"SCRIPT_ID"}'
bin/studio "$P" search '{"q":"门厅","kind":"paragraph","root":"NOVEL_ID","at":2}'
bin/studio "$P" search '{"duplicates":true,"kind":"block","root":"SCRIPT_ID"}'
bin/studio "$P" search '{"duplicates":true,"kind":"shot"}'
bin/studio "$P" asset compare 钥匙 --summary
```

看 `location`、`shotCount` 和 `shots`。重复组按完整对白或画面文字相等统计，示例最多八项。分页固定 `data.at`，把 `nextOffset` 作为下一次 offset。`impact` 的 `groupBy=episode` 返回 `unit=episode`、`total` 集和跨页去重的 `totalShots` 镜。先取计数再决定需要哪些明细，未读完的页明确标为未核。
