# DocDB 0.5.0 · 本地版本化文档库

用 Go 加载一个项目目录，把 JSON 和 Markdown 里的对象映射到集合。Agent 先查少量结果，再按 ID 读取原文、前后文和引用。文件可以用普通编辑器修改。正式版本由 Git 记录，查询索引只在内存中存在。

**0.5.0**　Go 宿主可从同一视图读取原稿、预制证据并整批保存，使用投影分页和直接反查。详见 [StoryStudio 存储约定](../../design/headless/storage.md)和[公开 API](worktree.go)。项目文件与历史证据沿用原格式。

**0.4.0**　修改已有文件时逐项核对读取版本。前端和 Agent 可用带时限的写会话保留多次调用之间的写权。`history ID '{"subtree":true}'` 按正式版本汇总整棵子树的变化。常规列表默认每页最多 24 KiB。详见[操作约定](OPERATIONS.md)。

**从 0.3 升级**　文件、标签和普通审查令牌沿用原格式。已有文件的 `update`、`delete`、`move`、`insert` 和 `pin` 每一项都必须带批次开始前的 `ifMatch`，缺失会使整批返回 `conflict`。空数组可用 `--all revision 相对路径` 获取文件版本。`pin` 继续校验目标摘要。先升级所有受管写入端，0.3 及更早版本不了解写会话。外部编辑器和原生 Git 可以直接修改文件，写入时仍须检查原始读取版本。

**从 0.2 升级**　项目文件、Git 标签和审查令牌沿用原格式。现有脚本需要为 `pin` 添加源和目标版本，按 `history`、`versions` 返回的 `items` 和 `next` 读取列表，并重新生成恢复预览。未完成的普通审查仍可沿用原令牌，建议重新从第一页取明细。

## 宿主集成

本分支的 [WithRecords 和 WithModel](model.go) 供可信 Go 宿主组装只读历史视图，在原有可见范围内映射业务字段、声明空集合的 Schema、按父记录排列子项。宿主的元数据和行投影计入响应分页预算。StoryStudio 的调用方式见[查询与保存](../../design/headless/language.md)。

## 双格式输出

默认输出 JSON。在命令后加 `--format agent` 阅读紧凑标签，加 `--json-out` 将同次结果的完整 JSON 留在库外新文件。新 JSON 请求使用 `exec`，可信管理方可用 `--all exec` 提交[批量写入](../../design/docdb/write.md)。query 和 stream 支持 `op` 只读请求。查字段、查询条件、分页、引用和用量实测见[双格式输出与读写请求](../../design/docdb/output.md)。

```sh
../../bin/docdb -C examples/cabinet query '{"op":"find","collection":"paragraphs","select":["text"]}' --format agent
```

## 先试一次

本目录为 StoryStudio 内嵌的上游库。以下独立命令行示例在 `third_party/docdb` 中执行，使用根目录提供的程序。只在空目录或示例副本中练习写入。StoryStudio 作品请用 `bin/studio` 保存。

```sh
../../bin/docdb -C examples/cabinet search 柜门 shots
../../bin/docdb -C examples/cabinet query '{"collection":"assets","filter":{"aliases":{"$fuzzy":{"value":"铁桂","mode":"phonetic"}}},"fields":["name"]}'
../../bin/docdb help
```

第一条命中镜头 `e4m16`，返回动作字段、短摘及从 0 开始的字符位置 2。第二条用同音字找到“值班室铁柜”。示例目录本身没有正式版本，演练写入、审查和恢复请用下面的独立副本。

### 多步写入要事先领用写会话

单次保存和提交各自持有一次内核锁。多个客户端可能交替执行命令时，任务发起方先执行 `../../bin/docdb -C "$PROJECT" --all session acquire`，将仅此一次返回的 `sessionToken` 作为 `DOCDB_SESSION` 传给任务内的后续写命令。在同一会话内读取原文、保存、审查。默认 900 秒，可用 `session renew` 续期，用 `session release` 释放。`--all session status` 可只读查看占用。完整的领用与释放示例见[操作约定](OPERATIONS.md)。下节为隔离的单客户端演示。

### 练习从外部改稿到局部恢复

```sh
DEMO=$(mktemp -d)
../../bin/docdb -C "$DEMO" demo
echo "$DEMO"
../../bin/docdb -C "$DEMO" refs p38 '{"depth":2}'
```

