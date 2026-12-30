# QA 工单分支

本分支只存工单与附件，不存产品代码。工具：StoryStudio 自带 studio-qa（从研发线经审核的源码构建），新工单在 .tickets/native/*.md，报告附件在 attachments/<工单ID>/。旧 .tickets/*.md 只读归档。本文供正式切换时复制为 qa 分支 README；切换前不得混用两套写入工具。

## 分支模型
- main：release稳定版，只收发布决策合入，不直接开发
- dev：研发开发线，feat-*从dev分、合回dev
- qa：本分支，工单流转
- test/clean：干净测试环境（main基线+去自动化测试+任务书），研发勿改
- test/baomu-2026-12-30-findings：旧测试报告存档，不再追加

## 流转
1. 测试组织方在 test/clean 拉 dev 代码测试，QA 用 studio-qa new 建单（open）+附件，推 qa；盲测执行者不得看到工单
2. 研发用 studio-qa --role dev ready 找单、claim 认领，在 dev/feat-* 修复，合 dev 后 handoff 完成交测（awaiting_qa）；推 qa，不得关单。实际 CLI 先指定 --dir 和 --actor。
3. 测试方独立复测：review pass 关闭，fail/needs-evidence 打回 open；变更验收用 amend，保留旧契约。
4. dev合main是发布决策，不由测试通过自动触发

## 约定
area：code/skill/agent；severity：hard/friction/polish。证据写 evidence（文件行号/附件路径及脱敏观察事实）。QA 独占 new、amend、review、reopen；研发独占 claim、handoff。双方只通过 CLI 写工单，禁止直接编辑 Markdown 或继续调用 tk。

研发可作出无需改代码的推论：handoff.decision 为 wontfix 或 discuss，写理由和双方证据，进入 awaiting_qa。discuss 不得通过关单，测试方补证据后重新交测。

## Muse 免费版盲测与复测

使用 Muse 免费版做独立盲测，目的是发现 GPT、Claude 等模型可能自行解决、因而未报告的操作困难。组织者在测试者看不到的地方保留工单、旧报告和修复线索。盲测只提供本轮委托、授权素材、干净环境和正常可用的产品说明。需要提示或代做时，记录介入时点，此后的结果标明有协助。

- 建单时记录受测提交、实际模型与测试方式、目标、当时可见的提示、首次卡点、重试或绕路、结果及影响。分开写观察事实、推测原因和建议。只提交脱敏证据。
- 复测时检查能否自己找到入口、从错误中恢复、识别未完成项并核对实际交付。已有功能或说明仍可能难以使用。按证据区分工具、Skill、环境和执行因素。
- 已知问题的定向复测、强模型对照和新一轮独立盲测分别记录。未用 Muse 免费版盲测就写明未测。强模型顺利完成不能单独作为关单依据。仍由测试方按工单验收条件裁决。

研发评估时在工单中简记：困难出现几次、失败后果和恢复成本、哪些用户受益、其他用户会增加哪些步骤或上下文负担、维护与回归风险。比较维持现状、改提示或 Skill、改产品行为，写明取舍和复测方法。仅 Muse 受益时说明收益是否足以覆盖代价。证据不足可先讨论。复测兼顾原卡点和原本顺畅的路径，不能以降低保护或验收标准换取通过。

## 从源码构建

复测前在独立测试副本核对受测提交，按该版本的dev 分支维护清单 design/maintenance.md和构建说明重建 `bin/studio`。工单记录实际受测的代码版本，避免误用 qa 分支的代码或上轮二进制。

discuss/wontfix 裁决规则：研发推论不能只靠论证成立。凡研发要求测试方补证据的，研发也须补自己推论的证据（复现、数据、对照），双方证据齐了才裁决；不能因为研发说得有道理就直接关单。证据不足用 review needs-evidence 打回 open，重新补证后交测。


## 双方必须执行的提交检查

从 dev 的 design/development/qa-cli.md 获取详细操作说明，构建 bin/studio-qa；运行 help / template 发现入口，不得向盲测执行者提供开发文档。每次 push 前同步并核对 QA 基线，--expect 使用实际最新修订。每个提交只含一个角色/actor 的新事件，禁止覆盖历史或强推。双方设定自己的 STUDIO_QA_BIN、STUDIO_QA_ROLE、STUDIO_QA_ACTOR，安装 dev 提供的 qa-pre-commit.sh（已有 hook 则组合，不覆盖），并在暂存后运行 studio-qa --dir QA --role ROLE --actor ACTOR verify --base HEAD --staged；接收者按父提交复核每个提交及可信 Git 身份。角色参数仅流程校验，不是身份认证，部署远端权限与必要检查之前不能宣称不可绕过。

切换时先冻结旧 tk 写入。保留旧文件原字节；QA 对每个未结单用 template new 填写当前契约，然后 new 旧ID --legacy --input FILE。已关闭历史不迁移、不改写，未导入旧单不进入 ready。show 的当前契约是工作依据，history 保存全部旧决定。不得将已有研发自测冒充 QA 裁决。
