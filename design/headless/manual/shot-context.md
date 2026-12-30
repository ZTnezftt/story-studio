# 对照最近修改的分镜

每稿 `timing` 给出 `estimatedShots`、`missingDurations`、`knownDurationMs` 和 `spokenChars`。可传正整数 `targetMs`（每集目标毫秒数）及正数 `charsPerSecond`（每秒试读字数）。`readMs` 按实际发声文字估读。全部已估时才有 `durationMs` 和相对目标的 `differenceMs`。

本地只读，适用于 CLI 和 NDJSON。把 P 换成作品目录，T 指向作品外的私有临时目录。命令读取业务保存记录，不领锁、不写批注、不切换剧本、不签发版本。

## 先核对范围

```sh
bin/studio "$P" handoff --compact
bin/studio "$P" change-summary '{"workspace":"both","limit":20}'
```

先看交接的 `through`、待同步文件、诊断、候选和笔记。`recentBoardHint` 从最近一次保存分镜往前找，合并同一操作者连续、同操作和同分镜动作的保存，返回建议的 `(after,through]` 和紧邻的前一笔 `preceding`。连续两轮可能被合在一起，中间有笔记也可能断开。更晚的剧本、笔记或候选仍要另查。`impact` 为零也可能已经改过很多镜头。

`change-summary` 按保存号倒序，每行是一笔保存。检查 `op`、`actions`、`requestId`、操作者和时间，区别 `restore`、新建、换版、逐镜编辑和未采用候选。`boards` 列出稿 ID、集号、换版时点和按变动类型分组的镜头短名。`episodes` 列出直接改动的剧本集。`kinds` 只统计新增修订的对象，`actions` 还包含排版和候选等事件。可传 `target` 限定对象及其子树，或传 `actor` 筛操作者。`workspace` 默认 creative，也可用 internal 或 both。

按实际范围替换下例中的 5 和 8。要排除一次恢复，就以恢复完成的保存号为下界。不能确定时列出可能的边界和差异。`change-summary` 和 `shot-context` 都可以用 `offset` 和 `limit` 分页，默认每页 40，最多 1000。续页原样传回 `data.next`。摘要、筛选结果和本轮审阅范围均不能代替双区 `changes` 已读位置。需要推进全项目进度时另按[接手与查询](query.md)完整补读。

```sh
bin/studio "$P" change-summary '{"workspace":"both","after":5,"through":8}'
bin/studio "$P" shot-context '{"after":5,"at":8,"summaryOnly":true}'
bin/studio "$P" shot-context '{"after":5,"at":8,"selection":"affected","neighbors":1,"charsPerSecond":4}' --format agent --json-out "$T/shots.json"
```

