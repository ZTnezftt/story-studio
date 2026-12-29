# DocDB 操作约定

## 1. 项目里保留什么

| 路径 | 生命周期 |
| --- | --- |
| `docdb.json`、集合文件、声明的 Schema、受管附件 | 当前工作区的权威数据。替换项目时一并携带 |
| `.docdb/snapshots/<摘要>.json` | 被引用的对象内容。随正式版本保存，不能作为缓存删除 |
| `.docdb/writer.lock`、`.docdb/epoch` | 本机写锁入口与批次代号。每次受管写入时由内核文件锁串行执行 |
| `.docdb/write-session.json` | 跨进程写会话，仅含本地项目标识、令牌摘要、时长与到期时间，未纳入正式提交 |
| `.docdb/pending.json`、`.docdb/tx-*/` | 中断处理所需的意图、备份和临时文件。未完成恢复时保留 |
| `.docdb/last-receipt.json` | 最近一次超长写入回执的路径清单。只读续查使用，丢失后不影响已写入内容，不纳入 Git |
| `.docdb/config-backup-*.json` | 配置修复时保留的原始坏文件。仅本地保管，核对修复后由负责人决定保留时长 |
| `.git/` | 正式版本和历史原文。标签为 `docdb-v1`、`docdb-v2` 等 |
| 内存 | 对象位置、关系、搜索字段、摘要和校验结果。退出即丢弃 |

交接全项目时包含隐藏目录。若只交接纯文档副本，可以查到当前内容和携带的取材快照，无法由当前文件重建从未携带的正式历史。不要把只含当前正文的目录误作完整仓库。

## 2. 受管写入

### 先选择写权限的持续时间

一次独立 `save` 从权限检查到批次完成都会保持内核锁，命令退出后自动释放。若任务包括多次保存、思考、前端与 Agent 交接等，先申请写会话再获取读取依据。在会话有效期间，另一个兼容的写入客户端可以查看占用并读取，不能修改其他对象或文件。并发竞争不排队，未取得锁时返回 `busy`。

以下示例在 macOS 终端的子 shell 中完整领用、续期和释放。`PROJECT` 是已经建立的测试项目根目录。`plutil` 为 macOS 自带工具。将实际写入放在持有会话的作用域内，退出时释放。

```sh
(
  set -e
  set -o pipefail
  SESSION=$(./bin/docdb -C "$PROJECT" --all session acquire '{"ttlSeconds":900}' | /usr/bin/plutil -extract sessionToken raw -o - -)
  test -n "$SESSION"
  export DOCDB_SESSION="$SESSION"
  trap './bin/docdb -C "$PROJECT" --all session release' EXIT
  ./bin/docdb -C "$PROJECT" --all session status
  ./bin/docdb -C "$PROJECT" get p38
  ./bin/docdb -C "$PROJECT" --all session renew
)
```

- `acquire` 只在成功领取时给出 `sessionToken`。建议由上层在内存保管，只向所属任务的子进程传入 `DOCDB_SESSION`。独立进程之间的环境变量不会自动继承前一次工具调用。可选的 `--session` 在命令前使用，优先于环境变量，但可能暴露在进程参数中。令牌不应进入项目、审查报告或共享日志。
- `session status` 的 `active` 反映会话，`busy` 也包含正在执行的批次。普通 `--all status` 同样显示 `busy`。会话信息不会进入正式版本，不随项目副本继承。外部编辑器、原生 Git、旧版 CLI 不受新版会话约束，所有受管写入端需一起升级。
- 默认有效期 900 秒。`ttlSeconds` 为 1 至 86400 的整数。`renew` 保留原时长或接受新的时长，从续期时间开始计算。采用本机时钟。到期后，先前已开始的批次仍持有内核锁直到完成。后续持旧令牌的写入、续期、释放会报 `invalid_session`。命令异常退出后无需守护进程，最长等到租期结束，未完成的批次还需恢复。检测到 `session_state` 时保留状态文件并检查，普通查询仍可用。
- 会话内所有写入都要带同一令牌，包括初始化、保存、提交、应用恢复预览、修复配置、恢复中断批次。会话令牌不代替文件版本、审查或恢复令牌。单次写入仍可在无会话时使用，调用方不能据此推断获得了跨命令写权。
- Go 使用 `AcquireSession`、`SessionStatus`、`RenewSession`、`ReleaseSession` 以及 `db.SaveInSession`、`db.CommitInSession`、`db.RestoreInSession`、`db.RepairConfigInSession`、`RecoverInSession` 和 `InitInSession`。这些写方法首参数是会话令牌，包级初始化与恢复函数则先传项目路径。进程内连续写入也可以单独使用 `db.AcquireWriter()` 并在结束时 `Close()`，无需再叠加写会话。

