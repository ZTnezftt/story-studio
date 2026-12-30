---
id: qp-e0h8
status: in_progress
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: bug
priority: 1
tags: [code, hard, discuss]
---
# 资产核心逻辑在Python，Go只是壳

cmd/studio/scripts/asset.py 766行承载全部资产业务，Go侧assets.go仅128行。部署多Python依赖，报错风格两套。

## Acceptance Criteria

承认双语言写进README，或排期迁Go


## Notes

**2026-12-30T10:33:49Z**

研发评估（dev 9b8f63f，Muse 免费版未复测）

README 已明确资产脚本需要 Python 3.9+，cmd/studio/scripts/asset.json 也有运行提示。迁 Go 会同时牵动查询、历史读取、登记计划和审计，当前未提供部署失败样本。请补缺少 Python 或跨语言错误导致停工的实例，区分单文件部署需求与错误提示问题，再评估迁移。

**2026-12-30T11:10:23Z**

补充：高速迭代期不考虑兼容，资产Python壳若阻碍迭代可直接重构，不必等部署失败样本；但迁Go排期由研发评估成本后回复。
