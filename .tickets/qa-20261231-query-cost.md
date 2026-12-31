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
- DEV/Codex 认领 r1，基线 dev ea7c723c53b273f23ba4cc1d974ba6696cce7a14，待本轮研发交测。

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
