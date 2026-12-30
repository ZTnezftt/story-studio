---
id: qp-xx7d
status: open
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: task
priority: 2
tags: [code, friction]
---
# 锁ttl上限3600无强制回收

lease.go:79硬编码，长任务续期，异常未释放靠复制续跑。

## Acceptance Criteria

放宽上限或加force-unlock带审计

