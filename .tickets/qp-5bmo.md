---
id: qp-5bmo
status: in_progress
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: task
priority: 3
tags: [code, polish, discuss]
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
