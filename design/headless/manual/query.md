# 01　接手与查询

```sh
bin/studio "$P" handoff
bin/studio "$P" asset boards
bin/studio "$P" describe '{"collection":"shots"}'
```

核对 `data.title`、`project`、`through`、`pendingCount` 和 `changedReferences`。有待同步手改先核实。Git 差异也可能来自已保存的业务修改。按 `episode` 和 `title` 从 `asset boards` 的 `data[]` 选 `board`，同集可能有多稿。`describe` 的 `data.fields` 是按字段名索引的对象。按[分镜对照](shot-context.md)用 `change-summary` 核实范围，再用 `shot-context` 取材。

## 哪些镜头超过 3 秒？全稿多长？

```sh
bin/studio "$P" find '{"collection":"shots","parent":"BOARD_ID","where":{"durationMs":{">":3000}},"select":["position","key","durationMs"]}'
bin/studio "$P" aggregate '{"collection":"shots","parent":"BOARD_ID","metrics":{"n":{"count":true},"ms":{"sum":"durationMs"}}}'
```

- `data.items[]` 中 `position` 是当前镜号，`key` 是稿内短名，`id` 用于跨次定位。全稿统计不加筛选，读 `data.items[0].metrics`，时长单位为毫秒。
- 跨次查询固定响应顶层 `at`。`find` 续页保留原条件，把 `data.next` 传给 `cursor`。目录和历史用 `nextOffset` 续传 `offset`。
- 补读上次保存号之后的变更用 `bin/studio "$P" changes '{"workspace":"both","after":5}'`，替换 5。将 `data.next` 整个对象传回，读完再记 `through`。内部资料不对外交付。
