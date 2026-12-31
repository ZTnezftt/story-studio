---
id: qa-20261231-export-episodeindex
status: awaiting_qa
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
- 待复测。
## 历史（只追加）
- 2026-12-31T14:15:00Z | QA | 创建 r1
- 2026-12-31T06:50:07Z | DEV | open → in_progress | DEV/Codex 认领 r1，基线 dev e3b5c59895634196d7a0cbb2f3972f9f9e3a51cf，核对 ZIP 预览与正式导出参数。
- 2026-12-31T06:54:23Z | DEV | r1 | in_progress → awaiting_qa | 交测 dev 788cb6672d483e1252f4869300c4bcd92a19f935，原认领记录见 qa b1a76a3。
