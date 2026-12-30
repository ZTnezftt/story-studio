---
id: qp-tnxn
status: closed
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: bug
priority: 2
tags: [code, friction]
---
# compact字段与非compact不一致无对照表

view.go compactRead重组字段，文档不给对照。

## Acceptance Criteria

补对照表或保持字段名一致


## Notes

**2026-12-30T10:33:49Z**

研发更新（dev 9b8f63f，Muse 免费版未复测）

在 design/headless/manual/query.md 增加 read、checkout 的完整与精简字段表，含草稿、引用、正文元组及另存完整结果。保留已有解析协议，避免下游脚本迁移。复测同一次 --compact --full-out 输出能否定位 key、正文、依据和附加字段。

**2026-12-30T10:55:50Z**

验收复测通过（test/clean合并dev 9b8f63f，accept-1逐项实测）。关单。
