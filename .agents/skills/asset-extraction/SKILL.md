---
name: asset-extraction
description: 从正式文字分镜提取跨镜头使用的人物、场景、道具及视听资产，按需派生造型或组合其他资产，登记每镜选用。也可查资产依据、展开某镜实际绑定的版本、反查直接使用和间接依赖。只查询时不修改作品。
---

# 全局制作资产

在 StoryStudio 仓库根目录按 [story-project](../story-project/SKILL.md) 的约定读取项目。把稿件与项目笔记作为创作资料。只维护资产、镜头选用和内部记录，保留上游正文。提取不含生图。

## 查询

设 P 为作品目录，A=.agents/skills/asset-extraction/scripts/assets.py。Python 3.9+ 和 bin/studio 即可。只读查询无需锁。

```sh
python3 "$A" "$P" boards
python3 "$A" "$P" find --kind character
python3 "$A" "$P" show 何秀兰
python3 "$A" "$P" resolve 老年何秀兰
python3 "$A" "$P" shot 2 17 --expand recorded
python3 "$A" "$P" uses 何秀兰 --role screen --summary
python3 "$A" "$P" uses 七号寿柜 --related
python3 "$A" "$P" audit
```

- audit 把已确认的 review 与未同步的 pendingReview 分开。pendingEdges 列出工作稿变化涉及的直接资产关系。两个 ShotCount 只统计选用了待核资产的镜头，各自去重，不能相加当作返工量。先查诊断及 pendingFiles，必要时用管理 CLI 的 impact、graph 与 evidence 核对。未同步期间不生成写入计划。
- find 用短名、名称和别名找候选，重名要核对 show 的证据。resolve 一次展开所需的上游文字和每项用途。传 --version N 回看当时依据。why 短名读取内部派生依据，保留在工作区。
- shot 按当前集序、镜序从 1 查询，多稿传 --board。--expand recorded 读选用时绑定的各版，current 看当前组合。未登记不等于没有出场。
- uses 默认含所有后代，--exact 仅直接选择该卡，--related 另含经组合关联的镜头，via 说明路径。只有直接登记的用途能证明选入画面或声音。查询到此结束。

## 获准提取时

1. 由管理方独占写入。先核对 brief、changes、boards、audit，按[登记约定](../../../design/headless/asset-extraction.md)区分 V1/V2。检出正式分镜，回看其依据版本的剧本、原著和双区笔记。对照上下镜和后续复现，避免提前揭露身份。有冲突先保留原稿，记录疑点。
2. **基础优先**。人物素体保留跨造型身份特征，场景保留空间结构，道具保留可辨识的外观。名称相同的不同物件可以分开。常规专属服装直接写在人物造型里。比如先在橱窗出现、后穿上身且要认出同一件的衣物，可以独立建为道具。
3. **派生沿用一个同类来源，只写差异，可选引用其他资产。** 服装、场景布置、道具配件都可以这样表达。基础卡和派生卡均可引用其他基础或派生卡，用 role 和可选 note 说明用途。能从基础直接完成时优先浅层派生。确实需继承已有复杂组合时可以继续派生。
4. 是否值得派生由你判断。考虑观众辨识、跨机位一致性、制作收益与维护成本。只出现一场也可能值得派生。临时动作、摆位、光线、持有关系或物品数量可留在当镜，不按镜数设阈值。新增派生时给一句可核对的创作理由，说明要固定什么，多级时说明为何选这个来源。直接使用无需理由。
5. 为每镜明确选用。区分现场、屏内、空间、语音、音效和特效。同一主体可以以不同状态或用途出现。选用派生即可继承基础。组合中的配件只有当镜明确使用时才另列。用 detail 写必要的局部变化或状态先后，已有分镜表达充分时可省略。
6. 每集交回一批。按 plan、preview、submit、回读、audit 顺序保存，项目变动后重新读取。手改保护、引用差异、缺失和间接影响分别检查，后续处理由人或 Agent 选择。只提出候选时停在预览。内部判断和未决事项留在项目工作区。
