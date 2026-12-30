---
id: qa-20261231-query-cost
status: open
type: task
priority: 2
tags: [code, friction, query]
deps: []
links: []
owner: null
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
- 未认领。
## 当前测试裁决（QA填写）
- 待复测。
## 历史（只追加）
- 2026-12-31T02:59:00Z | QA | 创建 r1 | 对照实测数据。
