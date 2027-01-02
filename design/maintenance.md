# 功能关联与维护清单

[仓库约定](../AGENTS.md) · [按参数反查命令](headless/parameters.md) · [构建与完整测试](development/build.md) · [操作手册](headless/manual/README.md) · [自动检查](../cmd/studio/maintenance_test.go)

## 怎么接手一次改动

1. 保留开工基线。对照 `git diff --name-status 基线SHA` 和 `git status --short`，按[分段查阅步骤](development/workflow.md#分段查阅维护清单)在目标版本查全相关条目。用 `git grep` 查参数、返回字段、错误码和调用点，包括 `.agents/skills`、`examples` 和 `tests`。未跟踪的新文件另查。改名、替换和删除还要搜旧名，核实每个残留用途。
2. 从输入追到最终使用者。例如改镜头时长要看交换格式、局部修改、逐集时长、查询统计、历史回读和导出。改 `asset read` 则要看卡片格式、脚本帮助、整卡修订、选用时的版本和资产 Skill。共享文件可以出现在多处，所有受影响的条目一起检查。
3. 同步下表适用项，更新下面的功能条目。新增能力即使复用旧文件也要写明新行为、影响和验证。新类别在同一改动中加检查，构造一个会被拦下的漏改例子。对无法自动判断的内容写清人工复核方法。移除旧入口时同步清理失效规则，保留确实需要的历史说明和拒绝旧输入的测试。
4. 审查最终差异，按[分阶段验证](development/workflow.md#分阶段验证)核对已通过的检查，补跑受改动影响或缺证据的部分。交接时给出基线、受测提交或文件树、涉及的条目与修改、命令和结果，说明复用了哪些验证。未做或失败的验证注明原因及复现方法，解释有影响嫌疑但无需改动的部分。不要把重要决定只留在聊天里。

| 触发条件 | 一起核对什么 | 怎样证明 |
|---|---|---|
| 命令、子操作、参数、返回值、错误 | 调用入口、分发、校验、默认值、权限、输出、帮助示例、任务手册和索引，核对 README、Skill 调用和解析回执的脚本 | 实跑成功和失败路径，文件输入给模板或完整样例，检查退出码、错误位置、回读和无副作用 |
| 查询、批量处理、权限 | 数据来源、时点、投影、排序、计数、游标与截断、命令行和 HTTP 各自的授权 | 空值、多页、跨页并发变更、不可见目标和内部字段，核对汇总与明细 |
| 写入、恢复、文件操作 | 预览与确认、锁与身份、版本和摘要、手改、请求重试、事件与证据、候选、冲突和恢复 | 预览无写入，旧凭据被拒，重发不重复保存，中断后能核验，原稿和旧版仍可读 |
| 字段、类型、引用、集合 | Schema、样例、生成与校验、存储映射、读写与查询、引用授权、影响分析、导出、定稿和备份 | 新旧修订对读，往返无丢失，未授权不泄露，校验失败整批不落盘 |
| 创作、角色、资产或工具交接 | [创作流程与专业能力的分工](headless/project-skill.md#创作流程与专业能力的分工)，谁选择、谁读写、谁审核，输入依据、交稿格式、脚本、引用手册、角色限制和接手记录 | 新作与续作、切换角色、拒稿重试、换人回读，保留未采用稿和原始依据 |
| 依赖、构建、性能 | 共享库、依赖清单、两端 CLI、离线构建、索引复用、错误恢复和平台差异 | 同一输入比对结果、权限和资源开销，保留失败用例和重现命令 |
| 研发流程与验证范围 | [仓库入口](../AGENTS.md)、[分支与合并](development/workflow.md#分支与合并)、[构建说明](development/build.md)与本页 | 跨分支用共享文件核对目标版本的所有关联条目。用代码未变、仅改流程说明、基线更新和代码再改四种情况核对验证选择，确认分支检查和 QA 职责保留 |
| 合入 `dev` 后的工单交接 | [研发交测步骤](development/workflow.md#合入-dev-后同步-qa-工单)、关联工单、契约版本与实际合入的修复 SHA | 回读远端 `qa` 的状态、交测记录和追加历史，核对多单、无关联单、重复交测及验收变化，确认未改 QA 契约和裁决 |
| 多 QA 平权与并发裁决 | [协作约定](development/qa-workflow.md#多-qa-平权协作与证据裁决)、[QA 入场](development/qa-agents.md)、[工单模板](development/qa-ticket-template.md) 与 qa 分支同版副本 | 检查两份独立证据可并行追加、异议保持/复开、同契约及实际受测版本核对、非快进时对账，不设 QA leader 或伪造独立证据 |
| 创作阶段归因与时长闭环 | [共享指导](development/qa-workflow.md#创作质量阶段归因与时长闭环)、[研发判定](development/workflow.md#muse-免费版盲测与研发判定)、关联工单与受影响的创作 Skill | 自由创作、刻意无法满足目标的压力样本和正确决策分别记录；核对目标、估计/实测、修订授权、上游采用及受影响镜头换版，不把创作质量直接当产品错误 |
| QA 使用障碍与盲测交接 | 对照 [研发判定](development/workflow.md#muse-免费版盲测与研发判定)、[Markdown 工单约定](development/qa-workflow.md) 和 qa 分支 README，核对原入口、当时可见提示和实际绕路，并做正确决策对照以区分 Agent 能力与产品机制 | 核对 [工单模板](development/qa-ticket-template.md)、角色、契约版本及历史；分开记录 Muse 免费版独立盲测、定向复测和强模型对照，检查能否自主发现、纠错并核实交付 |

## 怎么验证

在仓库根目录运行。第一条命令用于快速关联检查，无需二进制、网络、Git 历史或真实作品。合入 `dev` 前核对全量 Go 测试与 `go vet` 的结果。全量测试已含关联检查。构建命令用于需要 CLI 的用例。

```sh
go test -count=1 ./cmd/studio -run '^TestMaintenance'
go test -count=1 ./...
go vet ./...
go build -trimpath -o bin/studio ./cmd/studio
go build -trimpath -ldflags="-s -w" -o bin/docdb ./cmd/docdb
```

[统一回归入口](development/build.md)按测试文件发现独立套件。用 `python3 -B tests/regress.py --full --list` 查看完整范围，`python3 -B tests/regress.py consistency agent_io` 会重建程序并运行所选套件。Go 功能测试由全量命令覆盖。按影响范围选取下方列出的 Python 用例，用 `python3 -B tests/文件名.py` 单独运行，先重建所用的程序。涉及共享入口时还要覆盖对应业务。`tests/agent_scale.py` 分别带 `--batch` 和不带参数运行。基准测试另用 `go test ./internal/studio -run '^$' -bench .`，可选消耗测量见[测量记录](headless/cli-agent-findings.md)。只在新临时目录试验，业务写入只走 `bin/studio`。

例如新增资产子操作时，按顺序核对[命令接入](headless/commands.md)、[制作资产查询与逐镜选用](#制作资产查询与逐镜选用)和对应业务条目。重建后用 `bin/studio help asset` 查入口，运行 `python3 -B tests/command_registry.py` 和 `python3 -B tests/asset_extraction.py`。后者将帮助目录和 `helper` 实际成功调用过的子操作逐项比较。补充返回内容、非法输入和不应发生的写入断言。

## 怎么维护本页

每个三级标题代表一个功能。先写一段说明，交代上下游和必须保持的行为。沿用下面的列表，每项用反引号包住，路径从仓库根开始。每个条目必须列出实现、说明和验证。将命令放在主要负责的条目，其他条目在正文说明依赖。

- Studio 用 `read`、`write`、`manage` 对应注册权限，脚本写完整命令及子操作。`GET` 列出 `publicQueries` 里的专用查询和允许的参数，`HTTP` 列出路由单独分发的资源名，`DocDB` 列出独立 CLI 的命令。每个入口只登记一次。
- 实现包括生产代码、内嵌资源、交换样例和 Skill。说明指向实际使用文档。验证指向相关测试。文件可以复用。命令要有对应说明和测试，脚本子操作在任务手册使用全名。项目内另装的外接副本按 `studio.json` 与接入规则管理。
- 快速检查从注册表和分发源码核对入口，从相关文档查原生命令参数、脚本选项和 Schema 字段名，从测试源码查调用线索。它还检查手册索引、引用文档的本地链接、常见 CLI 示例的命令名和 DocDB 内嵌源码摘要。源码分发方式改变时先核对 `dispatchNames`。新增目录或文件类型时核对 `checkFiles`。
- 名称出现不能证明示例能运行、权限合理或测试有正确断言。已有文件内改变语义、条件或调用关系时，仍要更新规则并实测。不要为通过检查添加无关词、空文件或无效断言。

## 入口、读写与交接

### Studio 调用与帮助

核对脚本与原生 INVALID_REQUEST 退出码，NOT_FOUND 和无效引用的 path，空查询成功。

复核导出路径、预览和单项导出分别提示，续期、解锁、目录跨稿分页以及精简字段对照与实际输出一致。

原生命令从注册表走参数校验、`prepare` 和核心分发。核对 `help`、`--help` 的文本、JSON 与 Agent 输出，区分单次 CLI、NDJSON 和仅本地入口。业务命令的 JSON 声明和注册的 Go 函数一起编译，逐项检查位置参数、互斥、值域及文件输入。把原生命令标为 `read` 会自动允许脚本调用，先确认无写入、无凭据暴露。写入交给调用者审查。 CLI 特有的 `selectionFile` 只接受带分集索引的 ZIP 预览。核对正式导出误传 `episodeIndex` 时提示去掉该字段且不写文件，保留 `selectionFile` 可复用原选稿。脚本入口误用 NDJSON 要提示本地命令。

本地命令表以 withLock 标明哪些原生写入可用 --with-lock。同步单项帮助、参数索引和命令解析。脚本的位置参数也能与选项互斥，核对 asset compare 的名称与 --all 二选一。

- 实现 `cmd/studio/main.go` `cmd/studio/commands.go` `cmd/studio/help.go` `cmd/studio/script.go` `internal/studio/options.go` `internal/studio/store.go`
- 说明 `design/headless/commands.md` `design/headless/parameters.md` `design/headless/manual/README.md` `.agents/skills/story-project/references/cli.md` `design/headless/manual/export.md`
- 验证 `cmd/studio/commands_test.go` `internal/studio/options_test.go` `tests/command_registry.py` `tests/delivery.py` `cmd/studio/language_test.go` `tests/agent_accuracy.py` `tests/agent_session.py`

### 输出与批量调用

初始化也可在作品外预留回执。检查全新目录、已有空目录、同名文件、父目录别名与输出失败不建项。

JSON、Agent 标签、`--json-out`、`--raw`、`--compact`、`--full-out` 与逐行 `view` 的支持范围须和帮助、速查页一致。输出选择不能改变业务摘要。验证目标已存在、作品内路径、预览与原文冲突，以及流中一行失败后下一行仍可读。 核对精简 read 的 hash、资产分集分行显示、视图互斥、侧存防覆盖与只含统计的试验记录。原始日志与会话值由 TestMaintenanceTrialPrivacy 检查，不能靠忽略规则掩盖已跟踪文件。 Agent 会话由 STUDIO_FORMAT 指定直接输出偏好，显式选项和 view 优先。验证帮助、脚本、错误与侧存，NDJSON、HTTP、demo 和 serve 保持原协议。脱敏检查覆盖改名后无标签的单行会话值。用 STUDIO_FORMAT=agent 跑验收，显式验证独立脚本仍读取 JSON。

--json-out 和 --full-out 传已有目录 DIR/ 时在作品外生成独占新文件，标准错误给出路径。逐集 --out 沿用相同约定。检查已有文件、路径别名、写入前预检、失败回执、流与脚本。

- 实现 `cmd/studio/view.go` `cmd/studio/shot_view.go` `cmd/studio/script.go` `cmd/studio/main.go` `internal/studio/view.go` `cmd/studio/maintenance_test.go` `.gitignore` `cmd/studio/help.go` `internal/skill/episode.go`
- 说明 `design/headless/commands.md` `.agents/skills/story-project/references/cli.md` `design/headless/cli-agent-findings.md` `design/headless/continuous-creation.md` `design/headless/manual/practice.md` `design/headless/manual/save.md`
- 验证 `internal/studio/view_test.go` `tests/shot_context.py` `cmd/studio/language_test.go` `tests/agent_io.py` `tests/studio_language.py` `tests/review_trial.py` `cmd/studio/maintenance_test.go` `tests/agent_receipts.py` `tests/agent_session.py` `tests/consistency.py`

### 建项与示例

空目录建项写入集合配置和项目头，初始化 Git 仓库。此时没有业务事件或正式快照。检测旧库及格式不符要停止。示例使用内嵌交换样本，修改样本要核对命令帮助、手册练习、单集时长及预期输出。

- manage `init` `demo`
- 实现 `internal/studio/store.go` `internal/studio/files.go` `cmd/studio/demo.go` `examples/fixture/fixture.go`
- 说明 `design/headless/management.md` `design/headless/manual/practice.md`
- 验证 `internal/studio/docdb_test.go` `cmd/studio/demo_test.go` `tests/agent_io.py` `tests/command_registry.py`

### 写会话与协作

双客户端抢锁复核 owner、expiresAt 和会话保密，过期后复查。

CLI、HTTP 和 DocDB 共享写会话。核对空闲管理、持锁身份、续期、竞争、失效和释放，脚本与输出不得泄露凭据。人工修改保护另按对象检查。 核对超限提示、过期后的拒绝、续期沿用原凭据和竞争写锁。

本机单笔 save、submit、import、media-upload 和 media-select 确认请求与 studio --skill episode DIR save 可用 --with-lock ACTOR 临时领锁。测试竞争、已有会话拒绝混用、请求失败释放、版本冲突、幂等重试和凭据隔离。NDJSON、HTTP、长会话仍显式持锁。

- read `lock-status`
- manage `lock` `renew` `unlock`
- 实现 `internal/studio/lease.go` `internal/studio/store.go` `cmd/studio/serve.go` `cmd/studio/main.go` `cmd/studio/commands.go` `cmd/studio/view.go` `internal/skill/episode.go`
- 说明 `design/headless/management.md` `design/headless/manual/save.md` `.agents/skills/story-project/references/cli.md`
- 验证 `internal/studio/management_test.go` `tests/management.py` `tests/docdb_integrity.py` `tests/agent_io.py` `tests/agent_session.py`

### 通用查询与依据

发声量使用对白、旁白和镜头声音的同一计数规则。对照 get、find、aggregate 和整稿统计，复查符号、非 BMP 字符、历史稿与只读限制。

已保存、磁盘和 Git 视图分开授权。核对 DocDB 参数、Studio 选择器、`describe`、逻辑字段和公开查询。`refs` 的 id 与 target 形式分别验证。后者和 `batch-refs` 共用已保存反向边扫描，范围、选版、并行关系和分页都要比对。改过滤、索引或引用时检查早期修订、固定证据、脏文件、反向遍历和分页。

- read `describe` `get` `find` `context` `refs` `basis` `aggregate`
- 实现 `internal/studio/language.go` `internal/studio/language_model.go` `internal/studio/options.go` `internal/studio/query.go` `internal/studio/batch_refs.go` `internal/studio/shot_script.go`
- 说明 `design/headless/language.md` `design/headless/manual/query.md` `design/headless/manual/sources.md`
- 验证 `internal/studio/language_test.go` `internal/studio/batch_refs_test.go` `internal/studio/boundary_test.go` `cmd/studio/language_test.go` `tests/studio_language.py` `tests/consistency.py` `tests/query_cost.py`

### 目录、检出和定位

核对 children 的业务顺序和 refPins 的版本，完整 refs 仍需给出正确摘要。检索对照原文、计数、逐稿镜号与翻页，查重分别核对画面三字段与合并文字。

普通检索逐字段比较原文，区分 JSON 键名、转义串和实际内容。核对 8 项详情首页及续页、摘要和总数。镜头查重默认按起幅、动作、落幅分别分组，`pictureMatch=text` 按显示文字比较，复核原文含箭头。

目录、子项顺序、正文搜索和完整检出共享身份与时点。核对选列、短名作用域、`basisFile`、`nextOffset` 和历史版本，检出凭据能用于原范围交回。检索命中不能代替登记引用。`locate` 的 `keys` 查整稿，`sourceKeys` 限定小说段落。核对保存历史、选区外提示、段落父章和根顺序、越界、待同步及改回原文的新版本。 普通 search 验证 countOnly 全范围去重、summaryOnly 的定位与分页、私有隔离和冲突参数。搜索按保存号返回集、场、块、镜和原文段序。查重与反查均标明样本截断，跨剧本和多稿需分开验证。

catalog 列剧本子集、按 kind 列 episode 或 storyboard 时默认 100 行，CLI 和 HTTP 共用。核实显式 limit、其他对象原有 40 行以及按保存点翻到第 101 条。

- read `overview` `list` `catalog` `search` `read` `checkout` `locate`
- 实现 `internal/studio/catalog.go` `internal/studio/keys.go` `internal/studio/query.go` `internal/studio/schema/catalog.json` `internal/studio/search.go` `internal/studio/picture.go`
- 说明 `design/headless/content-api.md` `.agents/skills/story-project/references/cli.md` `design/headless/management.md` `design/headless/manual/query.md`
- 验证 `internal/studio/catalog_test.go` `internal/studio/agent_test.go` `internal/studio/handoff_search_test.go` `cmd/studio/catalog_test.go` `tests/agent_io.py` `internal/studio/agent_workflow_test.go` `tests/agent_batch.py` `tests/agent_session.py` `tests/original_episodes.py` `tests/consistency.py` `tests/query_cost.py`

### 接手、进度和单集上下文

定长稿核对目标、分场预算、试读范围、漏填、改稿失效、采用后换版及公开交付边界。

按路径反查标题节时核对草稿、采用集和分镜。单节与批量参数共用同一份选区记录。对照 draftReview、creativeBasis 的 noteChanges 与 memory 的 change。重名、删除、改名和子节修改需待核，同级调序不误报。整篇追加仅提示原因，仍须复核。

三集联查 read、handoff 和汇总。上集仅更新自动关联的前集版本时不继续传播待核。改场景或其他输入仍要提示，历史草稿不改写。

改事件、候选、笔记或分镜归属时核对双区增量、外改提示、截断、规划选区、取材和单集待办。保留分页边界，在读完后才前移进度。逐集脚本和紧凑输出共同消费这些回执。`recentBoardHint` 仅按连续动作建议范围，应以 `change-summary` 核实前一笔、恢复边界和区间内逐次保存。 按集号截取规划，只展开本集约束。按明确的目标集数检查尾部缺口，区分规划与实际保存。本机 episode-context 用 memory 和 offset 分页反查草稿、采用集和绑定分镜。creativeBasis 从同次汇总的 outputs、uses 还原各集创作依据。核对版本、范围、隐私与规划局部变化。草稿保存依据用于接手和影响检查，区分无关改动与待复核的草稿。 单独的 Markdown 分幕标题紧接下一集时不计入前集。验证保留正文、约束和已写稿依据。

- read `brief` `handoff` `changes` `episode-context`
- 实现 `internal/studio/brief.go` `internal/studio/episode_context.go` `internal/skill/choose.go` `internal/skill/materials.go` `internal/studio/query.go` `internal/skill/episode.go` `internal/studio/planning.go` `internal/skill/timing.go` `internal/studio/note_sections.go` `internal/studio/note_review.go`
- 说明 `.agents/skills/story-project/references/cli.md` `.agents/skills/story-project/references/episodes.md` `design/headless/manual/query.md` `design/headless/project-skill.md` `design/headless/management.md` `design/headless/agent-workflow-checklist.md`
- 验证 `internal/studio/agent_test.go` `internal/studio/handoff_search_test.go` `tests/agent_workflow.py` `tests/agent_workflow_edges.py` `tests/planning.py` `internal/studio/agent_workflow_test.go` `tests/original_episodes.py` `tests/agent_pacing.py` `tests/consistency.py` `tests/note_sections.py` `internal/studio/note_sections_test.go`

### 分镜对照和批量引用

boardIds 按所给顺序选稿，核对分页和每稿实际依据。outline 加 includeScript 时，与逐稿完整读取对照剧本和声音。

镜头定位同时保留稳定身份、相对次序、显示镜号和场次。只移动场界时，按镜头短名对照增量与全稿，前插产生的改号单独核对。

speechSummary 逐稿核对单镜多人、匿名发声、非 BMP 字符、无声镜头、多稿和分页。只有入选稿参与交付统计。

`shot-context` 按分镜实际依据展示原文、台词、画面和镜长。核对 `targetMs`、已填合计、含台词镜数、`counts.reviewCount` 及 `review`。定位信息只列明示决定和唯一命中。核对重复、改写、同名场、跨镜、同镜多个声音项的 `cue` 和跨块。改稿或插镜后按稳定 ID 关联原先命中项。

从接手摘要、保存记录、分镜依据和引用回到可审读的镜头。核对逐稿版本、镜头顺序、引用换版、未绑定的新块、画面文字和对白切分、邻镜、公开批注与登记选用。结构缺项按整稿计算。用 terms 逐字检索，compareSpeech 逐字对照，核实拆句、回放、重复原句删减、换人、连词、金额、型号、场名部分命中、显式解除及语气标点。直接和自动定位分列，引用场次和名称线索分别核对。验证空项、回退、多稿、历史分页、待同步文件、私有资料和 Agent 输出。三项均是供 CLI、NDJSON 和内置脚本使用的本地只读入口，保持 HTTP 白名单不变。真实盲测须另建副本，核对前后摘要、帮助与业务请求计数、跨进程计时和越权拒绝，不提交作品、结论或调用明细。 核对按请求追踪的写入状态、候选与回退。outline 省去整份引用材料，保留选镜的画面、声音与整稿结构缺项。

- read `change-summary` `shot-context` `batch-refs`
- 实现 `internal/studio/change_summary.go` `internal/studio/shot_context.go` `internal/studio/shot_script.go` `internal/studio/shot_checks.go` `internal/studio/speech_diff.go` `internal/studio/batch_refs.go` `internal/studio/brief.go` `internal/studio/shot_review.go` `internal/studio/interchange.go` `internal/studio/query.go` `cmd/studio/shot_view.go` `cmd/studio/view.go` `cmd/studio/commands.go` `internal/studio/shot_match.go` `internal/studio/layout.go`
- 说明 `design/headless/manual/shot-context.md` `design/headless/management.md` `design/headless/cli-agent-findings.md` `.agents/skills/story-project/SKILL.md` `.agents/skills/story-project/references/cli.md` `design/development/storyboard-v2.md`
- 验证 `internal/studio/shot_context_test.go` `internal/studio/batch_refs_test.go` `internal/studio/speech_diff_test.go` `internal/studio/shot_review_test.go` `tests/shot_context.py` `tests/review_trial.py` `internal/studio/agent_workflow_test.go` `tests/storyboard_v2.py` `tests/consistency.py` `internal/studio/layout_test.go` `tests/query_cost.py` `tests/multiround.py`

### 局部保存

保存、整批编辑与候选统一核对字段和引用形状。省略保留，空数组清除可替换的引用，null 拒绝。预览与提交都检查摘要。

分镜根按 `scenes` 记录边界，`insert` 用场次短名和锚点插入，复制还核对来源 `ifMatch`。查新身份、原批注与顺序。换序与插入按原成员排列、锚点插入两步在一个事务完成，新增导致的编号变化不计为主动移位。镜长秒数和毫秒数不可混传，省略和显式清空分别测试。

从最新 `get` 取得 `ifMatch`。核对创建、修改、顺序和引用，CLI 的 `requires` 与公开写入分开。和整稿编辑共用事务校验，预览及重试不能多增版本。 本地 swap 从同分镜两镜短名生成完整顺序。确认根对象版本、审查、重试、手改保护和 HTTP 边界。 按暂存的最终版本计算 data.summary，区分改镜、移位与元数据，误在单镜填顺序时给出根对象操作。

- write `save`
- 实现 `internal/studio/save.go` `internal/studio/store.go` `internal/studio/write.go` `internal/studio/language_model.go` `internal/studio/write_summary.go` `internal/studio/picture.go` `internal/studio/layout.go` `internal/studio/references.go`
- 说明 `design/headless/language.md` `design/headless/manual/save.md` `design/headless/formats.md`
- 验证 `internal/studio/language_test.go` `cmd/studio/language_test.go` `tests/studio_language.py` `internal/studio/agent_workflow_test.go` `tests/agent_receipts.py` `tests/storyboard_v2.py` `tests/consistency.py` `tests/multiround.py`

### 导入、交稿与回执

按 ID 修改旧对象必须在 validate、preview、submit 核验 baseHash。核对 productFile 与内联附注一致，拒绝重复、空值和未知字段。

`productFile` 的封装字段以产品参数表为准。核对内联、包装文件、重复来源和未知字段。验证摘要、隐式版本、同批依赖与显式旧版。

分镜新稿自动分配场、镜短名，回执给出显示镜号、对象和版本。`summary.reviewCount` 统计空场、缺画面、缺镜长和发声者未明，`summary.review` 最多十条。单稿 `timing` 计入含台词镜数和已填镜长。核对分镜预览、提交、候选、采用及重放的 `sceneWarningCount` 和 `sceneWarnings`。验证未命中、多个候选和局部镜头指定，唯一命中、显式空范围和整场逐镜指定不提示。核对绑定版本、跨稿样本上限和 Agent 展示，提示不生成关联或阻断保存。禁止生成推测的证据，拆合镜另案记录旧版来源。

小说原件和工作本分开。剧本允许场次信息留白和未署名对白，核对 schema、导入、整稿、导出及两个示例转换器。原文选择随 productFile 展开，预览、提交和候选采用按同一范围复核。整稿、局部编辑、块插入、顺序、证据和随稿记录在同一事务校验。核对文件展开、预检、试算、真实提交、手改保护和 `requestId`，重发或丢回执时比对保存号和完整内容。 试算和落库按同一口径汇总，保存时连同请求号写入原回执。验证候选、采用、笔记、隐式换版、重发及后续覆盖，现行状态仍从 change-summary 查询。

- read `original` `preview` `validate` `receipt`
- write `import` `submit`
- 实现 `cmd/studio/main.go` `internal/studio/store.go` `internal/studio/write.go` `internal/studio/insert.go` `internal/studio/ledger.go` `internal/studio/write_summary.go` `internal/studio/shot_match.go` `internal/studio/proposal.go` `cmd/studio/view.go` `internal/studio/keys.go` `internal/studio/references.go` `cmd/studio/commands.go`
- 说明 `design/headless/management.md` `design/headless/manual/submit.md` `design/headless/delivery.md` `.agents/skills/story-project/references/storyboard.md` `.agents/skills/story-project/references/cli.md` `design/headless/manual/save.md`
- 验证 `internal/studio/studio_test.go` `internal/studio/records_test.go` `internal/studio/assets_test.go` `internal/studio/shot_review_test.go` `tests/agent_io.py` `tests/creative.py` `tests/original_episodes.py` `tests/agent_receipts.py` `tests/storyboard_v2.py` `tests/consistency.py`

### 候选与手改保护

候选复核提案时的引用、同批结果和采用时点。关注临时类型隔离、未采用的笔记隐私、旧回执重放和明确历史版本。

候选试算使用独立暂存区并按整稿校验。隐式外部引用按候选事件的父保存点还原，审阅核对 `referenceInputs`，采用核验版本和摘要。区分同批新增类型与实例、提交后更改或手改的目标、显式旧版，核对拒绝和失败均不改变正文。

检查候选目标、所用输入与笔记是否仍匹配。公开提示需隐藏内部路径。采用前明确确认，过期整批拒绝，未采用稿保留。改保护规则时同时核对换版、恢复和手改同步。

- read `proposal`
- write `adopt` `reject`
- 实现 `internal/studio/proposal.go` `internal/studio/write.go` `internal/studio/records.go` `internal/studio/ledger.go` `internal/studio/references.go` `internal/studio/write_summary.go` `internal/studio/keys.go`
- 说明 `design/headless/manual/submit.md` `.agents/skills/story-project/references/cli.md` `design/headless/management.md`
- 验证 `internal/studio/studio_test.go` `internal/studio/rebind_protection_test.go` `internal/studio/records_test.go` `tests/agent_io.py` `tests/consistency.py`

## 创作、资产与交付

### 交换格式与字段

分镜主版本从 Schema 的 format.const 读取。`storyboard/2` 以场次为序、画面任选、声音独立、镜长可缺。以错版本、旧字段、非正数和误差超出整毫秒的输入验证拒绝且不写入。

三种正文的 Schema 同时影响树形拆装、逻辑查询、编辑校验和草稿转换。核对 `key`、`extra`、必填与可选、空值、引用和整数单位。从 `studio --skill prepare` 跟到 `reservedField` 和 `checkPatch`，按父子层级比较检出和交回，核对 Markdown、Fountain、CSV、镜头表。目录和历史响应的 Schema 另随查询更新。

- read `schema`
- 实现 `internal/skill/prepare.go` `internal/studio/save.go` `internal/studio/objects.go` `internal/studio/schema/novel.json` `internal/studio/schema/screenplay.json` `internal/studio/schema/storyboard.json` `internal/studio/language_model.go` `examples/fixture/novel.json` `examples/fixture/screenplay.json` `examples/fixture/storyboard.json` `examples/fixture/screenplay.md` `examples/fixture/storyboard.md` `internal/studio/picture.go`
- 说明 `design/headless/formats.md` `design/headless/content-api.md` `design/headless/example.md` `design/development/storyboard-v2.md`
- 验证 `internal/studio/catalog_test.go` `internal/studio/studio_test.go` `cmd/studio/catalog_test.go` `tests/creative.py` `tests/storyboard_v2.py`

### 笔记、批注与跨区引用

分别验证选稿前已过期和选稿后才过期的笔记。对照实际附件、历史核对清单和换版前后的提示。

核对随稿记录的输入来源、输出对象与依赖版本。局部授权只按已确认的引用和固定依据生效。检查正文、内部笔记、公开批注、反查、计数、历史、候选和交付包，未确认修改不能扩大访问范围。

- 实现 `internal/studio/records.go` `internal/studio/noterefs.go` `internal/studio/files.go` `internal/studio/delivery.go` `internal/studio/references.go`
- 说明 `design/headless/storage.md` `design/headless/project-skill.md` `design/headless/delivery.md`
- 验证 `internal/studio/records_test.go` `internal/studio/noterefs_test.go` `internal/studio/note_regression_test.go` `internal/studio/boundary_test.go` `internal/studio/delivery_scope_test.go` `tests/consistency.py`

### 受管工作区与创作保存

首次绑定前区分讨论、设定、时序事实和成稿对照。核对只读参考、跨集约束、按节采用与整篇间接引用的实际范围。用顺写项目验证内置编剧将未分集的试稿直接交回 WS，随创作保存人物和伏笔，换人后再定集、采用、重新检出拆镜、登记资产。不要预制自由区或接收包。工作区允许按需新增路径与显式引用，核对同批版本、只读参考、私有记录和公开边界。仅凭备份改人物笔记，确认原依据仍可读，反查受影响的集、块和分镜。受管入口和独立交付分别核对。

- 实现 `.agents/skills/story-project/SKILL.md` `.agents/skills/story-project/references/workspace.md` `.agents/skills/novel-to-screenplay/SKILL.md` `.agents/skills/screenplay-to-storyboard/SKILL.md` `.agents/skills/asset-extraction/SKILL.md` `.agents/skills/story-workflow/SKILL.md` `internal/studio/references.go` `internal/studio/planning.go`
- 说明 `AGENTS.md` `README.md` `design/headless/manual/creation.md` `design/headless/project-skill.md` `.agents/skills/story-project/references/workflows.md` `.agents/skills/story-project/references/episodes.md` `.agents/skills/story-project/references/creative.md` `.agents/skills/story-project/references/screenplay.md` `.agents/skills/story-project/references/storyboard.md` `.agents/skills/story-project/references/assets.md`
- 验证 `tests/tracked_workspace.py` `tests/standalone_skills.py` `tests/custom_workflows.py` `tests/creative.py` `tests/asset_extraction.py` `tests/creative_intake.py` `tests/note_sections.py`

### 库外整理与纯文本接收

独立整理者可只交阅读指引。核对接收清单、字段、大小和数量限制只留在管理方，接收示例与样包一致。`--skill intake` 只在本地检查指定包，按管理方给出的 KEY 预演同批私有新建请求，作品外独占输出。通用 note 与旧分类均可由接收方指定新的私有笔记路径。检查清单不能自定写入位置，覆盖越界路径、文件与目录冲突、大小写重名、默认与自选位置冲突、改路径重试、同批引用和索引。复用必须核对回执、实际版本、原文和关系。检查未决项与提案不自动采用、越界和循环拒绝、内容变化和未同步手改停止、失败无输出。整理者保留名不进入编剧或导演选择。

对照样例的原文和单集逐行查漏。断开自由区后接收，停用输入、临时文件和旧库后只从已验证备份回读。用逐集材料和场块范围追溯旧依据，核对改动时的重写、候选、两次汇总和选稿。区分私有依据与公开引用，解压实际 ZIP 检查。链接、附件、同名、冲突和是否获准采用仍需人工核对。TestMaintenanceProjectOptions 单独核对工具名和选项的说明与 CLI 用例。

- 实现 `.agents/skills/story-organizer/SKILL.md` `.agents/skills/story-organizer/agents/openai.yaml` `internal/skill/cli.go` `internal/skill/roles.go` `internal/skill/intake.go` `internal/outfile/path.go` `examples/creative/handoff/manifest.json` `examples/creative/handoff/research/试锁.md` `examples/creative/handoff/design/林秋.md` `examples/creative/handoff/screenplay/交钥匙.md` `examples/creative/keys.episode.json`
- 说明 `.agents/skills/story-project/references/intake.md` `.agents/skills/story-project/SKILL.md` `design/headless/manual/creation.md` `design/headless/project-skill.md` `design/headless/commands.md` `design/headless/parameters.md` `README.md`
- 验证 `internal/skill/intake_test.go` `tests/creative_intake.py` `tests/standalone_skills.py` `tests/custom_workflows.py` `tests/skill_adapter.py` `tests/consistency.py` `internal/studio/language_test.go` `cmd/studio/maintenance_test.go`

### 独立创作工作流

改工作流或内置创作 Skill 时，按[创作流程与专业能力的分工](headless/project-skill.md#创作流程与专业能力的分工)核对阶段顺序、可见材料和首份交付。检查局部方法是否被写成额外的必交任务，精简入口时是否仍能找到专业方法、案例和质量标准。让同一内置 Skill 独立完成任务，再按适用工作流分阶段交稿，对照实际产物。包检查与 CLI 回归只能证明各自覆盖的行为，未做创作演练时注明未验证。

由工作流安排交稿顺序、可见输入、复核和返工。核对入口摘要与所选定义一致，尤其不能把规格提前交给编剧。项目内置创作默认 WS。流程显式指定 `free/` 时核对可写范围、单一工作版本和转交条件。每份 WORKFLOW.md 只在工作流包维护，改正文提升版本并核对测试中的摘要。TestMaintenance 检查入口能找到对应定义，项目工具的选项仍在接入说明和 CLI 测试中核对。检查编剧、导演、资产提取、整理者和工作流分别复制以及工作流加编剧、再加导演和资产提取时的引用、提示和调用边界。管理、编排、整理和演示入口即使误放角色标记也不能被选成创作者，演示命令单独保留。

独立演练只用仓库外新目录和合成素材。顺写第 4 版在转入连续扩写、切换时间线、主要事件结束或连写五集时复盘，核对主角连续缺席或在场被动、返回时间线的声画提示、推迟行动的理由、回放的新后果与未决冲突的修订。验证旧选择不被自动升级，恢复时补查遗漏，单集委托不增加全剧复盘。结局先行时首份交稿应是末集正文，无需先交全集大纲，补齐前文后再回看末集。先写戏再定集时，隔离完整需求，核对独立子 Agent 的实际输入。冻结自然稿、独立估算容量后才给规格，分集、改稿和确认都在 `free/`。核对直接修改过程稿也能接手，不要求另交改前稿。缺隔离条件须区分暂停与获准非盲，不能把事后补估当盲估。换人时故意只留大纲、空文件、错误进度或缺复盘，逐项打开实际产物，核对最早缺口和可复用稿。再试同名伪指令、缺失的已选角色、受限入口、旧摘要和自定义流程。自动化校验包和工具行为，创作品质、是否盲测和时长依据单列。

- 实现 `.agents/skills/story-workflow/SKILL.md` `.agents/skills/story-workflow/agents/openai.yaml` `.agents/skills/story-workflow/references/resume.md` `.agents/skills/story-workflow/workflows/default/WORKFLOW.md` `.agents/skills/story-workflow/workflows/ending-first/WORKFLOW.md` `.agents/skills/story-workflow/workflows/free-first/WORKFLOW.md` `internal/skill/roles.go`
- 说明 `AGENTS.md` `README.md` `design/headless/manual/creation.md` `design/headless/project-skill.md` `.agents/skills/story-project/SKILL.md` `.agents/skills/story-project/references/workflows.md`
- 验证 `tests/standalone_skills.py` `tests/custom_workflows.py` `tests/skill_adapter.py` `cmd/studio/maintenance_test.go`

### 项目管理与连续创作

从小说定位作品时，用临时目录核对多点文件名、显式位置、自由区、旧库、原件变化及多个来源。路径经链接再返回上级时按物理位置核对原件和作品目录，包括从目录别名传入相对路径。拒绝无关目录、嵌套作品、链接文件和自身为新旧作品库的自由区。含 BOM 的空稿须拒绝，有正文的原件按完整字节接续。只读定位不得建库或改动正文。

- 实现 `internal/skill/resolve.go` `internal/skill/cli.go` `internal/studio/catalog.go` `internal/studio/query.go`
- 验证 `tests/work_location.py`


变更工作流须核对管理 Skill 入口、默认顺写、先写结局和先写戏再定集、授权和选人、选择笔记与断点恢复。检查 --list 不自动选择，--no-plan 和 --no-previous 只省略对应输入，--episodes 按指定顺序汇总。用同源临时项目验证采用后依据仍可追溯，工作流记录不混入交稿。free-first 第 6 版核对新作确认前不建库，旧项目不静默换版。确认后核对整理、私有接收、正文转换与采用分别完成，断开自由区后能按库内版本接手、拆镜和追查依据。用接收完成、尚未转换的备份验证按确认稿逐集转换、汇总与采用，无需补写规划。核对正文、时长、分集取材、引用反查、改稿影响和中断续接。

逐集 `context --seen` 只用匹配上集草稿的核验文件。单选和批量选节共用 `marks.noteSections`，按笔记路径比对 `refsHash`，按标题路径比对规范化选区的 `sectionHashes`。核对连续省略、换序、末尾新增同级节、隔集重选、局部改动和仅改引用。整篇、固定行、只读参考和不同路径之间不互相省略。对照有无 `--seen` 的上下文文件完全一致，重名、待同步和失效引用仍拦截，省略的节在保存前变化仍拒存。

匹配作品、保存并回读配置、导入素材、规划选区、逐集检出与交稿、回读复盘和中断恢复相互依赖。检查管理方工具、近期变化和完整回执，核对时长、重试、写锁释放和下一位接手者的可见范围。 逐集 context 优先沿用本集依据，采用稿按汇总时的草稿版本定位。handoff.config 和 choose 按全项目草稿识别唯一配置，含无规划草稿。核对先写结局、后补规划、同配置多规划仍能选人、多配置截断时拒绝自动选择和写入。核对中文标题、正文边界、总纲提示、范围分隔、超长约束回读和仅改交稿安排。--note 采用整篇，--note-lines 限定来源行，--note-section 可重复选同篇不同节，--note-sections 按中英文逗号批量选择，同篇混用须与逐节等效。检查八人同选、空项、含逗号单标题、重名和互斥错误。--reference 只读参考，save --cite 细化作用范围。核对围栏、同名路径、同篇互斥、检出后移位、失效拒存、回执重放、按版本回读、另有整篇引用和汇总阻断。核对规划前依原检出搜索关键短语，段序与短名不同时并列展示。核对未引用的素材不锁定、直引不越界、修订保留旧稿和内部依据不进入交付。核对新短名回显、跨集重名、按已采用稿续写、实际改动对照、独立指定起始集、分别检出后直引汇总和重试。回放六集及六十集，测试早期决定、恢复、重排规划、明确修订、原笔记遗失和汇总过期。外部复测状态单列。 管理方按需评估事件容量，成稿对照独立维护。逐集正常保存比对预览和本次回执，结果遗失才查询原回执。studio --skill episode DIR save 默认展示正文，--format json 输出与 --out 相同的复用凭据。保留按保存号及现行稿回读。

定长短剧用 --target-ms 与 --trial-ms 核对实际试读差额。目标随本集草稿独立保存，修订沿用，明确 --clear-target 撤销。读数按正文摘要复用。检查 targetMs、reviewHint、两向差额、无试读和取消后重放。检查 `creativeBasis.draftTrial`、续集不因纯计时变更待核、改词后不套旧读数、ZIP 不带计时记录。保存已核对只确认写入与回读，重试核验原回执。--review-from 在指定保存号读取选定区间的 notesJSON，--tail-from 使用实际成稿集号。核对 paceWindow.episodes、发声范围与序列、逐集字幕最多场 peakScene 与最密场 denseScene、最长块、场次预算和分范围试读覆盖。对照短场在两组前八名中独立入选、同场合并、预算缺失与精度、出场称谓去重、missingCastScenes 和 read --review-from 配合 --keys 的逐集出场表。用同段多块、不同来源同名、仅读选区及选稿重排核对 reusedSources 与实际直引及汇总 links 一致。检查缺稿和无效稿不产生区间统计，临时读数和过期记录不混入，重排保留原集号，字幕并列及八集截断，静默戏、目标换算和交付字节不受影响。TestMaintenanceProjectOptions 核查项目脚本选项的操作指引和回归引用。

- 实现 `.agents/skills/story-project/SKILL.md` `.agents/skills/story-workflow/SKILL.md` `internal/skill/materials.go` `internal/skill/context.go` `internal/skill/draft.go` `internal/skill/assemble.go` `internal/skill/review.go` `internal/skill/pace.go` `internal/skill/episode.go` `internal/skill/timing.go` `internal/skill/prepare.go` `internal/studio/planning.go` `internal/skill/rebind.go` `internal/outfile/path.go` `internal/studio/note_sections.go` `internal/studio/note_review.go`
- 说明 `README.md` `design/headless/project-skill.md` `.agents/skills/story-project/references/workflows.md` `.agents/skills/story-project/references/creative.md` `.agents/skills/story-project/references/episodes.md` `.agents/skills/story-project/references/operations.md` `.agents/skills/story-project/references/cli.md` `design/headless/continuous-creation.md` `MEMO.md` `AGENTS.md` `design/headless/manual/creation.md` `design/headless/agent-workflow-checklist.md` `.agents/skills/story-project/references/workspace.md` `.agents/skills/story-project/references/intake.md` `design/headless/management.md`
- 验证 `tests/custom_workflows.py` `tests/skill_adapter.py` `tests/reference/__init__.py` `tests/reference/episode.py` `tests/reference/episode_timing.py` `tests/reference/prepare.py` `internal/skill/cli_test.go` `internal/skill/draft_test.go` `tests/agent_workflow.py` `tests/agent_workflow_edges.py` `tests/agent_scale.py` `tests/agent_io.py` `tests/planning.py` `tests/review_trial.py` `tests/original_episodes.py` `tests/agent_receipts.py` `tests/agent_pacing.py` `tests/agent_session.py` `tests/creative.py` `cmd/studio/maintenance_test.go` `tests/note_sections.py` `internal/studio/note_sections_test.go`

### 编剧、导演与交稿转换

按[独立创作工作流](#独立创作工作流)检查阶段边界。只委托审阅分镜时，允许逐镜核对，但不要求先交重拆稿。

编剧按问题选用包内方法，核对改编、场次与对白示例、容量与修订、风格策略的入口。单独指定一场戏时，检查没有强制追加规划、前情或整稿。对照正文已写明的人物特征和未揭晓的身份，核对前者可从具体场或块取证，后者按授权另存并随改稿更新，避免泄露到正文或资产卡。换人续写时，不提供上轮对话，核对接手者能否从获准资料定位稿件版本和关键场次，准确承接人物知情范围、伏笔、跨集约束和未决项，无需通读全部前文。单包检查须拒绝缺失的参考资料和对工作流包或定义文件的依赖。单独安装时核对包内链接、默认提示、受限简报与普通剧本交付，手工试写一部此前未准备好成稿的短篇。受管项目由管理方按当前阶段提供交接约定，另核对无规划或无前情交稿、逐集和整稿格式、角色选择与定长复核。
剧本和分镜共用严格 JSON 解码。复验 BOM、嵌套重复键、非有限数、精确和不可表示的毫秒，失败不生成待提交文件。

导演可只用普通剧本或片段。单包检查默认提示、许可和包内调度参考，移除参考或引入项目命令应失败。复核独立画面、连续运镜、跨镜声音、邻镜接戏和原镜边界。受管项目由管理方重新检出已采用的单集，核对独立试拆稿与正式依据。内置与外接导演共用单场或多场输入。用不填场镜短名的最小示例、13 镜样例和演示转换器交回，核对实际台词、缺项和原句复核。

用已存在的输出验证 PREPARE_IO、旧文件时间和内容不变，再换路径重试。对读相似台词的实际后果。用同句异果和换景同果作对照，复核相邻集回读与延后兑现。检查非法声音项的字段路径，核对 prepare 失败的 JSON、显式目标差额、极短镜和跨镜台词的原文及字数。

剧本和分镜分别交付。管理方保存剧本后重新检出指定集才转交导演。检查原文选区、局部标识、取材映射、草稿转换、逐镜试读、逐场串读和随稿笔记。`studio --skill demo` 演示转换器和样例遵循同一协议，转换时不根据正文填写镜长。角色改名时同步检查 `agents/openai.yaml` 的调用提示和角色选择器。

分集估算事件容量，回读时核对移集与收尾。`internal/skill/timing.go` 为交稿和换版提供字数、镜长和显式目标统计。双方按 `voicedShots`、`estimatedShots`、`knownDurationMs`、缺项后的起止与完整稿的 `differenceMs` 对读。`--short-drama` 的逐集复盘见[项目管理与连续创作](#项目管理与连续创作)。独立准备报告保留发声均值或画面同文。复核气味和内心判断有没有声画依据、屏幕文字与同场对白能否兼顾，重复泛称不直接判为同一人。分镜对照实际发声总量，不按人名分类。用单集静默、多人抢话、自然拆句、缺镜长、缺稿和历史回读验证。旧语速开关须拒绝。编剧核对整集，导演和管理方按分镜交接逐镜试读并逐场对照。

交稿和 `studio --skill rebind` 换版复用核心的秒转毫秒、字数和时间轴统计。分镜准备、指定分镜回读与换版预览用 `--shot-trial-ms` 按镜头短名核对含停顿的本次实测。检查多处断句、连续标点、省略号、接话的 `pauseMarks` 与 `pauseReview`，未测不推算时长。检查整集达标时单镜仍提示超时、缺镜长无差额、插镜重排后 `shotTrialDifferenceMs` 对应正确、重复或无效短名拒绝、请求和作品不带实测。

- 实现 `.agents/skills/novel-to-screenplay/SKILL.md` `.agents/skills/novel-to-screenplay/agents/openai.yaml` `.agents/skills/screenplay-to-storyboard/SKILL.md` `.agents/skills/screenplay-to-storyboard/agents/openai.yaml` `.agents/skills/demo-novel-to-screenplay/SKILL.md` `internal/skill/prepare.go` `internal/skill/script.go` `internal/skill/board.go` `internal/skill/timing.go` `internal/skill/demo.go` `internal/skill/input.go` `.agents/skills/demo-screenplay-to-storyboard/SKILL.md` `examples/creative/script.draft.json` `examples/creative/board.draft.json`
- 说明 `.agents/skills/novel-to-screenplay/NOTICE.md` `.agents/skills/novel-to-screenplay/strategies/hongguo.md` `.agents/skills/novel-to-screenplay/references/adapt.md` `.agents/skills/novel-to-screenplay/references/revision.md` `.agents/skills/screenplay-to-storyboard/NOTICE.md` `.agents/skills/screenplay-to-storyboard/references/direct.md` `.agents/skills/story-project/references/screenplay.md` `.agents/skills/story-project/references/storyboard.md` `design/headless/drama-skills.md` `.agents/skills/story-project/references/episodes.md`
- 验证 `tests/standalone_skills.py` `tests/creative.py` `tests/agent_workflow_edges.py` `cmd/studio/demo_test.go` `tests/original_episodes.py` `tests/agent_pacing.py` `tests/storyboard_v2.py` `tests/consistency.py`

### 创作 Skill 独立适配

适配器只在改造或升级时使用。单独复制适配器和渡口编剧样例，各自检查入口、界面提示与相对引用。只保留原件中已选的创作方法和必要资料，检查固定读写、混合交稿、脚本及显式调用限制。用空目录核对单包不能依赖项目管理或命令，副本不能要求再加载适配器。安装在受管副本旁也不应自动进入角色候选。

用合成材料验收一项设计和一段正文，检查获准的 `free/` 范围、同稿可读、旧稿保留和缺项补做。确认实际文件与创作方法，静态检查不能代替这一步。注册项目角色另按下节覆盖直接交稿和用户选择。

- 实现 `.agents/skills/studio-adapter/SKILL.md` `.agents/skills/studio-adapter/agents/openai.yaml` `.agents/skills/studio-adapter/references/creator.md` `.agents/skills/story-workflow/SKILL.md` `examples/creative/ferry/SKILL.md` `examples/creative/ferry/references/style.md` `examples/creative/ferry-author/SKILL.md` `examples/creative/ferry-author/agents/openai.yaml` `examples/creative/ferry-author/references/style.md`
- 说明 `AGENTS.md` `README.md` `design/headless/manual/creation.md` `design/headless/drama-skills.md` `design/headless/project-skill.md` `.agents/skills/story-project/SKILL.md` `.agents/skills/story-project/references/adapter.md`
- 验证 `tests/standalone_skills.py` `tests/skill_adapter.py` `cmd/studio/maintenance_test.go`

### 外部 Skill 接入与选择

明确注册受管角色时通过 `studio --skill` 调用本地工具。新增入口时登记帮助、手册和用例，核对无 Python 的 PATH、文件拒绝覆盖与非法参数。仅编剧和导演可替换。适配器等保留名称不可选。核对角色元数据、保留原件、按交付物制作副本、引用文件、明确点名限制、作品选择记忆和回退。接入副本按实际授权单独验收，不扫描或执行作品中的代码。

- 实现 `.agents/skills/studio-adapter/SKILL.md` `.agents/skills/studio-adapter/agents/openai.yaml` `internal/skill/cli.go` `internal/skill/adapt.go` `internal/skill/roles.go` `internal/skill/choose.go` `cmd/studio/main.go` `cmd/studio/help.go` `examples/creative/ferry/SKILL.md` `examples/creative/ferry/references/style.md`
- 说明 `design/headless/project-skill.md` `.agents/skills/story-project/references/creative.md` `.agents/skills/story-project/references/adapter.md` `README.md`
- 验证 `internal/skill/cli_test.go` `tests/skill_adapter.py` `tests/creative.py`

### 分镜换版、画面和声音

换版保留显式笔记版本并提示过期项。换场与重排共用保存和回读的位置比较。

对照旧文、新文和原有镜头，手工确认以 `links` 登记。改发声者或实词应复核原关联，单改表演说明保留确认。覆盖七种画面、占位、同镜多人、跨镜拼句和依据变化。

改剧本块、镜头画面或声音时核对两条读取路径。`shot_review.go` 供写入、回读和交付汇总结构缺项与已填镜长。`shot_match.go` 的场次匹配同时供写入摘要和回读使用，只有 `shot-context` 和换版预览按稿定位原句，手工关系和唯一位置按 `cue` 读取。重复、改写或未命中时保留双方原文，不造引用、候选、缺词或超时提醒。验证漏整句、重播、倒序、正常拆句和跨块声桥不改变原文及缺项数。换版由 boardBasis 核对整板原检出。先按全部原 ID 重排，再按场次锚点插镜。核对跨场变化、真实新镜身份、空场、保护、遗漏与重复拒绝。分批 locate 验证 999、1000、1001 镜，定位期间上游变化时拒绝旧请求。换版仍需显式指定新依据，核对 `scriptChanges`、原稿回读、整批修订、保护与候选。资产登记与用途审计另行核对。

- 实现 `internal/studio/picture.go` `internal/studio/rebind_edit.go` `internal/studio/shot_review.go` `internal/skill/rebind.go` `internal/outfile/path.go` `internal/studio/render.go` `internal/studio/shot_match.go` `internal/studio/layout.go`
- 说明 `.agents/skills/story-project/references/rebind.md` `design/headless/shot-audio.md` `design/headless/management.md` `design/headless/formats.md`
- 验证 `internal/studio/storyboard_v2_test.go` `internal/studio/rebind_edit_test.go` `tests/rebind_layout.py` `internal/studio/shot_review_test.go` `internal/studio/shot_context_test.go` `internal/studio/rebind_protection_test.go` `internal/studio/delivery_test.go` `tests/agent_workflow_edges.py` `tests/storyboard_v2.py` `tests/consistency.py` `internal/studio/layout_test.go` `tests/agent_pacing.py` `tests/multiround.py`

### 通用类型与资产

类型定义、实例、数据投影和引用授权影响通用查询、局部保存和 HTTP。验证中文等顶层字段按原键精确过滤、类型发布约束、保留字段、精确数字、定义与实例同批提交、反查和越权。制作资产还要检查下两项。

- read `types` `assets`
- 实现 `internal/studio/assets.go` `internal/studio/language_model.go` `examples/assets/seed.json`
- 说明 `design/headless/asset-runtime.md` `design/headless/language.md`
- 验证 `internal/studio/assets_test.go` `internal/studio/language_test.go` `cmd/studio/serve_test.go`

### 独立资产提取与美术设计

按[独立创作工作流](#独立创作工作流)检查阶段边界。只委托设计一件道具时，可核对相关人物和场景，无需先交全套资产清单。

资产提取只需一个包。检查普通材料、现有设定、提取清单、别名与造型匹配，再按委托核对画风和三类设计。只提取不补设，只有剧本不认定现场可见。单包检查参考资料、调用提示和先提取后设计的顺序，去掉设计参考、插入库内命令或依赖相邻 Skill 时应被拦下。项目特有的读取、批次、选稿审核和保存由管理方按下面两项验证。

- 实现 `.agents/skills/asset-extraction/SKILL.md` `.agents/skills/asset-extraction/agents/openai.yaml` `.agents/skills/asset-extraction/references/extraction.md` `.agents/skills/asset-extraction/references/matching.md` `.agents/skills/asset-extraction/references/art-direction.md` `.agents/skills/asset-extraction/references/character.md` `.agents/skills/asset-extraction/references/prop.md` `.agents/skills/asset-extraction/references/scene.md` `.agents/skills/asset-extraction/references/review.md`
- 说明 `AGENTS.md` `README.md` `design/headless/manual/creation.md` `design/headless/asset-extraction.md` `design/headless/project-skill.md` `.agents/skills/story-workflow/SKILL.md` `.agents/skills/story-project/SKILL.md` `.agents/skills/story-project/references/assets.md`
- 验证 `tests/standalone_skills.py` `tests/skill_adapter.py` `tests/tracked_workspace.py` `cmd/studio/maintenance_test.go`

### 制作资产查询与逐镜选用

整季按计划中的分镜 ID 批量取各稿实际依据。词面提及独立于登记，复查未登记镜头与已登记镜头。

提及以每镜的画面或台词正文为准，补登无关用途不应改变提及数。

对照 `outline` 中实际画面段、发声者与场次。验证省略起幅、同名场、画外音、仅在备注提名、仅时长变化及换声后版本待核。

只查询 V4。选稿先核登记与有效版本影响，零镜不可报齐全。发声差异、可选的 `--text` 文字对照、同名和名单分开验证。只改别名、镜长或未使用的声画分组时保留旧引用，核对来源计数、单镜、整卡、历史选稿和摘要一致。

核对新卡类型、历史查询和用途提示。全库审计与选稿疑点的操作提示仅在 Agent 视图显示，保留完整 JSON。

同一次查询固定保存号并取完分页。asset uses --batch 按原序逐项与单查对照，检查多页、多稿、选稿历史、角色混用、部分非法和派生路径。asset overview --summary 对照目录及画风。检查总体风格、角色、道具、场景、别名、派生与组合、绑定时与当前版本、去重和漏登。内部派生理由不能混入公开交付。更新查询时核对 Skill 里的选择方法和引用手册。新增子操作同步 `internal/asset/library.go` 的 `Run` 分发和 `tests/asset_extraction.py` 的帮助检查，另实测调用结果和拒绝条件。 按集 ID 去重。对照画面、动作、声音、名单和角色用途，限定范围和样本上限。同名、名单与词面命中只提供查阅线索。 asset audit、asset uses 用 --selection-file 复用 ZIP 预览，按原保存号和入选稿计数。核对主空间提示、缺稿、未登记、无效绑定和后续修订。

asset compare 单卡与 --all 均可接 --selection-file，选稿 audit 同时给出 accuracy。单卡 --text 对照 mention 的逐镜去重和画面、对白、现场、屏内、发声的独立口径。逐稿只展开一次原依据，区分登记状态、版本待核和名称匹配疑点。测试派生、重名、屏内、发声、仅提及、未选稿、补登与旧预览。Agent 示例有上限，完整 JSON 供逐项核对。

- read `asset` `asset overview` `asset boards` `asset find` `asset read` `asset show` `asset why` `asset resolve` `asset shot` `asset uses` `asset compare` `asset audit`
- 实现 `cmd/studio/scripts/asset.json` `internal/asset/library.go` `internal/asset/fold.go` `internal/asset/graph.go` `internal/asset/review.go` `internal/asset/uses.go` `internal/asset/compare.go` `internal/asset/audit.go` `.agents/skills/asset-extraction/SKILL.md` `.agents/skills/story-project/references/assets.md` `internal/studio/shot_context.go` `cmd/studio/main.go` `cmd/studio/script.go` `internal/studio/delivery.go`
- 说明 `design/headless/manual/assets.md` `design/headless/manual/query.md` `design/headless/manual/asset-cards.md` `design/headless/asset-extraction.md` `design/headless/manual/export.md`
- 验证 `internal/asset/library_test.go` `tests/asset_extraction.py` `tests/asset_boundaries.py` `cmd/studio/commands_test.go` `tests/skill_adapter.py` `tests/agent_batch.py` `tests/agent_receipts.py` `tests/agent_accuracy.py` `tests/storyboard_v2.py` `tests/consistency.py` `tests/query_cost.py`

### 资产登记和整卡修订

底稿只负责它能表达的引用，附加引用按目标、类型、版本和摘要保留。核对原样零变更、单改外观、旧版与交付包。

合批与拆批核对相同结果。验证匿名来电、无声人物、无空间或并列空间、未知空间、不同来源和私有笔记变化。无效 evidence 和无卡 voice 标出数组位置。验证同批建卡、只闻其声和跨稿路径。

生成计划只读。验证内联 JSON、坏文件与缺文件的 /file 错误，不回显输入或系统异常。批次模板、类型定义、整卡保留字段和引用须一致。核对 `at`、项目、镜头、卡片摘要、用途、依据与理由。持锁后重读、预览、提交、回读和审计，检查旧卡片及绑定版本仍可追溯。 多稿 assignments 同一批原子保存，避免为单卡变动捏造镜头。补查跨页和错误时无部分写入。 脚本取编辑计划显式选择 JSON。跨稿无效版本须整批拒绝，核对重放。

重复短名、缺失来源和已登记绑定摘要的提示必须指向实际取值位置。asset read 和 asset shot 的 --for-plan 可带回当前卡片或绑定、依据和摘要，保留显式请求号、来源复核与版本校验，验证多层派生、未登记镜头的原依据与旧绑定不会被静默升级。

- read `asset plan`
- 实现 `cmd/studio/scripts/asset.json` `internal/asset/plan.go` `internal/asset/schemas.json` `internal/asset/library.go` `internal/asset/graph.go` `.agents/skills/asset-extraction/SKILL.md` `.agents/skills/story-project/references/assets.md`
- 说明 `design/headless/manual/asset-plan.md` `design/headless/manual/asset-cards.md` `design/headless/manual/practice.md` `design/headless/asset-extraction.md`
- 验证 `internal/asset/library_test.go` `tests/asset_extraction.py` `tests/command_registry.py` `tests/agent_batch.py` `tests/agent_receipts.py` `tests/agent_accuracy.py` `tests/consistency.py`

### 角色素体与声音样本

按[媒体资产管理](headless/media-assets.md)在独立临时作品中验证。候选归基础角色，素体和录音分别单选。核对内容解码、摘要去重、写锁、预览变更、重复请求、中断恢复与备份。原件和候选同时生效，拒绝手改同步。选用换版不改文字卡，复核只列实际引用旧选用的记录。按逐镜登记的 visible 和 screen 及固定的派生链去重。分清未上传、未选用、原件缺失和内容异常，不影响其他范围。公开 HTTP、普通编辑和导出不得泄露候选。

- read `media-list` `media-read` `media-check`
- write `media-upload` `media-select`
- 实现 `internal/studio/media.go` `internal/studio/media_write.go` `internal/studio/media_check.go` `internal/studio/media_format.go` `internal/asset/v4/id.go` `internal/asset/library.go` `internal/studio/options.go` `internal/studio/store.go` `internal/studio/query.go` `internal/studio/ledger.go` `internal/studio/files.go` `internal/studio/objects.go` `internal/studio/language.go` `internal/studio/write.go` `internal/studio/restore.go` `internal/studio/snapshot.go` `cmd/studio/commands.go` `cmd/studio/main.go` `cmd/studio/view.go` `cmd/studio/serve.go` `go.mod` `go.sum` `vendor/modules.txt`
- 说明 `README.md` `design/headless/media-assets.md` `design/headless/commands.md` `design/headless/asset-extraction.md` `design/headless/manual/asset-cards.md` `design/headless/storage.md` `design/development/storage.md` `design/development/build.md` `.agents/skills/story-project/references/assets.md`
- 验证 `internal/studio/media_format_test.go` `tests/media_assets.py` `cmd/studio/commands_test.go` `cmd/studio/serve_test.go` `tests/distribution_package.py`

### 单项导出、打包与签发

单件与整季以选稿时的集序编号，依据集号有变须提示。缺稿、零镜或缺时长时只汇总已知镜长。对比同一选稿的警告、清单和附件正文。

`text` 输出逐镜文字稿。检查未估镜长及之后的起止留空，JSON 保留场序和听到的原话。所有格式复用相同选稿、警告与签发原件。

单项渲染和 ZIP 共用固定依据。核对原件、逐集选稿、对话与时长、被引用笔记和媒体、警告、清单、目标拒绝覆盖。核对 `render.go` 的 Markdown 和九列 CSV、`interchange.go` 的 shotlist 和 ZIP 内十八列 CSV，分别断言表头与行。下载凭据只允许导出。签发要确认，修改现稿后仍能取回原字节。 整季预览和导出沿用同一时点与稿件，用 editHead 拒绝从备份分叉的同号异稿。核对预览索引的 `reviewCount`、有结构缺项时的 `review`、HTTP 参数边界、默认目录和重名保护。 与资产核查共用选稿文件校验，拒绝选集索引与入选稿不符。内部用料明细不进入 ZIP。

剧本包默认不附小说或全库资产笔记。按 `novelId` 和 `includeAssetNotes` 选附件，核对待选和已选小说、`noteCounts` 分列与跨稿去重、引用更新后的回执和清单脱敏。用零到两本参考书、同库两稿、同笔记异版本、历史选稿及篡改附件参数回归，单本归档保留导入字节。核对 CLI、下载页、HTTP 和资产核查复用的选稿条件。

用两集 17 镜核对换词、原人工关联保留和主动撤销、共享来源、仅改别名与实改外观的差异。用 121 镜对照全名、明确别名、同名和泛称，核对完整发声者与名单、纯文字查询、旧预览及当前引用范围。按预览核查用途时沿用原保存点和分镜依据，选稿仍需显式消歧。仅委托文字稿时不要求资产齐全。

- read `export` `released`
- write `release`
- 实现 `internal/studio/render.go` `internal/studio/interchange.go` `internal/studio/delivery.go` `internal/studio/delivery_selection.go` `internal/studio/noterefs.go` `internal/studio/keys.go` `internal/studio/release.go` `cmd/studio/download.go` `cmd/studio/export.html` `cmd/studio/main.go` `cmd/studio/view.go` `internal/studio/options.go`
- 说明 `design/headless/delivery.md` `design/headless/parameters.md` `.agents/skills/story-project/references/operations.md` `design/headless/manual/export.md` `.agents/skills/story-project/references/cli.md` `design/headless/management.md` `design/headless/manual/assets.md`
- 验证 `internal/studio/delivery_test.go` `internal/studio/delivery_scope_test.go` `internal/studio/release_test.go` `cmd/studio/download_test.go` `tests/delivery.py` `internal/studio/agent_workflow_test.go` `tests/agent_batch.py` `tests/agent_receipts.py` `tests/agent_accuracy.py` `tests/storyboard_v2.py` `tests/consistency.py` `internal/studio/layout_test.go` `tests/agent_pacing.py` `tests/multiround.py`

## 历史、存储与服务

### 业务修订与恢复

恢复预览和确认都暂存实际新修订，核对写入数量、镜长、保护和溢出。

区分对象版本、业务保存号、对象定稿和项目快照。对比单项和子树，恢复字段、顺序或整树时先预览，确认后新增修订。检查旧预览失效、受保护内容、引用和非目标对象不变。通用资产字段筛选与单字段恢复使用相同顶层键，覆盖中文、点号、连字符和同名片段，检查历史字节与当前其他字段。

- read `history` `diff`
- write `restore`
- 实现 `internal/studio/restore.go` `internal/studio/assets.go` `internal/studio/catalog.go` `internal/studio/schema/history.json` `internal/studio/query.go` `internal/studio/write_summary.go`
- 说明 `design/headless/content-api.md` `design/headless/manual/restore.md` `design/headless/management.md`
- 验证 `internal/studio/management_test.go` `internal/studio/assets_test.go` `internal/studio/catalog_test.go` `internal/studio/studio_test.go` `tests/command_registry.py` `tests/management.py` `tests/consistency.py`

### 对象定稿

管理方核对依赖、覆盖成员、版本前提和理由。独立保存定稿事件，核对 `formalVersion` 在查询、取材、历史、恢复、导出和备份中的含义。审批 HTTP 入口另有开关。 confirmFields 提醒带回三项版本前提。confirmInput 只带回目标、版本、预览号及依赖选择，禁止预填确认、理由、身份或请求号。验证过期预览、角色权限和重试。

- read `formal-versions` `formal-diff`
- write `finalize`
- 实现 `internal/studio/formal.go` `internal/studio/formal_query.go` `internal/studio/ledger.go`
- 说明 `design/headless/formal-versions.md` `design/headless/manual/restore.md` `.agents/skills/story-project/references/operations.md`
- 验证 `internal/studio/formal_test.go` `cmd/studio/formal_test.go` `tests/formal_recovery.py`

### 手改、文件与同步

检查登记文件、媒体、未确认变更和损坏内容。区分磁盘与已保存读取。核对路径选择、仅排版变化、确认期间外改、手改保护、受管目录和状态提示。 整包预览切换子集时必须按相同 paths 重新预览。 保护错误按文件列出受阻路径和其余待预览路径。同文件不得部分确认。

- read `status`
- write `sync`
- manage `track`
- 实现 `internal/studio/files.go` `internal/studio/snapshot.go` `internal/studio/assets.go` `internal/studio/restore.go` `internal/studio/write_summary.go`
- 说明 `design/headless/storage.md` `design/headless/asset-runtime.md` `design/headless/management.md`
- 验证 `internal/studio/docdb_test.go` `internal/studio/management_test.go` `internal/studio/assets_test.go` `tests/management.py`

### 工作稿、影响和证据

区分可达关系、直接取材变化和文本命中。检查引用边去重、分集定位、旧证据、未确认目标、缺失诊断和不完整结果。变更引用或对象层级时联查交接和换版。 分集统计按集 ID 和镜头分别计数，页级统计和草稿样本必须计入 DocDB 字节预算。草稿复核在当前内部区单列，不改变引用变化总数。对照按节采用的待核集数与 memory 分页结果。

- read `live` `graph` `impact` `evidence`
- 实现 `internal/studio/snapshot.go` `internal/studio/impact_episode.go` `internal/studio/noterefs.go` `internal/studio/planning.go`
- 说明 `design/headless/storage.md` `design/headless/manual/sources.md` `design/headless/management.md` `design/headless/manual/query.md`
- 验证 `internal/studio/docdb_test.go` `internal/studio/impact_episode_test.go` `internal/studio/noterefs_test.go` `tests/asset_extraction.py` `tests/agent_io.py` `tests/planning.py` `tests/note_sections.py`

### 项目快照与审查

核验完整差异及取材影响。带审查令牌翻完每页后由管理方持锁确认，文件或基线变动须重新审查。快照保留已有定稿。测试范围过滤、Git 版本回读和审查失效。 review 标出正式基线与业务保存区间，project-diff 标签列本页文件与对象数。检查审查后再次保存、令牌失效和翻页，返回数量不能代替内容审核。

- read `versions` `tree-history` `project-diff` `review`
- manage `snapshot`
- 实现 `internal/studio/snapshot.go` `internal/studio/ledger.go` `cmd/studio/view.go`
- 说明 `design/headless/storage.md` `design/headless/management.md`
- 验证 `internal/studio/agent_test.go` `internal/studio/assets_test.go` `internal/studio/formal_test.go` `internal/studio/finder_test.go` `tests/docdb_integrity.py` `tests/agent_receipts.py`

### 事务、完整性与灾后恢复

Headless 格式 6 保存场次边界、镜头正文和整数毫秒。旧开发格式拒绝原地打开或恢复，保留原目录。当前格式按原流程检验修订、快照、定稿及签发。

项目头、事件链、对象证据、附件和 Git 历史须可一并独立打开。核对格式拒绝、缓存失效、文件摘要、事务重放、冲突保留和回执。备份需排除锁并校验，禁止覆盖目标。修改底层时联查 DocDB 客户端。

- read `check`
- manage `backup` `rebuild` `recover`
- 实现 `internal/studio/store.go` `internal/studio/ledger.go` `internal/studio/files.go` `internal/studio/backup.go` `internal/studio/snapshot.go`
- 说明 `design/headless/storage.md` `design/headless/management.md` `design/development/storage.md`
- 验证 `internal/studio/management_test.go` `internal/studio/docdb_test.go` `internal/studio/finder_test.go` `tests/docdb_integrity.py` `tests/formal_recovery.py`

### 本机 HTTP 与下载

公开查询按各自白名单核对参数和返回范围。检查 `POST /v1/query` 的 `QueryPublic`。写入分两路验证，`POST /v1/save` 走 `SavePublic`，资产 PUT 和对象 PATCH 转为 `submit` 走 `Run`。另查写锁、定稿与下载。核对来源、令牌、请求体限制、状态码、公开 ID、跨区隔离与拒绝路径。CLI 新能力默认不扩大 HTTP 授权。

- manage `serve`
- HTTP `assets` `types` `changes` `objects` `lock` `renew` `unlock` `query` `save` `export` `finalize`
- GET `catalog includeFormal formalVersion target parent kind type at version offset limit`
- GET `history formalVersion target scope after at offset limit` `diff target from to at`
- GET `refs formalVersion target version at offset limit` `schema format`
- GET `formal-versions target at offset limit` `formal-diff target from to at offset limit`
- 实现 `cmd/studio/serve.go` `cmd/studio/download.go` `cmd/studio/export.html` `internal/studio/catalog.go` `internal/studio/language.go` `internal/studio/save.go`
- 说明 `design/headless/content-api.md` `design/headless/asset-runtime.md` `design/headless/management.md` `design/headless/formal-versions.md` `design/headless/language.md`
- 验证 `cmd/studio/serve_test.go` `cmd/studio/language_test.go` `cmd/studio/formal_test.go` `cmd/studio/catalog_test.go` `cmd/studio/download_test.go` `tests/management.py` `tests/studio_language.py`

### DocDB 内嵌库与独立客户端

共享库源码以 `EMBEDDED.sha256` 为清单，改动时逐文件复核并更新对应摘要，保留上游基线，核对模块、vendor、两个二进制和离线构建。读请求与 `--all exec` 权限分开，验证查询、保存、会话、分页、输出和配置恢复。只在独立临时库测试 DocDB 写操作。

- DocDB `help` `version` `init` `demo` `exec` `query` `stream` `get` `stats` `search` `context` `refs` `basis` `diff` `diff-fields` `status` `refresh` `rebuild` `check` `session` `revision` `save` `receipt` `recover` `raw` `history` `versions` `review` `commit` `restore` `restore-fields` `repair-config`
- 实现 `cmd/docdb/main.go` `cmd/docdb/output.go` `cmd/docdb/owner.go` `third_party/docdb/EMBEDDED.sha256` `third_party/docdb/UPSTREAM.sha256` `go.mod` `go.sum` `vendor/modules.txt`
- 说明 `design/docdb/language.md` `design/docdb/write.md` `design/docdb/output.md` `design/headless/storage.md` `third_party/docdb/OPERATIONS.md` `third_party/docdb/README.md`
- 验证 `cmd/docdb/main_test.go` `cmd/docdb/owner_test.go` `cmd/docdb/output_test.go` `third_party/docdb/request_test.go` `third_party/docdb/save_request_test.go` `third_party/docdb/recovery_test.go` `tests/docdb_integrity.py`

### 单 Skill 安装包

只发布一个入口。构建时从受信清单组装，校验包内引用和工作流原始字节。仅构建 macOS 与 Linux 的 amd64、arm64，检查 Windows 目标在编译前拒绝。解压到临时路径，脱离仓库检查内置角色、执行权限与作品定位。入口模板的链接相对成品，交给构建程序检查。用重复入口和断链作反例。

从带空格的安装路径生成编剧和导演副本，在暂存与复制到扩展目录后分别核对交接链接。检查成品示例从包外执行，ZIP 默认输出、显式路径和目录别名都不能写入安装包，指定包外路径仍可交付。

- 实现 `distribution/build.py` `distribution/story-studio/SKILL.md.in` `distribution/story-studio/agents/openai.yaml` `internal/skill/choose.go` `internal/skill/adapt.go` `cmd/studio/main.go` `internal/outfile/path.go`
- 说明 `design/development/build.md` `README.md` `design/headless/manual/export.md` `.agents/skills/story-project/references/adapter.md`
- 验证 `tests/distribution_package.py` `tests/work_location.py` `tests/standalone_skills.py` `tests/skill_adapter.py` `tests/delivery.py` `cmd/studio/maintenance_test.go`

### 性能、回归工具和本清单

检查范围含 tests。新增独立脚本须进维护清单并由回归入口自动发现。辅助脚本需明确排除。验证漏入口、额外运行模式、禁用断言和下游失败。

共享验收助手变更要复查所有调用脚本。核对本次新建镜头和空场的临时短名，同时验证旧名、手填短名、镜号、问题和时长不一致时测试仍能失败。可选测量只读测试样本。改本页结构时同步检查解析、入口链接和本页说明，在临时副本中分别试漏登记、失效文档及无关改动。增加源码目录或新种类的入口时扩展发现范围。

- 实现 `tests/docdb_common.py` `tests/agent_tokens.cjs` `tests/studio_tokens.cjs` `tests/docdb_tokens.cjs` `cmd/studio/maintenance_test.go` `tests/regress.py`
- 说明 `design/development/workflow.md` `design/development/architecture.md` `design/development/storage.md` `design/development/build.md` `AGENTS.md` `README.md` `design/headless/cli-agent-findings.md`
- 验证 `cmd/studio/maintenance_test.go` `internal/studio/bench_test.go` `tests/agent_scale.py` `tests/agent_io.py` `tests/regression_plan.py` `tests/consistency.py` `tests/agent_batch.py` `tests/query_cost.py` `tests/multiround.py`
