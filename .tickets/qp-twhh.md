---
id: qp-twhh
status: closed
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: bug
priority: 2
tags: [code, friction]
---
# renew/unlock不支持--raw与lock不一致

baomu-g实测。

## Acceptance Criteria

统一--raw支持


## Notes

**2026-12-30T10:33:49Z**

研发更新（dev 9b8f63f，Muse 免费版未复测）

lock --raw 用来取得令牌，renew 续用会话，unlock 只报告释放状态。为避免空值误覆盖令牌，保持后两者拒绝 --raw。补齐 unlock 的即时纠错、帮助和 manual/save.md。TestRecoveryHints 覆盖两处误用。请核对失败后原锁仍有效、去掉选项即可续期和解锁。

**2026-12-30T10:34:38Z**

研发补测通过。持有效会话误加 --raw 调用 renew 和 unlock 均失败且仍持原锁，按提示去掉后续期和释放均成功。

**2026-12-30T10:55:51Z**

验收复测通过（test/clean合并dev 9b8f63f，accept-1逐项实测）。关单。
