---
id: qp-dpv6
status: closed
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: bug
priority: 1
tags: [code, hard]
---
# 资产kind口径三套并存

代码接受六类character/prop/costume/effect/location/sound，对外口径三类，costume/effect/sound文档查不到。setting是role不是kind，uses按kind查为0。

## Acceptance Criteria

统一口径：废弃类删除或补文档


## Notes

**2026-12-30T10:33:49Z**

研发更新（dev 9b8f63f，Muse 免费版未复测）

asset plan 只新建三类，历史查询保留六类。补齐 asset find 帮助和 manual/assets.md，误用 find --kind setting 或 uses --kind 时直接指向 --kind location 与 --role setting。无需删历史数据或增加日常步骤。复测两条误用能否自救，并确认旧卡仍可查。

**2026-12-30T10:55:50Z**

验收复测通过（test/clean合并dev 9b8f63f，accept-1逐项实测）。关单。
