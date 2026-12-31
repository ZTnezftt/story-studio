# Studio 查询与保存

使用 `bin/studio` 访问作品。程序消费 JSON。Agent 会话用 `export STUDIO_FORMAT=agent` 默认阅读标签，单次可选 `--format json` 或 `--format agent`。输出规则见[命令接入](commands.md)。作品的身份、字段、顺序、修订和访问权限由 Studio 确定。筛选、搜索、图遍历、统计和分页共用 DocDB 的请求引擎。

## 一分钟试用

在仓库根目录运行，演示作品会建在新的临时目录里。

```sh
T=$(mktemp -d)
P="$T/demo"
bin/studio "$P" demo
bin/studio "$P" describe
bin/studio "$P" describe '{"collection":"shots"}' --format agent
bin/studio "$P" find '{"collection":"shots","where":{"durationMs":{">":3000}},"select":["key","durationMs"],"sort":["key"]}' --format agent --json-out "$T/long.json"
bin/studio "$P" aggregate '{"collection":"shots","groupBy":["parent"],"metrics":{"shots":{"count":true},"ms":{"sum":"durationMs"}}}'
```

分镜根 `boards.scenes` 按场记录标题、短名和镜头数，镜头 `shots` 用 `parent` 和 `position` 定位。查同名场和计划起止可用 `shot-context`。镜长可缺，核对完整性用每稿的 `timing`，仅有合计不表示每镜都已填写。

演示项目中筛选出 m3 和 m5，各 4000 毫秒。整份分镜有 8 镜，共 24000 毫秒。标签和留存的 JSON 来自同一个结果。留存文件包含这次请求的投影和这一页，路径必须在作品目录之外且尚未占用。脚本可用 `@请求文件`，也可启动 `bin/studio "$P"` 逐行发送 NDJSON。每行带 `op`，需要标签的行加 `"view":"agent"`。流式命令也支持整体使用 `--format agent --json-out 新文件`。

### 选择输出

完整 JSON 供程序读取，`--format agent` 供人和 Agent 阅读。标签按行列出结果，单元格中的竖线、换行和标签字符会转义。`get` 显示 `parentAndRoot` 表示父级和根相同，`rootIsSelf` 表示根就是对象自身。`basis` 中 `to` 标识被采用的原文，`refs` 中 `via` 使用边表的行号。保存预览只展示变化字段。创建内部笔记的预览与输入逐字一致时，标签用 `verifiedTextChars` 提示已核对的字符数。未变化的正文和完整版本摘要仍在 JSON 中。

`--json-out` 会把同次请求的成功或错误回执保存在项目外的新文件，NDJSON 每个请求留存一行。要重放写入，使用原始 JSON 请求和相同的 `requestId`。完整检出、回执等文件应保存在私有临时目录中。

可用 `python3 -B tests/studio_language.py` 检验 CLI。若本机 Node.js 已能加载 `tiktoken`，运行 `node tests/studio_tokens.cjs` 可在新演示项目上复测。下表为一次 `o200k_base` 输出计数，含换行，不含请求。随机 ID、摘要与正文都会影响结果。

| 示例 | JSON | Agent |
| --- | ---: | ---: |
| 分镜字段说明 | 408 | 246 |
| 8 镜列表，含编号、时长与画面 | 305 | 232 |
| 镜数与时长统计 | 46 | 30 |
| 单镜详情 | 182 | 167 |
| 两跳引用 | 447 | 422 |
| 取材原文 | 164 | 145 |
| 同级上下文 | 131 | 120 |
| 只改镜头时长的预览 | 223 | 81 |

## 只记一套查询参数

`find`、`context`、`aggregate` 和按 `id` 查询的 `refs` 可用 `maxBytes` 设置每页字节预算。单行过大时缩小投影或提高预算并重新查询，续页保留已有条件和预算。

