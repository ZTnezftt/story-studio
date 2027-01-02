# StoryStudio Headless · DocDB

本地无头短剧工作室，技术预览版。输入小说或剧本，保存结构化作品、项目记忆和历史版本。创作由人或外部 Skill 完成，程序不调用模型，不需要服务器。

## 安装 StoryStudio

[构建单 Skill 安装包](design/development/build.md#单-skill-安装包)。解压到用户的 `~/.agents/skills/` 下，确认只有 `story-studio/SKILL.md` 一个入口和可执行的 `story-studio/bin/studio`。新会话中直接说「把 /路径/保姆.txt 改编成剧本和分镜」。运行时需要 Git，编剧和导演随包提供。作品保存在安装目录外。

给出小说文件并委托实际改编，默认在原件旁使用 `保姆/project/`。先只读[核对作品](.agents/skills/story-project/references/creative.md#从小说定位作品)，有明确要求按指定位置办理。未指定流程且没有已有选择时按集顺写。只讨论、试写或明确要普通文件时不自动建库。下面的独立 Skill 及其路径面向源码使用者。

## 开始使用

写剧本、组织创作、整理稿件或改造外部 Skill 时可直接[使用独立 Skill](#创作-skill)，无需建库。本机管理项目需要 Git。制作资产和项目工具内置于 `bin/studio`，无需安装 Python。用 `bin/studio help asset` 查文字资产，`bin/studio help media` 查角色素体和声音样本，用 `bin/studio --skill help` 查看逐集创作、角色选择、接入、离线交稿准备、分镜换版和演示转换。`bin/studio` 内嵌 DocDB 0.5.0，`bin/docdb` 可独立查询和校验。每部新作品在单独的空目录建立，保留隐藏的 `.git` 和 `.docdb/snapshots`。项目内容写入走 `bin/studio`。

```sh
P=./projects/my-story
bin/studio "$P" init '{"title":"新作"}'
bin/studio "$P" handoff
bin/studio "$P" check
```

含 `project.sqlite` 的旧目录保留原格式。新版遇到这类目录会返回 `LEGACY_PROJECT`，不会打开旧库或创建新库。查看旧作品时使用切换前备份里的程序和作品副本。

## 按需查看命令

接手长篇先看[按集取材与修订](.agents/skills/story-project/references/episodes.md)。复测从[长项目工作清单](design/headless/agent-workflow-checklist.md)核对范围。

第一次使用可打开 [Studio 操作手册](design/headless/manual/README.md)。按任务查[来源追溯](design/headless/manual/sources.md)、[分镜对照与批量取材](design/headless/manual/shot-context.md)、[资产批次 JSON](design/headless/manual/asset-plan.md)、[恢复确认](design/headless/manual/restore.md)和[分镜导出](design/headless/manual/export.md)，也可以用[临时样例](design/headless/manual/practice.md)试一遍。

从目录进入一组命令，或直接查一项操作。帮助不打开作品。

```sh
bin/studio help
bin/studio help data
bin/studio help find
bin/studio help asset uses
bin/studio help save --format json
```

帮助默认显示简短用法，程序可读 `--format json`，Agent 可选 `--format agent`。用 `help` 确认参数和权限，用 `bin/studio "$P" describe` 核对当前作品可用的集合和字段。新增业务命令见[命令目录与脚本接入](design/headless/commands.md)。

## 查询、统计和局部更新

[Studio 操作指南](design/headless/language.md)给出字段、时点、引用、写入和错误示例。查询默认读已保存稿。命令行和前端共用查询 JSON，Agent 可选标签输出。

```sh
bin/studio "$P" describe '{"collection":"shots"}' --format agent
bin/studio "$P" find '{"collection":"shots","where":{"durationMs":{">":3000}},"select":["key","durationMs"]}'
bin/studio "$P" aggregate '{"collection":"shots","groupBy":["parent"],"metrics":{"n":{"count":true},"ms":{"sum":"durationMs"}}}' --format agent
```

编辑已有对象时，持锁后用 `get` 取得 `ifMatch`，用 `save` 预览并提交。整稿仍用 `checkout` 和 `submit`。HTTP 客户端用 `POST /v1/query` 和 `POST /v1/save`。公开查询只能读已保存的公开内容。

查看磁盘改动用 `live`，查已保存稿用 `read`，查当时的取材用 `evidence`。`graph` 的两个方向分别回答谁用了它、它用了谁。`impact` 只报告直接依据不同的使用者。同步、审查、备份和异常恢复见[存储与版本约定](design/headless/storage.md)。

## 给单个对象定稿

资产、小说、章节、段落、剧本、单集、场次、内容块、分镜稿与单镜头都能独立编号。容器定稿固定当时的全部子项和顺序。定稿不会替其他对象加版，也不会创建项目快照。开发期只支持当前 Headless 格式 6。旧格式作品保留原样，请另建空目录开始新作品。

```sh
bin/studio "$P" catalog '{"includeFormal":true}'
bin/studio "$P" formal-versions '{"target":"对象ID"}'
bin/studio "$P" finalize '{"target":"对象ID"}'
```

最后一条只预览。确认、分组、恢复、权限与 HTTP 用法见[对象正式版本](design/headless/formal-versions.md)。

## 导出作品

`bin/studio 作品目录 export` 在当前目录的 `deliveries/` 下生成 ZIP，重名自动编号。整季先用 `export '{"preview":true,"episodeIndex":true}' --json-out 预览.json` 核对。`episodeIndex` 仅用于剧本 ZIP 预览。正式导出时去掉它，用 `export '{"selectionFile":"预览.json"}'` 复用同一保存号和选版。委托逐镜用料时，交付前用 `asset audit --selection-file 预览.json` 复核同一批稿件，再用 `asset compare --all --selection-file 预览.json` 查用途疑点。浏览器用户运行 `bin/studio 作品目录 serve` 后打开回执里的 `exportURL`，点击「导出 ZIP」。已有稿件合并为小说原文 TXT、剧本 Fountain、分镜 CSV，缺稿和原件缺失会提示。详见[导入原文与导出作品](design/headless/delivery.md)。

交付前用 `export '{"preview":true}'` 核对文件与提醒。多稿可用 `format:"zip"`、剧本 `target` 和 `boardByEpisode` 按集选分镜，按预览的 `at` 下载，`checklist:true` 可附核对清单。只传 `target` 导出单对象 Markdown。分镜传 `{"target":"分镜ID","format":"text"}` 可取逐镜文字稿。签发后用 `released` 和签发 ID 回看当时稿件及清单。

## 设计和查询全局资产

[整卡读取、人设修订和风格更换](design/headless/manual/asset-cards.md) · [临时项目实操](design/headless/manual/practice.md#整卡读写练习)

用 [asset-extraction](.agents/skills/asset-extraction/SKILL.md) 提取需求，核对已有资产，按需补充美术设计。在受管项目中由管理方[查询与登记](.agents/skills/story-project/references/assets.md)。用 `asset overview` 看总体风格和目录，`asset read` 一次读取整张设定卡。总体风格、人物信息、视觉设定和角色声音各用一段多行文本，按“中文标签：描述”组织。从分镜登记后还可以查选用、派生和组合关系。P 为作品目录，名称、集号和镜号换成作品中的实际值。

```sh
bin/studio help asset
bin/studio help asset uses
bin/studio "$P" asset overview
bin/studio "$P" asset find --kind character
bin/studio "$P" asset read stairs
bin/studio "$P" asset uses 长剑 --related
bin/studio "$P" asset uses 长剑 --related --count
bin/studio "$P" asset shot 2 17 --expand recorded
bin/studio "$P" asset audit --summary
```

`uses` 默认返回去重镜号，加 `--detail` 查看用途和待核原因，配合 `--related` 查看关联路径。只读查询无需写锁。`asset plan` 仅生成请求，提交步骤见[登记约定](design/headless/asset-extraction.md#提交和检索)。通用资产按类型读取仍用 `assets`。

基础角色可[上传、预览和选用素体图与声音样本](design/headless/media-assets.md)。制作一场戏前，用 `media-check` 查本场出镜人物还缺哪些素体。只在画外发声的人物无需素体，声音样本可选。

## 创作 Skill

**只写剧本**　将 [novel-to-screenplay](.agents/skills/novel-to-screenplay/SKILL.md) 所在目录连同参考资料和策略一起复制到客户端的 Skill 目录。单包只需简报和获准素材，无需仓库、Git、Go 或 Studio。例如「用 $novel-to-screenplay 把这篇短篇写成一部完整的戏，暂不分集，直接交正文」。

**只做分镜**　单独复制 [screenplay-to-storyboard](.agents/skills/screenplay-to-storyboard/SKILL.md) 整个目录。给它指定版本的普通剧本或片段即可拆镜。也可提供原剧本和现有分镜，只核对或改指定的镜头。正式制作时由管理方[重新检出已采用单集](.agents/skills/story-project/references/storyboard.md)，核实来源后再保存。

**只做资产**　单独复制 [asset-extraction](.agents/skills/asset-extraction/SKILL.md) 整个目录。用简报、剧本或分镜提取角色、道具和场景，有现成设定就一起提供。只要清单时不补设。需要美术设计时，同一个 Skill 先核对可复用的资产，再按缺口补充总体画风、角色造型与声音、道具和场景。只交普通稿即可。

**按流程写作**　将 [story-workflow](.agents/skills/story-workflow/SKILL.md) 和编剧两个目录一起复制。只交普通稿无需建库。按[所选流程](#选择创作工作流)指定工作区与移交时机。

**直接保存到作品库**　在项目内，内置编剧、导演和资产提取默认将成果交管理方通过 `bin/studio` 保存，已注册的受管角色遵循同样约定。受管的 `workspace/` 可以自由增补文档和引用。比如一份人物设定影响了哪段对白，改稿时可以从原版本反查。工作流显式指定 `free/` 时，该阶段先在库外创作，进入 Studio 前调用整理 Skill。见[直接保存和引用](.agents/skills/story-project/references/workspace.md#直接保存和引用)。

```text
作品目录/
├── free/                 可选，库外创作目录，不纳入项目跟踪
└── project/              传给 Studio 的作品库，已有库不用搬迁
    ├── studio/           管理记录，导入事件保留原文
    ├── workspace/        受跟踪的内部资料、设计、草稿与评审
    ├── creative/         小说、剧本、分镜等正文对象
    └── assets/           制作资产
```

只列创作相关目录，按实际内容产生。已有库无需搬迁。直接受管创作无需准备交接包，库外不另存一份同名工作区。

**整理或接收库外稿**　[story-organizer](.agents/skills/story-organizer/SKILL.md) 可单独整理指定范围的原文、人物提案、戏稿和未决项。需要接收时由管理方用 `bin/studio --skill intake` 生成私有新建请求，可为设计笔记指定新的库内路径，审核后再提交。按[《交钥匙》可运行样例](.agents/skills/story-project/references/intake.md#可运行样例)从普通文件接收、逐集采用并追查依据。`python3 -B tests/regress.py standalone_skills tracked_workspace creative_intake` 另测单包、备份换人改稿和默认 ZIP。

**在本仓库管理作品**　例如「用 $story-project 为这篇小说建项目，改编成 60 集，每集 1 分钟，红果风格」。默认顺写时 Agent 先查已有作品，新作先建库，写入创作配置，再导入原文。分析途中保存影响后文的决定，每集完成后从项目回读、复核并调整下一集计划。可在中途换人接手。只想讨论或试写时无需建库。详见[新作启动与分阶段保存](.agents/skills/story-project/references/creative.md#新作启动)。

打开本仓库后，可以直接委托 Agent「用 $story-project 接手指定项目，将第一章改编成一集，保留取舍，提交后拆成文字分镜」。已有单集剧本可只做下一步。未自动发现 Skill 的客户端可以直接读下列文件。

受管项目每次只调用负责当前正文的创作 Skill。仅改分镜就只改镜头。若用户希望从小说得到分镜，先完成剧本并正式提交，再检出具体集，之后才开始独立拆镜。允许同一 Agent 连续执行两次，也允许编剧释放写锁后由另一位 Agent 只凭项目接手。双方可以留下 Markdown 判断，不共用同时包含剧本与分镜设计的中间稿。

- [小说转剧本](.agents/skills/novel-to-screenplay/SKILL.md) 组织分集、动作和对白，保留段落来源。
- [剧本转分镜](.agents/skills/screenplay-to-storyboard/SKILL.md) 按[文字分镜 V2](design/headless/formats.md#4-文字分镜-storyboard2)规划机位、切点和镜长，逐镜试读、逐场对照原稿。
- [资产提取与美术设计](.agents/skills/asset-extraction/SKILL.md) 总体美术风格只写通用的渲染方式。角色卡写外貌、气质、造型、音色和说话习惯，道具与场景各自建卡。参见[同场设计示例](design/headless/asset-extraction.md#同场设计示例)。
- [项目管理与交回](.agents/skills/story-project/references/creative.md) 只给创作方所需的材料，统一持锁、预览、提交和管理内部笔记。

创作判断由读过 Skill 的 Agent 或人完成。接入项目后由管理方使用 `bin/studio --skill prepare` 准备草稿。运行 `python3 tests/creative.py` 可用[两份固定草稿](examples/creative/)在临时项目中复现完整交接。详见[Drama Skills 调研与适配](design/headless/drama-skills.md)。

### 选择创作工作流

可直接说「用 $story-workflow 和 $novel-to-screenplay 按红果风格改这篇小说，先写完整故事，保留自然稿，再看我给的分集规格，直接交剧本」。风格由编剧处理。完整写作本身不要求建库。

| 写作顺序 | 如何使用 |
|---|---|
| [按集顺写](.agents/skills/story-workflow/workflows/default/WORKFLOW.md) | 逐集回读，切换时间线、转入连续扩写、主要事件结束或连写五集时复盘主角选择、知情顺序和回放后果 |
| [先写结局](.agents/skills/story-workflow/workflows/ending-first/WORKFLOW.md) | 点名 `ending-first`，例如先写第三集，补齐第一、二集后再回看末集 |
| [先写戏，再定集](.agents/skills/story-workflow/workflows/free-first/WORKFLOW.md) | 点名 `free-first`，独立子 Agent 在 `free/` 写完自然稿并估算容量，再看规格、分集、改稿和复核。确认后如需入库，先整理再接收 |

未点名时沿用已核实的选择，没有选择才默认顺写。中断后回读实际成果。可[增加流程和比较成稿](.agents/skills/story-workflow/references/resume.md#扩展与比较)，无需重编译。受管项目按[接入和恢复约定](.agents/skills/story-project/references/workflows.md)核对已选版本及摘要，旧项目不自动换版。

### 接入已有 Skill

**独立使用**　复制 [studio-adapter](.agents/skills/studio-adapter/SKILL.md) 整个目录即可。它由 Agent 直接审读和改写第三方 Skill，保留原件、创作方法与调用限制，无需安装 Studio。可以对照[渡口原件](examples/creative/ferry/SKILL.md)和[适配后的独立编剧](examples/creative/ferry-author/SKILL.md)。

> 用 $studio-adapter 把 examples/creative/ferry 里的编剧部分做成独立 Skill，叫 ferry-author。保留误听和短对白的写法。让它在我指定的 free/ 范围里及时保存有用的设计和稿件。

日常使用时直接点名副本，提供任务、允许读取的素材、写入范围、约束和必交成果。例如「请 $ferry-author 只读这段素材，在 free/渡口/ 留下人物动机和一段戏，可写在一起，告诉我去哪里读」。不要求每份稿件带清单或固定文件名。已有普通稿也可以直接交接。

**注册 Studio 项目角色**　只有要在受管作品中选择外接编剧或导演时，才按[受管接入](.agents/skills/story-project/references/adapter.md)另做专用副本。

> 用 $studio-adapter 把 examples/creative/ferry 里的编剧和导演接入 StoryStudio。保留原来的写法和参考资料，副本分别叫 ferry-writer 和 ferry-director。用临时作品试一下。

受管作品的项目管理和资产提取固定使用内置的 [story-project](.agents/skills/story-project/SKILL.md) 和 [asset-extraction](.agents/skills/asset-extraction/SKILL.md)。

原件保留。Agent 挑出各阶段的方法和依赖，调整副本的输入、交稿和进度处理，审查后放进本仓库的 `.agents/skills/`。每个入口只读自己需要的[剧本](.agents/skills/story-project/references/screenplay.md)或[分镜](.agents/skills/story-project/references/storyboard.md)交接约定。升级时另建副本复核差异。

**万能编剧只接入一次。** 比如一位编剧会红果短剧、悬疑和古装，直接告诉它“这部要红果风格”。它自己决定用哪些技巧、什么时候读相应资料。项目只记住这位编剧。

编剧和导演分别[选择并随作品保存](.agents/skills/story-project/references/creative.md#选择与保存)。本次点名优先，否则沿用作品的选择。还没选过时，只有一位外接编剧就自动用它，多位时先问你选哪位，没有时才用内置。原本要求明确调用的 Skill 仍要点名。临时换人不会改掉作品选择。可以直接说名字，也可以给出已接入的 SKILL.md 路径。

> 用 $story-project 接手这部作品，让 $ferry-writer 改编第一章。剧本采用后用 $ferry-director 做第一集文字分镜。

管理方只收一次结构化稿件。日常由管理工具读取受管副本自带的 `studio.json`，无需再调用 Adapter、手工维护名单或让模型把全文再写成另一种格式。用 `python3 -B tests/skill_adapter.py` 可在临时作品中复核接入、选择和交稿。

## 管理 CLI 与公开数据

[创作数据接口](design/headless/content-api.md) 提供目录、子项、对象版本、整集修改记录和引用。[管理 CLI 使用指南](design/headless/management.md) 介绍持锁、同步确认、恢复与备份。DocDB 管理工作文件、引用证据及 Git 正式版本。修改已有对象须持锁。局部修改用 `get` 返回的 `ifMatch` 调用 `save`。使用 `submit` 时带目标 ID、base 和 baseHash，或在一次完整检出的范围内按 key 修订。

```sh
bin/studio "$P" catalog '{"type":"element-v4","limit":5}'
bin/studio "$P" history '{"target":"assets/element-v4/cab.json"}'
bin/studio "$P" schema '{"format":"catalog/1"}'
```

## 通用资产与本地服务

[使用指南](design/headless/asset-runtime.md) · [类型与资产示例](examples/assets/seed.json)

项目支持自定义 JSON Schema、Markdown 工作区、DocDB 查询、文件同步、局部变更和本地 Git 快照。在已登记资产的作品上可以执行以下命令。

```sh
bin/studio "$P" types
bin/studio "$P" assets '{"type":"element-v4","limit":5}'
bin/studio "$P" serve '{"port":7357,"watch":true}'
```

## 先试一次

在此目录运行。本机的 `bin/studio` 适用于 macOS Apple Silicon。使用源码或其他平台时请先按文末说明构建。

```sh
P="$(mktemp -d)/first"
bin/studio "$P" demo
bin/studio "$P" brief
bin/studio "$P" overview '{"workspace":"both"}'
bin/studio "$P" read '{"target":"workspace/progress.md"}'
bin/studio "$P" changes '{"after":3,"workspace":"both"}'
```

`demo` 在全新目录用[编号占位数据](examples/fixture/)创建格式测试项目，输出第 1 集、关键对白、分镜与末镜 ID。已有项目不覆盖。这里演示的是产物接收。实际创作时选用适合当前任务的创作 Skill。

从 demo 回执复制 data.board，替换下面的 BOARD。修改前先查看目标。

```sh
bin/studio "$P" export '{"target":"BOARD"}' --raw
bin/studio "$P" list '{"target":"BOARD"}'
```

已经有作品时从 `handoff` 开始。要交给 Agent，告诉它工具目录、作品目录和当前要求，例如「用 $story-project 接手指定目录，看看我改过的镜头，给我剧本修订候选，暂不采用」。[项目管理 Skill](.agents/skills/story-project/SKILL.md) 随仓库提供，未安装到全局。其他客户端可以直接读该文件和[操作速查](.agents/skills/story-project/references/cli.md)。

## 使用自己的作品

```sh
P=./projects/book
bin/studio "$P" init '{"title":"新作"}'
(
  set -e
  STUDIO_SESSION=$(bin/studio "$P" lock '{"actor":"agent/editor"}' --raw)
  export STUDIO_SESSION
  trap 'bin/studio "$P" unlock >/dev/null' EXIT
  bin/studio "$P" import '{"novelFile":"小说.txt","title":"新作","shortKeys":true,"requestId":"import-1"}' --compact
)
```

研发和 QA 复测同一部小说时，使用[《保姆女儿冒领身份钓金龟婿，宴会上我带全家来打脸了》](examples/fixture/baomu.txt)。在仓库根目录运行上面的示例时，将 `小说.txt` 换成 `examples/fixture/baomu.txt`，并在复测记录中注明所用的 `dev` 提交。

纯文本输入按非空行索引为一章，原文保留。持锁时可用 `bin/studio "$P" import @examples/fixture/screenplay.json` 开始。自由排版的剧本需要先由人或外部工具整理。查看[三种格式与镜头引用](design/headless/formats.md)和[完整数据](design/headless/example.md)。单独运行 `schema` 可以拿到实际使用的 JSON Schema。

### 调用约定

原生命令用 `bin/studio 作品目录 操作 [JSON 或 @请求文件]`。省略操作时，从标准输入逐行读 NDJSON。正常响应通常包含 ok、commit 和 data，失败带 error 和非零退出码。每条请求独立提交。导出、取原件、取签发文件或读带 text 的对象可用 `--raw` 仅输出正文。业务命令用 `bin/studio 作品目录 命令 子操作 [参数]`，返回结构见各命令的说明。

Agent 对[支持的命令](.agents/skills/story-project/references/cli.md#写入约定)可用 `--compact` 精简展示，NDJSON 用顶层 `"view":"compact"`。在命令末尾追加 `--full-out 新文件`，可把同次完整响应保存在项目外。编辑和交付继续使用完整文件。详见[精简输出、按集取材与实测结果](design/headless/cli-agent-findings.md)。

受管顺写中原创和改编共用[逐集流程](.agents/skills/story-project/references/episodes.md)。先保存配置、分集规划和创作决定，再[按本集实际依据选择笔记](.agents/skills/story-project/references/workspace.md#首次写稿前选择依据)。例如人物表有唯一的“沈栀”标题时，用 `bin/studio --skill episode "$P" context 1 --note-section workspace/人物.md "沈栀" --out "$T/c01.json"` 加载第一集，之后追加其他同级人物不会让本集待核。群戏用 `--note-sections workspace/人物.md "沈栀,陆媛"` 一次选多节。T 是作品外的私有临时目录。仅供参考的笔记用 `--reference`，小说章段可选。用 `save` 保存并回读本集，`read --number 10 --review-from 1` 可定位字幕总量与密度最高的场次及跨集直引，`assemble --short-drama` 按实际选稿复盘，汇总预览后单独提交。用 `episode-context '{"memory":"workspace/人物.md"}'` 反查使用该设定的草稿、剧本和关联分镜。

```sh
T=$(mktemp -d)
bin/studio "$P" handoff
bin/studio "$P" catalog '{"parent":"剧本根ID","fields":["id","key","title"]}'
bin/studio "$P" episode-context '{"target":"单集ID"}'
bin/studio "$P" checkout '{"target":"单集ID"}' --compact --full-out "$T/episode.json"
bin/studio "$P" changes '{"workspace":"both","after":0}' --compact
```

| 需求 | 操作与参数 |
| --- | --- |
| 交接与锁 | handoff 汇总磁盘、业务保存和正式基线。brief 取最近变更和未决候选。lock-status 查询，lock 领取，renew 续期，unlock 释放 |
| 定稿 | finalize 预览和确认。formal-versions 列出正式版本及工作稿。formal-diff 比较两个正式版或与工作稿比较 |
| 恢复与同步 | restore 按 formalVersion、version 或 at 选取旧内容。sync 处理外部文件。两者都先预览，确认要带 previewId |
| 公开数据和历史 | catalog 按 parent 有序读取子项，或按 target 选版。history 加 scope=tree 可查整集或整份分镜的修改。跨页复用 data.at 和 nextOffset |
| 目录和对象 | overview / list，支持 workspace、limit、offset。按 target 读子项。read 带 target 和可选 at（项目提交号）或 version（对象版本）。传 as 返回完整产物和 basis |
| 单集与定位 | episode-context 按已保存的单集 target 或内部草稿 number 汇总上下文。locate 带原始 basisFile 和 keys 批量找回目标、版本和保护状态 |
| 查修改 | changes 按 after 和 workspace 增量查询，可按 actor 或 target 精确筛选。下一页使用 data.next。diff 给出 target 的 from / to 两个版本 |
| 查询和统计 | describe 查字段，get 取单项，find 按 where 筛选，context 看前后文，aggregate 分组统计。默认读已保存版本，详见[查询与保存](design/headless/language.md) |
| 查关系和笔记 | refs 带 id 和 direction 沿图查找，basis 取回原始依据。refs 带 target 查看指定修订的依据与使用者。search 带 q 搜文字，可指定 kind 或 root。workspace 可用 creative、internal 或 both，默认 creative |
| 局部修改 | save 的 ops 可批量创建独立记录、更新字段和调整顺序。传 preview=true 先看计划，确认后用相同操作和 requestId 保存 |
| 写稿 | preview / validate 只做内存预演。submit 写入，mode 为 create、edit、candidate、rebind。actor 默认取当前持有者，requestId 必填，原请求重试复用原号。receipt 可按 requestId 取回回执 |
| 核对分镜 | `handoff` 和 `change-summary` 定位最近的保存区间。`shot-context` 按各稿实际依据对照剧本、对白和邻镜，列出结构缺项与制作疑点。`batch-refs` 批量核对准确引用 |
| 分镜换版 | [同稿联合修订](design/headless/management.md#换版并修订已有分镜)用 rebind 加可选 edits，一次预览并保存新依据和相关镜头。检查 scriptChanges 的原句和影响范围，逐镜试读、逐场串读并核对接戏 |
| 管理候选 | 用 proposal 加 target 查候选。adopt / reject 加 candidate、actor 和 requestId，采用另需 confirm=true。采用按原基准复核，不能越过旧版本冲突 |
| 交付 | export 给 target 和 format，支持 md、json，分镜另支持 text 逐镜稿、csv 简表、shotlist 制作表。release 加 confirm=true、actor 和 requestId。released 按签发 ID 返回文件与清单 |
| 备份 | backup 带 destination，选择另一个全新目录。经核验的备份包含内部资料、原件、业务版本、签发和 Git 正式版本 |

### 人工改稿

人类通过本机 API 领取写权限后更新。先 GET /v1/lock 确认是否空闲，再 POST /v1/lock。后续写请求携带 X-Studio-Session。同一 human/ui 身份可按新版本和新摘要连续修改，Agent 直接覆盖手改会被拒绝。完成后 POST /v1/unlock。详见[管理 CLI 使用指南](design/headless/management.md)。本机凭据用于操作协调，无法拦截直接改动磁盘文件的用户。

## 项目结构

- [项目备忘录](MEMO.md) 和 [下一步连续创作验证](design/headless/continuous-creation.md)
- [设计入口](design/headless/README.md) 和 [项目管理 Skill 设计](design/headless/project-skill.md)
- [CLI 入口](cmd/studio/main.go) 和 [核心与测试](internal/studio/)
- [DocDB 内嵌库](third_party/docdb/) 和 [DocDB 独立 CLI](cmd/docdb/main.go)。作品业务写入统一使用 `bin/studio`
- [交换格式 Schema](internal/studio/schema/) 和 [测试样例](examples/fixture/)

## 当前边界

- 已实现对象版本、局部更新、同级重排、受保护修改、整笔候选、按版本查引用和显式切换单集分镜依据。重做整份产物用新方案，不覆盖原树。
- 目前 checkout 返回 JSON 编辑数据。可输出 Markdown、Fountain 和 CSV。排版稿直接回写、逐项合并候选、除场次内插入内容块以外的节点增删拆并留给后续。`search` 保留已采用稿的子串查询，`find` 提供 DocDB 的过滤、搜索和精简字段投影。
- 已实现本机 HTTP API。未实现前端、MCP、调度器和模型调用。设计文档描述长期目标，当前可运行操作以本文和 --help 为准。

## 从源码构建

研发请读[构建与回归](design/development/build.md)、[研发流程](design/development/workflow.md)和[功能关联与维护清单](design/maintenance.md)。

研发与测试组织方使用[纯 Markdown 工单协作约定](design/development/qa-workflow.md)，不属于作品创作运行时。
