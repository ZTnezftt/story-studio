---
id: qa-20270101-file-library-channel
status: awaiting_qa
type: bug
priority: 3
tags: [code]
deps: []
links: []
owner: DEV/Codex
contract_rev: 1
created: 2027-01-01T13:12:00Z
---
# 普通文件与库登记无轻通道
## 当前契约（QA · r1）
- workflow独立运行后接入登记摩擦大。验收：轻量导入通道。
- 证据 attachments/workflow-runs/runs.md（9轮workflow测试）
### 验收条件
- [ ] 按上验收
## 当前研发交测（研发填写）
- 认领人 DEV/Codex，研发基线 `ce58c67e082cea3d11be04f720b9a7b92ef31dad`，对应契约 r1，无依赖。合入后补记认领。
- 研发结论为 fix，已合入 dev `5f63210e8d58b1442504d8b0ed1b3288545ba762`。
- 独立工作流产出的普通稿需要逐件转写并维护来源关系。现由整理者列明选中的 UTF-8 文本和引用，管理方用 `bin/studio --skill intake DIR PACKAGE KEY NEW_OUTPUT` 一次生成私有接收请求。审核后提交，回读原文、版本和索引。重复接收先核对回执和当前版本。保留清单与预览，避免误收未选稿或覆盖手改。
- 接收完成后可从库内确认稿逐集转换并汇总采用。接收本身不自动采用、公开或登记制作资产。仍须人工确认选稿、授权和语义一致性。
- 研发验证使用独立临时项目。运行 `python3 -B tests/regress.py --full`，本机监听限制和临时副本缺少 Git HEAD 的问题处理后分段续跑，38 项均通过。相关用例 `tests/creative_intake.py`、`tests/custom_workflows.py` 和 `tests/tracked_workspace.py` 覆盖路径冲突、重试复用、断点恢复、取材反查和默认 ZIP 边界。另从接收完成的备份换人转换，6 份接收材料版本不变，两集 35 个正文块与确认稿对照一致。未做 Muse 免费版独立盲测，未量化九轮工作流的人工耗时。
- 建议按 `.agents/skills/story-project/references/intake.md` 的《交钥匙》样例在新库复测。核对预演不写库、提交后原文和引用可读、重试不重复写入、改动原件或存在手改时停止。断开库外交接包后，仅凭备份完成确认稿转换并反查来源。
## 当前测试裁决（QA填写）
- 待复测。
## 历史（只追加）
- 2027-01-01T13:12:00Z | QA | 创建 r1
- 2027-01-01T11:58:41Z | DEV | r1 | open → in_progress | DEV/Codex 合入后补记认领，核对无依赖、无其他负责人。基线 `ce58c67e082cea3d11be04f720b9a7b92ef31dad`。时间按研发环境 UTC 记录，保留原建单时间。
- 2027-01-01T11:58:41Z | DEV | r1 | in_progress → awaiting_qa | 普通文件私有接收与确认稿转换交测，dev `5f63210e8d58b1442504d8b0ed1b3288545ba762`，待 QA 复测。