| 目的 | 请求 | 结果 |
| --- | --- | --- |
| 探索 | `describe`，可选 `collection` | 当前可见集合、操作、条件，或某个集合的字段、类型、单位 |
| 单项 | `get` 带 `id`，可选 `select` | 对象字段，最新已保存、可编辑且文件无待处理修改时含 `ifMatch` |
| 检索 | `find` 带 `collection` | 一条记录一个 `id`，`select` 选择额外字段 |
| 上下文 | `context` 带 `id`，可选 `before`、`after`、`select` | 同级窗口，`offset` 为 0 的行是目标 |
| 关联 | `refs` 带 `id` 和 `direction`，可选 `kind`、`depth` | 每个可达对象一行，含最短路径 `via` |
| 原始依据 | `basis` 带 `from`、`to` 和 `kind` | 指定引用保存的原始内容和当前引用状态 |
| 统计 | `aggregate` 带 `collection` 和 `metrics`，可选 `groupBy` | 每组一行，包含 `group` 和 `metrics` |

`find` 和 `aggregate` 共用 `where`、`parent`、`search`、`link`。查询条件直接写在顶层。等值直接写值，比较用 `>`、`>=`、`<`、`<=`、`=`、`!=`。字符串用 `contains`、`startsWith` 或 `endsWith`，数组用 `has` 或 `elem`，复合条件用 `$and`、`$or`、`$not`。`sort` 按数组顺序比较，负号前缀表示降序。统计结果可按指标名排序。`count` 按命中对象计数，`sum` 只接受整数，缺失、非整数和溢出均会报错。

```jsonl
{"op":"find","collection":"paragraphs","search":"归来","select":["key","text"],"limit":5}
{"op":"find","collection":"blocks","where":{"kind":"dialogue","speaker":"阿青"},"select":["key","speaker","text"]}
{"op":"find","collection":"shots","parent":"BOARD_ID","select":["position","key","action","durationMs"]}
{"op":"find","collection":"shots","link":{"direction":"out","kind":"source","status":"changed"},"select":["key","action"]}
{"op":"aggregate","collection":"shots","groupBy":["parent"],"metrics":{"shots":{"count":true},"ms":{"sum":"durationMs"}},"sort":["-ms"]}
{"op":"find","collection":"assets","where":{"type":"prop","data.quantity":{">":0}},"select":["type","data.name"]}
{"op":"refs","id":"BLOCK_ID","direction":"in","kind":"source"}
{"op":"basis","from":"SHOT_ID","to":"BLOCK_ID","kind":"source"}
```

用真实 ID 和项目已注册的资产类型替换示例值。`id` 在项目中唯一，`key` 仅在所属稿件内定位。指定 `parent` 查子项时，默认按父对象的业务顺序返回，`position` 从 1 开始。跨稿统计同名场次时应同时按 `parent` 和 `scene` 分组。

