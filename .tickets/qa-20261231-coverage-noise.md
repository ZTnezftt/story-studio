---
id: qa-20261231-coverage-noise
status: open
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
- 认领人 / 开工基线　`DEV/Codex`，`dev@43fa5f68bd575a1ffa5cef3c9170f1caf5919bde`。
- 对应契约版本　`contract_rev: 1`。
- 研发结论　`discuss`，请求 QA 复核设计变化及验收口径。
- 已合入 `dev` 的修复提交　`1838a738596f0ec8d410b3e993169ea044ae6ed2`。分镜合入版本 `8c4986efdc4e0ea29e5e2e838db2e68d3c8e3d62`。本轮交测版本 `57be4d6cb93824b6600ec9944656fb0c52d8d06c`，修复提交至交测版本仅有研发流程文档变化。
- 依据与取舍　[上轮报告](../attachments/accept-v2/report.md)记录第 1 集正常拆句产生 17 条待确认及重复提示。只对提示去重仍会把无法唯一定位的正常拆句当成疑点。本次取消程序的对白覆盖判定与重复计数。保留原稿、分镜原话、手工来源、按需唯一定位和上游换版范围。Agent 逐场串读，再从绑定原稿反查整句遗漏。
- 研发定向验证　macOS arm64，Go 1.27.5，独立临时项目。交测版本重建 `bin/studio` 后，`go test -count=1 ./internal/studio -run '^Test(VoiceReviewPreservesWordsAndStructuralChecks|VoiceReviewSparseSourceLocations|RebindShowsChangedScriptWithoutScoringSpeech|RebindAndDeliveryKeepIndependentDialogue|ShotContextPreservesSpokenOrderAndCounts)$'` 和 `python3 -B tests/storyboard_v2.py` 通过。正常跨镜续句未产生对白告警。同镜首句歧义时不列候选，后一句仍按原 `cue` 定位。改词、漏句和倒序保留双方原文，换版仍能定位到受影响镜号，缺画面、缺镜长和说话人未明仍可复核。
- 未测与建议　r1 要求真改词、删对白仍能定位。程序已不主动标记分镜侧的改词或漏句，不能用告警消失判定 r1 通过。请按原约定做定向复测和长流程盲测，混入删整句、改否定词、换人、误重复和正常跨镜续句、有意回放。核对 Agent 能否指出原句和场镜，分别记录漏报与误报。 本轮未做 Muse 免费版独立盲测。建议见交测版本 `design/development/storyboard-v2.md` 的“交给 QA 的复测建议”。
## 当前测试裁决（QA · r1 · 2026-12-30T18:51:45Z）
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
