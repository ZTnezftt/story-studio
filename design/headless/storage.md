# 一个作品目录就是一个 DocDB 库

[项目入口](../../README.md) · [管理命令](management.md) · [公开接口](content-api.md) · [资产提取](asset-extraction.md)

StoryStudio 在 Go 进程内调用 DocDB 0.5.0。每部作品有独立 Git 仓库。读写正文、查询引用、检出历史、交接、备份都可以离线完成。运行时没有 SQLite 驱动或第二套可编辑的数据库。旧版 SQLite 作品原样保留。新版检测到 `project.sqlite` 后以 `LEGACY_PROJECT` 退出，不读取或转换旧库。

## 同一份作品的三个时间点

| 需要回答的问题 | 读取入口 | 依据 |
| --- | --- | --- |
| 磁盘刚刚改了什么 | `status`、`project-diff`、显式 `at:"work"` 的查询、`live`、`impact`、`graph` | DocDB 当前工作文件。可以包含尚未确认的外部改动 |
| 其他 Skill 和前端此时拿到什么 | [Studio 查询](language.md)、`read`、`checkout`、`catalog`、`history`、`changes`、`export` | 最近一次已保存的业务版本。外部文件待确认时按对象回读原先的证据 |
| 上次定稿是什么，改编当时看到了什么 | `versions`、`project-diff`、`tree-history`、`live` 的版本参数、`evidence` | Git 正式版本及对象引用时固定的证据。引用可以早于该正式版本 |

`version:2` 是单个对象的第二版。`commit:24` 是这部作品的第 24 次业务保存，`at` 可指定当时的读取位置。`"v4"` 是 DocDB 第四个正式版本。正式版本可以包含很多次业务保存。`submit` 不自动执行 `snapshot`。`brief.through` 也不会因为手改了一个文件就自增。

[对象正式版本](formal-versions.md) 用 `formalVersion:2` 选择单个对象的 V2。定稿事件占用一个业务保存号，引用已保存的修订和整个子树的证据摘要，不产生对象修订或 Git 快照。项目快照保留当时已有的定稿记录，不会把任何工作稿提升为正式版。

## 哪些内容必须跟作品一起走

| 路径 | 内容与约束 |
| --- | --- |
| `docdb.json` | 集合、路径、对象类别、父级和可见范围，随版本保存 |
| `creative/{novel,screenplay}/` | 作品根和章节或单集的有序 ID |
| `creative/{chapter,episode,storyboard}/` | 按章、集、分镜稿分文件。一维 JSON 数组中每条记录独立寻址。`parent` 表明归属，`children` 表明顺序，`fields` 是业务字段 |
| `types/`、`assets/` | 类型定义、全局基础卡与派生卡、逐镜选用等。`data` 为校验过的业务数据 |
| `workspace/`、`comments/` | 内部笔记与公开批注。Markdown 首行注释含 DocDB 身份、版本和引用，正文自由书写。JSON 笔记用字符串 `text` |
| `source/`、`media/`、`exports/` | 受管附件。文件内容进入正式版本，业务保存记录摘要。导出物与原件均不反写创作正文 |
| `studio/meta/project.json` | 项目标识、标题、业务保存序号和最新事件摘要 |
| `studio/meta/events/` | 每次保存一份不可变事件，含父摘要、作者、请求摘要与回执、变更、文件摘要、证据地址。原件、候选与签发在发生时记录 |
| `studio/files/` | 附件登记对象，不接受手工改写 |
| `.docdb/snapshots/` | 每版对象的不可变证据，正文、恢复与引用共用。引用的 `basis` 指向同一份证据，`version` 和 `at` 保留业务时点 |
| `.git/` | 正式版本与基线。备份和迁移目录时须保留隐藏目录 |

原始小说随导入事件保留。改工作本或确认同步后，`original` 仍给出导入时的原始字节。作品 ZIP 中的小说 TXT 按原件交付。要读修订小说，使用 `checkout`。写正文时给管理 CLI 标准 JSON 或局部修改，不要求编剧、导演维护以上磁盘结构。

## 存储如何读写

1. 每个请求从 DocDB 取得同一次扫描的只读视图，核对项目头、事件链、版本顺序及证据摘要，构造进程内的历史定位表。没有常驻进程时，新命令需要重新读取受管文件。连续调用可用 NDJSON 或本机 HTTP 复用索引。
2. 对外编辑走 Headless 的对象版本、`baseHash`、字段校验、输入凭据和手改保护。`get` 给出的 `ifMatch` 将对象版本和完整摘要编码为一个值，`save` 解码后交给同一套编辑校验。写入前取得 DocDB 写会话，持有者标签通过 `LeaseID` 在本地关联，令牌由 `ValidateSession` 校验。文件批次的原生写锁只在落盘期间占用。创作期间保留写会话并按需续期。
3. 同批新版本先生成证据，再解析彼此的引用。证据中保留目标版本和取材位置，省去递归嵌套的证据摘要。这样同批可以相互引用。待写数组、内部笔记、证据、事件及新项目头进入同一个有条件的批次。旧请求重发先查回执。
4. DocDB 校验当前文件摘要，写入恢复日志后逐文件完成替换。其他受管读取如遇未完成批次会报 `RECOVERY_REQUIRED`，不能把半批数据当成成功。外部编辑器仍可能在此时直接看到部分文件。
5. `check` 会重新核对对象版本、当前记录、取材证据和引用，`rebuild` 重新读取受管文件并验证。备份只发布通过独立打开及完整性校验的目录。`.docdb/` 下的进程锁、写会话和未完成批次不会作为作品版本保存。

