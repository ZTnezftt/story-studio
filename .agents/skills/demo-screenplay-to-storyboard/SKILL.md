---
name: demo-screenplay-to-storyboard
description: 在 StoryStudio 测试剧本到文字分镜的交接时，将检出的单集 screenplay/1 拆成带场次、动作或声音引用的 storyboard/2，示范景别和运镜。仅用于演示和联调。
---

# 剧本转分镜演示

在本 Skill 目录执行 `python3 scripts/convert.py episode.json board.json`。输入为带场次和块 key 的单集 product 或包含 data.product 的 CLI 回执。多集按集分别检出和转换。批量运行也可加载脚本并调用 `convert(product)`。

按场次顺序铺镜。动作后的第一条对白、旁白、声音或字幕与动作同镜，其他块各成一镜。画面文字并入动作，音效写在 sound，实际对白和旁白逐项写入 audio。匿名对白保留原文，场次未写地点、时间和内外景时用场次短名标识。演示转换器用 links 显式登记来源。脚本省略 `duration`，景别和运镜仅供试跑。需要用于创作时由导演逐镜安排镜长、试读声音并逐场核对原稿。

将结果中的 `product` 交还管理方，使用这次单集输入的 basis 预览并提交。脚本不访问数据库，不回写剧本。
