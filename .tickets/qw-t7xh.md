---
id: qw-t7xh
status: awaiting_qa
owner: DEV/Codex
deps: []
links: []
created: 2026-12-30T14:01:26Z
type: bug
priority: 1
tags: [code, hard, workflow]
---
# overrun系统性超限：对白量与镜长未对齐，要求重新审视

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
