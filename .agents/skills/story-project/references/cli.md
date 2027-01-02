# CLI 速查 · StoryStudio

在工具仓库根目录执行，`P` 指向作品目录。示例中的 ID、版本和读取位置换成当前项目返回值。用 `bin/studio help` 看分类，`bin/studio help find` 或 `bin/studio help asset uses` 查看单项参数和示例，无需打开源码。用 `describe` 核对作品实际字段。完整新作按[新作启动](creative.md#新作启动)运行 `init`，已有作品直接接手。`demo` 只用于明确要求的示例。当前版本按本地协作设计，作者字段用于追溯。

## 写入约定

`--compact` 和 NDJSON 的 `"view":"compact"` 仅用于 save、import、preview、validate、submit、adopt、reject、receipt、read、checkout、locate、catalog、changes、brief、status、handoff、episode-context。init、export、search 和 impact 等使用完整响应。`--full-out` 配合 `--compact` 保存完整回执。逐集工具 `context --out` 另存过渡文件，两者都要用项目外的新路径，重复执行时换文件名。Agent 直接阅读在本次 Shell 设置 `export STUDIO_FORMAT=agent`。脚本显式 `--format json`，NDJSON 默认 JSON。`--format agent` 可单次选择标签，需要完整 JSON 时加 `--json-out 新文件`，不能再加 `--compact`。`checkout` 精简正文和原始检出结构不同，下一步只传完整回执。`read --compact` 保留 `data.hash`。

`save` 和 `submit` 的 `data.summary` 直接列出本次实际变动。对照[回执字段](../../../../design/headless/manual/save.md#本次写入摘要)与任务，正常保存无需再查同一 receipt。换序用分镜根的 id、ifMatch 和 `"swap":["m2","m3"]`，或对根传完整 order。时长改动不能证明已换序。

列集用 `catalog` 传剧本 parent 或 `kind=episode`，列稿可传 `kind=storyboard`。这三种目录默认每页 100 条，若有 nextOffset 仍须按同一 at 续页。

先用 handoff 判断项目状态。写任务开始前领取独占权，工作时段内用同一凭据。长时间离开前交锁，重新持锁后核对变化。过期前用 `renew` 续期，ttl 为 1 至 3600 秒，保留原凭据，按返回的 expiresAt 判断下次续期。每次操作的 actor 要和领取时一致，省略时按持有者处理。以下命令在同一 Shell 中使用。

```sh
STUDIO_SESSION=$(bin/studio "$P" lock '{"actor":"agent/editor"}' --raw)
export STUDIO_SESSION
bin/studio "$P" handoff
# 长任务到期前续期
bin/studio "$P" renew
# 完成本次写入后释放
bin/studio "$P" unlock
unset STUDIO_SESSION
```

lock、renew 的 ttl 为 1 到 3600 秒，默认 900 秒。退出 serve 后有效租约会保留到主动解锁或到期。下面的写入示例均在持锁期间执行。`get` 和 `save` 配合使用时沿用 `ifMatch`。按 ID 使用 `submit` 修改旧稿要同时传 base 和 baseHash。在同一个检出范围内可以用短名编辑，见第四节。对象恢复 restore 和同步 sync 都要以预览的 previewId 确认。待重放事务可先用 `recover '{"preview":true}'` 只读诊断，见[管理 CLI 使用指南](../../../../design/headless/management.md)。

### 单次写入与私有输出

已经核对内容、版本和授权，且当前没有会话时，可在本地单条 `save`、`submit`、`import` 或 `media-upload`、`media-select` 的确认请求后加 `--with-lock agent/editor`。逐集工具 `bin/studio --skill episode DIR save` 也可用同一选项。写入前领取 120 秒短锁，完成或失败后释放。竞争失败保留对方会话，不自动抢占或重试。进程被强杀后查 `lock-status` 与 `receipt`，等原锁到期再核实当前稿。不要将该选项与 `session`、`STUDIO_SESSION`、预览或 NDJSON 混用。长时间多步写入按上节显式领锁、续期和释放。

`--json-out`、`--full-out` 以及逐集工具的 `--out` 可以指定已有的作品外私有目录，路径须以 `/` 结尾。每次生成新文件，标准错误的 `studio output` 后面是 JSON 字符串形式的绝对路径。标准输出格式不变。显式文件名已存在仍会拒绝。失败时检查退出码和错误，不能把错误回执当成成功结果。

```sh
bin/studio "$P" preview "@$T/request.json"
# 仅在已获准提交、已核对预览且没有其他写会话时执行
bin/studio "$P" submit "@$T/request.json" --with-lock agent/editor --format agent --json-out "$T/"
```

## 一、接手并定位变化

```sh
bin/studio "$P" handoff '{"after":3,"limit":1}'
bin/studio "$P" overview '{"workspace":"both"}'
# 内部笔记存在时按需阅读
bin/studio "$P" read '{"target":"workspace/README.md"}' --raw
bin/studio "$P" changes '{"after":3,"workspace":"both","limit":40}' --compact
```

没有笔记时先从现行目录、目标和提交记录建立基线。上面示例的 3 换成实际完整读取的位置，无记录时 handoff 省略 after。需要完整历史时 changes 从 0 起。精简视图将同页同提交的公共字段放在 groups，逐项信息在组内 items。跨页仍有同一提交时继续读。`data.next` 非空时原样交回，包含固定的 through、offset 和展示方式。可以保存为 JSON 文件，再用 `bin/studio "$P" changes @next.json`。只在完整读完后保存 through。对象变更中 before=0 且 after>0 表示新建。format 表示已确认的文件排版变化，没有新的对象版本。

```sh
bin/studio "$P" diff '{"target":"对象ID","from":1,"to":2}'
bin/studio "$P" refs '{"target":"对象ID","workspace":"both"}'
bin/studio "$P" search '{"q":"备用钥匙","workspace":"both"}'
bin/studio "$P" catalog '{"parent":"剧本ID","fields":["id","position","key","title","protected"]}'
```

sources 是依据，users 是登记的使用者。继续沿选定的 ID 查询。列表或反查返回 nextOffset 时，带同样筛选和新的 offset 续读。若变化是 candidate，改用 `proposal` 按候选 ID 读取。检查是否已经采用，不能只读候选内容。

```sh
bin/studio "$P" proposal '{"target":"候选ID","workspace":"both"}'
bin/studio "$P" released '{"target":"签发ID"}'
bin/studio "$P" formal-versions '{"target":"定稿时选定的对象ID","limit":40}'
bin/studio "$P" impact '{"groupBy":"episode"}'
bin/studio "$P" impact '{"collection":"shots","locate":true}'
```

`formal-versions` 省略 limit 或填 0 都按每页 40 条，用 nextOffset 续读。`impact` 和 `graph` 用 next 作为下页的 cursor，保留查询条件。`refs` 带 `target` 时，version 省略或填 0 查所选保存点的现行对象及引用其各版的使用者，正数只查指定修订及其使用者。定稿版本另用 formalVersion。

交接时记录已读范围 `(after, through]`、已审集与镜头、待办、候选和外部文件。`handoff` 指定 after 时会列出所选规划和配置的 `planningChanges`。`episode-context` 列出同一集的分镜及相关手改，`plan.changedSinceAfter` 可提示范围外的规划变动。接班先看 `draftProgress` 与 `draftReview` 标出的集，按 `workspace=both` 分页核对变更。编号规划可按集号重取，行号仅适合已核实的自由规划。核对多笔写入用 `change-summary` 的 `requestIds`，详见[改稿核对](../../../../design/headless/manual/shot-context.md#按请求号核对改稿)。

`search` 默认只查 `creative`，内部资料用 `internal`，双区用 `both`。查询按原文匹配，区分大小写，外部修改需同步后才可检索。摘要最多 120 个 Unicode 字符，优先显示命中的草稿正文。只匹配 ID 时显示 ID。仅数命中对象用 countOnly，按页查位置用 summaryOnly，不混用。核对正式稿用 formal-versions，换版影响用 shot-context。

`export` 无参数生成新 ZIP，`{"preview":true}` 仅列文件与提醒。只传 target 时返回单对象 Markdown。分镜可用 `format:"text"` 导出逐镜文字稿。多稿整包须传 `format:"zip"` 和剧本 target，必要时用 boardByEpisode 按集选分镜。剧本包默认不附小说或全局资产笔记。核对授权后用 novelId 附指定原文，includeAssetNotes=true 附全局资产引用笔记。用同一保存点和选稿参数交付，详见[交付说明](../../../../design/headless/delivery.md)。

### 从保存记录取分镜对照

```sh
bin/studio "$P" change-summary '{"workspace":"both","limit":20}'
bin/studio "$P" shot-context '{"speechSummary":true}'
bin/studio "$P" shot-context '{"after":5,"at":8,"summaryOnly":true}'
bin/studio "$P" shot-context '{"after":5,"at":8,"selection":"all"}' --format agent
bin/studio "$P" batch-refs '{"at":8,"targets":["镜头ID",{"target":"块ID","version":2}]}'
```

先核实 `handoff` 的 `recentBoardHint` 和前一笔保存，再替换示例起止号。`change-summary` 倒序按整次保存，`shot-context` 按分镜稿分页，两者均原样交回 `data.next`。逐稿看 `previousBasisAt`、`basisAt` 和镜头 `refs`。分清 `basisChanges` 与 `pendingScriptChanges`，保留只换引用的镜头。`batch-refs` 按目标报告缺项，续读各项 `nextOffset`。详见[取材与检查](../../../../design/headless/manual/shot-context.md)。

### 从项目本身核对整集变化

```sh
bin/studio "$P" catalog '{"kind":"storyboard","limit":20}'
bin/studio "$P" catalog '{"parent":"分镜ID","limit":20}'
bin/studio "$P" history '{"target":"剧本集ID","scope":"tree","after":2}'
bin/studio "$P" catalog '{"target":"对象ID","version":1}'
```

按实际引用的 at 替换 after。catalog 与 history 翻页用同一 data.at 和 nextOffset。catalog.items[].refs[] 中的 version 和 observedVersion 区分当时的取材版本与该页可见版本。refs 命令用 sources[].version 和 users[].usesVersion 双向查找引用。集本身的版本没有增加时也可能有对白更新。用 history 的 tree 范围查看下属内容，再按需查 diff 和 refs。是否改编由人或 Agent 判断。详见[接口约定](../../../../design/headless/content-api.md)。

## 二、把输入交给创作方

仓库内置的两套创作 Skill 支持草稿、来源与 Markdown 记录。按[交回步骤](creative.md)准备标准包。以下通用流程也适用于已有的标准产物。

对已有剧本，用上面 catalog 找到集 ID。导入的整剧 ID 和集 ID 不通用。取一个新的临时目录存放本次交换包，避免覆盖作品文件。

```sh
T=$(mktemp -d)
bin/studio "$P" checkout '{"target":"集ID"}' --compact --full-out "$T/episode.json"
bin/studio "$P" schema '{"format":"storyboard/2"}'
```

交给创作方的是完整文件中 data.product 的必要内容和约束，管理方保留 data.basis。假定取得了本次创作的 board.json，按实际临时目录替换下方路径，请求另存为 `$T/request.json`。请求内相对路径基于执行命令的工作目录。

```json
{"mode":"create","actor":"agent/editor","requestId":"board-e1-take1","productFile":"/临时目录/board.json","basisFile":"/临时目录/episode.json"}
```

```sh
bin/studio "$P" preview "@$T/request.json" --compact
bin/studio "$P" submit "@$T/request.json" --compact --full-out "$T/receipt.json"
```

小说入口把输入换为小说 ID 和 novel/1，输出换为 screenplay/1。提交者可以附加 links，例如 `[{"owner":"b9","kind":"adapted_from","target":"p5"}]`。只能填本次产物与输入中真实存在的标识。普通剧本可以直接通过 `import @screenplay.json` 导入。

预览返回的临时 ID 不可复用。以正式回执为准。同一写入重试复用 requestId 和同一内容，可先用 `receipt` 传 requestId 核对。新操作用新请求号。返回 INPUT_CHANGED 或 VERSION_CONFLICT 时先重读。不要盲目提高 base 或改成 pinned。

## 三、写内部记忆

需要依赖其他已读对象时，直接 edit 可带顶层 `"requires":[{"target":"workspace/分集规划.md","version":1,"hash":"原始 read 的 data.hash"}]`。预览和提交都会检查每项的版本、哈希与待同步状态。这个条件只约束本次写入。要保留依据另用 refs，随整稿提交的记录用 uses。[逐集流程](episodes.md)会自动填写这些检查条件。

先 read 获得 data.object.version 与 data.hash，第一次创建用 base=0。set.text 是**整篇替换**。保留其他人添加的内容。下面只是一次接手时的示例，请使用真实的进度和版本。

```json
{
  "mode":"edit",
  "actor":"agent/editor",
  "requestId":"handoff-e1-5",
  "edits":[{
    "target":"workspace/progress.md",
    "base":1,
    "baseHash":"本次读到的hash",
    "set":{"text":"# 第 1 集交接\n两个工作区已补读至提交 5。镜 08 的新动作已看到，导演意图未确认。未改剧本。下次从 after=5 继续。"}
  }]
}
```

公开批注用 comments/，内部资料用 workspace/。通过相同的 preview 和 submit 写入。若要登记关系，在编辑项中附 `"refs":[{"kind":"about","target":"实际对象ID","version":2}]`。省略 refs 保留旧关系，传数组将替换整组。未指定 version 时，同一批次的引用会指向该批次完成后的版本。内部文档用 workspace/ 开头，.md 或 .json 结尾，JSON 笔记的 text 也要传字符串。

## 四、提出修订与保留依据

已检出某一集且只改其下的内容时，可用本次完整检出回执按短名批量定位。T 为项目外的私有临时目录。以下示例假设 b4 属于该集。核对定位和预览后再按授权提交。

```sh
bin/studio "$P" locate "{\"basisFile\":\"$T/episode.json\",\"keys\":[\"b4\"]}" --compact
bin/studio "$P" preview "{\"mode\":\"candidate\",\"basisFile\":\"$T/episode.json\",\"edits\":[{\"key\":\"b4\",\"set\":{\"text\":\"修订台词\"}}]}" --compact
```

短名写入只查原检出树，自动核对当时的保存历史、ID、版本、内容摘要以及当前顺序。保留完整 basis 中的 editHead 和 snapshot。旧凭据缺少 editHead 时重新检出并比较。不能与 target、base、baseHash、order 或 pinned 混用。提交时补 requestId，采用候选时会再核对依据。出现 INPUT_CHANGED 先读差异。需要跨范围、重排或保留旧输入时继续走显式 ID 流程。

- 局部编辑使用上面的 edits，把 target 换成实际对象 ID，base 换成目标版本，同时传 baseHash，set 只写改动字段。未获准覆盖、手改保护或需人决定时用 mode=candidate。若候选还依赖一份剧本或分镜，在请求顶层附上该输入的 basis。采用前会再次核对声明范围，避免使用陈旧依据。未采用前，计划和人物笔记不要将其写成事实。
- 已有分镜不会自动改用新剧本。确认要切换后读取分镜取 commit，取同一集的新输入凭据，用 mode=rebind，target 为分镜根、baseAt 为读分镜时的 commit、basis 为新的 data.basis。可同时传同稿现有镜头的 edits。按完整分镜检出的 boardBasis 可代替 baseAt，合并处理 order 及 insert。先 preview 检查 updatedShots、written、scriptChanges，核对授权与内容后传 confirm=true 提交。使用 `shot-context` 核对定位到的镜头，并逐场检查没有定位的变化。见[换版与局部修订](rebind.md)。
- 已看到但未解决的事情写入进度或相关笔记。已决定沿用时记明理由和依据。项目查询不触发处理。

`proposal` 默认隐藏未发布笔记引用。管理方传 `workspace:"both"` 对照 `referenceInputs`。候选中省略版本的外部引用在采用前会重新核实，变更后需重新确认。`refs` 省略表示保留，空数组清除可编辑引用，不接受 `null`。

## 查询与局部保存

默认查已保存内容。先按 `describe` 的字段名查，条件与投影直接写在顶层。单项的 `id` 是项目内身份，`key` 只在所属稿件中有意义。Agent 读标签，程序读默认 JSON。写作时仍按规定检出完整原始依据。

```sh
bin/studio "$P" describe '{"collection":"shots"}' --format agent
bin/studio "$P" find '{"collection":"shots","where":{"durationMs":{">":3000}},"select":["key","durationMs"]}' --format agent
bin/studio "$P" context '{"id":"段落ID","select":["key","text"]}' --format agent
bin/studio "$P" aggregate '{"collection":"shots","groupBy":["parent"],"metrics":{"n":{"count":true},"ms":{"sum":"durationMs"}}}' --format agent
bin/studio "$P" refs '{"id":"段落ID","direction":"in","depth":2}' --format agent
bin/studio "$P" basis '{"from":"引用方ID","to":"依据ID","kind":"source"}' --format agent
```

从首个 JSON 回执保存顶层 `at`，下一页原样带回查询条件和 `data.next` 对应的顶层 `cursor`。没有下一页时 `data.next` 为 null。参数报错按 `error.path` 修正，不能当成零命中。按版本查准确引用仍用 `refs` 的 `target` 和 `version`。

获准进行局部修改时，持锁 `get` 目标，用 `--json-out` 在项目外保存原回执，原样使用其中的 `data.ifMatch`。先 `save` 带 `preview:true`，核对后移除预览标记，携带 `requestId` 提交相同的 `ops`。遇到冲突先查原因。整稿、候选和换版沿用专用流程。见[完整示例](../../../../design/headless/language.md)。

## 五、查未提交的改动

在熟悉对象 ID 前，先用项目差异定位。查看未同步文件时读 `live`，核对已采用稿用 `read`，取得当时的取材快照用 `evidence`。下面示例按实际数据替换 ID。`target` 是使用者，`source` 是被使用的一方。

```sh
bin/studio "$P" status
bin/studio "$P" project-diff '{"limit":20}'
bin/studio "$P" find '{"at":"work","collection":"paragraphs","where":{"key":"p38"},"select":["key","text"]}'
bin/studio "$P" live '{"target":"段落ID"}'
bin/studio "$P" read '{"target":"段落ID"}'
bin/studio "$P" impact '{"workspace":"both","limit":10}'
bin/studio "$P" impact '{"groupBy":"episode"}'
bin/studio "$P" impact '{"locate":true,"collection":"shots"}'
bin/studio "$P" graph '{"target":"段落ID","workspace":"both","depth":2}'
bin/studio "$P" graph '{"target":"镜头ID","direction":"outgoing","depth":2}'
bin/studio "$P" evidence '{"target":"剧本块ID","source":"段落ID"}'
```

`impact` 只列出直接引用依据不同的对象。`pendingTargets` 标明存在外部修改的目标。`graph` 给出可达链条。用 `history` 查从 `basis.at` 以后确认的全部输入改动，传 `target=basis.target`、`scope=tree`、`after=basis.at`。另外核对 `project-diff` 尚未同步的部分。没有手改迹象也要核对曾经有意保留的依据。`hasMore` 为真时原样保留筛选和预算，把 `next` 放进 `cursor`。`find`、`context`、`aggregate` 和按 `id` 的 `refs` 按上节的 `data.next` 翻页。

`groupBy=episode` 按单集 ID 汇总可定位的分镜根、镜头和资产使用记录，`total` 是集数。可筛 `boards`、`shots`、`assets`。`shotCount` 按镜头 ID 去重。场次 `scene`、画面来源 `source`、声音 `audio` 和资产绑定 `assets` 分列，同一镜可同时命中多列。直接列表加 `locate:true` 可查剧本、集、分镜和镜号。汇总不含未绑镜头的卡片和内部笔记，交接时仍需看双区直接列表及资产审计。历史位置用当时的 `version`。`countOnly` 不与 `locate` 或游标合用。

评估完成后，若需要建立正式版本，在同一写会话内执行下面的操作。审查令牌用实际值替换，逐页检查差异。定稿与交接分开执行。未审完时保留现状，不要为了得到干净状态而批量替换引用。

```sh
bin/studio "$P" review
bin/studio "$P" project-diff '{"reviewToken":"TOKEN"}'
bin/studio "$P" snapshot '{"reviewToken":"TOKEN","confirm":true,"message":"本轮变更已经核对"}'
bin/studio "$P" versions
bin/studio "$P" project-diff '{"from":"v1","to":"v2"}'
bin/studio "$P" tree-history '{"target":"分镜稿ID"}'
```

