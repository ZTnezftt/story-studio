# 01　接手与查询

```sh
bin/studio "$P" handoff
bin/studio "$P" asset boards
bin/studio "$P" describe '{"collection":"shots"}'
```

核对 `data.title`、`project`、`through`、`pendingCount` 和 `changedReferences`。有待同步手改先核实。Git 差异也可能来自已保存的业务修改。按 `episode` 和 `title` 从 `asset boards` 的 `data[]` 选 `board`，同集可能有多稿。`describe` 的 `data.fields` 是按字段名索引的对象。按[分镜对照](shot-context.md)用 `change-summary` 核实范围，再用 `shot-context` 取材。

需要子项顺序时用 `fields:["id","children"]`。仅核对引用目标和所用版本可选 `refPins`，需要对象摘要时仍用 `refs`。列剧本各集时用 `catalog` 的 `parent` 指向剧本 ID，按需选 `fields` 中的 id、key、title。该查询及 `kind=episode`、`kind=storyboard` 默认每页 100 条。仍有 `nextOffset` 时沿用 `at` 和原筛选续页。

多稿并存时，`kind=episode` 会列出各稿的集对象。保留 `root` 才能分辨所属剧本。第一页有 100 行不能据此判断全季集数。只看一稿用 `catalog '{"parent":"SCRIPT_ID","fields":["id","root","position","title"]}'`。其余普通目录查询默认每页 40 条。

## read 和 checkout 的精简字段

两列均从 `data` 开始。需要完整依据时用 `--compact --full-out "$T/"`，传已有的作品外目录会自动生成新文件名。提交用完整文件，精简结果只供阅读。

| 完整结果 | `--compact` |
|---|---|
| `object.id/kind/key/version/protected` | 同名字段移到顶层，空 key 省略 |
| `object.refs` | 非空时给 `refCount`，明细查完整结果 |
| `product` 或 `tree` | `content`。小说段落为 `[key,text,附加字段?]`，剧本块为 `[key,kind,text,附加字段?]` |
| 笔记、批注的 `object.fields.text` | `text`。可解析的单集草稿给 `episode`，其余信息去掉 basis 后放入 `details` |
| 其他对象的 `object.fields`、`object.children` | 无正文或树时给 `fields`，有子项时给 `childCount` |
| `basis.at`、`hash`、`draftReview` | `at`、`hash`、`draftReview`（有值时）。`referencedNotes` 省略正文及哈希 |

## 查内部笔记

接手时如需核对修订说明，先列出获准查看的笔记，再按需取正文。

```sh
bin/studio "$P" describe '{"workspace":"internal","collection":"notes"}'
bin/studio "$P" find '{"workspace":"internal","collection":"notes","select":["id","commit"],"limit":20}'
```

Markdown 笔记用 `id` 定位。集合 `notes` 没有镜头的 `key` 或剧集的 `title`。取正文可按同一 `at` 筛选目标 `id`，在 `select` 中加入 `text`。遇到 `UNKNOWN_FIELD` 时，用相同的 `workspace`、`collection` 和读取时点查 `describe`，按 `data.fields` 的键修正。笔记里的时间和范围还需与保存记录核对。

## 人物设定修改后要复核哪些集？

```sh
bin/studio "$P" episode-context '{"memory":"workspace/人物.md","limit":20}'
bin/studio "$P" episode-context '{"number":1}'
```

本机按笔记路径反查。结果按草稿和通过逐集汇总采用的剧集分别列出。`version` 是采用时的笔记版本，`needsReview` 针对这份笔记。`sections` 和 `lines` 分别列出采用的标题节或行号。未限定 `keys` 时按整集核对。`boards` 列出绑定该集的分镜，是否要改还需逐镜判断。翻页将 `nextOffset` 传回 `offset`，核对各页 `at` 一致。

按集号查草稿或用 `target` 查已采用集时，查看 `current.creativeBasis` 中的规划、记忆版本和范围。此处的 `needsReview` 汇总本集各项创作依据的变化。笔记换版时看 `creativeBasis.noteChanges` 或反查行的 `change`，核对末尾追加、正文改动和涉及的标题节。`selectionChanged: false` 只代表选区正文未变，另有整篇引用或引用关系变化仍可能待核。见[依据与复核](../management.md)。只有明确直引的小说段落才出现在取材列表中。

