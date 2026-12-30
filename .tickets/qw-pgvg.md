---
id: qw-pgvg
status: closed
deps: []
links: []
created: 2026-12-30T11:35:16Z
type: task
priority: 2
tags: [code, friction]
---
# 开发说明与成品使用说明混杂，需拆分

AGENTS.md同时写分支/QA/盲测（开发）与逐集创作/skill接入（使用）；design/headless/同目录混architecture/storage与manual手册；story-project references出现分支合并词。创作agent读开发规则稀释上下文，研发读创作细节。

## Acceptance Criteria

开发说明与使用说明分文件分目录，AGENTS标注读者或拆分，skill不含开发流程词

## Notes

**2026-12-30T12:16:03Z**

研发交测 · dev `55194ff5e2a4754e39871717b48b59ba48158451` · 本轮为研发定向验证，Muse 免费版独立盲测未测。请从该提交重建，测试方复测后裁决。

原入口同时包含研发、QA、创作规则。AGENTS 现按读者分流，研发流程、构建、架构及存储实现归入 design/development，创作交接在 design/headless/manual/creation.md。保留作品恢复说明及“合并角色”等业务术语。维护检查增加本地链接与开发指令反例。额外一次按需打开文档，创作无需通读研发流程。

复测从 AGENTS 分别找逐集制作、开发基线、验收归属和构建入口。检查手册与 Skill 链接，执行 TestMaintenance 和 tests/shot_context.py。独立盲测核对创作者能否自行找到所需说明。

**2026-12-30T13:02:46Z**

第二轮长流程验收通过（dev 55194ff，accept-2八集串行）。关单。