### 逐项核对读取版本

以下为 `./bin/docdb -C "$DEMO" --all save` 可接受的一批示例。使用前用 `get e4m16` 和 `get e4b16` 返回的 `revision` 分别替换分镜和剧本摘要。传入数组可把多项改动合为一个批次，顺序执行，整体校验通过后落盘。JSON 参数也可改用 `-` 从标准输入传入。

```json
[
  {"op":"create","path":"assets/cloth.json","value":{"id":"cloth","name":"擦镜布"}},
  {"op":"insert","collection":"shots","parent":"board-04","before":"e4m16","ifMatch":"分镜原摘要","value":{"id":"shot-new","action":"蓝绳弹起"}},
  {"op":"update","id":"e4m16","ifMatch":"分镜原摘要","$set":{"camera.move":"后退","duration":3.5}},
  {"op":"update","id":"e4m16","ifMatch":"分镜原摘要","$unset":["camera.size"]},
  {"op":"move","id":"shot-new","before":"e4m15","ifMatch":"分镜原摘要"},
  {"op":"pin","id":"e4m16","target":"e4b16","kind":"source","ifMatch":"分镜原摘要","targetIfMatch":"剧本原摘要"},
  {"op":"delete","id":"shot-new","ifMatch":"分镜原摘要"}
]
```

- `create` 创建新的对象文件，Markdown 用 `{"id":"n2","text":"正文"}`。对数组集合的 `insert` 可以传文件 `path`，多层数组需传直接父 ID。`move` 只重排同一数组内的成员，省略 `before` 表示移至末尾。删除根对象会删除其文件及嵌套对象。删除一个数组成员仅移除该成员及其子树。
- `update` 以点路径寻址。禁止用普通补丁更改稳定 ID、集合判别字段、父级或替换已映射子集合。更新嵌套对象时先定位原文中的对象区间，再按 ID 复核。对该对象的多个字段做完修改后一次写回原位置，保留相邻对象的原始字节。新增字段、删除字段、重排、更新 Markdown 头部、恢复对象会局部调整格式。
- 修改批次开始前已存在的文件时，Go 和 CLI 的每项操作都要把原始 `get` 返回的 `revision` 用作 `ifMatch`。空数组可以用 `--all revision novel/01.json` 或 `db.FileRevision` 获取文件摘要。缺失、空值或过期摘要均拒绝整批。新建文件不会覆盖已有路径，在同批中继续编辑全新文件无需旧摘要。同一批次均与批次开始前的文件核对。一个文件里即便只变了另一个对象，旧摘要也会拒绝覆盖。Go 端保存前还会核对上次打开或刷新后的整个工作区，任何受管文件变化都需要先刷新并复核。
- `saved:true` 代表文件已保存。若 `indexReady:false`，按 `warning` 提示刷新，不能再次执行插入等非幂等操作。既有 `Reader` 继续代表其创建时的视图。重新调用 `db.Reader(...)` 才能读取刷新后的内容。

### 先读两端再取材

`pin` 强制校验调用时的读版本。源对象用 `ifMatch`，单个目标用 `targetIfMatch`，均来自读稿时对应对象 `get` 返回的 `revision`。同一批次内先前的操作可更新目标，校验仍以批次开始前的文件为准，随后固定本批次中已更新的内容。因文件是冲突单元，同一文件其他对象的改动也会触发冲突。

若按类型固定多个目标或一次固定所有引用，为每个不同目标传入 `targetRevisions`。集合必须与匹配的目标完全一致。不能将它和 `targetIfMatch` 同时传入。以下示例中的 ID 与摘要需换成项目中的真实值。

