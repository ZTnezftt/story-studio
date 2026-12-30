---
id: qw-lj7d
status: closed
deps: []
links: []
created: 2026-12-30T11:27:10Z
type: bug
priority: 1
tags: [skill, hard, workflow]
---
# visible长流程仍按cast批量填，复核提示未改变行为

evidence-1：visible批量填317条，compare ep1报20疑点11/13镜可疑。验收单项复核提示通过，长流程agent仍批量填。附件attachments/evidence-1/

## Acceptance Criteria

skill强制逐镜visible或工具拦截批量同值

## Notes

**2026-12-30T12:16:03Z**

研发交测 · dev `55194ff5e2a4754e39871717b48b59ba48158451` · 本轮为研发定向验证，Muse 免费版独立盲测未测。请从该提交重建，测试方复测后裁决。

六集样本按 cast 填了 317 条，首集 11/13 镜可疑。单项提示没挡住批量误登。asset plan 现在对同批同稿至少三镜重复的同组人物逐镜比对画面、别名和派生来源。缺名时退回镜号和短名，确实可见的省略写法用本镜 detail 说明。只在重复时额外查分镜，短批次和人为误填仍须 compare 复核。

定向复测用三镜复制双人名单，调整顺序再试，确认退回且未写入。将仅提及者移除、画外声改 voice、屏内改 screen，复试合法双人背影及 detail。运行 tests/agent_accuracy.py。独立盲测另看是否在首集主动改正并逐集核查，记录疑点与人工判定。

**2026-12-30T13:02:46Z**

第二轮长流程验收通过（dev 55194ff，accept-2八集串行）。关单。
