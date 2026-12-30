---
id: qp-9x7h
status: in_progress
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: task
priority: 2
tags: [code, hard, discuss]
---
# edition v1/v2/v3三代资产格式共存

asset.py默认v3回退v2/v1只读，集合名散布，查询审计兼容三代。

## Acceptance Criteria

定迁移截止，旧版转导出工具


## Notes

**2026-12-30T10:33:49Z**

研发评估（dev 9b8f63f，Muse 免费版未复测）

Library 默认优先 v3，无卡时回退旧版，plan 拒绝旧版写入。移除查询可能切断旧稿追溯。请用独立旧目录验证显式 --edition、默认读取与拒写，给出混用故障或维护成本，再决定旧格式退出及导出方案。未迁移任何作品。

**2026-12-30T11:10:23Z**

裁决：项目高速迭代期不考虑兼容。v1/v2读取回退可直接删除，只保留v3；旧作品目录保留原样不转换。按此修复，不再discuss。
