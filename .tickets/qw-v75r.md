---
id: qw-v75r
status: open
deps: []
links: []
created: 2026-12-30T13:02:46Z
type: bug
priority: 2
tags: [code, friction, workflow]
---
# visible疑点名称匹配噪声过高

accept-2：compare疑点109条suspect59/104，多为画面写车不写黑色宾利即报visibleWithoutPicture58条。噪声高会让agent无视警告。

## Acceptance Criteria

名称匹配容忍简称/别称，或疑点分级

## Notes

**2026-12-30T13:33:11Z**

研发交测 · dev `d75dea00fe8f8b46fd78a14e244b3aafa0f20d29` · 全量 Go 测试、go vet 和研发定向回归通过。Muse 免费版独立盲测未测，请从该提交重建后复测裁决。

原样本 104 镜中 59 镜有疑点。为避免泛称错认，采用分级方案。先列发声不符和疑似仅提及者出镜，其他疑点仍影响待核状态。排序变化，未证明误报数量减少。复测 tests/agent_accuracy.py，核对选稿、摘要和审计样本，样例 3 条中 first 2 条、review 1 条。请另用长流程复核是否更易发现真问题。

**2026-12-30T13:51:42Z**

第三轮：疑点109→31分级可读，car/bag简称噪声仍在。优化建议交研发重新评估：1资产卡加别称字段compare匹配全名+别称；2包含匹配（卡名含画面词算命中）；推荐1+3。画面写全名方案零开发但僵硬易漏。研发评估成本后回复，附证据。

## Notes 追加（QA · 2026-12-31）
V2验收：compare finding0/suspect0，visible疑点清零。关单。

## Notes 追加（QA · 2026-12-31 重开）
V2清零是样本差异非修复，关单过早。V3长流程（dev 8c4986e，8集121镜）compare finding22：简称噪声16（如宾利vs黑色宾利）、旁白voice3、speakerVisible3。
要求研发评估别称字段+包含匹配方案成本与误认风险，附证据回复，不接受仅分级。验收：长流程简称噪声≈0且无泛称错认。
证据 attachments/accept-v3/report.md
