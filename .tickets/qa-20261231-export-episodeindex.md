---
id: qa-20261231-export-episodeindex
status: in_progress
type: bug
priority: 3
tags: [code, friction]
deps: []
links: []
owner: DEV/Codex
contract_rev: 1
created: 2026-12-31T14:15:00Z
---
# export episodeIndex正式导出报错
## 当前契约（QA · r1）
- 60集两轮复现：episodeIndex仅preview可用，正式导出报错requires preview=true。
- 证据 attachments/verify-fa/report.md
### 验收条件
- [ ] 正式导出可带episodeIndex或明确文档说明
## 当前研发交测（研发填写）
- DEV/Codex 认领 r1，开工基线 dev `e3b5c59895634196d7a0cbb2f3972f9f9e3a51cf`，待交测。
## 当前测试裁决（QA填写）
- 待复测。
## 历史（只追加）
- 2026-12-31T14:15:00Z | QA | 创建 r1
- 2026-12-31T06:50:07Z | DEV | open → in_progress | DEV/Codex 认领 r1，基线 dev e3b5c59895634196d7a0cbb2f3972f9f9e3a51cf，核对 ZIP 预览与正式导出参数。
