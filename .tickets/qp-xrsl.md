---
id: qp-xrsl
status: closed
deps: []
links: []
created: 2026-12-30T09:15:12Z
type: bug
priority: 2
tags: [code, friction, workflow]
---
# 修订前段后链式待核须逐集确认才能assemble

baomu-g：修订前20集后第21集起逐集链式待核，须确认40集才能assemble。

## Acceptance Criteria

批量确认或只核受影响集


## Notes

**2026-12-30T10:33:49Z**

研发更新（dev 9b8f63f，Muse 免费版未复测）

三集先复现旧版问题。现在仅当上集只更新了自动记录的前集版本，其他内容、引用和输入均相同，才停止继续传播。显式采用的笔记、未同步文件仍须核对。临时 60 集合成稿改前 20 集后仅第 21 集待核，照用原文后第 22–60 集哈希全未变，汇总预览通过。再改第 21 集场景，只有第 22 集待核。省下 39 次无效确认，未提供批量跳过。复测见 tests/original_episodes.py 的 continuity，另检查实际跨集约束。

**2026-12-30T10:55:51Z**

验收复测通过（test/clean合并dev 9b8f63f，accept-1逐项实测）。关单。
