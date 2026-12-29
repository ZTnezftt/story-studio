# StoryStudio CLI 输入输出与 Agent 上下文开销

本页记录原调查、当前用法和回归结果。第 1、2 节保留最初调查的历史数据，当时 Git HEAD 为 `210b225`，工作区另有未提交修改。第 3 至 5 节对应当前 CLI，复测只用新建的临时项目。第 6 节记录 Finder 误报的原因和修复范围。

## 接手先看

**用 `handoff` 接手，用 `--compact` 查看结果，用 `--full-out` 留存同次完整回执。** 完整检出、提交映射和版本依据由调用方保管。CLI 沿用原有对象 ID、归档和版本机制。新增展示选项不参与业务请求摘要。

同规模合成项目的导入、预览、提交三份响应合计从 44,404 降到 211 个 token。60 集草稿的预览、提交与回读，从完整 JSON 的 96,868 降到紧凑 JSON 的 40,701。改用[逐集流程](../../.agents/skills/story-project/references/episodes.md)在本地核对完整回执，每集只显示一次库内复盘稿，60 集共 15,129 个。加上写前选区和上下文，连续写作每集约 486 个，重新接手约 553 个。这里按 `o200k_base` 统计送给 Agent 的文本，不含写稿、推理或模型调用开销。

接手时先读 [AGENTS.md](../../AGENTS.md) 和 [存储约定](storage.md)。保留已有工作区改动。仅在新临时项目中测试，业务写入使用 `bin/studio`。不要清理或修复用户原作品。

## 1. 样本与测量口径

样本为《叫我沈栀就好》，共 2 次业务提交。第一次导入小说，第二次提交整部剧本和 4 份内部笔记。

| 小说 | 剧本 | 内部笔记 | 合计 |
|---|---|---|---|
| 1 部、11 个章节对象（含引子）、635 段 | 1 部、60 集、78 场、621 个内容块 | 4 份 | 1,411 个对象 |

- 查询在原项目的临时副本上完成，仅排除了副本中 `studio/meta/.DS_Store`。写入数据来自当时保存的真实回执，未重复写入项目。
- 下表按紧凑 JSON 的 Unicode 字符数统计，含响应外层，不含末尾换行。纯文本对照按其正文计。未使用模型分词器，不能将比例直接换算成 Token、计费、耗时或内存收益。
- CLI 打印的内容只有送入模型才占用模型上下文。重定向到文件、在调用方筛选能减少上下文，未必降低底层扫描和序列化开销。
- 样本为批量补录作品。新流程会逐集存稿，提交次数和对象分布会变化。下列历史总量是展开全部明细的成本，不能算作每轮必付成本。

## 2. 实测结果

### 接手与变更

| 操作 | 字符数 | 观察 |
|---|---:|---|
| `brief` | 7,468 | 默认 40 条 recent 占 7,097 |
| `brief {"limit":1}` | 545 | 现有能力，减少约 93%。同时缩小 open 样本，仍须检查 openCount |
| `status` | 375 | 本样本没有待同步文件 |
| `overview` 双区 | 1,305 | 适合先定位作品根和笔记 |
| `impact` 双区 | 76 | 本样本没有变化引用 |
| `project-diff` 双区首页 | 16,328 | 文件和对象两类明细，含快照路径 |
| `project-diff` 双区全量 | 590,536 | 38 页，基准为 empty，1,492 个文件、1,411 个对象 |
| `changes` 双区首页 | 8,661 | 逐对象重复操作者、时间和请求信息 |
| `changes` 双区全量 | 309,502 | 从 after=0 开始，共 36 页、1,411 条 |

按调查时的接手约定，`brief + status + project-diff + impact` 默认首页合计 24,247 字符。只需要判断是否发生变化时，返回数量、范围、异常和后续入口即可。两个历史命令的基准不同，不能互相替代。

### 目录、取材与正文

