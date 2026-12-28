# StoryStudio CLI 输入输出与 Agent 上下文开销

**用 `handoff` 接手，用 `--compact` 查看结果，用 `--full-out` 留存同次完整回执。** 完整检出、提交映射和版本依据由调用方保管。CLI 沿用原有对象 ID、归档和版本机制。新增展示选项不参与业务请求摘要。

在同规模合成项目中，导入、预览、提交三份响应合计从 44,404 降到 211 个 token。逐集流程的 180 份草稿响应合计从 96,868 降到 40,701 个。这里统计 `o200k_base` 编码的响应文本，不含创作正文的生成或模型调用开销。

## 当前调用方式

在仓库根目录执行。P 为临时项目，按实际值替换 ID、已读位置和行号。双区摘要与单集上下文含内部资料，只在本机管理端使用。

```sh
T=$(mktemp -d)
bin/studio "$P" handoff '{"limit":1}'
bin/studio "$P" changes '{"workspace":"both","after":0}' --compact
bin/studio "$P" catalog '{"parent":"剧本根ID","fields":["id","key","title","position"],"limit":60}'
bin/studio "$P" read '{"target":"workspace/分集规划.md"}' --raw
bin/studio "$P" episode-context '{"target":"单集ID","planLines":[2,3]}'
bin/studio "$P" checkout '{"target":"单集ID"}' --compact --full-out "$T/episode.json"
bin/studio "$P" locate "{\"basisFile\":\"$T/episode.json\",\"keys\":[\"b4\"]}" --compact
```

### 接手和分页

- `handoff` 默认每组显示 3 条。检查 pendingCount、diagnosticCount、incomplete、changedReferences、openCount、git、diff 和截断标记。recentCount 统计全部历史的变更项。若已完整读至某次保存，传 `after` 获得 saved 区间计数。expand 列出适合继续查的命令。按需用 `status`、`impact {"workspace":"both"}`、`proposal` 和 `project-diff` 展开。
- `changes --compact` 将同一页同一提交的公共字段提至 groups，组内 items 保留逐项信息。同一提交可能跨页。逐页原样传回 data.next，其中固定 through、offset、筛选和 view。上界内的双区明细全部读完才推进读取位置。外层 commit 可能已更新，首个双区回执的 pendingFiles 另行核对。
- `catalog` 用 parent 保持剧本内的集序。fields 指定目标列，省略 fields 时 `--compact` 默认保留定位、版本、保护状态和可用的标题。跨页复用原条件和 data.at，把 nextOffset 作为 offset。多部剧本可能使用相同短名，跨根检索时保留 root。
- `project-diff` 省略 workspace 或传 both 时查全项目，creative 和 internal 只查对应范围。正式快照审查必须使用全项目差异，绑定 reviewToken，逐页把 next 放进 cursor，其余条件保持一致。handoff 不消耗审查页。

### 读写与恢复

