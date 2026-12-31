# 先写结局

标识 `ending-first`，版本 `1`。用于已知结局、至少两集的新剧本。目标是先验证最后一次选择能否兑现前文承诺。集数未定时先确定实验范围。已有成稿的纯分镜或查询任务按原范围处理，不重写剧本。

## 准备

按[工作流约定](../../references/workflows.md)和[新作启动](../../references/creative.md#新作启动)建项或接手。用 `choose screenplay --list` 查可用入口。遵守用户点名、已选角色和显式调用限制。做对照实验时两组固定同一位编剧。保存配置，按需导入并检出小说。

先读结局、主要转折和开篇，补读决定人物选择的段落。将不可改变的结局事实、人物最后的选择、所需铺垫和出处存为 `workspace/结局依据.md`，将推测单列。不预排逐集大纲。已获授权的范围内按下列顺序操作，每集单独交回，用[逐集工具](../../references/episodes.md)保存并回读。示例为三集，P 是作品目录，T 是作品外的私有临时目录。

## 结局、铺垫与回看

1. 先写第 N 集。只取配置、结局依据与必要原文，不假造上一集。核对结局动作、对白、代价和缺少的铺垫。回读后把需要前文兑现的条件另存为 `workspace/铺垫.md`，标明结局稿版本。结局稿不反向依赖这份笔记。
2. 从第 1 集起写到第 N−1 集。逐集引用铺垫，第二集开始按默认行为带入上集。每集回读后检查承诺是否成立。改变结局时先核对原稿和依赖，更新受影响的条件并复核相关集。
3. 重新读取结局与倒数第二集，逐项核对人物知情、物件、情绪与时间。用 `context N --no-plan --revise V --note workspace/结局依据.md` 加载实际前情，核实后按版本保存修订或确认沿用，仍保留取材依据。接手不能因已有末集就跳过这一步。按交付顺序汇总，核对每一集与原著的关系。

```sh
bin/studio --skill episode "$P" context 3 --no-plan --no-previous --note workspace/结局依据.md --out "$T/end.json"
# 编剧交回第 3 集单集稿后，持锁的管理方保存并回读
bin/studio --skill episode "$P" save "$T/end.json" "$T/03.json" --request-id ending-03-v1
# 已存铺垫后写第 1 集。第 1 集保存并复核后，按同样方式加载第 2 集
bin/studio --skill episode "$P" context 1 --no-plan --note workspace/铺垫.md --out "$T/start.json"
# 前两集已存、结局已复核，且无直接引用的原文段落时
bin/studio --skill episode "$P" assemble --episodes 1,2,3 --title "作品名" --record workspace/成稿.md --out "$T/season.json"
```

示例省略了原文选区。直接引用需在 context 加检出文件和选区，汇总与提交保留相应依据。编号只表示交付位置。复核前后的稿件都可从历史回读。定长任务核对时长。采用、分镜与资产按[管理方约定](../../SKILL.md#保存和核对)和委托范围执行。试验只交剧本时到此结束。
