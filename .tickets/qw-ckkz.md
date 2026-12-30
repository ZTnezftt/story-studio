---
id: qw-ckkz
status: open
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

