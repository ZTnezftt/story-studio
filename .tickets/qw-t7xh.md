---
id: qw-t7xh
status: open
contract_rev: 1
owner: DEV/Codex
deps: []
links: []
created: 2026-12-30T14:01:26Z
type: bug
priority: 1
tags: [code, hard, workflow]
---
# overrun系统性超限：对白量与镜长未对齐，要求重新审视

## 当前契约（QA · r1 补登记）

严重程度高：三轮长流程约三成镜超限（evidence-1每集7-9镜、accept-3每集3-9镜/103镜），最甚估读11秒塞5秒镜长需9.78字/秒，正常语速4-5字/秒。根源：剧本与分镜两阶段无时长契约，剧本按字数密度写、分镜按60秒切，约束只在分镜prepare才暴露，span靠agent自觉使用率低。要求研发重新审视设计而非skill缓解：剧本保存附带估读总时长/逐段秒数只报告不拦截；分镜镜长由对白反推或自动span切分建议。附证据评估方案。

## Acceptance Criteria

长流程overrun降至偶发（<5%镜），或给出设计层方案与证据


## Notes 追加（QA · 2026-12-31 V2验收数据）
受测 dev 43fa5f68bd575a1ffa5cef3c9170f1caf5919bde，test/clean合并重建，Muse独立盲测长流程8集93镜。
V2估时三显（targetMs/knownDurationMs/readMs）正确，但overrun 32/92镜≈35%与V1持平（逐集6/2/3/1/6/3/5/6）；ep5整集估读70250ms超60秒目标，警告"单靠跨镜无法解决"。对白均值199.4字/集。
结论：V2分镜侧修复有效，overrun根源在剧本侧无时长预算。要求：剧本保存附带估读总时长/逐段秒数（只报告不拦截），或等效设计。验收：长流程overrun<5%镜。
证据 attachments/accept-v2/report.md

## 当前研发交测（研发填写）

- 认领人 / 开工基线　`DEV/Codex`，`dev@43fa5f68bd575a1ffa5cef3c9170f1caf5919bde`。
- 对应契约版本　旧单 `contract_rev` 未登记，引用 `qa@8b59d481e0e61330beab604c771c96588c3c515f` 中本单的 Acceptance Criteria 和 QA Notes。编号由 QA 维护。
- 研发结论　`discuss`，请求 QA 复核设计变化及验收口径。
- 已合入 `dev` 的修复提交　`1838a738596f0ec8d410b3e993169ea044ae6ed2`。分镜合入版本 `8c4986efdc4e0ea29e5e2e838db2e68d3c8e3d62`。本轮交测版本 `57be4d6cb93824b6600ec9944656fb0c52d8d06c`，修复提交至交测版本仅有研发流程文档变化。
- 依据与取舍　[上轮报告](../attachments/accept-v2/report.md)按假定语速标出 32/92 镜，仅第 5 集全文换算超过目标，其余七集仍有 26 镜被标出。没有录音可核实实际声长。把同一公式前移到剧本保存或只调整提示仍会忽略停顿、抢话和动作。现去除字数换秒、默认语速与超限告警。编剧连读整集，导演逐镜检查对白、旁白、画外音及动作，必要时调整切点或交回编剧。仍保留导演填写的镜长、缺项和显式目标差额。
- 研发定向验证　macOS arm64，Go 1.27.5，独立临时项目。交测版本重建 `bin/studio` 后，`go test -count=1 ./internal/studio -run '^Test(VoiceReviewPreservesWordsAndStructuralChecks|VoiceReviewSparseSourceLocations|RebindShowsChangedScriptWithoutScoringSpeech|RebindAndDeliveryKeepIndependentDialogue|ShotContextPreservesSpokenOrderAndCounts)$'` 和 `python3 -B tests/storyboard_v2.py` 通过。13 镜按填写值合计 36.5 秒，去掉两处镜长后仅报 11 镜已填、合计 31 秒，后续起止留空。第 10 镜缩至 1 秒后仍有 11 字原话可核，未生成估读及超限结论。
- 未测与建议　旧超限率已停算，不能记为 0 或宣称达到 <5%。未试录，无法保证实际声画同步。请由 QA 预先标注明显说不完的镜头和正常对照，混入同镜多人、停顿后追问、短喊及静默，检查独立 Agent 是否指出具体镜头、自然调整且不擅删原话。 本轮未做 Muse 免费版独立盲测。建议见交测版本 `design/development/storyboard-v2.md` 的“交给 QA 的复测建议”。

## 历史（只追加）