`demo` 仅在空目录创建示例，固定三处对象的引用依据，生成独立 Git 仓库与 v1。可直接在编辑器里打开输出目录的 `novel/01.json`，把“柜门弹开”改为“抽屉滑出”，保存。以下每条命令都是新进程。

```sh
../../bin/docdb -C "$DEMO" --all diff
../../bin/docdb -C "$DEMO" search 抽屉
../../bin/docdb -C "$DEMO" --pretty refs p38 '{"depth":2}'
../../bin/docdb -C "$DEMO" basis e4b16 p38
../../bin/docdb -C "$DEMO" get e4b16
../../bin/docdb -C "$DEMO" get p38
```

读过两份内容后，保留各自的 `revision`。把下面两种占位文字替换为对应的摘要。若保存时小说或剧本已被外部改动，整批拒绝。重新核对稿件后再决定如何处理。

```sh
../../bin/docdb -C "$DEMO" --all save '[
  {"op":"update","id":"e4b16","ifMatch":"剧本摘要","$set":{"text":"值班员转动钥匙，抽屉滑出"}},
  {"op":"pin","id":"e4b16","target":"p38","ifMatch":"剧本摘要","targetIfMatch":"小说摘要"}
]'
../../bin/docdb -C "$DEMO" query '{"collection":"shots","filter":{"$refsChanged":true}}'
../../bin/docdb -C "$DEMO" context e4m16 1 action
```

只改小说时，`e4b16` 的直接依据变化。更新剧本并重新取材后，两个镜头才会报告直接依据变化。下面只调整其中一个镜头，保留另一处改编。

```sh
../../bin/docdb -C "$DEMO" get e4m16
../../bin/docdb -C "$DEMO" get e4b16
# 用刚读到的镜头和新剧本摘要替换下方占位文字
../../bin/docdb -C "$DEMO" --all save '[
  {"op":"update","id":"e4m16","ifMatch":"镜头摘要","$set":{"action":"抽屉滑出"}},
  {"op":"pin","id":"e4m16","target":"e4b16","ifMatch":"镜头摘要","targetIfMatch":"新剧本摘要"}
]'
../../bin/docdb -C "$DEMO" --all review
```

### 查看审查明细

从 `review` 取得 `token`。每次成功只返回五个字段。例如，模拟百集首次审查的输出如下，令牌已缩写。

```json
{"token":"…","added":9142,"modified":0,"deleted":0,"hasMore":true}
```

前三个计数都是**文件数**。一个 JSON 文件中改了多个对象只计一次。这里的 `hasMore` 表示文件变更超过默认一页的 40 条。即使它为 `false`，一个文件也可能包含很多对象。查看详情时从 `diff` 第一页开始。

```sh
../../bin/docdb -C "$DEMO" --all diff '{"reviewToken":"审查令牌","limit":2}'
```

把占位文字替换成实际值。若 **`diff.hasMore` 为 `true`**，保留令牌、范围与每页条数，将上页的 `next` 填入下一次的 `cursor`。文件与对象各自最多返回 `limit` 条。按需查看原文。

```sh
../../bin/docdb -C "$DEMO" --all diff '{"reviewToken":"审查令牌","limit":2,"cursor":"上一页的 next"}'
../../bin/docdb -C "$DEMO" --all raw storyboard/04.json
```

单独浏览差异仍可使用 `--all diff`。审查期间建议每页都带上 `reviewToken`。若有外部改动，重新执行 `review` 并从第一页开始核对。确认完毕后才把本轮 `token` 传给 `commit`。筛选或分页不改变正式提交范围。

```sh
../../bin/docdb -C "$DEMO" --all commit '审查令牌' '第四集改抽屉'
../../bin/docdb -C "$DEMO" --all diff '{"from":"v1","to":"v2","id":"board-04","subtree":true}'
../../bin/docdb -C "$DEMO" --all history board-04 '{"subtree":true,"limit":5}'
../../bin/docdb -C "$DEMO" --at v1 get e4m16
../../bin/docdb -C "$DEMO" --all restore '{"version":"v1","id":"e4m16"}'
../../bin/docdb -C "$DEMO" --all restore '{"version":"v1","id":"e4m16"}' '恢复预览令牌'
```

