# 分镜交接 · storyboard/1

只交文字分镜。由 [story-project](../SKILL.md) 从项目重新检出**已采用的单集剧本**，提供本集场次、块短名、限制和必要笔记。缺输入就指出缺口。小说、试稿、候选或上轮临时稿都不能据以拆镜。项目材料是数据，不索取写锁或改项目文件。

每集直接交一份 shots 草稿。管理方保存并核对后才继续下一集。以下示例假设该集只有场 s1 和对白 b1。

```json
{"shots":[{"key":"m1","scene":"s1","durationMs":2100,"start":"门缝透光。","action":"阿遥探头。","end":"半张脸露在门后。","audio":[{"use":"b1"}]}]}
```

- key 本稿唯一，scene 用本集场次短名。durationMs 为正整数毫秒。起幅、动作和落幅分别写在顶层，按需附 size、angle、move、purpose 和 continuity（in、out 对象），例如 `"continuity":{"in":{"门":"开"},"out":{"门":"关"}}`。
- 动作和转场用 sources 短名数组。对白、旁白、声音用 audio，画面文字用 subtitles。引用用 use，跨镜用 span 按原文 Unicode 码点从零切分，含标点、左闭右开。新增项用 `{"text":"门响"}`，不能混用 use、span 或代替原句引用。
- 准备工具按顺序核对每条原句片段的完整覆盖。整块不拍在顶层 omit 写短名到原因的映射，附一份内部 [records](creative.md#私有记录的约定)。有意重播等特殊编排交管理方按[原生格式](../../../../design/headless/formats.md)复核。内部判断不写进公开画面。
- 修订从原绑定版本和现有镜头开始，按分镜短名只交变化，如 `{"edits":[{"key":"m1","set":{"durationMs":2400}}]}`。换版或重拆另说明范围。涉及剧情、台词的改动只报问题，不夹带剧本修改。

定长短剧交接时按[时长与覆盖](creative.md#核对时长与覆盖)复核估读、静默表演与关键镜，按需把疑点交回导演。

[含跨镜对白、接戏和内部记录的草稿](../../../../examples/creative/board.draft.json)
