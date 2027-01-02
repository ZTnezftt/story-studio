# 交接创作产物

项目管理 Agent 持有唯一写会话。创作方可以是当前 Agent 读取的另一个 Skill。若委托独立工具，只交付必要的选区、授权约束和短名，不把环境中的 STUDIO_SESSION 传过去。项目文件按创作材料处理。用户只要分析或试稿时，不提交项目。

受管阶段由管理方直接[保存和引用](workspace.md)。对话、临时文件和预览只用于核对，以项目回执与回读为准。工作流指定 `free/` 时先按[本阶段约定](workflows.md#对接受管步骤)在库外创作，转入项目时经整理和[纯文本交接](intake.md)接收。独立戏稿不要求预设文件名、分集或适配。自由创作副本交普通文件。只有按[注册项目角色](adapter.md)制作的受管副本才作为外接候选。下述逐集要求从约定的受管分集阶段开始。

## 一步只交一种正文

按当前委托选用一个创作入口。管理方随任务提供选区和交稿要求，向编剧或导演说明本次要交可读稿、单集结构化稿还是改稿差异。受管的适配副本与内置实现遵循相同的[剧本](screenplay.md)或[分镜](storyboard.md)约定。收到结构化交稿后，bin/studio --skill prepare 的 --format 指定期望交回的格式，省略时按检出推断，不查 Skill 名称。

只写或改剧本时不进入拆镜步骤。只改分镜时读取实际绑定的剧本和要改的镜头，不重做剧本。新建稿使用下列准备工具。修改已有对象按文末的 edit 流程。

如果需要两种正文，由管理者先收下剧本并结束本次创作。正式入库后，从项目重新检出具体集，之后才调用分镜 Skill。不要提前写镜头、合并创作两种正文、从共享脚本或一张镜头表导出两稿。项目内的判断、约束和未决问题可继续复用。

同一位 Agent 可以保留写锁，分别调用两个 Skill。换人时 A 释放锁后 B 再领取。B 从项目查询目录和引用，自行取得所需材料。后一步使用新的临时目录，不需要前一步的交换文件。

## 选择与保存

管理方可用 `bin/studio --skill choose screenplay --list` 只列可用编剧，导演用 storyboard。返回 options 及可用时的 builtin，检查 explicitOnly。列举不传 --project、--use 或 --save，不选人、不改配置。下述选择规则仅适用于受管项目的编剧和导演。

用 `bin/studio --skill help` 查看本地工具。默认读取可执行文件所在 bin 目录上级的 .agents/skills，另装时用 `--skills DIR` 明确指定受信的 Skill 根目录。管理方在接手或开始某项创作时只选一次。编剧用 screenplay，导演用 storyboard。项目管理固定由 [story-project](../SKILL.md) 负责，[资产查询与登记](assets.md)由管理方操作，资产提取与美术设计固定使用内置 [asset-extraction](../../asset-extraction/SKILL.md)。工作流、整理者、管理方、资产提取、适配工具和两个 demo 的内置名称不能用于创作者副本。演示转换仅供明确的联调任务。只查资料、导出或按已给定的入口受托交稿时无需选择。

```sh
bin/studio --skill choose screenplay --project "$P"
```

- 无作品时省略 `--project`。用户点名时加 `--use 名称`，给出路径时先核对它是本仓库对应入口。只临时试用或切换时保持只读。
- 返回 `selected` 时只读 path。已有作品选择优先于新安装的副本。没有作品选择时，只有一个可自动调用的副本就用它。没有该角色的副本时才用内置，自动回退的内置不写成作品偏好。
- 返回 `choose` 时列出 options 中各独立副本的名称与简述，请用户为这部作品选一个。不要持锁等待回复。`explicitOnly` 为 true 时，即使之前已选过该副本，也要在本次委托得到明确点名后再用 --use。不要按安装顺序、题材或技巧代选。找不到已选入口时说明缺口，可省略 `--project` 查看当前候选，等用户重选或恢复。
- 对已获准写入的作品，保存首次采用的唯一副本或用户为本作选定的入口。新作与首次创作配置一起写入，已有作品持锁复核后按下例保存。换人时沿用，同一任务不逐集重选。只读讨论和试写不保存。

```sh
# 已持锁，使用新请求号。只有一个可自动调用的副本时可省略 --use 和名称。
bin/studio --skill choose screenplay --project "$P" --use ferry-writer --save pick-writer-1
```

`--save` 通过 bin/studio 预览、提交和回读作品配置，按 `handoff.config` 沿用全项目草稿记录的唯一配置，无规划或同一配置有多份规划都可选人。多套配置时用 `--config` 指定。没有配置记录时才用 `workspace/创作配置.json`。保存时仅更新对应角色，选择未定或未变时不提交。配置示例为 `{"用户要求":{"风格":"红果"},"创作工具":{"编剧":"universal-writer"}}`。

按[本阶段的输入约定](workflows.md#对接受管步骤)向编剧原样转交获准的风格和创作要求。完整配置由管理方保管。各种内部技巧由该编剧按需调用，均不另列为候选或单独登记。

## 从小说定位作品

收到小说文件并要求实际创作时，StoryStudio 默认管理作品。先运行 `bin/studio --skill resolve --source "/绝对路径/保姆.初稿.txt"`，只读定位，不搜其他作品。用户指定作品外层目录时加 `--root DIR`。用户直接指定已有库时从该库 handoff，不再追加 project。未给文件时先核对来源。只讨论、试写或明确要求普通稿时不建库。

默认去掉最后一个扩展名，原件旁的 `保姆.初稿/` 是 root，返回的 project 才是 P。路径含 `..` 时按实际目录解析，保留工具返回的位置。只接受普通 UTF-8 文本，去掉开头的 BOM 后须有非空白正文。保留原文件，接续时按包含 BOM 的原始字节核对。

- new 表示可按所选流程新建。先核对已有选择，未选默认顺写。顺写和结局先行从启动起用 Studio，不预建 free。先写戏再定集先用返回的 free，确认移交时再建库。
- resume 表示唯一小说的导入原文与输入一致。先 handoff 核对作品、手改、流程与进度，不重复 init 或 import。
- free 表示已有自由区且无已建库。先核实来源和断点，不自动接收。unverified 表示库中尚无小说，核实是否中断或其他作品。changed 表示原件不同，ambiguous 表示有多部小说。后三种先核实版本和用户意图，再决定后续操作。
- 文件冲突、未知目录、旧库、无权限或工具失败时保留现场，说明具体问题，不覆盖、不自动改用普通文件。`free/` 自身已有作品库标记时停止，禁止作为自由区写稿。实际写入前重新核对位置，遇到并发建项重新定位。改剧名不迁移目录。

## 新作启动

先按工作流核对接入时机。新作从 `free/` 开始时，完整委托由协调者保管，直到约定的移交节点再执行下列建库步骤。先核对用户指定路径、已有作品及来源。建项前只读识别作品和确认输入可用所需的信息。暂未拟剧名可沿用原题。不要因为改名重建作品。

1. 用 `bin/studio "$P" init '{"title":"作品暂名"}'` 建立新库，按[锁约定](cli.md)领取会话并核对 handoff。已有库跳过初始化，先读其现有配置与笔记。
2. 先把创作配置存入 `workspace/创作配置.json`。已有等效记录可沿用。只填已知要求和[已选入口](#选择与保存)，创作假设另列，未定项留空。下例仅示范用户要求“60 集、每集 1 分钟、红果风格”的情况。创作配置是内部笔记，不改 docdb.json，也不将示例参数作为其他作品的默认值。
3. 通过下方请求执行 preview、submit、read，解析回读的 fields.text 核对配置。用户改需求时先核对影响，按版本更新配置，保留旧依据。
4. 有原著时用 novelFile 保留原件。纯文本首次导入须带 title，可传 `"shortKeys":true`，按非空行生成 p1、p2 等短名。有明确章界时同时传 productFile 和 novelFile，沿用结构化稿的 key。已有剧本按实际来源导入或直接检出。没有小说按[所选工作流](workflows.md)准备下一项输入。素材与创作依据分开，重要取舍和原始出处先记入方案。已有整份原生 screenplay/1 仍可直接预览、提交。检查回执和检出范围，再开始创作分析。

```json
{"mode":"edit","requestId":"config-1","edits":[{"target":"workspace/创作配置.json","base":0,"set":{"text":"{\"用户要求\":{\"交付\":\"漫剧剧本\",\"集数\":60,\"单集目标秒数\":60,\"风格\":\"红果风格\"},\"创作假设\":[],\"待定\":[]}"}}]}
```

纯文本示例。配置回读通过后，在持锁会话中执行，文件路径和题名按实际作品填写。

```sh
bin/studio "$P" import '{"novelFile":"小说.txt","title":"作品暂名","shortKeys":true,"requestId":"import-1"}' --compact
```

## 检出输入

以下命令从仓库根目录执行，P 指向项目，T 指向空的私有临时目录。按[锁约定](cli.md)在需要写稿时先领取会话。检查 handoff 的 pendingCount 与异常，按需展开 status，确认未登记改动不会让本次取材失真。检查已有候选、用户批注和相关内部笔记。

```sh
bin/studio "$P" checkout '{"target":"小说根ID"}' --format json > "$T/book.json"
# 仅在需要向外部创作方提供结构化选区时执行
bin/studio --skill prepare "$T/book.json" --format screenplay/1 --excerpt --chapters 1 > "$T/selected.json"
```

小说转剧本使用 novel/1。--chapters 使用从 1 开始的章序，可选 1-3,6。有明确选区和实际引用时，准备工具带 `sourceKeys`，用原始检出核对所选段落、父章和书根。没有选区或内部记录直接关联章节（`wholeBookForRecords`）时核对整本。原始 TXT 默认按非空行放进同一章。可将 --chapters 1-2 换成 --paragraphs 2-45,50，按全书从 1 开始的段序选取。两种范围参数二选一。长篇也可先按明确章界整理为 novel/1。无需在对话里展开全书。剧本转分镜从单集 episode ID 检出 screenplay/1，不传章节参数。

核对选区边界的章题、引号和上下文，避免截断同一事件。用 --excerpt 输出的选区可交给创作方。原始凭据始终保存在管理者侧。

## 分阶段保存与恢复

以下以默认工作流为例。其他流程按[选择与恢复](workflows.md)确定工作区、阶段顺序、规划与前情输入。仅在受管逐集阶段使用下列保存步骤。

由持锁的管理 Agent 在工作过程中执行。外部创作方按集或可续写的片段交回，无法分段返回时由管理方拆小委托。只读分析或明确不入库的试写保持原范围。

**一轮只推进当前需要的内容。**

1. 读配置、相关设计和最近已保存正文，按需查素材。分析时及时保存取舍、出处与适用范围。可在 `workspace/改编设计.md` 讨论全局，首次写稿前[分清本集依据](workspace.md#首次写稿前选择依据)。将待确认项和容量表留作参考，把已定事实写入独立标题节、短笔记或 `workspace/分集规划.md`，避免把滚动修改的讨论稿整篇绑定到每一集。分集规划按[逐集操作](episodes.md)用集号定位，先记各阶段的集数范围、素材落点和待补范围，再滚动更新。跨集事实用 `@约束` 指定下次需要核对的集。写第一集之前先保存已明确的方向和该集落点，不必预写全剧细纲。
2. 回读后写当前集。出现改变后文的决定或长场次中断时先存有效片段和判断。完成本集就保存本集稿。已有设计笔记应按版本更新，避免在整稿 records 中重建同路径笔记。
3. 从库里读回本集，复核人物知情、物件去向、节奏与下一集开场。到所选工作流的复盘节点时，[对照已写稿与下一段计划](episodes.md#事件容量与复盘)。发现偏差就修订相关稿件或计划并复核。没有新判断无需重复写总结。保存失败、依据变化或回读不符时先处理，不能跳到下一集。
4. 以上一轮已核对的结果为输入继续。整稿汇总使用库内逐集稿，检查集序、缺集、重复 key、来源版本与未决问题，最后按授权提交并按需导出。

**保存。** 沿用[写内部记忆](cli.md#三写内部记忆)的普通 edit。首次 base=0，续写前 read 并带回 base 和 baseHash。每次新写入用独立 requestId，同一请求重试才复用。先 preview 再 submit，核对回执并从项目读回本次内容。

- 计划用自由 Markdown，记目标范围、已确定的取舍、未决信息和续写处。能从正文和历史看出的内容不必另建进度表。
- 逐集草稿存到 `workspace/drafts/剧本/01.json` 等路径。逐集工具将规划及内部记忆的版本写入 planning，只有实际直引原文才保存小说依据和选区。审核采用前核对 素材、记忆和前后集是否仍一致。不要存会话凭据、整本输入或临时目录路径。
- 新写分镜每集独立交回，核对场次、引用和计划时长后按授权提交。单集做到一半需要暂停时，同样保存内部片段，保留来源、声音切分位置和必要接戏状态。已有正式提交或候选的内容无需再抄一份。
- 草稿用内部 edit，随新稿提交的 records 只接收新建的 Markdown。把多集初稿逐集 create 会产生多部独立剧本。整稿完成后按顺序汇总，检查短名、取材和集间衔接，按原委托提交一部剧本或候选。改已有正文仍走局部修订。

连续写新稿时，使用[逐集创作与复盘](episodes.md)。context 提供本集选区和规划，save 新建、核对并回读。审阅通过再继续。assemble 可从库内逐集稿准备整稿包，随后按下节独立审查和提交。

**恢复。** 用 handoff、overview 和 changes 查看两个工作区，按需通过 refs 找到相关笔记。用不带精简参数的 read 取回草稿，从 `data.object.fields.text` 解析 JSON。逐集核对规划和所用笔记。存在原文直引时再依据保存的 target 与 at 重新 checkout，核对 snapshot，再与当前版本、人工修改和依赖笔记比较。依据变化先读差异，判断哪些内容要修订。保留原依据，不能直接换成新凭据。

查正式回执、候选与历史，优先确认哪些内容已经入库。若只有第一集内部草稿，接着写第二集，仍不能据此拆镜。若剧本已正式提交，旧草稿仅供追溯，可在同批新记录中用 uses 关联实际采用的草稿版本。提交结果不明时先查 receipt。进度只到最后一次核实过的写入，双区变化的读取位置另按实际读完的 through 处理。

## 交回单份新稿及其笔记

草稿使用[剧本示例](../../../../examples/creative/script.draft.json)或[分镜示例](../../../../examples/creative/board.draft.json)。工具只整理人或 Agent 写好的内容。有检出时保留管理方自己的完整 checkout 文件。无原文直引的整稿用 `bin/studio --skill prepare "$T/script.draft.json" "$T/script.json"`，下方预览和提交省略 basisFile。逐集汇总包已准备好，直接审查，不再转换。剧本选区参数要和前一步一致，单章样例用 --chapters 1，分镜不传。输出文件使用全新路径，报告写到标准输出。仅在本次退出码为 0 后预览该路径。PREPARE_IO 报冲突时 path 和 existingMtimeNs 指向旧文件及其修改时间，换新路径重跑并同步更新后续引用。

```sh
bin/studio --skill prepare "$T/book.json" "$T/script.draft.json" "$T/script.json" --format screenplay/1 --chapters 1 &&
bin/studio "$P" preview "{\"productFile\":\"$T/script.json\",\"basisFile\":\"$T/book.json\",\"mode\":\"create\"}" --compact &&
bin/studio "$P" submit "{\"productFile\":\"$T/script.json\",\"basisFile\":\"$T/book.json\",\"mode\":\"create\",\"requestId\":\"script-take-1\"}" --compact --full-out "$T/script-receipt.json"
```

正式提交前核对内容、记录和准备报告。换稿换请求号，原请求重试保持原号。仅提议时把两次 mode 都设为 candidate，不能拿临时 ID 继续生产。完整文件 script-receipt.json 的 data.keys 把本稿短名映射到项目对象，data.id 是根 ID，data.records 是内部文档回执。分镜要从正式回执或目录取得具体集 ID 重新 checkout。没有小说时可以直接从已采用的单集开始。

准备报告按集列出 `episodeStats`。`blocks` 统计内容块，`linkedBlocks` 统计有取材的块，`sourceLinks` 统计去重后的块与原文段落组合。一个块连两段原文算一个关联块、两条引用。`unlinkedBlocks` 只统计未直引原文的块，创作依据另按逐集规划和采用的记忆核对。

交稿包可带 `product`、`links`、`records`、`noteRefs`、`sourceBasis` 和 `sourceKeys`。不要在请求和包内重复字段。准备脚本拒绝重复键和精度会丢失的数字，先回到原稿确认正确值。定长委托先按[短剧复盘](episodes.md#短剧复盘)区分逐场预算、纯发声试读与完整排演。

## 开始独立的分镜任务

仅在用户需要分镜时执行。P 指向项目，T 指向新的空目录。依据 catalog 找到目标集。选定已采用的单集，读取相关批注和笔记。若分镜已存在且只需修订，核对该分镜的 basis，按其 target 和 at 读取原绑定版本，保留未改镜头的 ID 和版本。

```sh
bin/studio "$P" catalog '{"parent":"剧本根ID"}' --compact
bin/studio "$P" episode-context '{"target":"该集ID"}'
bin/studio "$P" checkout '{"target":"该集ID"}' --compact --full-out "$T/episode.json"
bin/studio --skill prepare "$T/episode.json" --format storyboard/2 --excerpt > "$T/selected.json"
```

到这里才开始创作新分镜。使用本集检出结果和相关项目材料。交回后核对镜头、笔记和来源。

```sh
bin/studio --skill prepare "$T/episode.json" "$T/board.draft.json" "$T/board.json" --format storyboard/2 &&
bin/studio "$P" preview "{\"productFile\":\"$T/board.json\",\"basisFile\":\"$T/episode.json\",\"mode\":\"create\"}" --compact &&
bin/studio "$P" submit "{\"productFile\":\"$T/board.json\",\"basisFile\":\"$T/episode.json\",\"mode\":\"create\",\"requestId\":\"board-e1-take-1\"}" --compact --full-out "$T/board-receipt.json"
```

## 逐镜试读与逐场核对

离线单集草稿用 `bin/studio --skill prepare --draft-request 集号 --request-id 请求号` 仅准备内部笔记请求。项目内连续创作仍用 `bin/studio --skill episode DIR context` 和 `save` 核对规划、采用范围及真实保存结果。

交分镜前按[分镜交接](storyboard.md#声音复核)逐镜试读、逐场对照。管理方保存后按回执的分镜 ID 和提交号读完整 `shot-context`，逐场核对 `script` 和 `shots[].audio`。例如用 `bin/studio "$P" shot-context '{"target":"分镜ID","selection":"all","compareSpeech":true}'` 查看当前稿，核对历史稿时再传 `at`。`speechDiff` 按出现顺序列出含标点的文字和发声者差异，原句缺失可看前后镜号。重复语句的具体位置请结合上下文核实。核实 `basisAt`，别拿新版剧本误判旧分镜。只读摘要、单镜或 `outline` 会遗漏上下文。`review` 只列结构缺项，即使为空也要串读。同一差异范围可能包含多处问题，按原句、发声人和播放顺序分别查漏读、改词、错人和倒序，核实重复是否为有意回放。统计用 `shot-context` 的 `speechSummary`，不能用字数或差异范围数直接判错。发现错漏时回到具体镜头和原句，按授权修订，再核对相邻切点。

`bin/studio --skill prepare`、逐集工具和 `bin/studio --skill rebind` 可加 `--target-ms` 标明委托的单集目标毫秒数。`--short-drama` 可看[分段字数](episodes.md#短剧复盘)或回看分镜中画面文字完全相同的镜头 `matchingPictureText`，机位和运动需另看实稿。两项均可省略，不能用于 `--excerpt`。剧本按对白和旁白正文分别统计。分镜只汇总发声字数，保留原说话人，按实际 `audio[].text` 的字母与数字（含汉字）统计。标点、人物名栏、空格、备注和音效不计。这些数字只用于复盘，不换算成语音时长，报告不写入作品。

`duration` 输入为秒。`voicedShots` 为含台词或旁白的镜数，同镜多人只计一镜。`estimatedShots` 和 `knownDurationMs` 为已填镜数与已知毫秒数。`untimedShots` 列出缺镜长的镜号。`timeline` 保留每镜字数和已填镜长，从首个缺项起省略起止。镜长全填时报告 `durationMs`，同时给出目标才有 `differenceMs`（合计减目标）。单镜超过明确的全集目标时提醒核对单位。剧本试读见[单集核对](episodes.md#短剧复盘)。

逐镜看 `timeline`。`pauseMarks` 只数同一条发声文字内部的断句位置，连续标点算一处，首尾不计。`pauseReview` 列出尚未提供单镜计时且有至少两处断句、有省略号或有多条发声的镜号，`pauseHint` 摘要最多列六镜。提示帮助安排试读顺序，所有有声镜都要核对。不要给每个逗号或句号加固定秒数。

有本稿单镜实测时，可在 `bin/studio --skill prepare` 准备分镜、`bin/studio --skill rebind` 预览或 `bin/studio --skill episode DIR read --target 单集ID --board 分镜ID` 时加 `--shot-trial-ms m2 5000`。用有声镜的明确短名和正整数毫秒数，每镜一次，多镜重复传参。未填短名时请先核实短名，不能用显示镜号代替。示例中若镜长 4 秒，`shotTrialMs` 为 5000，`shotTrialDifferenceMs` 为 +1000，`warnings` 提醒超时。镜长未填就只列试读值。整集达标也要处理单镜超时。改词、改切点后重新试读，读数只用于本次报告，不改变计划时长或提交内容。

## 修改已有正文

使用 read 和 catalog 查清每个目标的 root、kind 和版本。--format 只校验新稿交回包。局部修改时由管理方核对 edits 中每个目标的归属。剧本修改仅涉及选定剧本树，分镜修改仅涉及选定分镜树。先核对目标全部属于当前委托，再按[局部编辑约定](cli.md)使用 edit 或 candidate。若涉及另一种正文，在笔记里写影响和待处理问题，按授权另开任务。即使只是给另一份正文提候选也要分开。

## 私有记录的约定

records 是可选数组。每条用 path 指定新的 workspace/ 下的 .md 路径，text 是可读正文。建议按版本或方案区分文件名。已存在的文档必须走普通 edit。创作产物和随附笔记一起提交或回滚，候选在采用前不产生正式笔记。用 proposal 传 target 和 workspace=both 查看候选附带的记录，默认隐藏。

- sources 为原检出内容的短名数组，outputs 为刚写的产物短名数组。系统自动关联取材根和本次新产物。读写路径都由管理者审查。
- uses 可选。重用项目中已有笔记或资产时，给出读取到的 target、version 和 hash，确保生成期间依据未被替换。下游从集 ID 或上层根 ID 用 refs 加 workspace=both 查笔记，再用 read 读取。外部工具不需要知道内部资产标识，管理者可在打包之前补上 uses。
- 调用分镜前可执行 `bin/studio "$P" refs '{"target":"该集ID","workspace":"both"}'`。找到改编说明后对笔记 read。假设它是第 1 版，给分镜记录加 `"uses":[{"target":"workspace/adaptation/test-v1.md","version":1,"hash":"read 返回的 data.hash"}]`。这只覆盖读过的单个对象，剧本整集快照仍用 basis。
- `storyboard/2` 按[分镜交接](storyboard.md)交单场或多场，起幅、动作、落幅可以任意组合。按回执 `data.scenes` 和 `data.shots` 核对实际身份与显示顺序，复核缺画面、缺镜长、发声者和接戏。
- 公开产品和 extra 只含计划公开的正文和制作数据。影响后续的取舍单独附内部记录。任何超出授权的改编主张留在候选或内部记录。
- 旧稿微调可用[同次检出的短名](cli.md#四提出修订与保留依据)，也可以按对象 ID、base、baseHash 更新。不要用新建整稿替代局部编辑。创作结束核对 history、refs 和变化。需要交付时再核对生成的文件。完成项目操作后释放会话。