```json
{"op":"pin","id":"shot-1","kind":"source","ifMatch":"源文件摘要","targetRevisions":{"a":"目标 A 的摘要","b":"目标 B 的摘要"}}
```

Go 端可以用阅读时的同一份视图创建操作，随后把操作交给写入方。跨进程传输时保留整个操作。若返回 `conflict`，需要重新阅读和决定，不能自动替换为刚获得的新摘要后重试。

```go
r := db.Reader("public")
script, err := r.Get("e4b16")
if err != nil { return err }
paragraph, err := r.Get("p38")
if err != nil { return err }
// 把 script 和 paragraph 展示给审查者，并保留对应的 r。
fmt.Println(script["data"], paragraph["data"])
pin, err := r.PinOp("e4b16", "p38", "adapted_from")
if err != nil { return err }
receipt, err := db.Save(pin)
if err != nil { return err }
fmt.Println(receipt.Saved, receipt.IndexReady)
```

### 引用和取材依据

```json
{"id":"e4m16","action":"柜门猛开","refs":[{"kind":"source","target":"e4b16"}]}
```

`pin` 针对已有引用保存取材原文。省略 `target` 和 `kind` 会固定该对象所有现存引用。更换目标时先用 `$set` 替换引用，再在同一批次 `pin`。快照存放目标自身字段与直接引用、当时的类型定义和可见范围。同一摘要下的已有文件若被外部修改，再次 `pin` 会返回冲突并保留现场。保存的是可还原的逻辑内容，JSON 的缩进、键顺序等原始排版通过正式文件历史读取。

| 关系状态 | 含义 |
| --- | --- |
| `current` | 当前目标与固定依据的内容相同 |
| `changed` | 目标自己的内容或引用关系发生变化 |
| `untracked` | 仅记录了引用，未固定依据 |
| `basis_missing` | 取材快照缺失、损坏或指向其他对象 |
| `missing` | 目标缺失或身份有歧义，管理视图可查看诊断 |

依据不会递归展开。上游段落改动不会自动把镜头标为直接变化。只更新剧本自身的取材版本、未修改正文或取材目标时，镜头的直接内容仍可相同。`refs` 对可见对象做广度优先遍历，每个目标返回一条最短路径，深度上限 32。同目标的多种角色可用 `kinds` 分别过滤，完整直接引用见 `get`。无法从没保存过的外部草稿恢复原文。

## 3. 故障处理

写入先模拟并校验整批操作。DocDB 在事务目录用空文件预检新路径，在同一文件系统检查大小写、Unicode 规范化及文件与目录冲突。通过后才准备旧内容、新内容、独立的安装副本和清单。支持原子交换的本机文件系统上，更新时交换新旧文件并复核被换出的版本。新建使用禁止覆盖的重命名，删除先把旧版本移至恢复目录。遇到安装副本缺失时，从已验证的 `.new` 重建。

发布日志前、安装前和整批安装后，DocDB 都会按实际目录项核对受影响的文件名与父目录名。恢复也会执行这项检查。例如，清单指定 `docs/part/file`，但磁盘上出现了 `Docs`，即使按原路径仍能读到相同的字节，也会报告冲突。若已发布日志，会保留日志并停止。遇到这种情况先复制整个项目，核实名称和内容，再决定如何处理冲突。

发布前先核对路径和原始内容，记录已有文件的权限，再由最多 16 个任务并行准备副本和清单。小批次可分别写入新内容和安装副本。流式附件或一次变更 16 个及以上文件时，两份新内容由同一任务写入，流式数据只需读取一次。每份文件仍单独同步。所有任务退出后才允许发布日志或清理准备目录。

发布后按清单顺序安装，整批安装完再按子目录到父目录的顺序同步受影响的目录。目录同步或最终校验失败时保留恢复日志。恢复时，已经安装的文件也会参与目录同步和整批校验。

`.docdb/pending.json` 和 `.docdb/tx-<批次 ID>/intent` 各自保存一份完整清单。发布前、安装前和整批安装后都要核对两份清单。恢复时还会检查事务目录，确保每个编号的 `.old`、`.new` 和 `.swap` 文件都有对应条目。即使两份清单同时少了最后一项，只要目录中还保留该项的副本，恢复就会在写入前停止并保留日志。

