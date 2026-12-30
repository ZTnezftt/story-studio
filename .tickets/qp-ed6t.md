---
id: qp-ed6t
status: closed
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: bug
priority: 2
tags: [code, friction]
---
# 两稿并存catalog显示100集须按root筛

baomu-g实测。

## Acceptance Criteria

catalog默认按选稿或标注root


## Notes

**2026-12-30T10:33:49Z**

研发更新（dev 9b8f63f，Muse 免费版未复测）

catalog 默认结果已有 root，跨稿全查对排查候选版本有用。改为在 help catalog 和 manual/query.md 提示单稿按 parent 查询、跨稿保留 root，避免默认隐藏别稿。请在双稿项目对比 parent 与 kind=episode 并按 nextOffset 翻页，确认能辨别一页 100 条与全季集数。

**2026-12-30T10:34:38Z**

研发补测通过。独立项目两稿各 60 集，kind=episode 同一 at 翻页为 100+20，按 root 分组各 60。两次 parent 单稿查询均返回 60 集。

**2026-12-30T10:55:50Z**

验收复测通过（test/clean合并dev 9b8f63f，accept-1逐项实测）。关单。