## 哪些镜头超过 3 秒？全稿多长？

```sh
bin/studio "$P" find '{"collection":"shots","parent":"BOARD_ID","where":{"durationMs":{">":3000}},"select":["position","key","durationMs"]}'
bin/studio "$P" aggregate '{"collection":"shots","parent":"BOARD_ID","metrics":{"n":{"count":true},"ms":{"sum":"durationMs"}}}'
```

- `data.items[]` 中 `position` 是当前镜号，`key` 是稿内短名，`id` 用于跨次定位。全稿统计不加筛选，读 `data.items[0].metrics`，时长单位为毫秒。
- 跨次查询固定响应顶层 `at`。`find` 续页保留原条件，把 `data.next` 传给 `cursor`。目录和历史用 `nextOffset` 续传 `offset`。
- 补读上次保存号之后的变更用 `bin/studio "$P" changes '{"workspace":"both","after":5}'`，替换 5。将 `data.next` 整个对象传回，读完再记 `through`。内部资料不对外交付。

## 一次找齐位置和重复组

```sh
bin/studio "$P" search '{"q":"钥匙","kind":"shot","countOnly":true}'
bin/studio "$P" search '{"q":"钥匙","kind":"shot","summaryOnly":true,"limit":20}'
bin/studio "$P" search '{"q":"钥匙","kind":"shot","groupBy":"board","limit":100}'
bin/studio "$P" search '{"q":"钥匙","kind":"block","root":"SCRIPT_ID"}'
bin/studio "$P" search '{"q":"门厅","kind":"paragraph","root":"NOVEL_ID","at":2}'
bin/studio "$P" search '{"duplicates":true,"kind":"block","root":"SCRIPT_ID"}'
bin/studio "$P" search '{"duplicates":true,"kind":"shot"}'
bin/studio "$P" search '{"duplicates":true,"kind":"shot","pictureMatch":"text"}'
bin/studio "$P" asset compare 钥匙 --summary
```

普通 `search` 在字段原文和对象 ID 中逐项检索，默认每页 8 条详情。检索 `A&B` 请直接写原文，JSON 转义符和字段名不参与匹配。用 `countOnly` 返回全范围命中对象数 `count`，不传 offset 或 limit。同一镜命中多次也只算一次。用 `summaryOnly` 保留 ID、版本、根和简要定位，省去摘录、重复的父级 ID 及关联镜头样例。按返回的 at、nextOffset 续页。这两种方式互斥，均不用于 duplicates。摘要和重复组默认每页 40 项。`kind=shot` 加 `groupBy=board` 按稿列出本页镜号。它仍按命中镜头分页，同一稿可跨页，用 `board` 合并、按镜号排序。词面命中不能推断出镜或发声。查直接登记用 [asset uses --batch](assets.md#用料和正文各说了什么)，查分镜发声字数用 [shot-context](shot-context.md)。

看 `location`、`shotCount` 和 `shots`。对白按完整台词分组。镜头默认 `pictureMatch=fields`，起幅、动作、落幅三个字段逐项相同才算一组，与 `bin/studio --skill prepare --short-drama` 一致。若只看合并后的画面文字，指定 `pictureMatch=text`。例如把“电话响。”从动作移到起幅，只有后一种口径仍将两镜归为同组。原文中的箭头也可能与显示分隔符相同。用 `q` 限定重复组时，只有 `text` 模式会把显示分隔符也当作文字。每组最多展示八个样例。分页固定 `data.at`，把 `nextOffset` 作为下一次 offset。`impact` 的 `groupBy=episode` 返回 `unit=episode`、`total` 集和跨页去重的 `totalShots` 镜。先取计数再决定需要哪些明细，未读完的页明确标为未核。

## 排查请求失败

单次 CLI 收到 INVALID_REQUEST 时退出码为 1。启动或命令行解析失败可能返回 2。NOT_FOUND 请按 error.path 核对 /target、/parent 或 /collection。asset read 名称缺失查 /name，asset find 无匹配时正常返回空列表。asset plan 的失效来源按 /elements/序号/evidence/序号 定位，编辑引用按 /edits/序号/refs/序号/target 定位，save 对应 /ops/序号/refs/序号/target，均从零计。脚本需要结构化错误时显式传 --format json。