只想确认上一轮分镜或恢复前的差异时，先用同一范围的 `summaryOnly:true` 核对涉及的稿件和镜号，按需用 `target` 和 `shotKey` 展开。需要看内部修订说明时，按[接手与查询](query.md#查内部笔记)先查笔记的 `id` 和 `commit`。

## 读哪一版、哪些镜头

- `after` 是对照基线，`at` 是本次采用的业务保存号，默认当前。没有 `target` 时，传 `after` 找区间内有分镜、镜头或上游剧本修订的稿。`boardTouched`、`scriptTouched` 区分原因。涉及多稿时逐份返回，按 `board` 区分。只传 `summaryOnly:true` 可查全项目分镜。`episodesWithoutBoard` 提示所选范围内没有分镜的剧本集。
- `target` 可用镜头、分镜根、单集或剧本 ID。用单集选到多稿会报 `AMBIGUOUS`，取 `details.boards` 中的目标 ID 重查。单镜自带前后镜。也可直接用摘要里的分镜 `board` 作 `target`，配合 `shotKey` 选本稿内的短名，保留默认 all 和正文。分镜或镜头也可改用 `formalVersion` 取定稿当时的保存点，与 `at` 互斥。例子中的 ID 和版本号需要替换。
- `selection` 默认 all。changed 需给 `after`，只选有新修订或位置变化的镜头。affected 还纳入取材依据变动或剧本已更新的直接关联镜。`neighbors` 默认前后各 1 镜，取 0 至 50，按所选分镜现顺序补齐，相邻范围去重。单镜目标用默认 all。取整集审读时保留 all。
- `boardCount` 统计整个结果的分镜稿数。分页按整稿，`pageCounts` 是本页各稿 `counts` 的合计。所有检查与计数均针对整份分镜，`selection` 和 `neighbors` 只缩小呈现的正文。多个备选稿共用同一上游时，计数按各稿各算一次。`summaryOnly` 省去逐镜正文和剧本原文。`worktreePending` 和 `worktreeDiagnostics` 是当前磁盘提示，历史内容仍取保存记录。

```sh
bin/studio "$P" shot-context '{"target":"BOARD_ID","after":5,"at":8}'
bin/studio "$P" shot-context '{"target":"BOARD_ID","shotKey":"m2","neighbors":1}'
bin/studio "$P" shot-context '{"target":"SHOT_ID","neighbors":2}' --format agent
bin/studio "$P" shot-context '{"target":"BOARD_ID","formalVersion":1}'
```

逐稿看 `previousBasisAt` 与 `basisAt`。每稿独立解析，不套用一个共同的集取材点。`basisChanges` 比较两端分镜各自采用的剧本，`pendingScriptChanges` 比较所选稿的依据与 `at` 时剧本，覆盖新增、无引用块和顺序变化。`script` 按原序给出已采用的集、场次及块。`scenes` 按出现顺序列出场次标题、短名和镜头数。同名场按 `sceneKey` 区分。`shots` 保留已有的画面、机位、预估毫秒数、`audio` 原话、`sound` 音效、`notes` 公开说明和 `refs`。`sources` 仅列明示的剧本块来源。`before` 取旧镜和旧依据。`scriptChanges` 见[换版预览](../management.md#换版并修订已有分镜)，按 `scope` 核对受影响的镜头、场次或整集。

`matches` 按从 0 起的 `cue` 对应每条声音。`confirmed` 是人工确认，`automatic` 为比对唯一，`pending` 有待核候选，`unlinked` 未关联，`added` 导演新增，`changed` 表示确认的原句或发声者已不能唯一对齐。`ranges` 中 `span` 是程序计算的原文码点区间，左闭右开。比对可忽略空白和标点，不改写实际文字。`scriptScenes` 给出本镜核对范围。详见[比对规则](../shot-audio.md)。

`--format agent` 按原文、旧镜、现镜逐行显示，镜头和剧本块用稿内短名。镜头的 `v2@8` 表示修订 2 在保存 8 写入。后面各来源的 `v1@5` 表示采用修订 1，读取位置是保存 5。来源没有变化时可能保留早于整稿取材点的引用。标签的 `returned` 统计展示行，稿数看 `boardCount`。需要对象 ID、逐字段值或机器核对时读默认 JSON 或同次 `--json-out`。

`related` 显示明确关联的公开批注和逐镜资产选用，`stale` 指使用的镜头或分镜版本已旧。查完整设定按[资产查询](assets.md)进行。

`shotChanges` 按区间两端比较。同一镜头多次保存只计一次。`content` 指字段变化，`refsOnly` 指字段没改但取材对象、版本或关系改变，`pinOnly` 只换了引用时点，`metadataOnly` 表示仍有新修订但字段与引用相同，`created` 表示基线时还没有该镜。`orderChanges` 和 `previousNumber` 另列镜号变化。`directShots` 是直接关联两版依据差异的镜头数，`pendingShots` 是直接关联待跟进剧本修订的镜头数。两种集合都可能与 `revisedShots` 重叠。不能只查上游引用，反应镜、接戏和道具也可能独立修改。

## 分开看结构与制作疑点

`coverageIssues` 按整稿检查空场、占位、发声者未明、镜长缺项、未匹配对白、区间缺口与重叠，以及同一来源块的起点在实际播放时倒退 `outOfOrder`。故意重播或倒叙需人工复核。`splitDialogue` 按同一对白块有声音出现在多镜来计数，`splitChangedDialogue` 只数其中换过依据的块。不同块之间的剧情顺序仍须对读。

`hints` 是供人复核的线索，不会阻止提交和导出。

| 线索 | 证据与限制 |
|---|---|
| `lineOrder` | 同一场的不同对白或旁白块在已定位的音轨中逆序。音效、无定位的声音和跨场交错不参与。检查是否有意调序 |
| `castMention` | 同剧本场次表里出现过的姓名或本集对白人，出现在场次表以外的发言、动作或画面中。常见成对引号内的人名不单独触发。物件署名、提及、画外音可能无需列入，别名与未登记群众可能漏掉 |
| `speechOverrun` | 显式提供正数 `charsPerSecond` 后，按本镜 `audio[].text` 的字母、数字和汉字计数，向上取整到毫秒。`readMs` 超过 `durationMs` 才提醒。示例每秒 4 字仅是试读假设。未匹配的原话也计入，音效、动作和读屏另核对 |
| `screenSequence` | 屏幕场景匹配多次操作或带引文的输入。`steps` 是命中的词，`quotedChars` 是输入引文中的字数。核对方向、实际输入、定位、发送和留给观众的时间 |
| `speechAndMovement` | 同镜有人声、走位或取放动作词和机位运动。核对先后、能否并行、道具位置和前后镜衔接 |

中文词面匹配会误报和漏报。没有提示也不等于表演、视线和信息传递成立。报告注明实际审读范围、版本、证据、影响、建议与待验证项。只读委托不向作品写入。

## 批量查准确引用

```sh
bin/studio "$P" batch-refs '{"at":8,"workspace":"creative","targets":["SHOT_ID",{"target":"BLOCK_ID","version":2}],"direction":"both","limit":50}'
```

同一个 `at` 可传 1 至 500 项，按输入顺序返回。`direction` 用 out、in 或默认 both。`workspace` 默认 creative，目标、来源和使用方都按同一区域筛选。要跨区核对内部资料显式传 both。`targets` 可混合 ID 与 `{target,version,offset}`。`version` 为 0 或省略时读取该时点的对象并查所有版本的使用者，正数限定修订。`resolvedVersion` 是实际读到的对象版本。

`sources` 返回该版全部可见来源，`limit` 只限制每项 `users`。某项有 `nextOffset` 时只重传该项并带入 `offset`，保持外层 `at`、范围和版本。缺失或不可见的项标 `error=NOT_FOUND`，由 `missingCount` 汇总。保存已成功的行，补查缺项即可。非法参数整批拒绝。若需要记录使用者当时的版本，核对 `usesVersion` 和 `at`。

## 先定位再展开

```sh
bin/studio "$P" search '{"kind":"block","root":"SCRIPT_ID","q":"钥匙"}'
bin/studio "$P" shot-context '{"target":"BOARD_ID","outline":true}'
bin/studio "$P" shot-context '{"target":"BOARD_ID","shotKey":"m7","neighbors":0}'
```

`outline` 适合扫一集。保留原依据、画面、声音、场次、来源短名、修改标记和整稿提示，省去相关资产全文、完整引用、前版和剧本正文。与 `summaryOnly` 二选一。按镜改动前展开所选镜和必要邻镜。整季先看[项目 ZIP 预览](export.md#项目-zip)，避免自行猜测多稿的采用版。

## 按请求号核对改稿

```sh
bin/studio "$P" change-summary '{"workspace":"both","requestIds":["edit-01","try-02","note-03"]}'
```

每批 1 到 100 个不同请求号。核对现行状态时不传 after、through、offset、limit。可用 target 限定对象树，actor 限定操作者。按输入顺序看 status、commit、objectCount 和 objects 中的对象、修改类型、写入版与现行版。对象超过 12 个会标 objectsTruncated，用 receipt 及 changes 补齐。`currentWrites` 只计 current 请求数。再读目标字段核对改动符合要求。

| 状态 | 如何处理 |
|---|---|
| current、metadataOnly | 当前仍为写入版。区分内容、引用、只更新绑定时间和仅元数据。 |
| pending、superseded | 有外部待同步或已有后续版本。逐项看 pending 和 backToBefore，后者只表示内容、顺序、依据和引用回到改前值。 |
| candidate、notesOnly | 看候选决定并另查采纳请求，或仅写入笔记。均不能据此宣称正文已改。 |
| noTargetWrite、noRevision | 没有命中目标的修订或未生成对象版本。 |
| notFound | 在指定范围没找到记录。查原响应、项目、workspace 和 receipt。不要推断成功、失败或冲突。 |

记录手改冲突必须先核对两份真实写入与版本。`PROTECTED` 是手改保护，未写入的一次尝试无法证明两份修改发生冲突。恢复和再改要分开记录。
