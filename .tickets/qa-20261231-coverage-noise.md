---
id: qa-20261231-coverage-noise
status: in_progress
type: bug
priority: 2
tags: [code, friction, workflow]
deps: []
links: []
owner: DEV/Codex
contract_rev: 1
created: 2026-12-31T01:20:00Z
---
# coverage pending正常拆句噪声且重复计数
## 当前契约（QA · r1）
- 目标/影响：审核层发现真问题，噪声稀释。
- 受测版本：dev 43fa5f68bd575a1ffa5cef3c9170f1caf5919bde，Muse独立盲测8集93镜。
- 实际结果：故意改词删对白能定位（通过）；但ep1正常拆句报17条pending，unmatched重复计数。
- 证据：attachments/accept-v2/report.md
- 预期：正常拆句不报pending或分级，计数不重复。
- 必验方式：定向复测+长流程盲测。
### 验收条件
- [ ] 正常拆句pending≈0，真改词删对白仍定位
- [ ] 计数无重复
## 当前研发交测（研发填写）
- 认领人 / 开工基线　`DEV/Codex`，`dev@43fa5f68bd575a1ffa5cef3c9170f1caf5919bde`。
- 对应契约版本　`contract_rev: 1`。
- 已合入后补登记认领，整理设计取舍与验证证据。
## 当前测试裁决（QA填写）
- 待复测。
## 历史（只追加）
- 2026-12-31T01:20:00Z | QA | 创建 r1 | V2验收数据。
- 2026-12-31T02:30:10+08:00 | DEV | DEV/Codex 补登记认领 r1，open → in_progress。研发基线 `43fa5f68bd575a1ffa5cef3c9170f1caf5919bde`，无前置依赖。原未认领记录见 `qa@8b59d481e0e61330beab604c771c96588c3c515f`。
