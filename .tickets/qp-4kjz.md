---
id: qp-4kjz
status: closed
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: task
priority: 2
tags: [skill, friction, wontfix]
---
# 换序写法文档缺失

board级order编辑存在write.go:228，两版agent用shot级被拒。

## Acceptance Criteria

manual补换序示例


## Notes

**2026-12-30T10:33:49Z**

研发评估（dev 9b8f63f，Muse 免费版未复测）

当前 manual/save.md 的“两镜换序”、manual/submit.md、help save 和 shotOrderHint 已说明根对象 swap 与全量 order。重复添加相同示例会分散维护。请让盲测者尝试单镜换序，若错误路径未给根对象指引，记录实际入口和错误文案再修。

**2026-12-30T10:34:38Z**

单镜传换序参数属于定向复测。独立盲测只给换序目标，不提示任何参数，观察实际走法。

**2026-12-30T10:55:51Z**

换序盲测通过：不查手册help save直接写明swap用法，实测换序成功。认可wontfix，关单。
