---
id: qw-smqf
status: open
deps: []
links: []
created: 2026-12-30T11:27:10Z
type: bug
priority: 2
tags: [code, friction]
---
# PROJECT_LOCKED不带expiresAt/owner

evidence-1锁实测：B尝试持锁报PROJECT_LOCKED无过期时间与持有人，等待方无法判断等多久。

## Acceptance Criteria

锁冲突响应带expiresAt和owner

