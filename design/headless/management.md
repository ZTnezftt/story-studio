# StoryStudio 管理 CLI 使用指南

本版面向本机项目。DocDB 从文件管理正文、取材依据、回执和候选。正式版本由本地 Git 保存。程序不会判断剧情是否需要传播修改。

[Studio 操作指南](language.md)介绍字段发现、工作稿和历史统计、引用取材、带 `ifMatch` 的批量更新及 Agent 标签输出。下面的工作流覆盖完整产物、候选和管理操作。

## 先试一次

`export`、`release`、`impact`、`graph`、`refs`、`search`、`history`、`changes`、`change-summary`、`batch-refs` 和 `shot-context` 会拒绝未知的顶层选项和错误类型。`serve` 只接受整数 `port` 和布尔选项 `watch`、`allowFinalize`，在监听前检查。停止服务不释放写会话，退出前主动解锁。`watch` 在外部改动进入待确认状态和恢复正常时都会提示。

`impact`、`graph` 翻页用 `next` 传给 `cursor`，保留其余参数。行数与字节预算同时生效，以 `hasMore` 判断是否读完。`refs` 带 `id` 查图时用 `next` 和 `cursor`，`next:null` 表示结束。带 `target` 查采用版本时，和 `search`、`history` 一样用 `nextOffset` 和 `offset`。此时 `version` 取非负整数，省略或填 0 查询当前版本和所有版本的使用者。

从程序目录运行。空白作品用 `bin/studio "$P" init '{"title":"作品名"}'`。下面的演示用另一个新目录生成独立作品，已有目录中的作品不会被重置。

```sh
P=./projects/first-managed
bin/studio "$P" demo
bin/studio "$P" handoff
bin/studio "$P" brief '{"limit":10}'
bin/studio "$P" catalog '{"kind":"storyboard"}'
```

`handoff` 一次汇总磁盘待确认文件、已保存内容、正式版本基线、引用变化和诊断，默认每组最多 3 条。传上次读完的 `after` 还会给出区间保存数与双区变更数。按 `expand` 展开相关命令。出现 `incomplete` 或截断标记时先核查详情。摘要含内部资料，不能直接交给公开前端，也不能当成已读进度或快照审查。详见[精简调用与完整回执](cli-agent-findings.md)。

核对最近修改的分镜时，从 `handoff` 的 `data.recentBoardHint` 看最近连续操作。按[分镜对照](manual/shot-context.md)用 `change-summary` 倒查恢复和修改边界，`shot-context` 读取每份分镜实际绑定的剧本和邻镜，`batch-refs` 批量复核指定版本。这三项只读业务保存记录，未纳入 HTTP 查询。

`brief` 返回项目、提交位置、锁持有者和过期时间、对象数量、最近修改、未处理候选及待确认文件。recent 和 open 默认各取 40 条，openCount 为全部未决数量。pendingFiles 表示待确认的外部文件，changedReferences 按直接使用者去重，diagnosticCount 汇总文档诊断。要完整补读，用 changes 的 workspace=both 和分页回执。

## 项目独占

