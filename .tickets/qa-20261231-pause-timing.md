---
id: qa-20261231-pause-timing
status: in_progress
type: bug
priority: 2
tags: [skill, friction, timing]
deps: []
links: []
owner: DEV/Codex
contract_rev: 1
created: 2026-12-31T10:11:00Z
---
# 镜长估算不计标点停顿，逐镜拥挤无提示
## 当前契约（QA · r1）
- 样本：60集盲测ep1镜2，对白"刘叔，开车。别让她上来了，挤死了。"14字3处停顿，镜长4秒。字数/语速看似3.5字/秒达标，计停顿自然说完约5秒，时长低估。
- 影响：逐镜拥挤系统性低估，整集时长达标是假象。
- 要求评估：试读流程计入标点停顿（逗号/句号/省略号），或逐镜拥挤提示。
- 证据：attachments/hongguo-60/report.md
### 验收条件
- [ ] 含多停顿对白镜长估算与自然试读一致
## 当前研发交测（研发填写）
- DEV/Codex 认领 r1，基线 dev fa353bd7e6f5d8503bec1b2a7e600510e1e89549，评估含停顿的逐镜试读与镜长核对。
## 当前测试裁决（QA填写）
- 待复测。
## 历史（只追加）
- 2026-12-31T10:11:00Z | QA | 创建 r1 | 用户指出停顿问题。
- 2026-12-31T04:10:41Z | DEV | open → in_progress | DEV/Codex 认领 r1，基线 dev fa353bd7e6f5d8503bec1b2a7e600510e1e89549，评估含停顿的逐镜试读与镜长核对。