恢复只修改工作区。若 `preview.hasMore` 为真，把 `preview.next` 放入原请求的 `cursor` 继续。最后一页才包含 `token`，单页恢复首次就会收到。确认时传原请求和该令牌。恢复整份文件时，把 `id` 替换为 `path`。

### 如何少读一点

- `diff` 默认比较公开范围内可见的逻辑对象和相应文件。完整文件、原始字节、内部笔记、快照和正式审查仅供项目管理者通过 `--all` 读取。
- `query`、`refs`、`context` 默认每页 20 项。差异、状态、历史等默认每类 40 项。单页可能因字节预算提早结束，以返回的 `hasMore` 为准。
- `diff-fields` 专门分页返回一个对象的完整变化字段名。查看恢复方案中的字段时使用 `restore-fields`。大批保存后用 `receipt` 继续查路径，无须再次提交写入。
- `get`、`basis`、`--all raw`、`--all status full` 会显式展开详情。确有需要时再调用。

```sh
../../bin/docdb -C "$DEMO" diff '{"collection":"shots","limit":5}'
../../bin/docdb -C "$DEMO" diff-fields '{"id":"e4m16","maxBytes":4096}'
../../bin/docdb -C "$DEMO" --all versions '{"limit":5}'
../../bin/docdb -C "$DEMO" --all history e4m16 '{"limit":5}'
```

## 定义项目

`../../bin/docdb -C ./my-project init` 创建默认配置和专用仓库，保留已有 `docdb.json`。只有读写需求时直接创建配置和数据即可。参考 [小样本](examples/cabinet/docdb.json)。

```json
{
  "version": 1,
  "collections": {
    "boards": {"files": "storyboard/*.json"},
    "shots": {
      "files": "storyboard/*.json",
      "path": "$.shots[*]",
      "inherit": ["episode"],
      "schema": "schemas/shot.json"
    },
    "notes": {"files": "notes/**/*.md", "scope": "internal"}
  },
  "synonyms": {"柜子": ["铁柜", "储物柜"]},
  "attachments": ["media/**"]
}
```

