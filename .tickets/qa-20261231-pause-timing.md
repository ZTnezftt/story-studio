---
id: qa-20261231-pause-timing
status: closed
type: bug
priority: 2
tags: [skill, friction, timing]
deps: []
links: []
owner: DEV/Codex
contract_rev: 1
created: 2026-12-31T10:11:00Z
---
# 镜长估算不计标点停顿，逐镜拥挤无提示
## 当前契约（QA · r1）
- 样本：60集盲测ep1镜2，对白"刘叔，开车。别让她上来了，挤死了。"14字3处停顿，镜长4秒。字数/语速看似3.5字/秒达标，计停顿自然说完约5秒，时长低估。
- 影响：逐镜拥挤系统性低估，整集时长达标是假象。
- 要求评估：试读流程计入标点停顿（逗号/句号/省略号），或逐镜拥挤提示。
- 证据：attachments/hongguo-60/report.md
### 验收条件
- [ ] 含多停顿对白镜长估算与自然试读一致
## 当前研发交测（研发填写）
- DEV/Codex 交测 r1，决策 fix。开工基线 dev `fa353bd7e6f5d8503bec1b2a7e600510e1e89549`，合入 dev `e3b5c59895634196d7a0cbb2f3972f9f9e3a51cf`。
- 复现与归因。样句按脚本口径为 13 个汉字，句内有三处断句。基线只列 4000 毫秒计划镜长和字数，已有整集计时也不能定位单镜差额。附件未给逐镜录音或计时记录，无法认定实际需要 5 秒，也无法由一镜推断整部的超时频率。
- 取舍。逐镜人工相减容易在整集总时长达标时漏查，单改说明仍须手算，按标点统一加秒会误判抢话、跨镜与语气。导演指引补充按切点含停顿连读。分镜准备、回读和换版预览将多处断句、省略或接话镜列为优先复核项。可按明确的镜头短名传 `--shot-trial-ms`，实测超过镜长才提示超时，不抬高计划总长，不增加交稿必填项，不写入作品。
- 研发自测。临时工程在目标与计划均为 5000 毫秒时，首镜静默 1 秒，第 2 镜 m2 为样句 4 秒。`episode.py read --target 单集ID --board 分镜ID --target-ms 5000` 提醒试读第 2 镜。加 `--shot-trial-ms m2 5000` 提示超出 1000 毫秒，换成 4000 差额为零，再去掉读数回到未测。工程提交号不变，`check` 通过。以上为模拟输入。
- `python3 -B` 分别运行 `tests/agent_pacing.py`、`tests/creative.py`、`tests/rebind_layout.py`、`tests/storyboard_v2.py`、`tests/agent_workflow_edges.py` 均通过，覆盖连续标点、数字、多人、缺镜长、异常参数、插镜重排、回读与提交内容不变。关联检查 `go test -count=1 ./cmd/studio -run '^TestMaintenance'`、全量 `go test -count=1 ./...` 和 `go vet ./...` 通过。
- 未测与复测建议。未做真人试录、Muse 免费版独立盲测或 60 集全片复核。断句提示可能漏掉无标点长句，也可能标出能自然说完的抢话。请在独立临时项目按角色自然试读样句及省略号、跨镜接话对照，记录计时和切点，比较实测与回报差额。调镜后重读，确认无赶读、重复计时或挤占邻镜。
## 当前测试裁决（QA填写）
- 待复测。
## 历史（只追加）
- 2026-12-31T10:11:00Z | QA | 创建 r1 | 用户指出停顿问题。
- 2026-12-31T04:10:41Z | DEV | open → in_progress | DEV/Codex 认领 r1，基线 dev fa353bd7e6f5d8503bec1b2a7e600510e1e89549，评估含停顿的逐镜试读与镜长核对。
- 2026-12-31T04:18:03Z | DEV | in_progress → awaiting_qa | r1 fix 已合 dev e3b5c59895634196d7a0cbb2f3972f9f9e3a51cf，逐镜提示和实测差额已自测，实际自然试读待 QA 独立复核。

## Notes 追加（QA · 2026-12-31裁决）
样本镜提示+回填超1000ms正确，覆盖低估92%。保留：漏5镜单逗号、提示面56%偏宽。关单。证据 attachments/verify-pause/report.md
