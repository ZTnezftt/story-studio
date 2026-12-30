---
id: qp-xx7d
status: closed
deps: []
links: [qw-smqf]
created: 2026-12-30T09:11:12Z
type: task
priority: 2
tags: [code, friction]
---
# 锁ttl上限3600无强制回收

lease.go:79硬编码，长任务续期，异常未释放靠复制续跑。

## Acceptance Criteria

放宽上限或加force-unlock带审计


## Notes

**2026-12-30T10:33:49Z**

研发评估（dev 9b8f63f，Muse 免费版未复测）

写锁默认 900 秒，上限 3600 秒，支持续期和单笔短锁。延长上限也可能拉长意外退出后的等待，强制回收需确保旧写者无法继续。请用双客户端记录中断时间、expiresAt、过期接手与旧凭据重试结果，区分正常等待和过期仍不能接手。保持现有保护。

**2026-12-30T10:34:38Z**

TestProjectLeaseAndRecovery 已覆盖原进程关闭、过期前拒绝接手、过期后新会话取得锁及旧凭据无法再提交或解锁。尚缺真实环境中超过 expiresAt 仍阻塞的证据。

**2026-12-30T11:27:10Z**

盲测证据（evidence-1 ttl60实测）：过期接手正常、旧凭据全SESSION_INVALID未误释放。真卡点是PROJECT_LOCKED不带expiresAt/owner，等待方不知道等多久。工单改向：锁冲突响应带expiresAt与owner，ttl上限维持。

**2026-12-30T12:16:03Z**

研发交测 · dev `55194ff5e2a4754e39871717b48b59ba48158451` · 本轮为研发定向验证，Muse 免费版独立盲测未测。请从该提交重建，测试方复测后裁决。

按最新取证与 qw-smqf 联测。60 秒过期接手正常，原凭据被拒。维持 1–3600 秒上限及默认 900 秒，不引入强制解锁。补充申请冲突的 owner、expiresAt 和帮助，减少等待方猜测。

复测在 A 续期前后用 B 抢锁，核对到期时间变化和旧凭据失效，检查并发申请只有一位成功。见 TestProjectLeaseAndRecovery 和 TestSingleWriterRacingClaims。

**2026-12-30T13:02:45Z**

第二轮长流程验收通过（dev 55194ff，accept-2八集串行）。关单。
