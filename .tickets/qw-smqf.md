---
id: qw-smqf
status: closed
deps: []
links: [qp-xx7d]
created: 2026-12-30T11:27:10Z
type: bug
priority: 2
tags: [code, friction]
---
# PROJECT_LOCKED不带expiresAt/owner

evidence-1锁实测：B尝试持锁报PROJECT_LOCKED无过期时间与持有人，等待方无法判断等多久。

## Acceptance Criteria

锁冲突响应带expiresAt和owner

## Notes

**2026-12-30T12:16:03Z**

研发交测 · dev `55194ff5e2a4754e39871717b48b59ba48158451` · 本轮为研发定向验证，Muse 免费版独立盲测未测。请从该提交重建，测试方复测后裁决。

与 qp-xx7d 同一申请锁路径。原来一次实测中 B 申请被拒后须另查状态，renew 已有详情。现在捕获 ErrBusy 后重新读当前锁，PROJECT_LOCKED 返 details.owner 和 expiresAt，不返会话凭据。若复查时已释放可见 locked=false。额外读取仅在冲突发生时。

研发实测 JSON 与 --raw 报错均与 lock-status 一致，1 秒过期后 B 可接手，旧凭据续期、解锁均被拒。

双客户端复测时，A 持锁后 B 申请，比较 lock-status 与错误详情，续期后再试；过期后 B 接手，A 旧凭据续期、解锁和写入均应失败。核对 --raw 失败只写标准错误。见 TestProjectLeaseAndRecovery。

**2026-12-30T13:02:45Z**

第二轮长流程验收通过（dev 55194ff，accept-2八集串行）。关单。
