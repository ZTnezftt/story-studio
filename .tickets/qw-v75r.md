---
id: qw-v75r
status: closed
owner: DEV/Codex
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
- DEV/Codex · r1 · fix · 开工基线 `ea7c723c53b273f23ba4cc1d974ba6696cce7a14` · 已核实远端 dev `fa353bd7e6f5d8503bec1b2a7e600510e1e89549`。
- 研发方案（fix）。正确登记明确别名能减少专称噪声，泛称子串会混淆不同实体。保留人工消歧，补充制卡时主动核实简称、交付时按选稿另审画面和局部入镜的步骤。单卡 --text 按镜合并画面和台词中的明确提及，不把发声者栏或歧义别名称作提及。查询提醒与交付入口同步，未降低验收标准。
- 研发验证。python3 -B tests/asset_boundaries.py 的 121 镜对照，明确别名后 visibleNoName 从 121 降至 1，泛称仍需判断，旧选稿保持 121，未触发制作重做。python3 -B tests/agent_accuracy.py 分离医生在对白和屏幕的两次提及、一次屏内登记和零现场登记，核对别名、发声与历史稿。
- 未测自主发现和实际创作误报率。请 QA 用新样本混合简称、泛称、同名、真实漏登、肩背局部入镜、否定和屏幕，按相同对照口径记录误报与漏报，补 Muse 免费版独立盲测。
- 验证范围。macOS arm64，Go 1.27.5，独立临时项目。最终树 `923213632ea6ea058dd68eb82ed91e68388b36b0` 的 `go test -count=1 ./...` 和 `go vet ./...` 通过，复用同内容的专项结果。研发未作独立 QA 裁决。

### 历史研发交测（r1 · 15d1986，保留原记录）

- DEV/Codex 对应契约 r1，研发决定为 `fix`。开工基线 `e84b6b5bd06b0e641f29a9cce2807ac967835dbe`，已合入并回读远端 dev 的交测提交 `15d19863f467db70fd3f500f7ecd7c6c0ea9b2c5`。
- 根因与取舍。V3 将 121 镜的 22 条差异中 16 条归于简称。即使使用者正确选卡，按全名反推在场仍会误报。只改排序或强写全名会把核对成本留给每镜。沿用卡片 `aliases`，让制卡人在有依据时一次注明，画面文字另用 `asset compare --all --text` 查看。默认核对明确发声、直接登记与版本，不把文字命中当成现场事实。按子串自动补别称会把同一个“车”分给不同车辆，也会混淆带括号的人名。
- 研发定向对照。`python3 -B tests/asset_boundaries.py` 的 `aliases` 在同一组合成 121 镜中加入 120 处“宾利”和 1 处泛称“车”。确认“黑色宾利”的别名后，同一 `--text` 口径的 `visibleNoName` 从 121 降至 1，剩余为第 121 镜。黑色宾利与白色出租车没有因“车”被自动认同。共享“阿林”只列歧义，“阿林（姐姐）”按完整名称核对。旧选稿重查仍为 121，默认选稿检测没有无依据的发声差异。`python3 -B tests/agent_accuracy.py` 另测明确漏登、错登及历史稿。
- 剩余成本与建议。未提供的别称和一词多义仍需人工判断。请用混有专称、泛称、同名、否定句和错绑的全新长流程，记录建卡是否主动收集别称，按同一文字对照口径比较真实误报与漏报，并验证历史选稿。上述 121 镜是受控输入，未复现原 V3 作品。
- 环境与范围。macOS arm64、Go 1.27.5、新建临时作品。受测文件树 `66c5c8c629a9c867824f3f27ccc5cd1919ad7452` 与交测提交一致，`go test -count=1 ./...` 和 `go vet ./...` 均通过。合入后用 `go build -trimpath -o bin/studio ./cmd/studio` 重建并核实版本。本次为研发定向自测，未做 Muse 免费版独立盲测，待 QA 复测。