- 一个受管文件可以映射多个集合。`files` 支持常规路径通配和独立的 `**` 目录段。仅收录匹配的普通文件、配置、声明的 Schema、快照和附件。路径用 `/`，不接收越界路径或受管符号链接。
- `path` 默认 `$`，支持 `$[*]`、`$.shots[*]`、`$.scenes[*].blocks[*]` 等属性与数组遍历。仅提供这一小部分路径语法。`match` 可用顶层字段等值条件区分同数组中的对象种类。
- 身份字段 `idField` 默认 `id`。所有集合共享稳定、非空的字符串 ID。`key` 可作为业务短码。重排按实际数组顺序。父级由最近的已登记祖先推断，也可用 `parentField` 显式指定。
- `inherit` 只继承标量，优先保留自己的字段。查询可见继承值。更新请改来源对象。已登记的子对象独立参与搜索和差异比较，父级不会重复返回整组子项。
- `schema` 指向本地 JSON Schema 文件，按对象原始结构校验。默认草案为 2020-12。可引用已登记的 Schema，不从网络加载。缺 ID、重复 ID、非法 JSON、校验失败和悬空引用会进入诊断。
- `scope` 默认 `public`。同一物理文件采用同一可见范围。外部调用只暴露应用指定的 `DB.Reader(...)`。CLI 的 `--all`、`--scope` 用于可信本机操作，不提供操作系统级访问控制。持有项目目录的人能直接读取文件和历史。
- Markdown 默认按 `.md` 识别，亦可设 `format: "markdown"`。建议第一行写 `<!-- docdb {"id":"n1","refs":[{"kind":"source","target":"p38"}]} -->`，其余正文自由书写。无头信息的 Markdown 仍可查，临时 ID 为 `md:相对路径`，移动后会变化。刷新不替用户补写文件。
- 附件按文件字节比较，纳入正式 Git 树，支持整文件恢复。配置、Schema、集合文件和取材快照即使匹配附件规则，也按各自的文档类型处理。只读索引分块计算纯附件摘要。可写库处理大附件时可以[启用分块读取](#内嵌版的读写成本)。

## 查询协议

`query` 的参数是一份 JSON。使用 `-` 时从标准输入读取。没有 HTTP 服务或兼容 MongoDB 的网络协议。查询表达式由本地 Go 代码解释。

```json
{
  "collection": "shots",
  "filter": {
    "episode": {"$gte": 4, "$lte": 8},
    "characters.name": "值班员",
    "camera.move": {"$contains": "推进"}
  },
  "$search": {"any": ["钥匙", "柜门"], "exclude": ["衣柜"]},
  "sort": ["episode", "-duration"],
  "fields": ["action", "camera.move"],
  "limit": 5
}
```

| 场景 | 表达式或选项 |
| --- | --- |
| 精确、范围、集合 | 标量或 `$eq`、`$ne`、`$gt`、`$gte`、`$lt`、`$lte`、`$in`、`$nin`、`$exists` |
| 文本 | `$contains`、`$startsWith`、`$endsWith`、`$like`、`$regex`、`$fuzzy` |
| 逻辑 | `$and`、`$or` 接过滤器数组，`$not` 接单个过滤器。字段默认求交集 |
| 数组 | `characters.name` 搜索任意成员。`characters.1.name` 指定下标。`$elemMatch` 要求多个条件由同一成员满足 |
| 全文 | `"$search":"柜门"` 或 `"$search":{"all":["钥匙","锁孔"],"exclude":["柜门"]}`。同义词用 `{"any":["柜子"],"synonyms":true}`，按项目字典单向展开 |
| 范围 | `collection`、`parent`、`path`、`filter` 和 `$search` 可组合。`text` 是搜索简写 |
| 输出 | 默认最多 20 条，`limit` 取 1–500。`fields` 显式展开字段，保留 ID。`countOnly:true` 只计数 |
| 分页 | 把返回的 `next` 作为下一次同一查询的 `cursor`。默认按匹配代价再按 ID。`sort` 字段前的 `-` 表示降序，最终用 ID 破同值。视图或权限变化时旧游标会失效 |
| 引用 | `{"filter":{"$refsChanged":true}}` 查找直接取材内容变化的对象。`refs` 按 `incoming` 或 `outgoing`、`kinds`、`depth` 限定路径 |

### 模糊匹配的选择

- 普通关键词按原文子串匹配，区分大小写，支持一字、两字中文。默认全文检索对象的字符串值，排除 ID、引用和父级元数据。`offset` 和 `length` 按 Unicode 码点计算，`offset` 从 0 开始，`excerpt` 是局部短摘。
- `$like` 全字段匹配，`*` 匹配任意长度，`?` 匹配单个字符，反斜杠转义。`$regex` 使用 Go 正则语法。
- `{"$fuzzy":"铁桂"}` 默认在字段内找最接近的子串，允许一次增、删或替换。同距离优先同音候选。两字词只差一个字时可能产生较多候选。
- `{"$fuzzy":{"value":"铁桂","mode":"phonetic","maxEdits":1}}` 只允许汉字同音替换。忽略声调，接受字典中多音字的任一读音，不做语境消歧。英文、数字和标点仍要求相同。
- `mode:"whole"` 比较整段字段，`mode:"edit"` 是默认子串模式。最多 96 个字符，`maxEdits` 在 0–3 之间且小于词长。单字使用原文匹配。也可在 `$search` 中写 `{"$fuzzy":...}`、`{"$regex":...}` 或 `{"$like":...}`。
- 按对象去重。一个对象默认给出一个命中位置。多关键词可分布在同一对象的不同字段中，全文检索只提供线索。引擎不会据此创建引用或改写其他对象。

### 让 Agent 连续查询

命令行的 `stream` 对每一行输入返回一行 JSON，复用已打开的索引。单行 `:refresh` 重新扫描。普通 CLI 每次启动都读取当前目录。

```sh
printf '%s\n' '{"$search":"柜门","limit":2}' ':refresh' '{"collection":"assets","countOnly":true}' | ../../bin/docdb -C examples/cabinet stream
```

纯查询可用 `docdb.OpenReadOnly(projectDir)`，返回的 `ReadStore` 提供 `Reader`、`Admin` 和 `Refresh`。它只保存查询所需数据，获取取材原文时按摘要读取并核对快照。快照外部丢失或损坏时读取会失败。

需要写入或跨版本比较时，Go 端可以直接持有 `DB`。读取器固定在创建时的视图，刷新或保存后须重新获取。用同一个读取器完成多页查询，结果不会被后续变动打乱。

## 内嵌版的读写成本

常驻客户端可在请求之间调用 `RefreshCached`。保存前后仍会枚举整个受管目录，检查新增、删除和替换。大目录通过同一个已打开的目录句柄并行读取文件元数据，最多同时检查 4 个条目，按文件名顺序处理结果。设备、文件号、大小、修改时间和状态变更时间都相同且时间精度可靠时，扫描可以沿用旧视图的字节。刚写入的文件、配置、Schema 和时间不可靠的文件会重新读取。事务对目标文件和日志副本仍逐次核对内容摘要。

- `db.LastSaveScans()` 分别返回最近一次进入磁盘校验阶段的保存前、保存后统计。`Read`、`Reused` 和 `Bytes` 只计工作区扫描，不含事务日志或 Git 的 I/O。跳过或失败的扫描返回零值。
- `Refresh` 重读全部字节，`Rebuild` 还会丢弃解析缓存。默认 `Open` 把全部受管文件保存在内存，重读大文件时逐块比对旧内容。只读检索大附件项目可用 `OpenReadOnly`。
- 可写库可选 `docdb.OpenWithOptions(projectDir, docdb.OpenOptions{StreamAttachmentsAt: 1 << 20})`。这个例子对至少 1 MiB 的纯附件分块计算摘要，配置、Schema、集合文件和取材快照不受影响。阈值小于等于零时与 `Open` 一致。扫描、差异比较和恢复预览仍覆盖完整内容，历史附件按对应 Git 对象读取。
- 宿主可在 `OpenOptions.ExcludeAttachments` 列出应排除的纯附件相对路径。按完整路径匹配，通配符无效。该选项仅影响当前句柄的工作稿及 Git 视图，并禁止通过该句柄写入这些附件。配置、Schema、集合正文、快照和受管符号链接检查不受影响。
- `Worktree.Read` 显式返回完整的 `[]byte`，需要容纳单个文件。启用分块读取后，工作稿附件如果已被改动或删除，旧视图读取时返回 `ErrConflict`，调用方应刷新后复核。已取得的正式版视图不会回退到工作目录取数据。
- 一次历史查询先按正式标签取得首版文件，再按相邻的正式版本比较变动路径。每组最多 64 版，共用一个 Git 进程分块读取文件内容，未变文件复用上一版的数据。`docdb.json` 变化时重读该版完整文件树，按新配置重新判断文件类型。Git 无法批量比较时逐版读取，工作稿和其他请求不共享本次历史数据。
- 同一视图的 `Find` 按需建立集合、父级、路径和字符串 `key` 等值索引。筛选后仍逐项核对可见性，再计数和分页。默认顺序的普通列表复用 ID 顺序，全文搜索及自定义排序仍需处理候选记录。索引随视图保存在内存中。

```go
db, err := docdb.Open(projectDir)
if err != nil { return err }
reader := db.Reader("public")
page, err := reader.Find(docdb.Query{
    Collection: "shots", Filter: docdb.Doc{"episode": 4},
    Search: "柜门", Limit: 5,
})
if err != nil { return err }
for _, hit := range page.Items {
    fmt.Println(hit["id"], hit["excerpt"])
}
```

## 在 StoryStudio 中验证

当前目录包含内嵌库源码及查询样例。[独立 CLI](../../cmd/docdb/main.go) 与 [Studio](../../cmd/studio/main.go) 共用这份库和根目录的 [Go 依赖](../../vendor/modules.txt)。在 StoryStudio 根目录执行以下命令。

```sh
(cd third_party/docdb && shasum -a 256 -c EMBEDDED.sha256)
go test -race ./...
go vet ./...
go build -trimpath -o bin/studio ./cmd/studio
go build -trimpath -ldflags="-s -w" -o bin/docdb ./cmd/docdb
python3 -B tests/docdb_integrity.py
go test ./third_party/docdb -run '^$' -bench 'Benchmark(OpenMedia|RestoreMedia|HistoryMedia|PatchDocument|SmallSaveWithMedia|IndexedFind|GraphQueries|DiffDocuments|RefreshFileStamps|BatchEvidence)' -benchmem
```

[管理 CLI](../../README.md) · [写入、Git、恢复与迁移约定](OPERATIONS.md)