StoryStudio 内嵌版增加只读 `InspectRecovery(dir)`，返回相对路径、冲突和安装数量，不输出文档内容。检查期间持有已有锁文件上的共享锁，不创建文件或续期。`RecoverWithReport(dir, session)` 在写锁下重新校验，返回重放结果。`RecoverInSession` 沿用原调用方式。空事务目录仅作提示，不自动删除。作品侧操作见[恢复流程](../../design/headless/storage.md#同步正式提交和恢复)。

遇到清单冲突时，先复制整个项目保留现场，再结合原始请求和同批的文件副本核实。不要直接删除日志或用其中一份覆盖另一份。

| 现象 | 做法 |
| --- | --- |
| `conflict` | 重新读取最新内容，应用或放弃原补丁。不要沿用旧的审查或预览令牌 |
| `busy` | 等持有者结束操作。不能以删除锁文件的方式接管 |
| `recovery_required` | 运行 `./bin/docdb -C 项目目录 --all recover`，再运行 `--all check` |
| 发现第三方新内容或恢复文件缺失 | 停止自动覆盖。先复制整个项目保留现场，对照 `pending.json` 和同批次的 `*.old`、`*.new`、`*.swap` 进行人工核对 |
| 查询带 `incomplete:true` | 先检查 `--all status`，必要时分页。损坏文件仍保留，`--all raw 相对路径` 可读取新旧文本。修复后重开或刷新 |

日志发布前中断不会改动工作文件。发布后中断，恢复按已确认的整批意图继续完成。所有受影响文件必须能与已知旧值或新值核对。外部程序可能短暂看到某些文件已更换、其他文件尚未更换。普通文件系统不能提供跨文件瞬时原子可见性。测试覆盖了进程中断和外部编辑，没有模拟硬件断电、网络盘写入或不配合的程序持续写同一文件句柄。

### 项目配置损坏或丢失

普通工作区查询会返回 `invalid_config`。此时 `--all status` 和 `--all diff` 仅提供配置诊断或差异，标记 `configOnly:true` 与 `incomplete:true`。这些结果不足以判断整个项目是否干净。正式历史使用对应版本的配置和 Schema，仍然可读。

```sh
./bin/docdb -C "$PROJECT" --all status
./bin/docdb -C "$PROJECT" --all raw docdb.json
./bin/docdb -C "$PROJECT" --at v1 get p38
./bin/docdb -C "$PROJECT" --all versions '{"limit":5}'
./bin/docdb -C "$PROJECT" --all repair-config base
./bin/docdb -C "$PROJECT" --all repair-config base '刚才取得的 token'
./bin/docdb -C "$PROJECT" --all check
```

`base` 选最后一个正式版本，也可指定 `v1` 等版本。先用 `raw docdb.json v1 work` 核对将要采用的定义。修复只会替换损坏或缺失的配置，并为已有的坏文件返回本地 `backup` 路径。当前配置已有效、没有可用正式版本、令牌过期、正在写入或有未恢复的事务时，拒绝替换。没有正式历史的项目需从外部备份取回配置。修复后需要重新打开或刷新。配置有效但选错了集合范围时，应由负责人直接检查规则。

Go 端通过 `OpenHistory` 获取工作区未加载的句柄。可调用 `At`、`AdminAt`、`VersionsPage`、`HistoryPage`、`ConfigStatus`、`RawConfig`、`ConfigDiff`、`PlanConfigRepair` 和 `RepairConfig`。

## 4. 比较与审查

### 审查接口

`DB.Review()` 和 CLI 的 `--all review` 读取当前受管文件，比较最后一个正式版本。成功时仅有以下字段。没有待审变化时仍返回错误，不生成空提交令牌。

| JSON / Go 字段 | 含义 |
| --- | --- |
| `token` / `Token` | 绑定完整工作区内容、Git 分支、提交及正式基准。统计相同的两次不同改稿会得到不同令牌 |
| `added` / `Added` | 新增的受管路径数，首次审查含配置、取材快照和附件 |
| `modified` / `Modified` | 两端都有但原始字节不同的路径数。只改排版也计入 |
| `deleted` / `Deleted` | 从基准中消失的受管路径数。文件移动按旧路径删除、新路径新增计数 |
| `hasMore` / `HasMore` | 三项之和是否超过默认文件页大小 40。只描述文件量，实际翻页看 `diff.hasMore` |

升级时，原来的 `Review.Changes` 及 JSON `changes` 改由 `Diff.Files` 分页读取。原来的 `Review.Files` 和 `Review.Version` 分别从 `Status.Files` 和 `Status.Git.Version` 取得。JSON 对应 `status.files` 和 `status.git.version`。原来只取令牌的程序可以继续使用 `review.Token`。项目文件、Git 标签和令牌计算规则均未改变。

### 逐页核对

在 `DiffOptions` 设置可选的 `ReviewToken`，CLI 对应 `reviewToken`。它只用于最后一个正式基准到当前工作区的差异。每次调用对照完整审查范围检查文件和 Git 状态，包含当前筛选以外的文件。外改导致冲突时，丢弃旧令牌和游标，重新审查。普通历史比较可以省略令牌。

```go
review, err := db.Review()
if err != nil { return err }
opts := docdb.DiffOptions{ReviewToken: review.Token, Limit: 10}
for {
    page, err := db.Diff(opts)
    if err != nil { return err }
    // 上层只展示这一页，也可根据需要暂停并保存 opts 与 page.Next。
    fmt.Println(page.Files, page.Objects)
    if !page.HasMore { break }
    opts.Cursor = page.Next
}
// 完成业务审查后，再单独调用 db.Commit(review.Token, message)。
```

文件和对象两个列表各自遵守同一 `limit`，默认 40，允许 1 至 500。`fileCount` 和 `objectCount` 为筛选后的总数。两个列表共用游标，一个列表先读完时会返回空数组。不要据此提前停止。分页期间保持筛选条件、端点、令牌及 `limit` 不变，只更新 `cursor`。每页返回的数据量有上限，计算总数仍需检查比较范围内的内容。

### 状态与提交边界

- `status` 分开列出 `changes` 和 `git.staged`。默认工作区路径、暂存路径、诊断和集合统计各最多 40 项，合计受字节预算限制。总数看 `changeCount`、`git.stagedCount`、`diagnosticCount` 和 `collectionCount`。`status full` 显式展开。`check` 遇到不完整结果时退出码非零。无稳定头部的 Markdown 会提供警告。
- `diff` 默认比较最后一个正式标签和磁盘，首次提交前以空目录为基准。`from`、`to` 支持 `base`、`work`、`empty`、`v1` 等正式版本名或完整正式提交 ID。`id`、`subtree`、`path`、`collection` 限制范围。`limit` 分别约束文件和对象列表，使用 `next` 继续。
- 普通差异查询直接比较指定版本或已读取的工作稿。即使本机 Git 暂存区损坏，正式标签和对象完整时仍可用 `history`、`diff`、`diff-fields` 和 `raw` 核对历史。`review`、带 `reviewToken` 的差异查询和正式提交仍需检查暂存区、分支和工作稿。
- 在管理视图下文件按原始字节比较，对象按稳定 ID 匹配。语义变化拆分为 `added`、`deleted`、`moved`、`modified`、`reordered`、`references`。只改格式不报正文变化，同级重排按共同成员的相对次序判断。坏文件使用 `rawOnly` 降级。`raw` 显式输出两端的 UTF-8 全文，纯附件只显示摘要与长度。配置、Schema、集合文件和取材快照即使匹配附件通配符，仍可查看原文。
- `review` 冻结本轮受管文件清单、内容摘要、Git 基准及分支。按对象浏览仅影响显示范围，正式提交仍覆盖整个受管项目。上层有权确认保留旧改编。结构错误、既有暂存、分支偏离、Git 合并或变基进行中时，暂停正式提交。悬空引用和缺失依据由业务方决定能否放行。
- `commit` 用独立临时 Git 索引构造候选树，逐文件与审查结果核对，再检查工作区和 Git 状态，条件更新 `main` 与正式标签。Git 版本仅保留受管普通文件的字节，使用普通文件模式，无执行位语义。提交身份固定为本机占位身份 `DocDB <docdb@local.invalid>`。创建工作区时只使用独立仓库，不能直接作为已有业务代码仓库的子路径提交。
- 原生 Git 提交或切换后 `git.external` 会提示差异。读取遵循当前检出，正式基准仍按标签解释。先保留自己的外部改动，再由项目负责人协调回最后的正式主线。切勿把移动或删除正式标签当作日常编辑步骤。Git 引用已经更新但进程在安装索引前退出时，先检查 `git log`、标签、`git status` 和 `.git/index.lock`，不要重复提交或盲目清锁。
- `restore` 先预览，令牌绑定当前工作区、源版本和目标。对象默认在当前位置恢复自身字段，保留当前顺序、已映射的子对象与其他未提交修改。恢复已删除的数组成员时，以实际存放它的数组为准，放在原来排在其后、仍在目标数组内的第一名成员之前。混排时该成员可以属于其他集合。历史结构不兼容、父级消失或位置不明确时报告冲突。整份文件恢复应独立预览确认。

### 只查对象或整棵子树

```sh
./bin/docdb -C "$PROJECT" --all history board-04 '{"limit":5}'
./bin/docdb -C "$PROJECT" --all history board-04 '{"subtree":true,"limit":5}'
./bin/docdb -C "$PROJECT" --all diff '{"id":"board-04","subtree":true,"from":"v1","to":"v2","limit":5}'
```

默认历史仍返回对象自身的各次 `change`。子树历史与 `diff` 使用相同的对象比较规则。每个命中版本返回一行，按历史顺序列出 `name`、`commit`、`from`、`objectCount`、`rootChanged`。包含新增、删除、引用变化、跨父级移动和同级重排。仅改排版的版本不计入对象历史。

查本版明细时，将该行 `from` 和 `name` 作为 `diff` 的起点和终点，并带上相同的 `id` 与 `subtree:true`。`from` 始终是紧邻的前一个正式版本，首版为 `empty`。仅改镜头的版本会令所属分镜的 `rootChanged` 为假。多页使用 `next` 续查，历史游标和差异游标不能混用。Go 入口为 `db.SubtreeHistoryPage(id, opts)`。历史按正式版本遍历，每页仍需计算完整总数。

### 普通 Agent 的可见差异

`diff` 和 `diff-fields` 无须管理员权限即可读取授权范围。Go 端使用 `db.ScopedDiff(opts, "public")` 和 `db.ScopedDiffFields(opts, "public")`。先按比较两端各自的集合定义和许可范围过滤，再比较和计数。只读结果的 `scoped:true` 表示文件摘要取自可见的逻辑内容，忽略纯排版、配置、附件、快照和不可见关系。不可见对象的独立路径、父 ID、字段和计数不会出现。只改变隐藏笔记的正文不会使公开差异游标过期。

受限视图不接受 `reviewToken`。原始文件、正式审查和提交均由受信任的上层处理。命令行的 `--scope` 和 `--all` 是本机选择器。由宿主固定权限并只转发允许的调用，不能将完整目录或任意命令执行权交给受限 Agent。

### 怎样恢复多页内容

```sh
./bin/docdb -C "$PROJECT" --all restore '{"version":"v1","path":"novel/01.json","limit":20}'
./bin/docdb -C "$PROJECT" --all restore '{"version":"v1","path":"novel/01.json","limit":20,"cursor":"上页 preview.next"}'
./bin/docdb -C "$PROJECT" --all restore-fields p38 '{"version":"v1","path":"novel/01.json","limit":20}'
./bin/docdb -C "$PROJECT" --all restore '{"version":"v1","path":"novel/01.json"}' '末页 token'
```

预览一次返回本页的 `paths`、`preview.files`、`preview.objects` 和 `warnings`，总量看 `preview.fileCount`、`preview.objectCount`、`warningCount`。任一列表尚未读完就有 `preview.next`。原请求中仅更新 `cursor`。末页才包含可执行的 `token`，只有一页时首屏即末页。收到令牌后仍需明确执行确认命令，浏览本身不会修改项目。上层程序可以逐页处理，只给 Agent 转发相关片段和需要判断的异常。令牌核对恢复范围和内容，无法证明操作者实际读过每项。外改后丢弃游标，重新预览。切勿用审查提交令牌代替恢复令牌。

## 5. 输出预算与只读内存

所有常规列表默认按紧凑 JSON UTF-8 字节数计量，包含结尾换行，最多 24 KiB。`maxBytes` 允许 1,024–1,048,576。每个列表的 `limit` 范围为 1–500。每页可能少于指定条数。只有明确请求的 `get`、`basis`、`raw` 和 `status full` 会直接展开。格式化输出会增加空白字符。单行超出预算时返回 `page_too_small`，可提高预算或缩小投影。

| 命令 | 默认每页 | 继续读取 |
| --- | ---: | --- |
| `query`、`refs`、`context` | 20 | 使用原请求和 `next`。例如 `context e4m16 '{"radius":20,"limit":5}'`。简写搜索的下一页使用同条件 `query` |
| `stats`、`--all status` | 每类 40 | 返回的 `next` 填入相应命令的 JSON。校验、刷新和重建的摘要可用 `status` 续查 |
| `diff`、`--all restore` | 每类 40 | 读取 `next` 或 `preview.next`。同一对象显示至多 32 个字段名，超出时标记 `fieldsTruncated` 和 `fieldCount` |
| `diff-fields`、`--all restore-fields` | 40 | 指定对象 ID 后使用该明细查询自己的游标。审查时给 `diff-fields` 传入同一 `reviewToken` |
| `--all versions`、`--all history ID` | 40 | CLI 返回 `items`、`total`、`hasMore` 和可选的 `next`。Go 调用 `VersionsPage`、`HistoryPage` 或 `SubtreeHistoryPage`，原切片方法仅供确需全部记录的本地程序使用 |
| 批量保存的路径 | 40 | 保存结果含 `pathCount`。超限时使用 `--all receipt 回执令牌 '{"cursor":"上页 next"}'` 读取后续路径。单独查询从头开始时可指定自定义预算 |

保存回执的 `receiptToken` 对应最近一份超长清单，下一份不同的超长清单会替换它，旧令牌无法读取新结果。回执错误不撤销已写入内容。务必先看 `saved`、`indexReady` 和 `warning`。不要为了查看路径而重放写入。

### 读取器和刷新

- CLI 的普通查询和 `stream` 使用 `OpenReadOnly`。打开时仍会扫描目录，校验对象和取材快照。附件采用流式摘要。索引不保留每份原始文件和每份已展开的取材正文。调用 `Basis` 时读取对应快照并核对摘要，外部移除或损坏时返回不可用。完整 `DB` 的旧读取器则保留自己的原始字节。
- `DB.RefreshPath` 总会读取指定文件、配置和 Schema。其他文件检查设备、文件身份、大小、修改与状态变更时间。时间信息过粗、元数据变化或路径变化时重新读取。目录枚举、对象关系核对仍然发生。用 `LastScan()` 检查上次刷新的读取、复用数量和读取字节数。文件系统不能可靠报告变更时间时，使用完整 `Refresh()`。
- `Refresh` 和涉及审查、写入、恢复的检查仍核对完整输入，未变文件可沿用原解析结果。`Rebuild` 从头构建。Git 历史逐个读取对象，逐字节相同的文件可复用内存。旧视图被持有期间，其数据仍然存活。
- 当前 CLI 在未设置 `GOGC` 时采用 35，显式环境变量优先。Go 库不会修改宿主的垃圾回收参数。短命令每次都重新打开项目，连续查询时优先复用读取器或 `stream`。

## 6. 旧项目与离线交接

在本目录使用示例库检查交接内容。按对象 ID 查询段落，用公开视图和完整视图分别追踪引用，核对内部笔记的可见范围。

```sh
../../bin/docdb -C examples/cabinet --all stats
../../bin/docdb -C examples/cabinet get p38
../../bin/docdb -C examples/cabinet refs p38 '{"depth":2}'
../../bin/docdb -C examples/cabinet --all refs p38 '{"depth":2}'
```

示例目录没有预先创建的 Git 正式历史。需要演练提交时，按[说明](README.md)在新目录运行 demo。交接旧项目时独立保留原数据库和来源记录，旧写入序号不能代表审查版本。
