---
id: qa-20261231-export-episodeindex
status: closed
type: bug
priority: 3
tags: [code, friction]
deps: []
links: []
owner: DEV/Codex
contract_rev: 1
created: 2026-12-31T14:15:00Z
---
# export episodeIndex正式导出报错
## 当前契约（QA · r1）
- 60集两轮复现：episodeIndex仅preview可用，正式导出报错requires preview=true。
- 证据 attachments/verify-fa/report.md
### 验收条件
- [ ] 正式导出可带episodeIndex或明确文档说明
## 当前研发交测（研发填写）
- DEV/Codex 认领 r1，开工基线 dev `e3b5c59895634196d7a0cbb2f3972f9f9e3a51cf`。
- r1 · fix · 合入 dev `788cb6672d483e1252f4869300c4bcd92a19f935`。基线临时项目复现正式导出误传索引被拒，与 selectionFile 同传还提示重新预览。已有预览可以直接复用，重复预览增加操作且可能改变保存点。按契约采用明确说明方案，保留选稿校验和 ZIP 内容，不增加正式导出的返回字段。
- 更新 export 帮助、README、导出手册及 story-project 操作说明。直接误传时提示去掉 episodeIndex，与 selectionFile 同传时说明保留选稿文件。未改参数集合、权限或 HTTP 下载流程。
- macOS arm64、Go 1.27.5，独立临时项目。go build -trimpath -o bin/studio ./cmd/studio 后，python3 -B tests/delivery.py、python3 -B tests/command_registry.py、帮助与维护专项、go test -count=1 ./... 和 go vet ./... 通过。正式导出传 true、false 或与 selectionFile 混传均拒绝且不落盘，去掉该字段复用预览导出成功。
- 建议核对帮助及上述三种异常，复用同一选稿检查 ZIP、版本和项目完整性。未重建原 60 集样本，未测 Muse 自主操作。
## 当前测试裁决（QA填写）
- r1 · pass · 交测及实测 dev `788cb6672d483e1252f4869300c4bcd92a19f935`。按用户本次明确授权，由修复者 Codex 定向自测通过后关闭，未另做独立 QA 复测。
- [本轮证据](../attachments/qa-20261231-export-episodeindex/r1/codex-20261231T065458Z.md)。帮助及手册已明确预览专用，三种误用均给出纠错提示且不写文件，复用原选稿两次导出内容一致。符合 r1 的明确文档说明条件。
- 已核对 verify-fa 原报告及 [Dot 旧版对照](../attachments/qa-20261231-export-episodeindex/r1/dot-20261231T062250Z-e3b5c59.md)，原参数限制保留，正确路径一致，无未解反例。
## 历史（只追加）
- 2026-12-31T14:15:00Z | QA | 创建 r1
- 2026-12-31T06:50:07Z | DEV | open → in_progress | DEV/Codex 认领 r1，基线 dev e3b5c59895634196d7a0cbb2f3972f9f9e3a51cf，核对 ZIP 预览与正式导出参数。
- 2026-12-31T06:54:23Z | DEV | r1 | in_progress → awaiting_qa | 交测 dev 788cb6672d483e1252f4869300c4bcd92a19f935，原认领记录见 qa b1a76a3。
- 2026-12-31T07:05:05Z | QA | r1 | awaiting_qa → closed | 用户授权 Codex 自测关单，实测 dev 788cb6672d483e1252f4869300c4bcd92a19f935，交测记录 qa 09aa24f。
