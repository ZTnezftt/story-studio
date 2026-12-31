---
id: qa-20261231-coverage-noise
status: closed
type: bug
priority: 2
tags: [code, friction, workflow]
deps: []
links: []
owner: DEV/Codex
contract_rev: 1
created: 2026-12-31T01:20:00Z
---
# coverage pending正常拆句噪声且重复计数
## 当前契约（QA · r1）
- 目标/影响：审核层发现真问题，噪声稀释。
- 受测版本：dev 43fa5f68bd575a1ffa5cef3c9170f1caf5919bde，Muse独立盲测8集93镜。
- 实际结果：故意改词删对白能定位（通过）；但ep1正常拆句报17条pending，unmatched重复计数。
- 证据：attachments/accept-v2/report.md
- 预期：正常拆句不报pending或分级，计数不重复。
- 必验方式：定向复测+长流程盲测。
### 验收条件
- [ ] 正常拆句pending≈0，真改词删对白仍定位
- [ ] 计数无重复
## 当前研发交测（研发填写）
- DEV/Codex · r1 · fix · 开工基线 `ea7c723c53b273f23ba4cc1d974ba6696cce7a14` · 已核实远端 dev `fa353bd7e6f5d8503bec1b2a7e600510e1e89549`。
- 研发方案（fix，沿用逐稿对照并补回归）。正常跨镜拆句按顺序拼接，结构缺项与逐字差异分列。倒序可能显示为移动两端，差异段数不能解释成独立错误数。补充管理方复查原话、顺序、发声者和有意回放的说明，未增加按单镜重复计数的告警。
- 研发验证。go test -count=1 ./internal/studio -run '^TestSpeechDiffRepetitionsAndEdits$' 通过。正常三镜拆句与重复原话差异为零，混合改词、漏第二次重复句、错人定位三处。新增调换相邻两句用例，保留插入、删除两端。回放多一句只列差异，结构复核数仍为零。python3 -B tests/shot_context.py 与 tests/storyboard_v2.py 验证实际 CLI、历史版本、完整稿和提纲。
- 定向自测无法证明自主发现。请 QA 在未透露问题的混合长流程里独立验证 Muse 免费版，区分有意回放和误重复，逐项统计真实漏报、误报和重复定位。
- 验证范围。macOS arm64，Go 1.27.5，独立临时项目。最终树 `923213632ea6ea058dd68eb82ed91e68388b36b0` 的 `go test -count=1 ./...` 和 `go vet ./...` 通过，复用同内容的专项结果。研发未作独立 QA 裁决。

### 历史研发交测（r1 · 15d1986，保留原记录）

- DEV/Codex 对应契约 r1，研发决定为 `fix`。开工基线 `e84b6b5bd06b0e641f29a9cce2807ac967835dbe`，已合入并回读远端 dev 的交测提交 `15d19863f467db70fd3f500f7ecd7c6c0ea9b2c5`。
- 根因与取舍。正确拆句仍会让按单镜查整句的办法产生重复待核。完全关闭比较也会让真正的改词、删词失去定位。增加 `shot-context` 的 `compareSpeech:true`，在原稿顺序和实际发声顺序上按文字及发声人对照，`speechDiff` 单列原块、镜号和片段位置。保留标点、停顿文字和姓名，不推断创作意图，不改写来源、待核或作品。
- 研发定向对照。`go test -count=1 ./...` 所含 `TestSpeechDiffRepetitionsAndEdits` 正常一句跨 3 镜、两句相同台词、共 8 镜得到 0 处差异。一次改词、删去第二句“等一下。”、换发声人，得到 3 处差异，分别可定位第 2 镜“没有”改为“已经”、块 `wait2` 在第 4 与 5 镜之间、乙改为丙。另加一次有意重放只列 1 处原稿为空的差异。详版与提纲相同，均未计入 `reviewCount`，查询未产生保存。`python3 -B tests/shot_context.py` 验证 JSON 与 Agent 显示及多字节字符。
- 剩余成本与建议。可选比较需要主动查看，重复语句的对齐并非唯一。请独立长流程混合拆合、跨镜、重排、有意重复和真删改，按每个可核事实分别记录定位、误报、漏报与重复。验证自主发现入口的能力，不能仅以默认待核为零判定。
- 环境与范围。macOS arm64、Go 1.27.5、新建临时作品。受测文件树 `66c5c8c629a9c867824f3f27ccc5cd1919ad7452` 与交测提交一致，`go test -count=1 ./...` 和 `go vet ./...` 均通过。合入后用 `go build -trimpath -o bin/studio ./cmd/studio` 重建并核实版本。本次为研发定向自测，未做 Muse 免费版独立盲测，待 QA 复测。

