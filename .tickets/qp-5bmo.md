---
id: qp-5bmo
status: closed
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: task
priority: 2
tags: [code, polish]
---
# 错误码36种粒度不均

INVALID_REFERENCE 25次与PAGE_TOO_SMALL各1次并存。

## Acceptance Criteria

错误码分族或附category


## Notes

**2026-12-30T10:33:49Z**

研发评估（dev 9b8f63f，Muse 免费版未复测）

错误出现次数无法说明调用者是否能选择正确恢复动作。请补两个同码但处理方式冲突的请求、返回和重试成本。优先考虑具体提示，若多端需要稳定分流再评估 category，避免无依据扩展所有响应。

**2026-12-30T11:27:10Z**

盲测证据：NOT_FOUND六种触发恢复动作各异无path区分；INVALID_REQUEST退出码exit2/exit1不一致；prepare坏audio引用无错误码纯文本；asset find不存在exit0。要求：错误响应带触发path、退出码统一、prepare补错误码。

**2026-12-30T12:16:03Z**

研发交测 · dev `55194ff5e2a4754e39871717b48b59ba48158451` · 本轮为研发定向验证，Muse 免费版独立盲测未测。请从该提交重建，测试方复测后裁决。

原报告同码多种恢复动作。优先补已取证路径，避免全接口新增分类。核对 read、checkout、refs、单项 export 的 /target，catalog 的 /parent，find 的 /collection。无效引用带 /edits 或 /ops 的数组位置。asset read 未命中为 NOT_FOUND /name，plan 坏来源为 INVALID_REFERENCE 并定位 evidence。单次脚本 INVALID_REQUEST 与原生均退出 1。prepare 错误改用标准错误 JSON，错误音轨引用定位 use。空搜索仍成功，调用方看空列表。依赖旧退出码或纯文本的调用方需调整。

复测 TestLookupFailurePaths、TestReferenceFailurePaths、tests/creative.py、tests/asset_extraction.py。逐项更正出错字段后重试，核对无副作用。另测合法空搜索、现有 UNKNOWN_FIELD 建议和启动参数失败。

**2026-12-30T13:02:45Z**

第二轮长流程验收通过（dev 55194ff，accept-2八集串行）。关单。
