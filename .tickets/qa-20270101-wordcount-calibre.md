---
id: qa-20270101-wordcount-calibre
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
# 对白字数口径未定
## 当前契约（QA · r1）
- 标点/屏幕字/旁白口径三流程自定不一致。验收：文档定口径工具一致。
- 证据 attachments/workflow-runs/runs.md（9轮workflow测试）
### 验收条件
- [x] 按上验收（当前受测版本）
## 当前研发交测（研发填写）
- 未认领。
## 独立 QA 证据（各 QA 追加）
- Dot 定向复测：[attachments/qa-20270101-wordcount-calibre/r1/dot-20270101T051400Z.md](../attachments/qa-20270101-wordcount-calibre/r1/dot-20270101T051400Z.md)；历史公共报告仍保留。
## 当前测试裁决（QA填写）
- r1；研发未认领，无修复/交测 SHA，非研发修复裁决。实际受测 dev 6d68aa709a53d0cbee348336f7bb9a64d0d94136、feat-go-runtime 3596710951595eea8c8c5f2c212b8e4be29f1ce5。
- QA Dot，2027-01-01T05:46:24Z，原生默认模型，独立定向功能复测；当前同契约证据入口及历史报告均已核对，尚无同受测提交的有效反例。
- 共享裁决：pass（文档与工具口径一致，无需研发修改）。
- 关单理由及剩余风险：合成样本对白 8、旁白 12、发声总量 20，屏幕字/动作/音效/标点不计；同镜多条正确累计，feat 完整路径和 dev 核心查询一致。现有文档明确 Unicode 字母数字口径，r1 验收通过；历史 workflow 自报口径和时长目标问题归 workflow/统计流程核查，不强制按字数换算时长。按项目所有者要求关闭非 Studio 缺陷；有效同版本或后续回归反例可复开。
## 历史（只追加）
- 2027-01-01T13:12:00Z | QA | 创建 r1
- 2027-01-01T05:46:24Z | QA Dot | r1 独立定向复测；项目所有者明确要求处置非当前 Studio 缺陷，结果见 attachments/qa-20270101-wordcount-calibre/r1/dot-20270101T051400Z.md；关闭当前研发待办。旧状态与待复测正文见 QA 5e41a1052f407316c6e3b1b33b714102a8265918；无研发交测或修复，未虚构中间状态。