| 任务 | 完整返回 | 精简对照 | 限制 |
|---|---:|---:|---|
| 60 集目录 | catalog 19,338 | list 9,542；仅 key 和标题 927 | list 需指定剧本根；仅标题不够用于写入 |
| 读取分集规划 | read 8,104 | fields 2,605；纯正文 2,528 | refs 单独占 5,268，查取材时仍需要 |
| 检出原著 | checkout 27,578 | 段落 key 加正文 14,199 | 投影示例省略章题，正式设计应保留章界 |
| 检出第 1 集 | checkout 1,556 | product 1,026；Markdown 正文 455 | Markdown 缺少精确块标识与凭据 |
| 逐集检出 60 集并累加 | 95,281 | product 合计 63,027；紧凑带 key 文本约 28,688 | 紧凑试算保留场次、演员、块字段值，未计集标题及外层信息 |
| 整部导出 Markdown | 26,164 | content 26,093 | 一次整剧导出与逐集独立检出用途不同 |

正文阅读和编辑定位应分开考虑。阅读可使用导出，改稿和拆镜还需要场、块的 key、说话人、语气、声音来源等信息。以下是当时的短文本示意。当前精简检出使用可还原字段的 JSON 数组。

```text
e1 第01集 把我的车开回来
s1_1 校门口 夜 外景
b1_1_1 △ 沈栀刚拉开宾利后门……
b1_1_2 陆媛：刘叔，走吧。今天我带叙白回家吃饭，就别让她上来了。
```

### 写入与回执

| 操作 | 总字符数 | 其中 keys 映射 |
|---|---:|---:|
| import 小说 | 21,935 | 21,844 |
| preview 整剧 | 27,935 | 27,634 |
| submit 整剧 | 27,897 | 27,634 |

整剧回执有 759 个短名映射，约占提交返回的 99%。预览映射属于临时结果，不能用于正式操作。提交成功后，程序通常只需提取根 ID、当前涉及的少数对象和笔记回执。

本次整剧输入包的 product 为 59,782 字符，links 为 16,396，records 为 5,685，sourceBasis 为 159。已有 `@请求文件`、`productFile`、`basisFile` 可以避免模型在预览、提交、重试时反复复制整包。创作正文自身仍有生成成本。

## 3. 当前调用方式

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

## 4. 合成项目复测

[规模测试](../../tests/agent_scale.py) 通过真实 CLI 在临时目录运行。批量样本保持第 1 节的对象数量和分布，2 次业务保存，共 1,411 个对象。逐集样本单独保存配置、原著、规划、60 份草稿及汇总剧本，共 64 次业务保存、1,469 个对象。两组都使用合成文字。每次生成的 ID、摘要和时间会导致分词数小幅波动。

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

### 同一批 60 集的逐集工作流

[工作流测试](../../tests/agent_workflow.py)用真实 CLI 新建临时项目。每集从同一份 11 章、635 段的检出中选 10 或 11 段，取规划中该集所在行。对照组也只读这些选区。两组用同一份稿、同一请求号和同一次实际保存。旧流程展示 episode-context、prepare.py 选区及三份紧凑回执。新流程展示 context 与 save 的输出。各响应独立分词，去掉命令末尾的换行。运行中随机生成的 ID 会令基线略有波动。

| 送入 Agent 的内容 | 原流程合计 | 新流程合计 | 新流程每集均值 | 节省 |
|---|---:|---:|---:|---:|
| 写前选区和上下文，连续写作 | 35,289 | 14,049 | 234.15 | 60.19% |
| 预览、提交及完整复盘 | 40,701 | 15,129 | 252.15 | 62.83% |
| 上述两项合计，连续写作 | 75,990 | 29,178 | 486.30 | 61.60% |
| 两项合计，每集重新接手 | 75,990 | 33,173 | 552.88 | 56.35% |

连续写作每集 467 至 531 个 token。第一集加载配置。后续只有显式传入上集刚核验的文件、同一检出和上集版本仍匹配时，才可省略已读且未变的内容。重新接手每集 531 至 600 个，恢复配置、指定笔记和上集末两块的场次信息。两种模式互为替代，不能相加。用 `cl100k_base` 复算，连续写作由 87,303 降至 40,433，重新接手为 46,008。

另建临时库独立复核。保存后再次检查原著现状，分别读取指定保存号和现行稿。原流程合计 75,810 个 `o200k_base` token。新流程的写前、复盘和带短名阅读输出与前一轮逐项相同，连续写作和重新接手分别节省 61.51% 和 56.24%。

