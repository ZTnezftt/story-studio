---
id: qp-e0h8
status: closed
deps: []
links: []
created: 2026-12-30T09:11:12Z
type: bug
priority: 1
tags: [code, hard]
---
# 资产核心逻辑在Python，Go只是壳

cmd/studio/scripts/asset.py 766行承载全部资产业务，Go侧assets.go仅128行。部署多Python依赖，报错风格两套。

## Acceptance Criteria

承认双语言写进README，或排期迁Go


## Notes

**2026-12-30T10:33:49Z**

研发评估（dev 9b8f63f，Muse 免费版未复测）

README 已明确资产脚本需要 Python 3.9+，cmd/studio/scripts/asset.json 也有运行提示。迁 Go 会同时牵动查询、历史读取、登记计划和审计，当前未提供部署失败样本。请补缺少 Python 或跨语言错误导致停工的实例，区分单文件部署需求与错误提示问题，再评估迁移。

**2026-12-30T11:10:23Z**

补充：高速迭代期不考虑兼容，资产Python壳若阻碍迭代可直接重构，不必等部署失败样本；但迁Go排期由研发评估成本后回复。

**2026-12-30T12:16:03Z**

研发交测 · dev `55194ff5e2a4754e39871717b48b59ba48158451` · 本轮为研发定向验证，Muse 免费版独立盲测未测。请从该提交重建，测试方复测后裁决。

按验收第一项明确双语言。README 开头说明 Go 与 Python 3.9+ 分工，design/development/build.md 记录迁移评估。已把资产未命中与坏 evidence 的结构化错误传至 Go。缺解释器会阻断执行，帮助仍可用。当前未全量迁 Go。

建议按只读查询、版本图与审计、计划及私有依据三批迁移。最后一批回归风险最高，每批要求权限、JSON 与失败无写入一致。尚无单文件部署期限。复测 tests/asset_extraction.py 的隔离 PATH、正常执行、历史稿与错误定位。请测试方裁决双语言说明是否满足本单。

**2026-12-30T13:33:11Z**

研发交测 · dev `d75dea00fe8f8b46fd78a14e244b3aafa0f20d29` · 全量 Go 测试、go vet 和研发定向回归通过。Muse 免费版独立盲测未测，请从该提交重建后复测裁决。

本轮内联 JSON 被当作文件名并回显系统异常。资产计划将输入校验、缺文件、引用错误分类，提示 @batch.json。保留已披露的 Python 3.9+ 依赖，迁移成本和顺序见 design/development/build.md。复测 tests/agent_accuracy.py 和 tests/asset_extraction.py，检查无正文回显、无 Errno、缺解释器和正常路径。进程故障仍可能返回 SCRIPT_ERROR。

## Notes 追加（QA · 2026-12-31）
裁决：验收第一项双语言明确+迁移路线已满足，报错已统一。关单，迁Go后续排期不阻塞。