内置正文直接查询 `text`、`start`、`action`、`end`、`audio`、`durationMs` 等创作字段。`blocks.kind` 是正文块的业务种类。自定义资产保留 `type` 和 `data`，自定义属性使用 `data.name` 等路径，避免与系统的 `id`、`version` 冲突。`types` 和 `schema` 提供完整的业务校验规则。字段标记为 `observed` 表示来自所选视图的实际内容。单集合 `describe` 的 JSON `data.fields` 以字段名为键。Agent 展示才把各字段拆行。批量核实对象修订的来源和使用方用本地 [batch-refs](manual/shot-context.md#批量查准确引用)。旧 `query.filter`、`fields.durationMs`、Mongo 实验命令不再作为 Studio 查询语法。

`blocks` 和 `shots` 的只读整数 `spokenChars` 按 Unicode 字母和数字（含带圈数字）计数。剧本只计对白、旁白，分镜按每条 `audio.text` 相加，动作、标点、发声者和表演说明不计。两类正文分别统计，不能相加当作总量，也不能据此推算表演时长。用 `parent` 限定同一分镜后，可和 `shot-context` 的 `speechSummary` 对照。

```json
{"op":"aggregate","collection":"shots","parent":"BOARD_ID","metrics":{"spoken":{"sum":"spokenChars"}}}
```

### 统计道具直接出现在哪些镜头

对已按[资产登记约定](asset-extraction.md)建立 V4 资产的作品，已知短名时用 `asset read 短名` 直接读整卡。以下演示按名称查询道具卡并核对同名结果。将 `PROP_ID` 换为选定卡片的 `id`，`USE_ID` 换为第三条查询返回的逐镜选用记录 `id`。多次请求沿用第一页的 `at`。同一组请求可以直接发给 `POST /v1/query`。

```jsonl
{"op":"find","collection":"assets","where":{"type":"element-v4","data.kind":"prop","data.name":"工具箱"},"select":["data.name","data.visual"]}
{"op":"aggregate","collection":"assets","where":{"type":"shot-use-v4"},"link":{"direction":"out","kind":"visible","to":"PROP_ID"},"groupBy":["data.boardId"],"metrics":{"shots":{"count":true}}}
{"op":"find","collection":"assets","where":{"type":"shot-use-v4"},"link":{"direction":"out","kind":"visible","to":"PROP_ID"},"select":["data.boardId"]}
{"op":"find","collection":"shots","link":{"direction":"in","kind":"of_shot","from":"USE_ID"},"select":["key","position"]}
{"op":"basis","from":"USE_ID","to":"PROP_ID","kind":"visible"}
```

每镜有一条选用记录。`visible` 只统计该卡在现场直接可见的登记，结果对应 `bin/studio "$P" asset uses 工具箱 --exact --role visible`。分镜重排后，用稳定 ID 查 `position` 能获得新镜号。要复核当时采用的道具描述，用最后一条 `basis`。未登记的镜头无法据此判断道具是否出场。连同派生造型或组合依赖一起查时，用[本地资产命令](asset-extraction.md#提交和检索) `bin/studio "$P" asset uses 工具箱 --related`。只看总数加 `--count`，查看路径加 `--detail`。

## 选择时间和权限

- 省略 `at` 读取最新已保存内容。传非负整数读取对应业务提交，含当时的顺序和引用。工作文件被手改、损坏或出现未采用的新文件时，已保存查询使用修订证据重建只读视图。
- 本机可传 `"at":"work"` 查看包含未同步修改的磁盘内容，或 `"at":"v1"` 读取项目 Git 快照。可见记录损坏时返回 `INCOMPLETE_VIEW`，避免把部分结果当作完整统计。
- `get`、`context` 可用 `version` 选择单个对象修订，或用 `formalVersion` 读取正式版。`find`、`aggregate` 指定 `parent` 时可以用该父对象的 `formalVersion`。`at`、`version`、`formalVersion` 互斥。
- 响应顶层 `at` 是实际查询时点，`commit` 是当前业务保存号。`data.items` 是本页，`data.total` 是全部命中对象数或分组数。下页保留原查询和预算，把 `data.next` 放入顶层 `cursor`。默认读取已保存稿时，后续页可显式固定第一页的 `at`。已传 `version` 或 `formalVersion` 时保留原选择。`next:null` 表示结束。请求和视图不匹配时从第一页重查。
- 本机默认 `workspace:"creative"`。只有确认过的直接引用能授权访问对应 Markdown 笔记。按需选择 `internal` 或 `both`。项目快照使用当时的授权。`refs` 使用 `id`、`direction:"in"` 或 `"out"` 查图路径。精确到被采用修订的业务报告仍用 `refs {"target":"ID","version":1}` 查看 `sources` 和 `users`。
- 同一项目可有多个版本的剧本和分镜。查原始取材先用 `basis`。例如 b10 已改到第 2 版，m8 仍采用第 1 版，`get` 返回新原文，`basis` 返回原文第 1 版和 `changed`。

## 局部保存

可在 `save` 请求顶层用非空字符串 `reason` 记录修改理由。重发同一个 `requestId` 时保留原理由。

`save` 只处理局部更新和受支持的独立记录创建。整稿、候选、换版、定稿、恢复和导出见[管理指南](management.md)。先持有写会话，再读取本次编辑依据。下面沿用上方尚未修改的临时演示项目。不要把会话凭据写入请求文件。

```sh
(
  set -e
  STUDIO_SESSION=$(bin/studio "$P" lock '{"actor":"agent/example","ttl":300}' --raw)
  export STUDIO_SESSION
  trap 'bin/studio "$P" unlock >/dev/null' EXIT
  bin/studio "$P" find '{"collection":"shots","where":{"key":"m8"}}' --format json > "$T/target.json"
  SHOT=$(python3 -c 'import json,sys; rows=json.load(open(sys.argv[1]))["data"]["items"]; assert len(rows)==1; print(rows[0]["id"])' "$T/target.json")
  bin/studio "$P" get "{\"id\":\"$SHOT\"}" --format agent --json-out "$T/input.json"
  python3 - "$T" <<'PY'
import json, pathlib, sys
tmp = pathlib.Path(sys.argv[1])
m = json.loads((tmp / "input.json").read_text())["data"]
assert m["key"] == "m8" and m["durationMs"] == 3000
edit = dict(op="update", id=m["id"], ifMatch=m["ifMatch"], set=dict(durationMs=3500))
(tmp / "preview.json").write_text(json.dumps(dict(preview=True, ops=[edit])))
(tmp / "save.json").write_text(json.dumps(dict(requestId="example-edit-1", ops=[edit])))
PY
  bin/studio "$P" save "@$T/preview.json" --format agent
  # 此处仅用于已知的临时样例。实际编辑应先核对预览。
  bin/studio "$P" save "@$T/save.json" --format agent --json-out "$T/receipt.json"
  bin/studio "$P" get "{\"id\":\"$SHOT\"}"
  bin/studio "$P" check
)
```

`update` 使用从该对象读取的 `ifMatch`，可传 `set`、`order`、`refs`。本地分镜根另可用 `swap` 指定两个短名，和 `order` 二选一，见[两镜换序](manual/save.md#两镜换序)。`set` 是顶层业务字段修改，`null` 删除可选字段。`order` 是完整子项 ID 顺序，`refs` 是完整的新引用列表，引用项使用 `kind`、`target` 和可选的 `version`、`hash`，产品依据和镜头绑定仍由创作规则保护。`create` 仅允许新笔记、批注、类型或资产，用 `id` 和 `set`，不带 `ifMatch`。资产使用 `set.data` 提交完整属性对象。新资产类型要先于同批使用该类型的资产声明。定义一经注册不能编辑。省略 `refs` 保持原有引用，传空数组清除允许修改的引用。同批引用未指定版本时指向批次完成后的版本。其他输入可通过顶层 `requires:[{"id":"ID","ifMatch":"原始凭据"}]` 约束，不会自动建立公开引用。

同一批使用一次业务提交，任一项校验失败整批取消。`preview:true` 不落库。确认局部更新时去掉 `preview`，携带 `requestId` 提交同样的操作。重试必须使用原请求号和原内容。冲突时先重读并比较，不能替换旧凭据强行覆盖。完整 JSON 回执中的 `written` 保留新版本和下一次编辑凭据。更换显示格式不产生第二次写入。

## HTTP 和错误

带编辑器令牌发送 `POST /v1/query`，正文与上述单行查询一致。此接口只允许公开业务内容，禁止指定工作区、工作文件、Git 快照和写操作。`POST /v1/save` 使用 `op:"save"`，支持更新公开作品对象以及创建、更新公开资产。实际保存须在请求头携带 `X-Studio-Session`，身份由服务端确定。此接口不允许提交内部记录、私有依赖或自定义类型定义。已有内部引用的对象可仅修改字段，替换引用列表需要在本机操作。鉴权、写锁和其他接口见[创作数据接口](content-api.md)。

条件拼错会收到 `UNKNOWN_FIELD` 和 `error.path`，例如 `/where/duratonMs`。未知参数、操作符、类型错误各有独立错误码。CLI 失败时返回非零退出码。脚本先检查 `ok` 再读 `data`。`ok:true` 且 `total:0` 才表示没有命中。
