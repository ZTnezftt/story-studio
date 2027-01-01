---
id: qa-20270101-csv-second-voice
status: closed
type: bug
priority: 3
tags: [code]
deps: []
links: []
owner: null
contract_rev: 1
created: 2027-01-01T13:12:00Z
---
# CSV每镜只导出首行发声
## 当前契约（QA · r1）
- Run08实测丢20行/157字，CSV口径7集跌破180。验收：CSV含全部发声行。
- 证据 attachments/workflow-runs/runs.md（9轮workflow测试）
### 验收条件
- [x] 按上验收（当前受测版本）
## 当前研发交测（研发填写）
- 未认领。
## 独立 QA 证据（各 QA 追加）
- Dot 定向复测：[attachments/qa-20270101-csv-second-voice/r1/dot-20270101T051400Z.md](../attachments/qa-20270101-csv-second-voice/r1/dot-20270101T051400Z.md)；历史公共报告仍保留。
## 当前测试裁决（QA填写）
- r1；研发未认领，无修复/交测 SHA，非研发修复裁决。实际受测 dev 6d68aa709a53d0cbee348336f7bb9a64d0d94136、feat-go-runtime 3596710951595eea8c8c5f2c212b8e4be29f1ce5。
- QA Dot，2027-01-01T05:46:24Z，原生默认模型，独立定向功能复测；当前同契约证据入口及历史报告均已核对，尚无同受测提交的有效反例。
- 共享裁决：pass（当前开发版本定向复测通过；历史 Run08 待原件复核，不代表认定原报告错误）。
- 关单理由及剩余风险：同镜 2/4/0/1 条发声，单项 CSV 与 ZIP CSV 标准解析后 7/7 均保留；只读单元格首行的人为对照仅 3/7。两个当前开发版本实际通过验收，旧 Run08 本地构建、原 ZIP 与解析命令未取得，非同一提交证据，不能认定历史丢失的原因。按项目所有者本次要求清理非当前 Studio 缺陷，关闭当前研发待办；若原始同选稿 CSV 确有缺句、实际消费端丢失或新版本有效反例，附原始记录、audio、SHA 与解析命令复开。
## 历史（只追加）
- 2027-01-01T13:12:00Z | QA | 创建 r1
- 2027-01-01T05:46:24Z | QA Dot | r1 独立定向复测；项目所有者明确要求处置非当前 Studio 缺陷，结果见 attachments/qa-20270101-csv-second-voice/r1/dot-20270101T051400Z.md；关闭当前研发待办。旧状态与待复测正文见 QA 5e41a1052f407316c6e3b1b33b714102a8265918；无研发交测或修复，未虚构中间状态。
