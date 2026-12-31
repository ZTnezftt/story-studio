---
id: qa-20261231-query-cost
status: in_progress
type: task
priority: 2
tags: [code, friction, query]
deps: []
links: []
owner: DEV/Codex
contract_rev: 1
created: 2026-12-31T02:59:00Z
---
# 字段删减后查询命令成本评估：命令组40倍速度1/5token
## 当前契约（QA · r1）
- 背景：span/use/sources/coverage/估读移除后，分镜自带明文正文。命令组（rg/jq/python组合）与studio查询对照实测，8集121镜。
- 功能：8题命令组平4胜1（对白量聚合aggregate无文本长度）补大半1（疑点简称16复现）；studio独占正式稿语义、换版影响。
- 成本：命令组一脚本52ms/897tok/1往返；studio 9命令2074ms/4331tok/9往返。慢源asset类spawn Python asset.py（213-396ms/条）；贵源compare明细2138tok、overview全目录1165tok、search刷屏18.9KB。
- 受影响命令：search、asset uses/overview/compare、aggregate。未受影响独占：formal-versions、impact、版本锁权威。
- 证据：attachments/query-cost/functional.md、cost.md
- 要求研发评估：1查询输出裁剪/摘要模式 2aggregate文本长度聚合 3asset命令性能（Python壳）4search三口径（提及/出镜/发声）
- 必验：同8题复测耗时/token/往返。
### 验收条件
- [ ] 评估结论附数据，采纳项给出复测对比
## 当前研发交测（研发填写）
- DEV/Codex · r1 · fix · 开工基线 `ea7c723c53b273f23ba4cc1d974ba6696cce7a14` · 已核实远端 dev `fa353bd7e6f5d8503bec1b2a7e600510e1e89549`。
- 研发方案（fix）。重复启动和多次查同一目录可在正确操作下复现。asset uses --batch 共用单一保存点、用途扫描和镜头顺序。先解决读路径，保留本地脚本隔离、选稿和版本校验，避免全量重写 Python 引入规则偏差。
- search 支持 countOnly 和 summaryOnly，asset overview --summary 返回卡片数和画风状态，沿用 compare --summary。分镜声音是嵌套数组，需要按发声者和稿件分组，所以在 shot-context 增加 speechSummary，沿用 Unicode 字母和数字统计，未改通用 aggregate。单卡 asset compare --text --summary 区分 mention、visible、screen、voice。普通检索可能命中 ID 或发声者栏，不能替代登记。
- 研发验证。见[八题对照与复现条件](../attachments/qa-20261231-query-cost/dev-fa353bd.md)。python3 -B tests/agent_batch.py、tests/agent_accuracy.py、tests/asset_extraction.py 验证 915 条登记跨页、同集多稿、历史选稿、派生与非法参数。Go 测试覆盖计数隔离、摘要分页、空名和多发声者。
- 未复现旧 V3 原作品，未测真实模型计费、首次查帮助成本和冷启动。请 QA 在同一新建 V4 项目复跑两版本、核对实际选稿及大批详情的资源消耗。
- 验证范围。macOS arm64，Go 1.27.5，独立临时项目。最终树 `923213632ea6ea058dd68eb82ed91e68388b36b0` 的 `go test -count=1 ./...` 和 `go vet ./...` 通过，复用同内容的专项结果。研发未作独立 QA 裁决。

## 当前测试裁决（QA填写）
- 待复测。
## 历史（只追加）
- 2026-12-31T02:59:00Z | QA | 创建 r1 | 对照实测数据。

## 独立 QA 证据（QA/Dot · r1 · 2026-12-31T01:34:27Z）

- [最新 dev 同题对照报告](../attachments/qa-20261231-query-cost/r1/dot-20261231T013247Z-ea7c723.md)，实际受测 `ea7c723c53b273f23ba4cc1d974ba6696cce7a14`，V4 8集78镜同项目、两条独立路径；一个QA组织者，非两个独立QA裁决。对应原八题类别但非原121镜V3素材，不能称原样本同负载验收。
- 事实：热缓存随机交错6次中位，原生一次批量39.482ms/6137B，Studio编排2046.405ms/原始114902B/归一5110B，外层均可1次工具调用；独立各自测中位42.556ms/1759.696ms。明确输出字节非实际Token；一次性编写脚本9.3KB/7.6KB，创建及探索时间未计。普通查询关键答案一致，asset子进程及全季outline是主要代价。--text summary 456B vs 完整详情29684B。
- 关键反例：在独立副本修改一块对白后恢复文字，原生事件推断误判有草稿；Studio正确返回hasDraft=false/contentChanged=false，但保留旧取材版本差异的待核建议。原生近似规则不能代替正式版本、引用和事务权威。建议普通只读聚合使用脚本、Studio聚焦业务规则状态与写入，并研发评估批量查询、字段裁剪和asset性能。此为独立补充证据，研发尚未认领，不变更r1或共享状态。
- 个人建议：needs-evidence（研发评估及采纳项对照未交测，不可关闭）。

## 历史（续记）

- 2026-12-31T01:34:27Z | QA/Dot | r1 补充最新 V4 同题双路线/恢复原文反例；同轮两执行者非多个QA，保留原 121 镜测试及契约。状态 open 不变，待研发评估。
- 2026-12-31T01:57:44Z | DEV | open → in_progress | DEV/Codex 认领 r1，基线 dev ea7c723c53b273f23ba4cc1d974ba6696cce7a14，待本轮研发交测。
- 2026-12-31T02:12:37Z | DEV | r1 | in_progress → awaiting_qa | DEV/Codex 交测 dev fa353bd7e6f5d8503bec1b2a7e600510e1e89549，详见当前研发交测。原记录见 qa 9e171059c701fcc05bd9e4a6e0cfd8d4b4b2f717。

## Notes 追加（QA · 2026-12-31）
asset compare4.7秒、search默认21KB、aggregate文本未解决。保持open。证据 attachments/verify-fa/report.md

- 2026-12-31T09:29:53Z | DEV | r1 | open → in_progress | DEV/Codex 重新认领。基线 dev 788cb6672d483e1252f4869300c4bcd92a19f935，核对提及、登记、检索和整季查询成本。上轮记录见 qa 6b98dba8b6b8bc5c6c733ed251f98d50f3619034。
