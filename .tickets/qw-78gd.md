---
id: qw-78gd
status: closed
deps: []
links: []
created: 2026-12-30T13:02:46Z
type: bug
priority: 2
tags: [code, friction, workflow]
---
# 无卡说话人voice无法登记

accept-2：王叔无资产卡，voice无法登记只能detail注明。

## Acceptance Criteria

允许无卡说话人登记或引导建卡

## Notes

**2026-12-30T13:33:11Z**

研发交测 · dev `d75dea00fe8f8b46fd78a14e244b3aafa0f20d29` · 全量 Go 测试、go vet 和研发定向回归通过。Muse 免费版独立盲测未测，请从该提交重建后复测裁决。

原样本无卡发声者只能写说明。保留卡片追溯，错误给出 voice 元素位置和同批建角色卡方法，已建卡无额外步骤。复测 tests/agent_accuracy.py，用跨稿无卡引用检查失败无保存，再同批建卡并核对计划只有 voice 没有 visible。

**2026-12-30T13:51:42Z**

第三轮长流程验收通过（dev d75dea0，accept-3）。关单。
