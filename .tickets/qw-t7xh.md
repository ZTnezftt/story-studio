---
id: qw-t7xh
status: in_progress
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
- 已合入后补登记认领，整理设计取舍与验证证据。

## 历史（只追加）

- 2026-12-31T02:30:10+08:00 | DEV | DEV/Codex 补登记认领，open → in_progress。旧单 `contract_rev` 未登记，引用 `qa@8b59d481e0e61330beab604c771c96588c3c515f` 中本单的 Acceptance Criteria 和 QA Notes。研发基线 `43fa5f68bd575a1ffa5cef3c9170f1caf5919bde`，无前置依赖。