### 集成边界

[内嵌库](../../third_party/docdb/)和[独立 CLI 入口](../../cmd/docdb/main.go)基于 DocDB 0.5.0。[UPSTREAM.sha256](../../third_party/docdb/UPSTREAM.sha256) 保留上游库基线，[EMBEDDED.sha256](../../third_party/docdb/EMBEDDED.sha256) 列出本分支内嵌库的 Go 源码及其摘要。两个程序都直接引用同一份内嵌库和根目录的 vendor 依赖。在仓库根目录可以离线构建并核对两种客户端的写锁和恢复行为。

```sh
(cd third_party/docdb && shasum -a 256 -c EMBEDDED.sha256)
go build -trimpath -o bin/studio ./cmd/studio
go build -trimpath -ldflags="-s -w" -o bin/docdb ./cmd/docdb
python3 -B tests/docdb_integrity.py
```

开发期只维护当前 Headless 格式 5。初始化直接写入当前项目头和集合配置，包括 notes 的引用授权设置。项目格式或配置不匹配时，Studio 拒绝打开、写入或恢复，不在原地迁移。DocDB 的通用 FileBatch.ConfigChange 仍可执行受限的集合配置变更。恢复日志只接受当前字段，未知字段会中止恢复并保留日志。

Studio 通过 `OpenWithOptions` 打开作品。达到 1 MiB 的纯附件在扫描和检出 Git 历史时分块计算 SHA-256，保留路径、大小和摘要。配置、Schema、集合正文和取材快照始终按原方式读取。显式读取附件时再次核对摘要，若工作目录中的原件已被替换或移除，则返回冲突。备份在临时目录中分块复制，逐个核对工作稿及 Git 文件，独立重开并通过校验后才发布。

Studio 在元数据附件中仅排除 Finder 产生的普通文件 `studio/meta/.DS_Store` 和 `studio/meta/events/.DS_Store`。它们不参与业务记录计数、工作稿差异、快照和备份。程序保留磁盘原件。符号链接、其他未知元数据、孤立事件及被篡改的证据仍按原规则检查。DocDB 默认打开方式不排除附件。

