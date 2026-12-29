# 项目备忘录

## 2026-12-30 · DocDB 与 Studio 阶段收尾

**下次从[同一 Agent 连续创作验证](design/headless/continuous-creation.md)开始。** 先看它写到第几集会反复查手册、重读旧稿或忘掉已定的情节，再决定是否值得改接口。当前查询、写入、资产命令与帮助先维持现状。

### 待办

- [ ] 在临时作品里让同一 Agent 连写一段有跨集伏笔的故事。分开记录第一次接手、连续写作和中断恢复的消耗，逐集核对成稿与依据。
- [ ] 核对一次中途改稿和一次恢复。重点看是否漏读手改、误用新版依据、重复交稿，或把未采用的候选当成现稿。把能复现的问题补成回归用例。
- [ ] 后续整合 `skill/asset-design` 时，把仍需要的规则和测试接到 `bin/studio … asset`。该分支曾改过旧 Skill 里的两个脚本，不能直接恢复旧入口，也不能因脚本已删除而丢掉其中的业务规则。
- [ ] 下一次整理版本历史时，按最终差异核对曾经加入又撤回的实现与说明。先看分支相对最新 `main` 的独有提交，再合并同一目的的过程提交。独立功能分开保留。

### 已决定的边界

- DocDB 负责[查询](design/docdb/language.md)、[写入](design/docdb/write.md)和[输出](design/docdb/output.md)。作品操作走 [Studio](design/headless/language.md)，业务写入只用 `bin/studio`。程序读 JSON，Agent 可按需选精简标签。
- 常见的资产反查、派生和组合关系统一走 [`asset` 命令](design/headless/manual/assets.md)。可复用的查询逻辑放进[命令实现](design/headless/commands.md)，Skill 说明何时查、怎样判断结果。日常操作按任务查[手册](design/headless/manual/README.md)。
- [MongoDB 风格实验](design/headless/mongo-experiment.md)只保留结论。`mongo`、`find.query.filter` 和直接调用 Skill 下 `assets.py` / `composition.py` 的方式都已撤下。

### 整理历史时别混淆两件事

本轮工作分支整理前与 `main` 同在 `7e54400`，独有提交为零，按最终有效差异一次提交。已在主线的提交保留。将来若要从满意的版本建立干净的发布仓库，先保留原仓库和可恢复的引用，另行确认范围，在独立副本比对文件树并重新验证。遵守[分支与合并约定](AGENTS.md)，不强推覆盖主线。

作品有自己的修订、正式版本、未采用稿和原始依据。整理源码提交不改变作品目录或作品历史。
