---
id: qw-ckkz
status: closed
deps: []
links: []
created: 2026-12-30T13:02:46Z
type: bug
priority: 1
tags: [code, hard, workflow]
---
# prepare输出已存在拒绝导致误提交旧版board

accept-2：prepare输出已存在被拒后误提交旧版board1（73s），旧文件冒充新结果。

## Acceptance Criteria

拒绝时明确旧文件时间/哈希，或自动唯一命名并返回实际路径

## Notes

**2026-12-30T13:33:11Z**

研发交测 · dev `d75dea00fe8f8b46fd78a14e244b3aafa0f20d29` · 全量 Go 测试、go vet 和研发定向回归通过。Muse 免费版独立盲测未测，请从该提交重建后复测裁决。

accept-2 一次准备失败后误交旧分镜。保留独占创建，冲突提示旧文件时间、路径及换名重试，示例在失败时停止，避免自动改名后仍引用旧路径。外部调用者仍须检查退出码。复测 tests/creative.py，检查冲突无成功输出、旧文件不变、新路径重试成功。

**2026-12-30T13:51:42Z**

第三轮长流程验收通过（dev d75dea0，accept-3）。关单。
