# Studio 操作手册

创作与交接先读[制作约定](creation.md)。已知命令用 `bin/studio help 命令名`。查作品字段用 `describe`。按任务打开一页即可。

| 查询 | 编辑 | 交付与练习 |
|---|---|---|
| [接手与统计](query.md) | [登记资产](asset-plan.md) | [导出与打包](export.md) |
| [追溯原著](sources.md) | [改稿与写锁](save.md) | [交稿与候选](submit.md) |
| [反查与漏登](assets.md) | [历史与恢复](restore.md) | [临时练习](practice.md) |

**长篇接手**　[按集规划、取材、补读和修订](../../../.agents/skills/story-project/references/episodes.md) · [按请求核对改稿](shot-context.md#按请求号核对改稿) · [两镜换序](save.md#两镜换序)

**分镜对照**　[从保存范围查到新旧镜头、剧本依据与批量引用](shot-context.md)

**全局资产**　[读整张卡、改人设和换画风](asset-cards.md) · [角色素体图、声音样本与制作前检查](../media-assets.md) · [登记一镜并核对回执](practice.md#整卡读写练习)

在仓库根目录执行。`P` 指向作品，`T=$(mktemp -d)` 在作品外创建临时目录。替换示例的 ID、短名、版本和数字。

- 默认 JSON。快速阅读加 `--format agent`，留存原始回执加 `--json-out "$T/新文件.json"`。先检查退出码，失败看 `error.code` 和 `message`。
- 只读和试算无需锁。获准保存时先[领锁](save.md)、重读、预览，保存后回读并解锁。所有业务写入只用 `bin/studio`。