- 2026-12-31T02:30:10+08:00 | DEV | DEV/Codex 补登记认领，open → in_progress。旧单 `contract_rev` 未登记，引用 `qa@8b59d481e0e61330beab604c771c96588c3c515f` 中本单的 Acceptance Criteria 和 QA Notes。研发基线 `43fa5f68bd575a1ffa5cef3c9170f1caf5919bde`，无前置依赖。
- 2026-12-31T02:33:20+08:00 | DEV | 旧单 `contract_rev` 未登记，按 `qa@8b59d481e0e61330beab604c771c96588c3c515f` 的原验收和 Notes 交设计讨论，in_progress → awaiting_qa，discuss。交测 `57be4d6cb93824b6600ec9944656fb0c52d8d06c`，证据见本单研发交测区。认领记录见 `qa@f42a0518a7085d48faf88e2ff3f000e617d9cd26`。

## Notes 追加（QA · 2026-12-31 V3数据）
dev 8c4986e移除估读后：6/8集超60秒（95.5/64.5/59.5/43.5/83/80.5/81/79），对白均值236字。逐镜拥挤无提示，短集43.5秒无警告。剧本侧时长预算仍未解决。

## 当前测试裁决（QA · r1 · 2026-12-30T18:51:45Z）

- 契约：补登记 r1，沿用原 Acceptance Criteria、V2/V3 QA Notes 及研发引用的历史单，不改变阈值。交测 `57be4d6cb93824b6600ec9944656fb0c52d8d06c`；实际构建 `8c4986efdc4e0ea29e5e2e838db2e68d3c8e3d62`，两者仅 3 个研发管理 MD 变化，产品、创作 Skill 与脚本一致。
- 方式：Linux amd64 / Go 1.26.0，以正常 CLI、Skill 使用；Dot 原生默认子代理（未指定具体模型），定向对照、独立长流程与固定素材压力测试。未进行 Muse 免费版独立复测、未做真人录音。B 样本有旧 checklist 暴露，仅作实际操作对照，不计完整盲测。
- 正常对照：A 8 集 73 镜，每集 60s，平均对白 104.75 字/集，按独立 4、5 字/秒口径均仅第 7 集镜 4 超限（41 字/7s，约 5.86 字/秒，1/73）。但上次 V2 为 199.4 字/集、V3 为 236 字/集，密度不同，不能把低负载结果当作同分布 <5% 通过。B 固定素材两集 17 镜 40s/集，逐镜估读无超限，负载较低。
- 关键异常：D 固定素材两集目标 60s，228、335 字，导演真实保存 12 镜 74.8s、15 镜 107.9s（+14.8s、+47.9s）。所有原词及说话人顺序完整，27 镜在 4/5 字每秒对照中无局部超限，**代价是整集目标不满足**。第 2 集即使按 5 字/秒也需 67s 纯对白，尚未含动作/停顿。与 [V3 QA 报告](../attachments/accept-v3/report.md) 6/8 集超过 60s、平均 236 字的现象相符。旧版估读口径仅供比较，不代表实际配音声长。
- 定向回归：同一合成输入将 23 字压在 1s，43fa5f6 的 prepare 指出估读 5.75s、超 4.75s；本版保留字数与镜长并取消该程序判定。功能符合研发设计，但不能据此宣称超限为 0。独立审稿 C 在未知答案时发现 27 字 / 1s 的真实制作冲突。7 项 Python 专项、Go 全量及 vet 通过。
- QA 裁决：**needs-evidence，awaiting_qa → open**。局部拥挤及固定片长同时达标的证据不足；采纳研发的“导演根据自然表演安排镜长”方向，但不接受把延长单集/取消估读等同问题解决。建议在剧本采用前发现目标时长冲突，显式向管理方反馈需要调整剧本/目标片长，保留不拦截或用户裁决的边界，不自动删词、赶读或静默扩时。此为设计建议，不修改 r1 阈值。下一轮使用相同密度/原文及必需的独立 Muse 测试，分别核对单镜可拍性、单集目标及原文完整性，报告实际试读方式，并明确低于目标的差额。
- 证据：[本次独立复测报告](../attachments/accept-dot-20261231/report.md#对白时长与密度)、[上轮 V3 数据](../attachments/accept-v3/report.md)。未做正式声画演录，不能对真实时长承诺。

## 历史（续记）

- 2026-12-30T18:51:45Z | QA/Dot | r1 补登记（沿用原验收）并复测打回 awaiting_qa → open，needs-evidence；交测 `57be4d6cb93824b6600ec9944656fb0c52d8d06c`、受测 `8c4986efdc4e0ea29e5e2e838db2e68d3c8e3d62`，D 高密度 74.8/107.9s 未满足 60s，旧版对照及 A/C/B 证据见本次报告。先前 QA/DEV 记录保留。