**为什么保留这部分文本**　只拼接每集的块正文平均 175.95 个 token，会失去场次、演员和说话方式等复盘依据。252.15 个包含这些信息、整集正文、未附取材标记和保存核验结果。修订前单独用 `read --number 集号 --keys` 展开集、场、块短名及取材段号，平均 348.40 个。程序保留和比较完整数据，创作方仍须逐集检查人物知情、物件去向、节奏和前后衔接。

**核验范围**　每轮核对原检出、选区和相关笔记。直接 edit 可用 requires 在预览与提交时校验读取过的版本、哈希及磁盘状态。提交后核对原请求回执、保存号、目标、版本、完整字段文本和引用，再核对现行稿。汇总时按集号从库内读取，另用一份内部记录的 uses 绑定 60 份草稿，因此共 1,470 个对象、64 次保存。整稿与输入校验一致，78 场、621 块中有 300 条取材关系，其余 321 块没有附取材。未把新增表演自动判定为错误。测试还覆盖同长度单字替换、中断重试、外部手改、跨集重名和失效依据。

**口径边界**　项目管理 Skill 入口由 3,062 缩至 1,696 个 token，单独的逐集操作页 1,036 个。文档按需读取，启动成本未摊进上述表格。合成样本只验证信息保留、数据一致性和可恢复性，不能衡量真实剧本的艺术质量，也不能作为不同长度作品的固定 token 上限。

## 5. 源码入口与验证

| 原调查优先级 | 已实现内容 | 回归入口 |
|---|---|---|
| P0 | 创建、候选、采用和原请求重试的回执，保存完整映射 | [CLI 端到端](../../tests/agent_io.py)、[警告和冲突](../../internal/studio/view_test.go) |
| P0 | 接手三类状态，按提交分组，跨页固定上界 | [接手与历史](../../internal/studio/agent_test.go)、[逐页还原](../../tests/agent_scale.py) |
| P0 | 纯正文与紧凑检出，保留章界、场次、对白和声音字段 | [正文还原](../../tests/agent_scale.py) |
| P1 | 目录选列、批量定位、同名隔离、重排与旧版冲突 | [检出及编辑范围](../../internal/studio/agent_test.go) |
| P1 | 项目和创作 Skill、单集请求、回读与恢复 | [逐集草稿](../../tests/agent_io.py)、[换人接手](../../tests/creative.py) |
| P1 | 写前按需加载、保存后逐字核对、汇总前检查 | [工作流](../../.agents/skills/story-project/scripts/episode.py)、[异常与恢复](../../tests/agent_workflow_edges.py)、[独立分词](../../tests/agent_tokens.cjs) |
| P2 | 单集上下文、取材版本、明确关联的笔记、人工修改与未决候选 | [单集上下文](../../internal/studio/agent_test.go) |

| 位置 | 关注点 |
|---|---|
| [CLI](../../cmd/studio/main.go)、[输出校验](../../cmd/studio/view.go)、[精简视图](../../internal/studio/view.go) | 分离请求与展示，保存完整响应，投影后输出 |
| [brief.go](../../internal/studio/brief.go)、[query.go](../../internal/studio/query.go) | recent、默认 limit、list、read、checkout、changes |
| [catalog.go](../../internal/studio/catalog.go)、[keys.go](../../internal/studio/keys.go) | 目录选列、短名查找及检出时点核对 |
| [episode_context.go](../../internal/studio/episode_context.go) | 逐集取材、草稿缺失、引用版本、候选和人工修订 |
| [objects.go](../../internal/studio/objects.go)、[store.go](../../internal/studio/store.go) | 创建结果的 keys 映射及预览 plan |
| [snapshot.go](../../internal/studio/snapshot.go) | impact、project-diff 和 DocDB 分页 |
| [项目 Skill](../../.agents/skills/story-project/SKILL.md)、[交接流程](../../.agents/skills/story-project/references/creative.md) | 接手、选区、逐集回读和恢复要求 |

测量公式如下。对完整 JSON 回执做一次解析，避免把缩进、换行或中文转义差异算入收益。按页累计时每页只计一次。

