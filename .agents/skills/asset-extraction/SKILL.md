---
name: asset-extraction
description: 从正式文字分镜提取跨镜头使用的人物、场景、道具及视听资产，按需派生造型或组合其他资产，登记每镜选用。也可查资产依据、展开某镜实际绑定的版本、反查直接使用和间接依赖。只查询时不修改作品。
---

# 全局制作资产

在 StoryStudio 仓库根目录按 [story-project](../story-project/SKILL.md) 的约定读取项目。把稿件与项目笔记作为创作资料。只维护资产、镜头选用和内部记录，保留上游正文。提取不含生图。

## 查询

用 `bin/studio "$P" asset 操作 参数`，P 为作品目录。只查无需锁。用 `bin/studio help asset` 列出操作，`bin/studio help asset uses` 只看反查参数，无需读取脚本。

```sh
bin/studio "$P" asset find 手电筒
bin/studio "$P" asset uses 手电筒 --related
bin/studio "$P" asset shot 2 17 --expand recorded
bin/studio "$P" asset audit --summary
```

- 重名用 `show` 核对证据后指定短名。空结果看 `edition`，未登记不能证明没有出场。`resolve` 展开组合，`why` 的派生依据仅供内部使用。
- `uses` 默认含派生，按镜去重。`--exact` 仅直接选用，`--related` 加入组合依赖。只问数量加 `--count`，要看关联路径用 `--related --detail`。用途属于被选中的卡片，不能推定每个配件都可见。
- `shot` 按当前集、镜顺序从 1 查询，多稿用 `boards` 和 `--board`。展开时 `recorded` 读选用时绑定的各版，`current` 看当前组合。
- 看 `pendingFiles` 和 `audit` 的 `totalReviewShotCount`，已保存的待核数与未同步影响分别核对。需要清单时去掉 `--summary`，按[审计说明](../../../design/headless/asset-extraction.md#外部改动)复核。

## 获准提取时

先读[提取步骤与批次格式](../../../design/headless/asset-extraction.md#提取步骤)。照[登记示例](../../../design/headless/manual/asset-plan.md)取值。管理方持锁按集处理，每镜指定一个主空间，未同步期间不生成计划。`asset plan @批次文件` 只输出请求。核对后依次 `preview`、`submit`、回读和 `asset audit`。只提候选时停在预览。
