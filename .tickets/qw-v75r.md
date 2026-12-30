---
id: qw-v75r
status: open
owner: null
contract_rev: 1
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

## 当前契约（QA · r1 补登记）
沿用原 Acceptance Criteria 与最新 V3 重开 Notes 的要求（简称噪声趋近零且无泛称错认，不能仅靠分级），不改变验收。

## 当前研发交测
尚未针对 V3 重开后要求交测；历史中的 d75dea0 交测及后续裁决保留。

## 当前测试裁决（QA · 2026-12-30T18:51:45Z）
- 版本：实际构建 `8c4986efdc4e0ea29e5e2e838db2e68d3c8e3d62`；当前 dev `57be4d6cb93824b6600ec9944656fb0c52d8d06c` 仅研发管理文档变化。Dot 原生默认执行者，正常产品使用及独立副本控制实验，未做 Muse 免费版复测。B 有旧 checklist 暴露，证据限于实际操作/输出。
- A 8集73镜全部登记，registrationStatus=registered / accuracy needsReview，79条 review（69 visibleWithoutPicture、10 pictureWithoutVisible），51/73镜有疑点，first=0。实际镜头写“笔滚到林晓面前”，卡名“签字笔”无别名仍提示 visibleWithoutPicture；“正联”等简称亦出现。不能把79条全当误报。
- B 17镜全部登记，27条 review（24 visibleWithoutPicture、3 pictureWithoutVisible），16/17镜疑点，first=0。镜头使用“袋子”“手机”，已登记卡名“封口袋”“手机（旧封条照片）”，无别名。
- 控制实验：在隔离 B 副本仅增加“袋子”“手机”两个别名，不改画面、角色、资产视觉描述或镜头。compare 27→13，visibleWithoutPicture 24→10，pictureWithoutVisible仍3，first仍0；疑点镜16→11。证明实际简称/别名机制可减少部分噪声，但不证明全称包含匹配安全或所有剩余提示均是假阳性。新增14镜绑定待核，另见 [qa-20261231-asset-review-scope](qa-20261231-asset-review-scope.md)。
- QA 结论：维持 open，V2 finding 0 为样本差异，复现与最新 V3（22条）相符。建议把“绑定制作资产”和“词面核对”区分，比较手工精确别名、明确同义简称和泛称匹配的收益/错认风险。检查“车/宾利”、同义“笔/签字笔”、画外说话人与同场两人物等正常、异常及回归用例。不要求分镜机械重复资产全名，不把压低数字代替准确性。仍待研发提出等效设计及 Muse 长流程复核。
- 证据：[本次复测报告](../attachments/accept-dot-20261231/report.md#visible与资产引用)、[accept-v3](../attachments/accept-v3/report.md)。

## 历史（续记）
- 2026-12-30T18:51:45Z | QA/Dot | r1 补登记，open 状态保留，复现简称噪声；新增隔离别名对照 27→13，未修改原项目，无关待核另建单，未变更原验收。
