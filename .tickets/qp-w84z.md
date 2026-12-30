---
id: qp-w84z
status: closed
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: bug
priority: 2
tags: [code, friction]
---
# 输出文件已存在即失败三处分散

view.go:20、main.go:95、asset.py --json-out各自定义unused filename，六家测试全中。

## Acceptance Criteria

收敛writeNewFile，考虑--force


## Notes

**2026-12-30T10:33:49Z**

研发更新（dev 9b8f63f，Muse 免费版未复测）

已存在的文件拒绝覆盖，ZIP 与侧存共用 checkOutputPath，侧存传作品外已有目录并以 / 结尾可自动命名。补充 manual/query.md 的 --full-out 示例，不加 --force，避免误覆盖旧稿。tests/agent_session.py 通过。请用同一文件名重试确认原文件保留，再传同一目录两次确认生成不同文件。

**2026-12-30T10:55:51Z**

验收复测通过（test/clean合并dev 9b8f63f，accept-1逐项实测）。关单。
