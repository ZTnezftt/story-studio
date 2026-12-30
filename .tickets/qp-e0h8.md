---
id: qp-e0h8
status: open
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: bug
priority: 1
tags: [code, hard]
---
# 资产核心逻辑在Python，Go只是壳

cmd/studio/scripts/asset.py 766行承载全部资产业务，Go侧assets.go仅128行。部署多Python依赖，报错风格两套。

## Acceptance Criteria

承认双语言写进README，或排期迁Go

