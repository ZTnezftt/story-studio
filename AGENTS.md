# StoryStudio

按当前任务选择入口。

- 创作、改编、资产和作品交接先读[创作与制作交接](design/headless/manual/creation.md)，再按任务读对应 Skill。独立写稿用 `novel-to-screenplay`，拆镜用 `screenplay-to-storyboard`，资产提取和美术设计用 `asset-extraction`。组织创作进度用 `story-workflow`，只整理用 `story-organizer`。改造第三方创作 Skill 用 `studio-adapter`，默认交独立副本。独立来稿可在库外 `free/` 创作。指定受管项目、写入作品库或正式交付用 `story-project`，只通过 `bin/studio` 写入作品库。内置受管创作直接保存，设计和草稿归[受管工作区](.agents/skills/story-project/references/workspace.md)。
- 看分支或审查代码，先只查 Git 概况和[代码审查](design/development/workflow.md#代码审查)一节，再按索引查目标版本的维护清单。
- 开发、修复、提交和合并先读[研发流程](design/development/workflow.md)，按目标版本和影响范围分段读[维护清单](design/maintenance.md)。禁止直接修改 `main`，开发以 `dev` 为基线。按[分阶段验证](design/development/workflow.md#分阶段验证)执行。开发和提交按影响范围验证，合入 `dev` 时核对并复用已通过的结果，同一份代码只做一次全量验证。
- 合入 `dev` 后，在同一任务内[同步关联 QA 工单](design/development/workflow.md#合入-dev-后同步-qa-工单)，推送 `qa` 并回读确认。没有关联工单时说明即可。
- QA 工单与复测先读[研发判定](design/development/workflow.md#muse-免费版盲测与研发判定)、[QA 工单 Markdown 约定](design/development/qa-workflow.md)及 qa 分支 README。正式切换后研发与 QA 只通过 Markdown + Git 流转，不维护工单 CLI。只用新建的独立临时项目测试，禁止在真实作品中试验。
