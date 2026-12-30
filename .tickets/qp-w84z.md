---
id: qp-w84z
status: open
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: bug
priority: 2
tags: [code, friction]
---
# 输出文件已存在即失败三处分散

view.go:20、main.go:95、asset.py --json-out各自定义unused filename，六家测试全中。

## Acceptance Criteria

收敛writeNewFile，考虑--force

