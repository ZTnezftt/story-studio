# 项目备忘录

## 2026-12-30 · DocDB 与 Studio 阶段收尾

**下次先看[长项目工作清单](design/headless/agent-workflow-checklist.md)里的外测列。** 本机已回放六集、六十集和中断恢复。按[同一 Agent 连续创作验证](design/headless/continuous-creation.md)复测真实使用，记录哪条信息没给、给晚了、被截掉或混在无关材料中。把复测证据和重开项写回同一张清单。

### 长项目规划

- [x] 总纲保留阶段和集数范围。本集按编号取材，约束按需在后续集带出。草稿保留选区、版本和私有依据，接手可查缺集与待复核项。
- [x] 本机验证前插标题、只改远期计划、改变已引用事实、漏传笔记、丢回执和重放。合成项目不评价成稿质量。
- [ ] 外测先跑六集连续会话，再看长篇后段。分开记录命令返回、实际向模型展示的材料和模型用量。自然压缩、换人和换机器分别记，不互相代替。

### 待办

- [ ] 在临时作品里让同一 Agent 连写一段有跨集伏笔的故事。分开记录第一次接手、连续写作和中断恢复的消耗，逐集核对成稿与依据。
- [ ] 核对一次中途改稿和一次恢复。重点看是否漏读手改、误用新版依据、重复交稿，或把未采用的候选当成现稿。把能复现的问题补成回归用例。
- [x] `skill/asset-design` 的 `18233de` 已在 `main` 和 `dev` 历史中。核对规则走 [asset 手册](design/headless/manual/assets.md) 和 `tests/asset_extraction.py`、`tests/asset_boundaries.py`、`tests/consistency.py`，重点看人物整卡、画风、派生与组合、额外引用和逐镜版本。旧脚本入口保持撤下。
- [ ] 下一次整理版本历史时，按最终差异核对曾经加入又撤回的实现与说明。先看分支相对最新 `main` 的独有提交，再合并同一目的的过程提交。独立功能分开保留。

### 已决定的边界

- DocDB 负责[查询](design/docdb/language.md)、[写入](design/docdb/write.md)和[输出](design/docdb/output.md)。作品操作走 [Studio](design/headless/language.md)，业务写入只用 `bin/studio`。程序读 JSON，Agent 可按需选精简标签。
- 常见的资产反查、派生和组合关系统一走 [`asset` 命令](design/headless/manual/assets.md)。可复用的查询逻辑放进[命令实现](design/headless/commands.md)，Skill 说明何时查、怎样判断结果。日常操作按任务查[手册](design/headless/manual/README.md)。
- [MongoDB 风格实验](design/headless/mongo-experiment.md)只保留结论。`mongo`、`find.query.filter` 和直接调用 Skill 下 `assets.py` / `composition.py` 的方式都已撤下。

### 整理历史时别混淆两件事

本轮工作分支整理前与 `main` 同在 `7e54400`，独有提交为零，按最终有效差异一次提交。已在主线的提交保留。将来若要从满意的版本建立干净的发布仓库，先保留原仓库和可恢复的引用，另行确认范围，在独立副本比对文件树并重新验证。遵守[分支与合并约定](AGENTS.md)，不强推覆盖主线。

作品有自己的修订、正式版本、未采用稿和原始依据。整理源码提交不改变作品目录或作品历史。