短时、单笔、已核对的本地 `save`、`submit`、`import` 和[媒体](media-assets.md)的 `media-upload`、`media-select` 确认请求可以选[单次短锁](manual/save.md#已审查的单次保存) `--with-lock ACTOR`。如需在多个步骤间保持独占，在读创作依据之前领取写权限。下面的括号让凭据仅存在于当前子 Shell。外部创作工具只需要输入和产物格式，向无关进程传参时不要附带 STUDIO_SESSION。

```sh
(
  set -e
  STUDIO_SESSION=$(bin/studio "$P" lock '{"actor":"agent/editor","ttl":900}' --raw)
  export STUDIO_SESSION
  trap 'bin/studio "$P" unlock >/dev/null' EXIT
  bin/studio "$P" brief
  bin/studio "$P" renew
  bin/studio "$P" submit '{"mode":"edit","requestId":"memo-1","edits":[{"target":"workspace/decisions.md","base":0,"set":{"text":"保留旧版旁白，原因待确认。"}}]}'
)
bin/studio "$P" lock-status
```

- lock、renew 的 ttl 单位为秒，可设 1 到 3600，默认 900。续期从调用时重新计时。长任务要在到期前续期，不能依赖任意读操作延长锁。进程断开后锁保留到显式释放或到期。过期后重新领取并重读基准。没有强行抢占接口。
- lock 的 JSON 回执含 data.session。NDJSON 客户端可以给每次写请求传顶层 session。命令行推荐环境变量，避免凭据出现在参数或作品文件。不同进程若共享同一个凭据，系统会视为同一持有者。
- 内容写入都需要有效凭据与 requestId。actor 默认取当前持有者，显式传入时必须一致。init 与 demo 用于全新项目。backup、track、rebuild 可以在空闲时单独运行，已有持有者时也需要其凭据。snapshot 始终需要写会话。读取无需锁。
- 本机锁约束遵守本协议的调用方。actor 是本机声明的身份。持有项目文件写权限的用户、旧二进制或外部编辑器可以绕过 CLI。请统一使用新版客户端。
- 新领锁的 actor 不能带首尾空白或换行，最多 160 字节。身份按完整标签区分，历史记录不会合并。人同步的手改由该人续改，Agent 代同步的外部手改归 `human/files`。先核实授权，不能自动借用或切换身份。

Agent 直接阅读时在当前 Shell 设置 `export STUDIO_FORMAT=agent`，单次程序调用用 `--format json`。先看[写入摘要](manual/save.md#本次写入摘要)，同一成功回执无需再查。结果不明、交接或判断是否仍是现行版时再查保存记录。

## 修改与接手

读完整产物时，`read` 或 `checkout` 可用 `as` 指定匹配的格式，例如 `{"target":"单集ID","as":"screenplay/1"}`。保留返回的 `product` 和 `basis`。`save`、`submit`、`adopt`、`reject`、`release` 等保存请求可用 `reason` 记录本次决定，重试时保持原值。

| 交稿参数 | 适用范围 |
|---|---|
| `novelText`、`title`、`shortKeys` | 纯文本导入时 `novelFile` 展开为 `novelText`。按非空行分段，`shortKeys:true` 生成 c1、p1 等短名 |
| `originalText` | 同时导入结构化小说与 `novelFile` 时，CLI 把原件放在此字段。导入时核对段落和原件 |
| `inputPolicy`、`sourceBasis` | 新产物默认按 current 核对依据。明确沿用旧输入时可选 pinned，按 `sourceKeys` 核对选区时仅允许 current。准备工具提供的 sourceBasis 仍须与实际检出凭据一致 |
| `records`、`noteRefs` | 前者随稿保存[内部记录](drama-skills.md)。后者从产物引用工作区 Markdown，核对 owner、target 和版本。引用可能使笔记随包交付，先查[导出范围](delivery.md) |

简单改稿优先用 [get 和 save](language.md#局部保存)。需要检出、提交候选或切换依据时使用下方的 `preview` 和 `submit`。读取目标时同时保存版本和对象摘要。read 返回 data.object.version 与 data.hash。catalog 返回每一项的 version 和 hash。assets 中的通用资产也返回 hash。

```json
{
  "mode": "edit",
  "requestId": "line-23",
  "edits": [
    {"target": "对象ID", "base": 2, "baseHash": "本次读取的hash", "set": {"text": "修订后的台词"}}
  ]
}
```

把真实请求先交给 preview 再交给 submit。已有对象按 ID 编辑时，edit 和 candidate 都要提供 baseHash，新建对象使用 base=0。单次检出树内可用 `basisFile` 配合 `edits[].key`。系统从核验过的原始保存记录还原目标、版本和摘要。短名编辑不接受混合定位、重排和 pinned。遇到冲突时重读、比较和决定是否重新修改。不要给尚未核对的旧稿直接换上新摘要。同一 human/ 身份可以连续修订自己的手改，其他写入者需提候选并经明确采用。提交重试使用相同的请求号和内容。

同一个项目换 Agent 时，从 handoff、候选、历史和引用判断上下文。实际处理过的范围和创作决定可以记为 Markdown。无需固定交接文档。一个镜头变更不会自动改写剧本。要发现上游改动，按创作依据的 at 调用 history，设置 scope 为 tree。随后用 diff 和 refs 判断具体变化。

交接写明 `(after, through]`、已审集和镜头、候选及待处理项。`handoff` 指定 after 后可见所用规划和创作配置的修改摘要。`episode-context` 按剧本单集 ID 补充相关分镜的手改和候选。`number` 按集号提取编号规划和适用约束，`planLines` 若与编号范围不一致会返回 plan.issue。若 `changedSinceAfter` 为真请核对变更影响。用 `changes` 的 `workspace=both` 补读规划、内部笔记和未抽样的记录。`search` 区分大小写，默认查 `creative`，可选 `internal` 或 `both`。仅搜索已保存内容。

`proposal` 的 `target` 使用候选 ID。审阅时核对 `proposedBy`、`protectedTargets` 和相对查询保存点的 `conflicts`。冲突检查是提示，采用时还会核查基准、输入和外部文件。允许保留旧基准的候选。`adopt` 需要独立请求号、`candidate` 和 `confirm:true`，请用 `reason` 记录结论。处理后可查 `resolvedBy`、`resolvedAt`，管理方用 `workspace=both` 回看理由。受信任本机允许同一身份明确采用，项目另有复核要求时仍须遵循。

审阅会分别核对目标修订与声明的检出依据。两者可能指向同一对象的不同修订。沿用的引用笔记或候选附带的内部记录发生冲突时，公开视图只提示 `internal:true`，管理方用 `workspace=both` 查详情。`stale:true` 表示发现待处理的冲突，最终以采用时的重新核对为准。

编辑、换版和恢复预览分别用 `contentChanged` 表示字段或顺序变化，`referencesChanged` 表示引用或依据变化。两者均未变时 `metadataOnly` 为真。明确保存同值编辑仍会增加工作修订。恢复原文会保留中间修订，先前引用的版本仍可能过期。相同依据、成员、正文及引用不会重复生成正式版。

`episode-context` 用 `target` 指定已保存单集，或用 `number` 指定草稿集号。草稿查询传 `noPlan:true` 略过规划，不能同时传 plan 或 planLines。传 `noPrevious:true` 略过上集，不能同时传 previousEpisode。两者都只改变本次取材，不删除已有依据。草稿明确未用规划时 creativeBasis 带 noPlan，仍核对配置和实际输入。

`config`、`plan` 可指定内部配置和规划路径。`planLines` 是从 1 开始的首末行，包含两端。`textLimit` 限制摘录长度，默认 600，允许 1 到 10000。`changes` 设 `scan:false` 会略去待同步清单，需要完整交接时另查 `status`。

候选采用前先用 `proposal` 核对 `stale`，管理方用 `workspace:"both"` 查 `referenceInputs` 与私有冲突。省略版本的外部引用按提出时点核验，明确选定的历史版按原版采用。默认视图的 `hiddenReferences` 表示隐藏了未采用的笔记引用。见[交稿与候选](manual/submit.md)。

## 外部文件

1. status 列出变化。changes 的双区首个回执另列 pendingFiles。正式历史只含已确认变更。
2. 在写会话中运行 `bin/studio "$P" sync`。检查 data.plan 中的文件摘要和正文差异，记录 data.previewId。未带版本的 Markdown 无法证明外部编辑器最初读的是哪一版，需特别核对新增内容是否被删掉。
3. 确认时提交 `{"confirm":true,"previewId":"预览回执中的值","requestId":"sync-1"}`。改动范围、文件内容或项目提交号发生变化时重新预览。已成功请求可以用原请求重试。
4. 一批中有损坏的文件时，保留原件。根据错误定位文件，可在两次调用中都传相同的 `paths` 数组，只处理独立的有效变更。关联文件在同一批确认。watch 只提示待处理变化，默认关闭。

同步报 `PROTECTED` 时，`details.path` 指向第一个受阻文件。`protectedPaths` 和 `otherPaths` 各最多列 10 条，超出时按总数和截断标记回到 `status` 核对。后者仅供选择，仍需用 `paths` 重新预览。相同文件内的修改不能拆开同步。

## 换版并修订已有分镜

上游改动不会自动重写分镜。先检出分镜及已采用的新单集，按旧分镜的 `data.object.basis` 回看当时的剧本。用 `impact` 查直接引用，用单集 `history` 的 `scope=tree` 对照新增块与改动。不要把新的剧本检出当成旧分镜的编辑基准。

`impact {"groupBy":"episode"}` 汇总有直接引用变化的分镜、镜头及资产使用记录，按集 ID 分开同序号的不同剧本。`shotCount` 按镜头去重，`scene`、`source`、`audio`、`assets` 允许重叠。`impact {"locate":true}` 列出直接变化对象及能定位的 `location`，按同一视图给出剧本、集、分镜、镜号和短名。全局卡片、未绑定使用记录等请另查直接列表。两种查询都使用 `next` 传回 `cursor`，续页保持筛选、版本和预算不变。

```json
{
  "mode": "rebind",
  "target": "分镜根ID",
  "baseAt": 15,
  "basisFile": "episode.json",
  "requestId": "episode-1-revision-2",
  "edits": [
    {"target":"镜头ID","base":1,"baseHash":"镜头原摘要","set":{"audio":[{"speaker":"阿遥","text":"等等，","note":"画外"}]}}
  ]
}
```

`baseAt` 是读取分镜时的业务保存号，`basisFile` 是新单集原始检出回执，直接调用时也可以传该集 `data.basis` 作为 `basis`。镜头的 target、base、baseHash 由分镜的原始检出调用 locate 取得。`edits` 只改这份分镜现有镜头的字段，不接受其他稿件或自定义引用。仅切换依据时省略 edits。按新版剧本一次性校验修改后的镜头与未改镜头，不必先在旧版上暂时移除对白。任一项失败都不保存。

需要在换版中重排或插镜时，顶层 `boardBasis` 填原分镜完整检出的 `data.basis`，其中 `at` 已包含读取位置。另给 `baseAt` 时须相符。顶层 `order` 填全部原镜头 ID 的排列。顶层 `insert` 使用[插镜请求](manual/save.md)的 `scene`、可选 `before` 和 `shots`，在重排之后按原场次边界插入。省略镜头不会被当成删除。`plan.orderChanges` 按原镜头 ID 列出原序 `from`、重排后 `reorderedTo`、插入后的最终镜号 `to` 和场次变化。`inserted` 列新镜，实际身份以提交或采用回执为准。

先 `preview`，检查 `plan.written` 的显式编辑、`updatedShots` 的实际修订镜头 ID，以及 `scriptChanges` 中的旧文、新文和影响范围。`scope` 为 `shots` 时看镜号，无法精确定位则按 `scene` 或 `episode` 复核。用 `shot-context` 查看原镜和邻镜。没有明确改动 `audio` 时，换版保留本镜台词。

核对旧稿与新稿的原句，同时查看计划保留的镜头。对照新的单集逐场串读，特别查改词、换人、整句遗漏、误重复及跨镜切点。未定位到镜头的新增内容也要检查。逐镜试读有声段落，结合反应和动作检查镜长。按[声音与剧本对照](shot-audio.md)区分原文变动与导演安排。`review` 仅列空场、缺画面、缺镜长和发声者未明，不能证明台词已核实。

有意省略或重播可在预览请求中填写 `reason`。确认审查通过后在同一请求上增加 `confirm:true` 再 `submit`。分镜根和改动镜头共享一次业务保存，每镜至多生成一个修订。回读分镜并查树历史。详见[管理方操作步骤](../../.agents/skills/story-project/references/rebind.md)。

涉及受保护的分镜根或镜头时，`PROTECTED` 的 `details.blockers` 会列出所有需要更新且当前身份无权直改的对象。确认授权后可用 `mode=rebind`、`asCandidate:true` 提交换版候选，不加 `confirm`。只保存候选，正文、引用和保护不变。明确采用时重新核查整板和新剧本，任一基准过期均不能部分换版。

换版以当前剧本检出为准，不接受 `inputPolicy:"pinned"`，沿用分镜根原先引用的笔记。核对预览 `plan.warnings` 和采用回执。比如笔记已从第 1 版改到第 2 版，换版后仍采用第 1 版。若要升级，另行核对并提交完整引用。普通编辑保留过期笔记时会提示 `INPUT_CHANGED`，明确确认引用版本后再提交。

## 恢复版本

以下示例在持锁会话中执行。把 ID、旧版号和预览凭据替换为实际值。

```sh
bin/studio "$P" history '{"target":"镜头ID"}'
bin/studio "$P" diff '{"target":"镜头ID","from":1,"to":2}'
bin/studio "$P" restore '{"target":"镜头ID","version":1}'
bin/studio "$P" restore '{"target":"镜头ID","version":1,"confirm":true,"previewId":"预览回执中的值","requestId":"restore-1"}'
```

- 恢复动作追加一个版本，保留原有历史。只恢复某一级字段时，两次调用均带 field。如 `"field":"quantity"`。自定义资产取 data 内的一级字段。
- 需要重现一整套分镜时，使用 `{"target":"分镜ID","at":15,"scope":"tree"}`。at 指项目提交号，只有发生差异的对象会产生新版。version 表示对象自身的某一版，不能与 at 同传。一个根对象的版本可能早于其下属内容的最近修改。
- 单对象恢复不会暗中改动子项。成员新增或删除、分镜依据不兼容、手改保护以及未确认的外部文件冲突都会阻止不安全写入。类型声明、原始文件和媒体二进制不适用对象恢复。项目整体恢复请打开已验证的备份。

## 备份与兼容

```sh
bin/studio "$P" backup '{"destination":"./projects/first-managed-backup"}'
bin/studio ./projects/first-managed-backup brief
```

使用项目外尚不存在的新目录。程序检查待处理变更、对象、证据、引用、Git 状态和文件摘要，再独立打开备份。仅当 `data.verified` 为 true 时发布。备份不继承写锁。`track` 兼容旧调用，返回当前登记状态。`rebuild` 单独使用会重建视图，带 `destination` 时进行核验复制。

## 正式版本

`versions`、`tree-history`、`project-diff`、`impact` 和 `graph` 可用 `maxBytes` 限制分页的字节预算，收到 `next` 后原样传给 `cursor`。`project-diff` 可用 `path` 按文件缩小范围，完整审查要去掉筛选。`graph` 用 `kinds` 数组筛选引用类型。`impact` 只看数量可用 `countOnly:true`，按集汇总用 `groupBy:"episode"`。

在同一写会话内先 `review`，再将获得的 token 带入以下请求。`hasMore` 为真时，保留原参数并把 `next` 传给 `cursor`。核实所有变化，处理需修改的内容或确定有意保留的旧依据后才创建正式版本。令牌失效时重新检查。

```sh
bin/studio "$P" review
bin/studio "$P" project-diff '{"reviewToken":"TOKEN","limit":40}'
bin/studio "$P" impact '{"workspace":"both"}'
bin/studio "$P" snapshot '{"message":"本轮改编已核对","confirm":true,"reviewToken":"TOKEN"}'
bin/studio "$P" versions
```

`project-diff` 默认比较上次正式版本与磁盘工作稿。指定 `{"from":"v1","to":"v2"}` 比较两个版本。省略 workspace 或指定 both 时检查全项目。creative 和 internal 分别只看对应范围内的对象与文件，不能与 reviewToken 混用。`tree-history` 追踪含子对象变化的正式版本。`history` 和 `changes` 查询更细的业务保存。请勿混用这两组序号。

确认同步、批次恢复、手改保护及本地 DocDB 适配范围见[存储设计](storage.md)。

核对 `review` 里的基线 `base` 和保存区间 `(after, through]`。即使 `hasMore=false`，汇总也没有读过任何差异页。用同一令牌从第一页查 `project-diff`，分别累计唯一文件和对象数并与 `fileCount`、`objectCount` 对比。Agent 显示的 `pageFiles`、`pageObjects` 仅为单页返回数。另查双区 `impact` 并记录处置。两类查询都要沿 `next` 续读到结束。遇到 `incomplete` 或未读页，写明待核范围。交付保存号变化后用 `change-summary` 补核新增区间。

## 前端写接口

HTTP 仍使用本地服务的 Bearer 口令。每个前端编辑会话独立请求锁。公开 API 不返回内部 brief 和工作区笔记。

`serve` 只接受整数端口 `port`（0 至 65535，0 为自动分配）、布尔值 `watch` 和 `allowFinalize`。开启 watch 后约每两秒检查一次，标准错误流会提示发现外部修改及恢复正常。Ctrl+C 或 SIGTERM 退出时会提示租约仍有效。需要结束编辑时，在原会话中调用 unlock，或等待到期。服务不自动替用户同步、续租或解锁。

| 方法 | 路径 | 操作 |
| --- | --- | --- |
| GET | /v1/lock | 查看 locked、owner 和 expiresAt |
| POST | /v1/lock?ttl=900 | 以 human/ui 领取凭据，取 data.session |
| POST | /v1/renew?ttl=900 | 用 X-Studio-Session 请求头续期 |
| POST | /v1/query | 以 JSON 提交已保存公开内容的查询或统计 |
| POST | /v1/save | 预览或批量保存公开对象修改，实际写入须携带 X-Studio-Session 和 requestId |
| PUT | /v1/assets/类型/短名 | 携带 X-Studio-Session，正文含 data、requestId、base 和已有对象的 baseHash |
| PATCH | /v1/objects/对象ID | 携带 X-Studio-Session，正文含 set、requestId、base 和 baseHash |
| POST | /v1/finalize | 仅在开启 allowFinalize 时可用，仍须核对预览，见[正式版本](formal-versions.md) |
| POST | /v1/unlock | 用 X-Studio-Session 释放权限 |

423 表示项目被占用，403 表示写会话无效，428 表示缺少基准摘要，409 表示保护或版本冲突。HTTP 的 Bearer 口令与写会话凭据作用不同。退出编辑时主动释放写权限。

除 `POST /v1/query` 外，公开读取使用 GET。可查 types、assets、objects、changes、catalog、history、diff、refs、schema、formal-versions、formal-diff 和 export。未提供 HEAD 读取。候选审阅、采用、驳回、换版与签发仍由管理方通过 CLI 办理。未知路径返回 404，未支持的方法返回 405，未知或重复查询参数返回 400。JSON 错误含 `ok:false`、`error.code` 和 `error.message`。HEAD 响应只读状态码。

## 草稿依据与改稿核验

`handoff` 按全项目草稿查找配置，包括未采用规划的草稿。配置唯一时返回 `config.id` 和已保存的 `version`，尚未保存标 `missing`，有未同步手改标 `pending`。多套配置时省略 `config`，请从 `planningChoices` 选定配置再查。候选不含 `plan` 表示该配置没有已记录的有效规划。同一配置有多份规划时仍返回 `config`，只查配置或选人无需选规划。候选受 `limit` 限制，核对 `planningChoiceCount` 和截断标记。

`handoff` 和 `episode-context` 均可用 `config`、`plan` 明确指定路径。单集优先沿用本集草稿记录的配置和规划，已采用单集按汇总时对应的草稿版本核对。其余情况先确定唯一配置，再在该配置下查找唯一规划。没有记录时分别查默认路径。多套时按 `planningChoices` 指定有歧义的路径。草稿传 `noPlan` 只跳过规划。

`handoff` 对编号规划给出 `planProgress`。`numbered` 计不同正整数标题，`duplicates`、`gaps`、`outOfRange` 及 `invalidLines` 均为有限样本。`gaps` 用包含首尾的区间。读取 `用户要求.集数` 或顶层 `集数` 的正整数、数字串或如“6集”的明确数量。不一致或无法读取时给出 `expectedUnknown`，只在已见编号内报告缺口。不会将自由文本解释成集数。`pending` 表示规划或配置还有待同步改动。`draftProgress` 只表示草稿路径和依据状态，不能证明已采用或已完成。

`episode-context` 的 `number` 选取草稿和“第01集”一类编号段。草稿按 planning 保存创作依据，无须小说。只有直接取材才增加 basis 和 selection。已采用稿按 `target` 查，不能从集序猜它属于哪一份规划。`@约束` 独立按范围选取，每次回读。约束列表也受 textLimit 限制。看 `constraintCount`、`constraintsTruncated` 和 `issue`。截断时按 `constraintLines` 从原版本读全。总纲范围见 `preambleLines`。约束诊断、草稿的 `preambleChanged` 与是否需要复核分别报告。现行 `read` 及单集上下文的 `draftReview` 根据历史规划片段、适用约束、引用及配置、上集、笔记版本判断。草稿没有跟踪记录时标 untracked。当前 `impact` 查询明确包括内部区且没有集合筛选、分组、定位或仅计数时，第一页附草稿进度，不加入引用问题 total。汇总字段计入每页字节预算。分集影响的 total 按集统计，totalShots 为跨页去重镜数。

新草稿交回前，指定 `number` 与 `draftKeys` 查短名冲突。`keyConflicts` 给出已保存的集号和冲突键。`previousEpisode` 只用于续写第 2 集及以后，选择已采用的前一集 ID，核实位置、整集检出和父稿。`draftProgress.continuations` 单列接续位置，`firstMissing` 仍按内部路径计算。上集结尾显示 `blockCount`，修订时用 `bin/studio --skill episode DIR` 对读前后版本。只更新自动前情版本不会逐集传递待核。

小说直引按[选区](manual/sources.md#按原文选区核对)的全部段落登记对象。选区外变化不阻断，同时保留原检出与各集旧依据。内部草稿的 `noteLines` 按路径指定固定行，`noteSections` 按路径列出采用的 Markdown 标题节，两者对同一笔记互斥。`scopes` 指定该笔记用到本集哪些部分。另有显式整篇引用的同一份笔记仍按完整版本复核。创作配置仅排除顶层 `创作工具`、`交稿日期`、`交付日期`、`导出说明` 和 `交稿说明`，影响创作的委托要求保留在 `用户要求` 等创作字段中。

`change-summary` 传 `requestIds` 时按现状核对，保留工作区和操作者过滤，只能证明已存改动。`shot-context` 的 `outline` 用于按画面和声音定位，回看原依据与新旧镜的完整对照时省略它。详见[核验流程](manual/shot-context.md#按请求号核对改稿)。

## 反查创作依据

`episode-context` 的 `current.creativeBasis` 列出所用草稿、规划、输入版本和记忆作用范围。按 number 查现行草稿，按 target 查逐集汇总时采用的版本。后续直接改正文不会重写当时的依据。独立导入且没有汇总记录的剧本不推测出处。

```sh
bin/studio "$P" episode-context '{"memory":"workspace/人物.md","limit":20,"offset":0}'
```

单传 memory 查内部方案、规划、前稿或设定的使用范围，不与 target、number、planLines 等单集参数混用。按 nextOffset 翻页并复核 at。items 分列当前草稿和采用集。version 是引用版本，currentVersion 是记忆现版。lines 表示采用的笔记行，sections 列出标题路径，keys 限定集、场或块，未指定则适用整集。needsReview 只检查所查依据，编号规划按相关段及约束复核。boards 给出绑定到该集的分镜，需再按实际剧本版本核对。该入口限本机双区查询，未向 HTTP 和交付包开放内部记忆。

本机 `episode context` 可多次传 `--note-section workspace/人物.md "沈栀/基础设定"`，每次选不同节。同篇多节可简写成 `--note-sections workspace/人物.md "沈栀/基础设定,陆媛"`，在命令解析时展开为相同的选择。含中英文逗号的标题用单节参数。按唯一标题或逐级路径后缀选取，含子节。保存时再次取各节和引用关系做摘要比对，并以核实后的文件版本及哈希提交。草稿保存选择与版本。复核时对原版和现版分别定位，忽略节外插行、同级调序、CRLF 与 LF 的差异和节末空行。原始选择无法还原时标为 `untracked`。现版缺失、重名、选区内容或引用关系变化均需复核。另有整篇引用时看 `creativeBasis.wholeInputs` 或反查行的 `wholeInput`。未同步的文件仍待核。

已保存的普通笔记换版时，`draftReview.noteChanges` 和 `creativeBasis.noteChanges` 按路径列出变化，反查行用 `change`。对照 `fromVersion`、`toVersion` 和 `kind`。仅在原文后新增行是 `appendedOnly`，修改或删除已有内容是 `modifiedExisting`，相同正文是 `unchangedText`。局部采用时 `selectionChanged` 表示选区正文是否变化，`changedSections` 列出有变化或无法定位的节。`refsChanged` 单列引用关系变化。分类仅帮助判断，不解除整篇采用的复核要求。
