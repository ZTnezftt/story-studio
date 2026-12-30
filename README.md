# QA 工单分支

本分支只存工单与附件，不存产品代码。工具：tk（wedow/ticket，单bash脚本），工单在 .tickets/*.md，报告附件在 attachments/<工单ID>/。

## 分支模型
- main：release稳定版，只收发布决策合入，不直接开发
- dev：研发开发线，feat-*从dev分、合回dev
- qa：本分支，工单流转
- test/clean：干净测试环境（main基线+去自动化测试+任务书），研发勿改
- test/baomu-2026-12-30-findings：旧测试报告存档，不再追加

## 流转
1. 测试方在test/clean拉dev代码测试，问题建工单（open）+附件，推qa
2. 研发 tk ready 看单，在dev/feat-*修复，合dev后回qa改状态in_progress并add-note写修复commit，推qa（修完不close）
3. 测试方复测：通过close，失败add-note打回并注明
4. dev合main是发布决策，不由测试通过自动触发

## 约定
tags分类：code/skill/agent + hard/friction/polish。证据写description（文件行号/附件路径）。close权在测试方。

研发可作出无需改代码的推论：打 `wontfix` tag + add-note 理由，或 `discuss` tag 待讨论；保持 in_progress 等测试方裁决，不自行 close。