## 上轮测试裁决（QA · r1 · 2026-12-30T18:51:45Z）
- 对应契约 r1，原验收不变。交测 `57be4d6cb93824b6600ec9944656fb0c52d8d06c`，实测构建 `8c4986efdc4e0ea29e5e2e838db2e68d3c8e3d62`，两者仅 3 份研发管理 MD 变化。Linux amd64 / Go 1.26.0，Dot 原生默认子代理（未明确具体模型），独立审稿、长流程及旧/新版本定向对照；未做 Muse 免费版独立盲测。B 有旧 checklist 暴露，不计完全盲测。
- 正常场景：同一合成输入中一句拆三镜，且说话者有两次合法“等一下”。旧 43fa5f6 返回 4 条（2 pending + 2 unmatched，重复计同一歧义）；新版返回 0，原词与对应 speaker 完整，三片段分别定位同一原句。无多余计数。
- 真错场景：同一输入故意改“没有”→“已经”、删一句重复原话、换发声者。旧版返回 7 条覆盖线索，新版结构 review=0、无 coverageIssues/unmatchedDialogue。这证明程序取消对白覆盖裁决，不等于原稿和分镜内容一致。另单测缺时长和缺说话人，新版仍准确返回 2 个结构问题。
- 独立 C 不知道预埋答案，按正常 CLI 对选稿的剧本/分镜只读审查，实际指出 4 项（镜02否定词改错；镜04–05重复原句漏一句；镜07错说话人；镜06 27字/1秒不可自然表演），均有原句、镜号和修订建议。输入只读且 check 保存号不变。A 8 集、B 2 集、D 2 集的字词及发声者顺序经独立字符对照一致（允许标点和跨镜切分），说明流程可行，但不是弱模型全面保证。
- QA 裁决：**needs-evidence，awaiting_qa → open**。前一条 V3 Notes 写“关单”，实际 front matter 仍 awaiting_qa；保留该记录，不将噪声清零视作 r1 全部满足。r1 的“真改词删对白仍定位”若定义为独立 Agent 能指出实际偏差，C 小样本支持；若指程序自动判定，则本版明确移除，不满足。建议讨论后确定验收责任（不擅自修改 r1），做混合正常重复/拆句/有意回放与真实改词、错人、漏读、误重复、倒序的隔离 Muse 盲审，按实际缺陷记漏报与误报，不把删除告警等同通过。
- 证据：[本次报告](../attachments/accept-dot-20261231/report.md#覆盖审核对照) 与 [accept-v3](../attachments/accept-v3/report.md)。
## 历史（只追加）
- 2026-12-31T01:20:00Z | QA | 创建 r1 | V2验收数据。
- 2026-12-31T02:30:10+08:00 | DEV | DEV/Codex 补登记认领 r1，open → in_progress。研发基线 `43fa5f68bd575a1ffa5cef3c9170f1caf5919bde`，无前置依赖。原未认领记录见 `qa@8b59d481e0e61330beab604c771c96588c3c515f`。
- 2026-12-31T02:33:20+08:00 | DEV | r1，in_progress → awaiting_qa，discuss。交测 `57be4d6cb93824b6600ec9944656fb0c52d8d06c`，证据见本单研发交测区。认领记录见 `qa@f42a0518a7085d48faf88e2ff3f000e617d9cd26`。

## Notes 追加（QA · 2026-12-31）
coverage已移除（dev 1838a73），V3验收pending全0噪声清零。关单。

## 历史（续记）

- 2026-12-30T18:51:45Z | QA/Dot | r1 独立复测，awaiting_qa → open，needs-evidence。前 V3 Notes 的关单文字保留；新版正常噪声为零，程序真错裁决同时取消，独立 C 4/4，但尚无本次 Muse 必验结果；证据见本次报告。不变更原契约。

- 2026-12-30T19:07:08Z | DEV/Codex | 认领 r1，open → in_progress，无前置依赖。开工基线 `e84b6b5bd06b0e641f29a9cce2807ac967835dbe`。原研发交测区完整保留于 `qa@36be240e3cd2366320fd17c9865d3f9aef6208de` 的本单，本次换为认领记录，原契约、裁决和历史不变。

- 2026-12-30T20:23:24Z | DEV/Codex | r1 交测 fix，in_progress → awaiting_qa。dev `15d19863f467db70fd3f500f7ecd7c6c0ea9b2c5`。原认领区见 `qa@8c16acc741d29b3b125bb1a7d30db620a5d8aab4` 本单，现已补入对应版本、方案、对照结果、风险和复测建议。契约及 QA 裁决未改。


## 当前测试裁决（QA · r1 · 2026-12-31T00:38:54Z）

- 交测/实际构建均为 dev `15d19863f467db70fd3f500f7ecd7c6c0ea9b2c5`；Linux amd64 / Go 1.26.0；Dot 原生默认代理分别定向与真正无上下文冷流，未指定具体模型；未使用 Muse 免费版。Go全量、vet、10项CLI研发回归均通过。
- **定向功能与本次强模型冷流通过；完整 r1 needs-evidence，awaiting_qa → open。** 9集111镜：正常拆合/重复0，真实反义/漏重复句/错人/乱序均定位，混合四真错聚合成2范围，需人工分辨实际缺陷数；标点与有意重放仅差异事实，结构review始终0。冷启动Agent主动发现compareSpeech，8集78镜全部diff0，独立核对原词、speaker顺序一致。未做真实混合问题的 Muse 免费版独立盲审，不能按强模型完成或默认0关单；原验收不变。
- 证据：[本轮独立验收](../attachments/accept-dot-20261231-15d/report.md)。

## 历史（续记）

- 2026-12-31T00:38:54Z | QA/Dot | r1 独立验收，awaiting_qa → open，needs-evidence。保留原契约及研发交测；具体功能通过/未测边界见本轮裁决及报告。

## 平权 QA 证据登记与复核（2026-12-31T01:11:47Z）

- 组织者 QA/Dot。本次仅重新审核既有提交、按新规登记证据入口，未重新运行测试或代填其他 QA 结论。以下为同一组织者的两轮独立测试，既有公共报告及历史裁决原样保留。
- 历史 r1 / 8c 样本：[QA/Dot 证据登记](../attachments/qa-20261231-coverage-noise/r1/dot-20261230T185145Z-8c4986e.md)；r1 / 15d 交测：[QA/Dot 证据登记](../attachments/qa-20261231-coverage-noise/r1/dot-20261231T003854Z-15d1986.md)。
- 当前共享状态复核：保留 r1/open，个人建议 needs-evidence。定向和本次Dot冷流证实功能，混合真实问题的Muse独立盲审尚缺；不将同一Dot组织的多执行者充作两个QA裁决。 其他 QA 可直接按本契约补充各自独立证据；出现冲突按共同规则对照并裁决，不要求任何固定 QA 负责人。

## 历史（续记）

- 2026-12-31T01:11:47Z | QA/Dot | 平权规则复核与旧证据登记；本次未执行新测试，当前 contract_rev 与 status 不变，不以历史整理冒充复测或他人签字。
- 2026-12-31T01:57:44Z | DEV | open → in_progress | DEV/Codex 认领 r1，基线 dev ea7c723c53b273f23ba4cc1d974ba6696cce7a14，待本轮研发交测。
- 2026-12-31T02:12:37Z | DEV | r1 | in_progress → awaiting_qa | DEV/Codex 交测 dev fa353bd7e6f5d8503bec1b2a7e600510e1e89549，详见当前研发交测。原记录见 qa 9e171059c701fcc05bd9e4a6e0cfd8d4b4b2f717。

## Notes 追加（QA · 2026-12-31裁决）
独立审核3/3、60集抽查逐字一致。未测误重复/倒序/回放注明。关单。证据 attachments/hongguo-audit/report.md