```python
import json

def chars(value):
    return len(json.dumps(value, ensure_ascii=False, separators=(",", ":")))

# reply 为完整 CLI JSON 回执
# chars(reply)                          完整输出
# chars(reply["data"]["keys"])          正式提交映射
# chars(reply["data"]["plan"]["keys"])  预览映射
# len(reply["data"]["content"])         导出的纯文本
```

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
python3 -B tests/agent_workflow_edges.py
python3 -B tests/agent_workflow.py --samples "$T/workflow.json"
node tests/agent_tokens.cjs "$T/workflow.json" o200k_base
node tests/agent_tokens.cjs "$T/workflow.json" cl100k_base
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

## 6. 独立问题：Finder 文件触发归档损坏告警

**历史现象**　调查时原作品《叫我沈栀就好》调用 brief、status、checkout 等均返回以下错误。

```text
CORRUPT_ARCHIVE
orphan save record or unexpected metadata; verify the project pointer
```

**证据**　原目录根、creative/、studio/ 和 studio/meta/ 下均有 Finder 的 .DS_Store。复制到临时目录时仅排除 studio/meta/.DS_Store，保留其他位置的同名文件，副本即可执行 brief、check、checkout 等操作。修复与回归均未操作原作品。

**定位**　[ledger.go](../../internal/studio/ledger.go) 中检查 `records == h.Seq` 的逻辑会统计 studio/meta/ 下除项目指针以外的路径。额外的 Finder 文件也会增加计数。这个错误本身不能证明业务记录已经损坏。

**当前行为**　Studio 打开 DocDB 时，只从纯附件中排除两个确定路径的普通文件，分别是 `studio/meta/.DS_Store`、`studio/meta/events/.DS_Store`。保留磁盘文件和原有归档计数检查。其他未知元数据、孤立事件、篡改、缺失证据及受管符号链接仍会报错。

[Studio 回归](../../internal/studio/finder_test.go) 在临时项目核对重新打开、业务写入、差异、审查、快照和备份。[DocDB 回归](../../third_party/docdb/exclusion_test.go) 核对默认打开方式、精确路径和配置、Schema、集合正文的保护。

## 重复一次分镜只读盲测

`python3 -B tests/shot_context.py` 在临时示例中验证保存、恢复、按版本对照、交互式调用、越权拒绝和计量。若要请独立接手者评估真实工作量，先在仓库按 [README](../../README.md#从源码构建) 构建。P 指向获准复制且已停止写入的作品，试验只在新副本进行。

```sh
T=$(mktemp -d)
python3 -B tests/review_trial.py prepare "$P" "$T/trial"
# 只把生成的 review 目录和相同的业务任务交给独立接手者
python3 -B tests/review_trial.py summary "$T/trial" --project "$P"
```

准备工具复制当前 Git 清单内的工作文件和构建好的 Studio，排除未跟踪材料、旧工作区和真实作品目录。使用前检查有没有把答案写进已跟踪文件或作品笔记。保留必要的项目记录并说明可见范围。工具不自动调用模型。每轮用全新上下文、不同临时目录和同一份作品快照，保留程序摘要与起点提交。复测提示词只提供作品名、只读要求、独立工作目录、仅在 `scratch` 写报告的限制。不得提供旧结论、关键镜号、预期计数和解题步骤。

`review/bin/studio` 只转发副本上的读取，按帮助目录限制命令。它是协作约束与计量工具，不提供系统级隔离。目录外的 `events.jsonl` 记录跨进程共用的单调时钟读数、进程号、操作名、退出码与标准输出字节数。无正文、参数、凭据或内部推理。汇总区分进程、NDJSON 逐条请求、帮助、拒绝、失败进程及最终保留的 Python 文件数和行数。时间是首末调用间隔，字节不含另存 JSON，未测模型 token、人工阅读量或行内临时代码。源作品和副本按相对路径与字节复核。

报告交付后，另在隔离副本用保存记录、逐对象差异与原始依据核对边界、集数、各类修订和跨镜切点。把有证据的制作风险与推断分开评分，记录漏项、误报和新增发现。只有相同范围的固定查询才能直接比较输出体积。独立接手样本的结果反映该次实际操作。原文、临时脚本和旧审核答案留在私有目录，不入库。