- `--compact` 支持 import、preview、validate、submit、adopt、reject、receipt、read、checkout、locate、catalog、changes、brief、status、handoff 和 episode-context。NDJSON 每行可以设顶层 `"view":"compact"`。失败返回完整错误和非零退出码。`read --raw` 原样输出 text，错误走标准错误。需要保护状态和版本时使用 JSON。
- `--compact --full-out 新文件` 在项目外以 0600 权限独占创建成功回执。文件保留本次原查询及分页范围内的完整结果。显式 fields、limit 和本身有界的 handoff 不会扩展为全量。若提交后写文件失败，退出码非零，标准输出保留完整回执，先查 receipt 再决定是否原样重试。禁止把会话凭据传给创作方。
- 正式创建的精简回执保留根 ID、数量和笔记，隐藏 keys。预览保留 preview 标记并移除创建时的临时 ID 映射。只有新建内部笔记且预览正文与请求完全一致时，才以 verifiedTextChars 代替回显。修改旧稿仍能检查前后差异。候选须经明确采用，正式 ID 从含 keys 的完整回执取。
- `checkout --compact` 在 data.content 保留作品层次、章题和场次。段落为 `[key,text]`，内容块为 `[key,kind,text]`，有其余属性时追加一个对象，含 speaker、delivery、tone、extra 等。引用笔记仅列定位、版本和变化标记。需要完整产物可在本地用 `jq -ce '.data.product' "$T/episode.json"` 提取。提交使用原始完整检出文件。
- 导入纯文本时 `shortKeys:true` 生成 c1 和按非空行编号的 p1、p2 等短名，保留原件字节。检出小说后可用 [prepare.py](../../.agents/skills/story-project/scripts/prepare.py) 的 `--excerpt` 配合 `--chapters` 或 `--paragraphs` 取选区，`--draft-request` 为一集生成新建草稿的请求。已有草稿按版本修订。每一集都要提交并回读复核，详见[逐集保存和中断恢复](../../.agents/skills/story-project/references/creative.md#分阶段保存与恢复)。
- `locate` 接受同一次完整检出的 basisFile 和 1 至 1000 个互异短名。edit 或 candidate 可在 edits 中用 key。检出凭据的 editHead 绑定原始保存历史，覆盖相同提交号、相同正文但不同引用或保护状态的副本。提交和采用时核对项目、检出树、版本、待同步文件和集序。不能混用显式 target、base、baseHash、order 或 pinned。遇到冲突先查差异。
- `episode-context` 用 target 指定已入库的集，用 number 指定内部草稿，二选一。默认读 `workspace/创作配置.json`、`workspace/分集规划.md`，可用 config、plan 改路径。planLines 按从 1 开始的闭区间取正文，省略时仅展示规划摘录。附上集末两块、固定版本的取材、显式关联的笔记、after 之后的相关人工变更和未决候选。每组默认 8 条、每段 600 字，可用 limit 和 textLimit 调整。检查 missing、pending、stale、viaStale、invalidBasis、invalidSources 和截断标记，回查原文后再决定。

以下是单集改稿候选请求。把 basisFile 改成上面保存的完整文件路径，确认 b4 存在后，将请求存为 `$T/edit.json`。在[持锁](management.md#项目独占)且获准保存候选时执行。

```json
{"mode":"candidate","requestId":"line-b4-take1","basisFile":"/临时目录/episode.json","edits":[{"key":"b4","set":{"text":"我来核对。"}}]}
```

```sh
bin/studio "$P" preview "@$T/edit.json" --compact
bin/studio "$P" submit "@$T/edit.json" --compact --full-out "$T/saved.json"
bin/studio "$P" receipt '{"requestId":"line-b4-take1"}' --compact
```

## 合成项目复测

[规模测试](../../tests/agent_scale.py) 通过真实 CLI 在临时目录运行。批量样本包含 11 章、635 段原著、60 集剧本、78 场、621 个内容块和 4 份笔记，2 次业务保存，共 1,411 个对象。逐集样本单独保存配置、原著、规划、60 份草稿及汇总剧本，共 64 次业务保存、1,469 个对象。两组都使用合成文字。每次生成的 ID、摘要和时间会导致分词数小幅波动。

| 任务 | 完整响应字符 | 精简响应字符 | 完整 token | 精简 token | token 减少 |
|---|---:|---:|---:|---:|---:|
| 导入、整剧预览及提交，共 3 份 | 77,764 | 585 | 44,404 | 211 | 99.5% |
| 接手，四个命令首页对照 handoff 取一条 | 24,216 | 828 | 9,650 | 265 | 97.3% |
| 60 集目录，只选 key 和 title | 20,190 | 2,259 | 8,790 | 1,006 | 88.6% |
| 读取关联 60 集的规划 | 5,544 | 969 | 2,561 | 708 | 72.4% |
| 原著检出，保留章界和段落 key | 28,678 | 19,717 | 16,462 | 14,204 | 13.7% |
| 逐集检出，共 60 份 | 95,790 | 55,884 | 45,254 | 28,755 | 36.5% |
| 双区 changes，共 36 页 | 300,031 | 161,702 | 105,490 | 55,684 | 47.2% |
| 逐集样本的草稿预览、提交及回读，共 180 份 | 233,211 | 96,325 | 96,868 | 40,701 | 58.0% |

前七行取批量样本，最后一行取逐集样本。每行按其任务单独比较，不能相加推算一次完整创作的节省。接手摘要只用于定位下一步。逐集检出和 changes 的测试分别还原并逐项比较完整 product 和 items。规划中引用很少时收益也会变小，逐集样本的规划从 758 降至 703 个 token。长篇原著优先用选区。

用 `tiktoken` 1.0.22 的 `o200k_base` 对各份紧凑 JSON 响应独立分词后求和。只计实际送给模型的响应文本。调用参数、缓存、工具包装、模型输出及后续展开另计。此测试不衡量计费、端到端耗时或内存。

## 源码入口与验证

| 原调查优先级 | 已实现内容 | 回归入口 |
|---|---|---|
| P0 | 创建、候选、采用和原请求重试的回执，保存完整映射 | [CLI 端到端](../../tests/agent_io.py)、[警告和冲突](../../internal/studio/view_test.go) |
| P0 | 接手三类状态，按提交分组，跨页固定上界 | [接手与历史](../../internal/studio/agent_test.go)、[逐页还原](../../tests/agent_scale.py) |
| P0 | 纯正文与紧凑检出，保留章界、场次、对白和声音字段 | [正文还原](../../tests/agent_scale.py) |
| P1 | 目录选列、批量定位、同名隔离、重排与旧版冲突 | [检出及编辑范围](../../internal/studio/agent_test.go) |
| P1 | 项目和创作 Skill、单集请求、回读与恢复 | [逐集草稿](../../tests/agent_io.py)、[换人接手](../../tests/creative.py) |
| P2 | 单集上下文、取材版本、明确关联的笔记、人工修改与未决候选 | [单集上下文](../../internal/studio/agent_test.go) |

| 位置 | 关注点 |
|---|---|
| [CLI](../../cmd/studio/main.go)、[输出校验](../../cmd/studio/view.go)、[精简视图](../../internal/studio/view.go) | 分离请求与展示，保存完整响应，投影后输出 |
| [catalog.go](../../internal/studio/catalog.go)、[keys.go](../../internal/studio/keys.go) | 目录选列、短名查找及检出时点核对 |
| [episode_context.go](../../internal/studio/episode_context.go) | 逐集取材、草稿缺失、引用版本、候选和人工修订 |

以下脚本自行创建临时项目。省略 `--samples` 时不会保留合成响应。常规验收只需 Python 标准库。最后一段为可选的离线分词复核，使用已装有 tiktoken 的 Node 环境。

```sh
go test ./...
go vet ./...
go build -trimpath -o bin/studio ./cmd/studio
python3 -B tests/agent_io.py
python3 -B tests/creative.py
T=$(mktemp -d)
python3 -B tests/agent_scale.py --batch --samples "$T/batch.json"
python3 -B tests/agent_scale.py --samples "$T/step.json"
node - "$T/batch.json" "$T/step.json" <<'JS'
const encoder = require("tiktoken").get_encoding("o200k_base")
for (const path of process.argv.slice(2)) {
  const groups = JSON.parse(require("node:fs").readFileSync(path, "utf8"))
  for (const [name, rows] of Object.entries(groups)) {
    console.log(name, rows.length, rows.reduce((n, row) => n + encoder.encode(row).length, 0))
  }
}
encoder.free()
JS
```

## Finder 元数据

**当前行为**　Studio 打开 DocDB 时，只从纯附件中排除两个确定路径的普通文件，分别是 `studio/meta/.DS_Store`、`studio/meta/events/.DS_Store`。保留磁盘文件和原有归档计数检查。其他未知元数据、孤立事件、篡改、缺失证据及受管符号链接仍会报错。

[Studio 回归](../../internal/studio/finder_test.go) 在临时项目核对重新打开、业务写入、差异、审查、快照和备份。[DocDB 回归](../../third_party/docdb/exclusion_test.go) 核对默认打开方式、精确路径和配置、Schema、集合正文的保护。
