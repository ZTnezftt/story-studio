# 对照最近修改的分镜

每稿 `timing` 给出已填镜长的镜数 `estimatedShots`、缺项数 `missingDurations`、已知合计 `knownDurationMs`、含台词或旁白的镜数 `voicedShots` 和正文字数 `spokenChars`。可传正整数 `targetMs` 表示单集目标毫秒数。镜长齐全才有 `durationMs`，同时指定目标才有 `differenceMs`（总镜长减目标）。字数不换算成时长。

只统计分镜发声量时运行 `bin/studio "$P" shot-context '{"speechSummary":true,"limit":20}'`。可用 target 指定剧本、单集或整板。逐稿按首现顺序列 `speakers`，每行按实际 speaker 原名累计 `cues` 和 `spokenChars`。空名独立计数。同镜多人或多条逐条算，按 audio 正文中的 Unicode 字母和数字计字，排除标点、备注和音效。整稿镜长和缺项见 timing。多稿逐稿分列，pageCounts 是本页所有稿的合计。沿 next 翻页，交付只汇总预览选中的 board 并固定 at。不能与局部选镜、after、neighbors、terms、outline、compareSpeech 合用。查实际差异还需另读原文。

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
bin/studio "$P" shot-context '{"after":5,"at":8,"selection":"affected","neighbors":1}' --format agent --json-out "$T/shots.json"
```

只想确认上一轮分镜或恢复前的差异时，先用同一范围的 `summaryOnly:true` 核对涉及的稿件和镜号，按需用 `target` 和 `shotKey` 展开。需要看内部修订说明时，按[接手与查询](query.md#查内部笔记)先查笔记的 `id` 和 `commit`。

## 读哪一版、哪些镜头

- `after` 是对照基线，`at` 是本次采用的业务保存号，默认当前。没有 `target` 时，传 `after` 找区间内有分镜、镜头或上游剧本修订的稿。`boardTouched`、`scriptTouched` 区分原因。涉及多稿时逐份返回，按 `board` 区分。只传 `summaryOnly:true` 可查全项目分镜。`episodesWithoutBoard` 提示所选范围内没有分镜的剧本集。
- `target` 可用镜头、分镜根、单集或剧本 ID。用单集选到多稿会报 `AMBIGUOUS`，取 `details.boards` 中的目标 ID 重查。单镜自带前后镜。也可直接用摘要里的分镜 `board` 作 `target`，配合 `shotKey` 选本稿内的短名，保留默认 all 和正文。分镜或镜头也可改用 `formalVersion` 取定稿当时的保存点，与 `at` 互斥。例子中的 ID 和版本号需要替换。
- `selection` 默认 all。changed 需给 `after`，只选有新修订或位置变化的镜头。affected 还纳入依据变动或剧本已更新的直接关联镜及自动定位的建议范围。`neighbors` 默认前后各 1 镜，取 0 至 50，按所选分镜现顺序补齐，相邻范围去重。单镜目标用默认 all。取整集审读时保留 all。
- `boardCount` 统计整个结果的分镜稿数。分页按整稿，`pageCounts` 是本页各稿 `counts` 的合计。所有检查与计数均针对整份分镜，`selection` 和 `neighbors` 只缩小呈现的正文。多个备选稿共用同一上游时，计数按各稿各算一次。`summaryOnly` 省去逐镜正文和剧本原文。`worktreePending` 和 `worktreeDiagnostics` 是当前磁盘提示，历史内容仍取保存记录。

```sh
bin/studio "$P" shot-context '{"target":"BOARD_ID","after":5,"at":8}'
bin/studio "$P" shot-context '{"target":"BOARD_ID","shotKey":"m2","neighbors":1}'
bin/studio "$P" shot-context '{"target":"SHOT_ID","neighbors":2}' --format agent
bin/studio "$P" shot-context '{"target":"BOARD_ID","formalVersion":1}'
```

逐稿看 `previousBasisAt` 与 `basisAt`。每稿独立解析，不套用一个共同的集取材点。`basisChanges` 比较两端分镜各自采用的剧本，`pendingScriptChanges` 比较所选稿的依据与 `at` 时剧本，覆盖新增、无引用块和顺序变化。`script` 按原序给出已采用的集、场次及块。`scenes` 按出现顺序列出场次标题、短名和镜头数。同名场按 `sceneKey` 区分。`shots` 保留已有的画面、机位、已填镜长毫秒数、`audio` 原话、`sound` 音效、`notes` 公开说明和 `refs`。`sources` 仅列明示的剧本块来源。`before` 取旧镜和旧依据。`scriptChanges` 见[换版预览](../management.md#换版并修订已有分镜)，按 `scope` 核对受影响的镜头、场次或整集。

`matches` 只列手工决定或能唯一定位的声音项。按从 0 起的 `cue` 找 `audio` 原话，不能用数组位置一一对齐。`confirmed` 表示手工指定来源，`added` 和 `unlinked` 表示主动标为新增或不关联。`automatic` 是在 `scriptScenes` 范围内找到的唯一位置。能唯一定位时才有 `ranges`，其中 `span` 为原文码点区间，左闭右开。例如第一句“等等”有多处同文，第二句“听，门外”只出现一次，`matches` 可只有 `cue:1` 这一项。位置只供导航，详见[定位规则](../shot-audio.md)。

`--format agent` 按原文、旧镜、现镜逐行显示，镜头和剧本块用稿内短名。镜头的 `v2@8` 表示修订 2 在保存 8 写入。后面各来源的 `v1@5` 表示采用修订 1，读取位置是保存 5。来源没有变化时可能保留早于整稿取材点的引用。标签的 `returned` 统计展示行，稿数看 `boardCount`。需要对象 ID、逐字段值或机器核对时读默认 JSON 或同次 `--json-out`。

`related` 显示明确关联的公开批注和逐镜资产选用，`stale` 指使用的镜头或分镜版本已旧。查完整设定按[资产查询](assets.md)进行。

`shotChanges` 按区间两端比较。同一镜头多次保存只计一次。`content` 指字段变化，`refsOnly` 指字段没改但取材对象、版本或关系改变，`pinOnly` 只换了引用时点，`metadataOnly` 表示仍有新修订但字段与引用相同，`created` 表示基线时还没有该镜。`orderChanges` 和 `previousNumber` 另列镜号变化。`directShots` 是直接关联两版依据差异的镜头数，`pendingShots` 是直接关联待跟进剧本修订的镜头数。仅有自动定位的镜头分别列为 `suggestedShots`、`pendingSuggestions`，行上标 `basisSuggested`、`scriptSuggested`。同组直接关联优先，按镜头去重。各组均可能与 `revisedShots` 重叠。不能只查上游引用，反应镜、接戏和道具也可能独立修改。

按同一次选稿核对多稿，可传 `{"boardIds":["BOARD_A","BOARD_B"],"at":7,"outline":true,"includeScript":true}`。用实际保存号和 1 至 100 个互异分镜根 ID，按传入顺序返回。`boardIds` 与 `target`、`after`、`formalVersion`、`shotKey` 互斥。`includeScript` 仅配整稿 `outline` 使用，按各稿实际采用的版次取剧本，即使两稿属于同一集也分别核对。

位置变化按稳定 ID、场次短名和已有镜头的相对次序判断。只移动场界，即使镜号不变也计入 `movedShots`，并给出 `previousSceneKey`。插镜造成的顺延计入 `renumberedShots`，在 `orderChanges` 标 `renumberedOnly`。镜长不齐时没有完整差额，已知部分超出 `targetMs` 时另列 `knownOverTargetMs`。

## 分开看结构与制作疑点

`review` 只列空场 `emptyScene`、缺画面 `missingPicture`、发声者未明 `unknownSpeaker` 和缺镜长 `missingDuration`。`counts.reviewCount` 为整稿缺项数。摘要不返回声音正文。

整集核对时指定分镜根，保留 `selection:"all"`，展开完整内容。逐场按镜号和 `audio` 顺序串读，对照 `script`，从原句反查遗漏、改词、错人、误重复和顺序变化。结合上下镜识别有意的拆句、回放和画外声。逐镜按语气、停顿、动作和反应检查是否明显说不完。只读 `review` 或 `matches` 无法判断台词是否正确。

```sh
bin/studio "$P" shot-context '{"target":"BOARD_ID","compareSpeech":true,"terms":["甲","转身","停住"]}'
```

`compareSpeech` 在整稿明细中对照发声者和原文，含标点、空白。回执在请求时回显 `compareSpeech:true` 和所填 `terms`，未命中也能确认范围。读 `speechDiff` 的 `script` 和 `audio` 两侧。正常拆句不产生差异，原句少了一次会显示涉及的块和相邻镜，重复句有多种对齐可能。按原稿复核语气、回放和换人，详见[逐字对照](../shot-audio.md#逐字对照)。

`terms` 可单独用，填互异的非空检索词。`termHits` 列出本次返回的剧本和镜头字段中含原词的位置。`outline` 默认省去剧本，只查选出的镜头。摘要不能用。按场次表、动作、发声者、表演说明或画面原文核实是否在场。单字、否定句、引语、屏幕文字、轻声和电话都保留原词。核对移动、屏幕操作和发声能否同时完成时，要结合运镜和真实动作，不能把动词数量算作操作步骤。报告说明范围、版本、证据、影响与待核项。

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

`outline` 适合扫一集。保留原依据、画面、声音、场次、来源短名、修改标记和整稿提示，省去相关资产全文、完整引用、前版，默认省去剧本正文。与 `summaryOnly` 二选一。按镜改动前展开所选镜和必要邻镜。整季先看[项目 ZIP 预览](export.md#项目-zip)，避免自行猜测多稿的采用版。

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
