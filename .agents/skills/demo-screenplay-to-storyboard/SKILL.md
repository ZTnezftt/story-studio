---
name: demo-screenplay-to-storyboard
description: 在 StoryStudio 测试剧本到文字分镜的交接时，将检出的单集 screenplay/1 拆成带场次、动作或声音引用的 storyboard/1，估算景别和时长。仅用于演示和联调。
---

# 剧本转分镜演示

在本 Skill 目录执行 `python3 scripts/convert.py episode.json board.json`。输入为带场次和块 key 的单集 product 或包含 data.product 的 CLI 回执。多集按集分别检出和转换。批量运行也可加载脚本并调用 `convert(product)`。

按场次顺序铺镜。动作后的第一条对白、旁白、声音或字幕与动作同镜，其他块各成一镜。画面通过 sources 关联动作，声音和字幕通过 use 引用原块。时长按字数估算，景别和运镜仅供试跑。

将结果中的 `product` 交还管理方，使用这次单集输入的 basis 预览并提交。脚本不访问数据库，不回写剧本。