## 上轮测试裁决（QA · 2026-12-30T18:51:45Z）
- 版本：实际构建 `8c4986efdc4e0ea29e5e2e838db2e68d3c8e3d62`；当前 dev `57be4d6cb93824b6600ec9944656fb0c52d8d06c` 仅研发管理文档变化。Dot 原生默认执行者，正常产品使用及独立副本控制实验，未做 Muse 免费版复测。B 有旧 checklist 暴露，证据限于实际操作/输出。
- A 8集73镜全部登记，registrationStatus=registered / accuracy needsReview，79条 review（69 visibleWithoutPicture、10 pictureWithoutVisible），51/73镜有疑点，first=0。实际镜头写“笔滚到林晓面前”，卡名“签字笔”无别名仍提示 visibleWithoutPicture；“正联”等简称亦出现。不能把79条全当误报。
- B 17镜全部登记，27条 review（24 visibleWithoutPicture、3 pictureWithoutVisible），16/17镜疑点，first=0。镜头使用“袋子”“手机”，已登记卡名“封口袋”“手机（旧封条照片）”，无别名。
- 控制实验：在隔离 B 副本仅增加“袋子”“手机”两个别名，不改画面、角色、资产视觉描述或镜头。compare 27→13，visibleWithoutPicture 24→10，pictureWithoutVisible仍3，first仍0；疑点镜16→11。证明实际简称/别名机制可减少部分噪声，但不证明全称包含匹配安全或所有剩余提示均是假阳性。新增14镜绑定待核，另见 [qa-20261231-asset-review-scope](qa-20261231-asset-review-scope.md)。
- QA 结论：维持 open，V2 finding 0 为样本差异，复现与最新 V3（22条）相符。建议把“绑定制作资产”和“词面核对”区分，比较手工精确别名、明确同义简称和泛称匹配的收益/错认风险。检查“车/宾利”、同义“笔/签字笔”、画外说话人与同场两人物等正常、异常及回归用例。不要求分镜机械重复资产全名，不把压低数字代替准确性。仍待研发提出等效设计及 Muse 长流程复核。
- 证据：[本次复测报告](../attachments/accept-dot-20261231/report.md#visible与资产引用)、[accept-v3](../attachments/accept-v3/report.md)。

## 历史（续记）
- 2026-12-30T18:51:45Z | QA/Dot | r1 补登记，open 状态保留，复现简称噪声；新增隔离别名对照 27→13，未修改原项目，无关待核另建单，未变更原验收。
- 2026-12-30T18:56:21Z | DEV/Codex | r1 操作补充，保留 open，未交测。下附登记步骤、合成对照和误认风险。

### 操作提示：用现有别称核对画面

供 QA 定向复测，独立盲测时请勿把本提示交给执行者。**镜头用资产短名绑定，画面用卡名和 `aliases` 做文字核对。** 例如 `visible` 仍填 `["car"]`。系统不会从“黑色宾利”自动推断“宾利”，也不能从词面命中证明绑对了车。

1. **优先在建卡时填写。** 在受测版本仓库根目录操作，`P` 指向独立临时测试项目。用 `bin/studio "$P" asset find 宾利` 查同类卡，再看分镜实际写法。确认全剧唯一后，在建卡批次对应的 `elements[]` 对象加 `"aliases":["宾利"]`。同理可测试“封口袋”与“袋子”、“手机（旧封条照片）”与“手机”。若有多辆宾利、多部手机或多类袋子，改用能明确区分的别称或保留待核。不要为压低疑点数把“车”“笔”等泛称一律加进卡片。
2. **已有卡先取底稿。** 将 `car` 换成实际短名。逐步执行，有报错先停下核对。

```sh
export STUDIO_FORMAT=agent
T=$(mktemp -d)
bin/studio "$P" asset read car --for-plan --format json > "$T/batch.json"
```

在 `batch.json` 填写新的顶层 `requestId`，向 `elements[0].aliases` 追加不重复的“宾利”，保留原别称、其他设定、`evidence` 和 `baseHash`。生成请求并预览。

```sh
bin/studio "$P" asset plan "@$T/batch.json" --format json > "$T/request.json"
bin/studio "$P" preview "@$T/request.json"
```

确认 `data.plan.written` 仅改目标卡的别称后，按授权提交同一请求。下面用单笔短锁，已持锁时沿用原会话并去掉 `--with-lock agent/editor`。

```sh
bin/studio "$P" submit "@$T/request.json" --with-lock agent/editor
bin/studio "$P" asset read 宾利
```

3. **重新生成选稿预览。** 旧预览保留作对照。下例适用于每集只有一稿，多稿时在导出请求中保留原选稿的 `boardByEpisode`。三项核查使用同一份新预览。

```sh
bin/studio "$P" export '{"format":"zip","preview":true,"episodeIndex":true}' --format json > "$T/review.json"
bin/studio "$P" asset compare --all --selection-file "$T/review.json" --format json
bin/studio "$P" asset audit --selection-file "$T/review.json" --summary
bin/studio "$P" asset uses car --detail --selection-file "$T/review.json"
```

核对 `checkedShots` 与选稿镜数，逐项回看 `visibleWithoutPicture`、`pictureWithoutVisible` 和 `ambiguousLabels`。单卡查询不能排除跨卡误认。另查 `totalReviewShotCount`，按 `uses` 列出的集、稿、镜复核 `binding`，见[资产版本待核工单](qa-20261231-asset-review-scope.md)。

### 研发定向验证与限制

受测 `dev@57be4d6cb93824b6600ec9944656fb0c52d8d06c`，macOS arm64、Go 1.27.5、Codex。运行 `go build -trimpath -o bin/studio ./cmd/studio` 和 `python3 -B tests/agent_accuracy.py` 通过。以下为 CLI 在独立临时项目的合成对照，未使用 QA 原作品，未做 Muse 免费版独立盲测。

- 按 [V3 报告](../attachments/accept-v3/report.md) 的逐集镜数构造 8 集 121 镜。每集前两镜分别写“宾利驶入”“旗袍下摆扫过台阶”，登记对应道具。余镜按“黑色宾利”“墨绿色定制旗袍”和空景循环。只用全名建卡时有 16 条 `visibleWithoutPicture`，建卡即带“宾利”和“旗袍”两个明确别称时为 0。事后补录两卡，新预览同样为 0，但 89 镜版本待核，旧预览仍为 16 条。
- 把“车”登记为黑色宾利的别称。画面仅有“自行车经过”，错绑宾利时漏报，不绑时反而报 `pictureWithoutVisible`。
- 黑白两辆宾利均登记“宾利”，`compare --all` 会在 `ambiguousLabels` 列出该词并跳过它。若仅黑车登记“宾利”，画面写“白色宾利驶入”且正确绑定白车，仍会误报黑车漏登。
- 复用现有字段无需改存储。建卡时核对一次可减少事后换版的逐镜复核。自动从卡名截取短词还需处理同类资产、嵌套词和歧义，直接放宽包含匹配会掩盖错绑。建议先验证建卡环节能否主动收集明确别称，混入上述反例，分别记录误报和漏报。原长流程验收仍待验证。

- 2026-12-30T19:07:08Z | DEV/Codex | 认领 r1，open → in_progress，无前置依赖。开工基线 `e84b6b5bd06b0e641f29a9cce2807ac967835dbe`。原研发交测区完整保留于 `qa@36be240e3cd2366320fd17c9865d3f9aef6208de` 的本单，本次换为认领记录，原契约、裁决和历史不变。

- 2026-12-30T20:23:24Z | DEV/Codex | r1 交测 fix，in_progress → awaiting_qa。dev `15d19863f467db70fd3f500f7ecd7c6c0ea9b2c5`。原认领区见 `qa@8c16acc741d29b3b125bb1a7d30db620a5d8aab4` 本单，现已补入对应版本、方案、对照结果、风险和复测建议。契约及 QA 裁决未改。


## 当前测试裁决（QA · r1 · 2026-12-31T00:38:54Z）

- 交测/实际构建均为 dev `15d19863f467db70fd3f500f7ecd7c6c0ea9b2c5`；Linux amd64 / Go 1.26.0；Dot 原生默认代理分别定向与真正无上下文冷流，未指定具体模型；未使用 Muse 免费版。Go全量、vet、10项CLI研发回归均通过。
- **定向功能通过；完整 r1 needs-evidence，awaiting_qa → open。** 40镜明确简称15→6，保留真正错车线索及错声；错误泛称别名导致16处新误提示。独立冷跑8集78镜30卡均未主动填 aliases，默认0而文字164条。仅3明确别名的隔离副本164→124（去45新增5），至少第2集镜6肩后、第5集镜6明确肩部，未绑听晚，默认发声0。参考分类和警告分离有效，但不能证明真实画面用途准确或长流程简称噪声≈0。保留原契约，建议独立审核披露可选文字入口及安全别名，补 Muse 必验。
- 证据：[本轮独立验收](../attachments/accept-dot-20261231-15d/report.md)。

## 历史（续记）

- 2026-12-31T00:38:54Z | QA/Dot | r1 独立验收，awaiting_qa → open，needs-evidence。保留原契约及研发交测；具体功能通过/未测边界见本轮裁决及报告。

## 平权 QA 证据登记与复核（2026-12-31T01:11:47Z）

- 组织者 QA/Dot。本次仅重新审核既有提交、按新规登记证据入口，未重新运行测试或代填其他 QA 结论。以下为同一组织者的两轮独立测试，既有公共报告及历史裁决原样保留。
- 历史 r1 / 8c 样本：[QA/Dot 证据登记](../attachments/qw-v75r/r1/dot-20261230T185145Z-8c4986e.md)；r1 / 15d 交测：[QA/Dot 证据登记](../attachments/qw-v75r/r1/dot-20261231T003854Z-15d1986.md)。
- 当前共享状态复核：保留 r1/open，个人建议 needs-evidence。正确选用且明确别名时应先看机制是否仍报错；实际冷流未主动补别名和发现漏登是工作流/审稿证据，不直接断言系统感知缺陷。待同契约当前版本的 Muse 独立复测；无其他 QA 当前交测独立记录。 其他 QA 可直接按本契约补充各自独立证据；出现冲突按共同规则对照并裁决，不要求任何固定 QA 负责人。

## 历史（续记）

- 2026-12-31T01:11:47Z | QA/Dot | 平权规则复核与旧证据登记；本次未执行新测试，当前 contract_rev 与 status 不变，不以历史整理冒充复测或他人签字。
- 2026-12-31T01:57:44Z | DEV | open → in_progress | DEV/Codex 认领 r1，基线 dev ea7c723c53b273f23ba4cc1d974ba6696cce7a14，待本轮研发交测。
- 2026-12-31T02:12:37Z | DEV | r1 | in_progress → awaiting_qa | DEV/Codex 交测 dev fa353bd7e6f5d8503bec1b2a7e600510e1e89549，详见当前研发交测。原记录见 qa 9e171059c701fcc05bd9e4a6e0cfd8d4b4b2f717。

## Notes 追加（QA · 2026-12-31裁决）
别称建卡60集743镜简称噪声清零。边界：泛称禁用、同别称冲突。关单。
