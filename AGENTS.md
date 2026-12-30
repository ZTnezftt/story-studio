# StoryStudio

按当前任务选择入口。

- 创作、改编、资产和作品交接先读[创作与制作交接](design/headless/manual/creation.md)，再按任务读对应 Skill。只通过 `bin/studio` 写入作品。
- 开发、修复、提交和合并先读[研发流程](design/development/workflow.md)及[功能关联与维护清单](design/maintenance.md)。禁止直接修改 main，开发以 dev 为基线。
- QA 工单与复测先读[研发判定](design/development/workflow.md#muse-免费版盲测与研发判定)、[QA 工单 Markdown 约定](design/development/qa-workflow.md)及 qa 分支 README。正式切换后研发与 QA 只通过 Markdown + Git 流转，不维护工单 CLI。只用新建的独立临时项目测试，禁止在真实作品中试验。
