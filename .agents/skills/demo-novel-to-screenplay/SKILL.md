---
name: demo-novel-to-screenplay
description: 在 StoryStudio 测试小说到剧本的交接时，把带段落 key 的 novel/1 工作本按章抽样，生成简短的 screenplay/1 和段落来源表。仅用于演示和联调。
---

# 小说转剧本演示

在工具根目录执行 `bin/studio --skill demo screenplay novel.json script.json`。输出请用新文件名。输入可为检出的 product 或包含 data.product 的 CLI 回执。每章一集，顺序抽取开头、中间和结尾附近最多五对相邻段落。简单识别引语，未识别的发声者以及未提供的时空与出场表留空。场景和人物需复核，抽样会省略情节。

可用 `--opening opening.json` 提供针对本次输入的首集编排。文件含作品名 `title`、首段原文 `first`、按 screenplay/1 编写的 `scenes`。每个块另带 `from`，如 `["p1_2","p1_3"]`，只列本章实际来源。换版本后先复核这些段落。工具为场次和块生成 key。

把结果中的 `product` 和 `links` 一起交回项目管理方。由管理方带上检出小说时保留的 basis 预览和提交。工具只读写指定的 JSON，不连接数据库。