常驻 Store 使用 `RefreshCached`。保存前后仍枚举全部受管路径，按可靠的文件元数据复用未变内容，事务内按内容摘要检查写入目标。普通 `Refresh` 重新读全部字节，`Rebuild` 同时重建解析结果。扫描最多保留 32 组目录句柄，超出部分从项目根读取。详见 [DocDB 扫描统计和查询索引](../../third_party/docdb/README.md#内嵌版的读写成本)。

工作区指纹不变时，Store 直接复用已验证的业务历史。指纹改变后，从最新事件沿父摘要回查，只有在原保存号遇到相同的事件摘要时才复用此前解析的历史，按顺序追加新事件。旧事件和各版证据的文件摘要仍逐一核对。检查失败会丢弃本次使用的历史缓存。新进程和历史快照读取仍从头还原，不写入额外的索引文件。

[Studio 查询](language.md)在磁盘与保存稿一致时直接复用 DocDB 索引。读取早期业务保存号或遇到待处理文件时，按当时的记录清单构造 `WithRecords` 只读视图。仅在文件摘要一致且该时点之后没有写过此文件时复用扫描内容。其他文件从各对象保存的证据重建，当时尚未创建的对象不会进入查询。`WithModel` 在授权后提供创作字段和同级顺序。常驻进程最多缓存一个投影视图，项目扫描指纹、工作区或查询时点变化会令缓存失效。Git 快照每次按所选标签重新打开。

当前工作稿的跨范围查询使用 `ReaderWithApprovedRefs`。只有引用文件与已确认记录一致，且引用目标、范围、集合及历史证据核对通过时，才允许公开这一跳笔记。引用文件有未确认修改时，其引用暂时不能授予公开可见性。已确认引用指向的笔记自身有改动时，仍可查看工作稿影响，导出按原来固定的版本。目标可见不代表其他来源、关系类型或历史摘要获批。受限读取、反查、遍历、计数及分页均按批准的引用过滤。

普通 DocDB Reader、At 和 ScopedDiff 仅按指定范围读取，Git 提交本身不授予跨范围权限。Headless 通过只读 WorktreeAt 读取正式版本，按该版本的项目标识、事件和文件摘要重新核准引用。缺少项目头或标识不匹配时没有跨范围授权。管理员仍使用独立的全量入口。

| 场景 | 使用的接口 |
| --- | --- |
| 读取 | `DB.Worktree` 提供同一时点的原文、摘要、诊断及索引。普通查询使用 `Reader`，受信任的管理操作使用 `Admin` |
| 保存 | `PrepareEvidence` 先生成每个版本的取材摘要，`SaveFilesInSession` 将 `FileBatch` 中的整组正文、证据、事件和项目头写入同一事务。按摘要恢复历史时使用 `ReadEvidence` |
| 反查和影响范围 | `IncomingIDs` 在干净工作区分页反查直接使用者。历史与待确认稿按已保存的边展开。`FindMapped` 把变化原因和待确认来源计入分页大小 |
| 备份 | 有会话时使用 `AcquireWriterInSession`，空闲时使用 `AcquireWriter`。备份完成后只释放本次写锁，原会话保留 |

切换开发版本前结束原客户端的写会话。重新编译 studio 与 docdb 时使用同一份内嵌源码。业务写入统一使用 `bin/studio`。旧客户端、直接 Git 操作或外部编辑器可以绕过业务校验。工作目录只供受信任的本机调用者使用。

## 检查改稿影响

将 P 设为已有作品目录，在仓库根目录执行以下只读查询。

```sh
bin/studio "$P" brief '{"limit":1}'
bin/studio "$P" project-diff '{"limit":30}'
bin/studio "$P" find '{"at":"work","collection":"paragraphs","limit":5,"select":["key","text"]}'
bin/studio "$P" impact '{"workspace":"both","collection":"blocks","limit":5}'
bin/studio "$P" asset audit
```

- 从 `project-diff` 的对象 ID 起查 `graph`。默认 `incoming` 追使用者，`outgoing` 寻找依据，`depth` 控制深度。被公开对象明确引用的 workspace Markdown 笔记在默认 graph 中可见；要同时看全部内部笔记，用 `workspace:"both"`。当前对象的内容见 `live`，当时引用的内容用 `evidence` 指定使用者 `target` 和来源 `source`。
- `impact` 仅列出直接取材已经不同的对象，`changedReferences` 按使用者去重，`changed` 展开具体边，`pendingTargets` 标出尚未确认的来源。多跳可达、直接取材变化和文本命中要分别看。有诊断或 `incomplete` 时先看缺失与解析错误。
- 章名或未引用的段落也属于差异。检查整棵来源树时，待同步阶段用 `project-diff` 和 `subtree:true`，确认后可用剧本根的 `basis.target` 与 `basis.at` 调用 `history`，传 `scope:"tree"` 和 `after`，不要求上一次取材刚好落在 Git 版本点。
- 只修改分镜可以反查剧本和小说。上游是否需要改、旧改编是否保留、是否需要新的资产派生都由人或 Agent 决定。

## 同步、正式提交和恢复

外部文件未确认时，先看 `status.files` 和 `sync` 预览。要纳入时，带写会话、相同 `paths`、`previewId`、`confirm:true` 和新的 `requestId` 再调用 `sync`。`formatOnly` 表示只登记排版变化，不递增正文版本。创作内容由 Agent 代为同步也保留手改保护。格式损坏、标识或引用被改、版本不符、删除文件、未审冲突需要单独核对。

正式提交前运行 `review`，带其 `token` 作为 `reviewToken` 翻完 `project-diff` 每一页，查 `impact`、未决候选和必要的内部记录。确认该处理的修改已处理，有意沿用的旧依据可保留。最后才用同一 `reviewToken`、`message` 和 `confirm:true` 调用 `snapshot`。文件、基线或审查点变化后重新检查。Git 干净时仍可能有保留旧依据的记录。

写入中断后先运行 `bin/studio "$P" recover '{"preview":true}'`。诊断只读，核对已发布清单、独立副本、备份、目标及交换文件。它不会打开半批作品，也不会推断业务保存号。事务清单或备份损坏时停止并保留现场。

| state | 如何处理 |
| --- | --- |
| idle | 没有已发布的待恢复批次。`emptyTransactions` 仅列出发现的空事务目录，程序不会清理它们 |
| conflict | `conflicts` 按清单顺序列出冲突路径。先在项目外完整保全现场和外部稿，再按授权人工核对。不要直接覆盖旧稿、删除日志、交换文件或证据 |
| ready | 使用原会话运行 `bin/studio "$P" recover '{"confirm":true}'`。无会话凭据时等租约到期。确认时重新检查磁盘及写权限，发现冲突会停止并返回 `RECOVERY_REQUIRED` |
| replayed | 已接续完成。执行 `check` 并按原 `requestId` 查 `receipt`。重试原请求不得另换请求号 |

`entryCount` 包含正文、证据和元数据。`alreadyInstalled` 是开始时已就位的数量，`remainingCount` 不含冲突项。`installedCount` 只计本次实际安装。若中断发生在文件安装完毕之后，仍可能 `replayed=true` 且 `installedCount=0`。确认回执的 `recovered=true` 表示已能打开作品，是否重放以 `replayed` 为准。
