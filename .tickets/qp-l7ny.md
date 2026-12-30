---
id: qp-l7ny
status: closed
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: bug
priority: 2
tags: [code, friction]
---
# 默认limit=40无文档提示

query.go:28默认40，catalog help不说页大小。

## Acceptance Criteria

help写明或catalog默认全量


## Notes

**2026-12-30T10:33:49Z**

研发更新（dev 9b8f63f，Muse 免费版未复测）

help catalog 已区分分集、分镜 100 条和其他 40 条。补充 manual/query.md 的普通页大小、跨稿误读和筛选示例。避免默认全量占用上下文。tests/agent_session.py 验证 101 条索引续页。请再查普通目录超过 40 条时能否沿用 at 和 nextOffset 取全。

**2026-12-30T10:55:50Z**

验收复测通过（test/clean合并dev 9b8f63f，accept-1逐项实测）。关单。
