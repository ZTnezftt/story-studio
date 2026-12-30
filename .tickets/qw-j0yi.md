---
id: qw-j0yi
status: closed
deps: []
links: []
created: 2026-12-30T13:02:46Z
type: bug
priority: 3
tags: [code, polish]
---
# span越界报错不指明原文长度

accept-2卡点。

## Acceptance Criteria

报错带原文长度与合法范围

## Notes

**2026-12-30T13:33:11Z**

研发交测 · dev `d75dea00fe8f8b46fd78a14e244b3aafa0f20d29` · 全量 Go 测试、go vet 和研发定向回归通过。Muse 免费版独立盲测未测，请从该提交重建后复测裁决。

越界后曾靠手数修正。音轨和字幕共用校验，错误带具体 span 路径、原文码点长度和合法范围。正确输入无额外步骤。复测 tests/creative.py，覆盖越界、错误类型、空区间和合法切分，保持覆盖与重叠检查。

**2026-12-30T13:51:42Z**

第三轮长流程验收通过（dev d75dea0，accept-3）。关单。
