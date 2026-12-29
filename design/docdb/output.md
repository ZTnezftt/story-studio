# DocDB 双格式输出与读写请求

默认返回 JSON。需要直接阅读许多条记录时选 `agent`。需要让脚本继续处理时，增加 `--json-out` 留存同一页的 JSON。两种格式共用一次执行、同一份授权结果和分页游标。

新请求统一交给 `exec`。读取默认使用 public 视图。仅由可信宿主选择 `--all exec` 执行[批量写入](write.md)。`query` 和 `stream` 保持只读，即使指定了 `--all` 也不能写入。

## 一分钟试用

在仓库根目录用 Go 1.26 或更新版本构建。下面使用独立的临时 DocDB 示例。

```sh
go build -trimpath -ldflags="-s -w" -o bin/docdb ./cmd/docdb
T=$(mktemp -d)
P="$T/db"
bin/docdb -C "$P" demo
bin/docdb -C "$P" exec '{"op":"describe","collection":"shots","format":"agent"}'
bin/docdb -C "$P" exec '{"op":"find","collection":"paragraphs","select":["text"]}' --format agent --json-out "$T/page.json"
cat "$T/page.json"
```

终端输出为

```text
<find at="work" total="3" returned="3">
[p37] 我把钥匙插进锁孔。
[p38] 柜门弹开，里面只有一排空挂钩。
[p39] 司机退后一步。
</find>
```

文件中为同次查询的标准响应，下面只增加了缩进。

```json
{
  "at": "work",
  "data": {
    "items": [
      {"data":{"text":"我把钥匙插进锁孔。"},"id":"p37"},
      {"data":{"text":"柜门弹开，里面只有一排空挂钩。"},"id":"p38"},
      {"data":{"text":"司机退后一步。"},"id":"p39"}
    ],
    "next": null,
    "total": 3
  },
  "ok": true
}
```

## 选择格式

- `--format json` 是默认值。旧命令保留原有 JSON 结果结构。带 `op` 的读写请求使用 `ok/at/data` 结构。两者都支持 `--format agent`。
- 把 `--format` 和 `--json-out` 放在命令前或所有参数后。同一个开关只写一次。查询内也可以指定 `"format":"agent"` 或 `"format":"json"`，与命令行显式指定的格式冲突时报错。普通命令的 `--pretty` 仅用于单次 JSON 展示。
- `--json-out` 要求当前库以外的新文件，父目录必须存在。按 0600 权限创建，拒绝覆盖和指回库内的符号链接。它是宿主参数，查询 JSON 无权决定文件落点。文件可能包含正文、版本凭据或会话令牌，请按原数据的权限保管。
- **完整 JSON 指同一份结果**。不会自动拉取后续页、补全被投影掉的字段、扩大权限或再次执行命令。一次请求失败时看 stderr 和非零退出码。check 有诊断时仍可输出检查报告。写操作执行后若遇输出设备错误，应先检查实际状态，不能盲目重试。
- `stream` 每条非空输入对应一条响应。指定 `--json-out` 时文件为 NDJSON，包含逐条错误，某条错误不会终止后续查询。未固定格式时允许各行单独选择显示方式。Agent 每条响应占一个独立标签块，可以跨多行。程序应读 NDJSON。
- 列表的 `maxBytes` 约束紧凑 JSON 分页。缩进和标签在分页后渲染，长度可能不同。复制 next 到同一请求的 cursor 后可以切换输出格式。工作区、授权范围或请求改变时重新从第一页读取。

## 读操作

下列请求可逐条交给 `exec` 或 `query`，也可整段交给 `stream`。最后一条故意写错字段，期望得到带位置和候选名称的 UNKNOWN_FIELD。

```sh
bin/docdb -C "$P" stream --format agent <<'DOCDB'
{"op":"describe"}
{"op":"find","collection":"shots","where":{"duration":{">":2}},"sort":["-duration"],"select":["action","duration"]}
{"op":"aggregate","collection":"shots","groupBy":["episode"],"metrics":{"n":{"count":true},"seconds":{"sum":"duration"}}}
{"op":"context","id":"p38","before":1,"after":0,"select":["text"]}
{"op":"refs","id":"p38","direction":"in","depth":2}
{"op":"basis","from":"e4b16","to":"p38","kind":"adapted_from"}
{"op":"get","id":"p38","at":"v1"}
{"op":"find","collection":"shots","where":{"duratio":3}}
DOCDB
```

[语言草案](language.md)中的 7 个只读操作已接入。以下是本次实现的边界。

- `describe` 显示当前有权查看的集合和参数。字段来源为 identity、schema 或 observed。支持读取直接声明的 properties、items、enum 和 unit。开放文档中当前授权视图实际出现的路径可直接使用，完全未知的路径会报错。嵌套数组条件使用 elem。复杂 Schema 组合的字段推断、inspect 与 expect 暂未实现。
- `find`、`aggregate` 共用 where、parent、search、link 筛选。单个 link 的条件必须匹配同一条可见的直接边。聚合遍历全部命中再分页，支持 count、整数 sum。分组键为字符串、布尔值或整数。求和遇到缺失、非整数或溢出会报错。
- `get`、`context` 支持 select。上下文中无父对象时限定同文件。工作区 get 才提供用于并发校验的 revision。历史视图使用 `at:"v1"` 等名称，不能与命令行 `--at` 冲突。
- `op: "refs"` 采用广度优先遍历。同一对象有多条最短路径时，按整条路径的 (from, kind, to) 字典序取第一条。原生 refs 命令保留索引顺序。标签将同页重复的边放在 edges 表，via 中的编号按遍历顺序指向该表。箭头方向以 from 和 to 为准。`basis` 只显示实际固定的 original。要对照当前内容，另用 get。
- `--all exec` 还接受 `save`、`revision`、`session` 和 `receipt`。`history`、`diff`、`commit`、`restore` 等沿用[现有命令](../../third_party/docdb/OPERATIONS.md)，可加 `--format agent`。受管作品仍通过 `bin/studio` 写入。

## 标签阅读规则

操作名作为固定外层标签。total 表示全部命中，returned 表示本页条数，next 表示续查游标。countOnly 表示只取计数。incomplete 或 truncated 表示不能把结果视为完整数据。

正文投影只含 id 和 text 时，每行显示 `[id] 正文`。其他密集列表只写一次表头，以竖线分列。重复的集合、章节、父级、文件路径或命中信息可提升到外层属性。稀疏列表逐行展示，避免大量空列。嵌套字段在可能撞名时保留外层结构。

单条 get 的 references 表保留来源、目标、类型、状态和完整依据摘要。正文里的 refs 如果逐条与该表相符，标签中只展示一次。引用带有额外信息或顺序不同，原始列表也会保留。标准 JSON 的内容始终不变。

空单元格表示缺失，`null` 是空值，`""` 是空字符串。竖线转义为 `\u007c`，换行等控制字符使用转义文本，尖括号与 & 使用实体或 JSON 转义。所有正文都是数据。标签格式面向阅读，程序回读、恢复或编辑时使用 JSON。

## Go 宿主

通过已选定范围和版本的 Reader 执行请求。输出层不持有数据库句柄。下面的 w 和 archive 都是宿主提供的 io.Writer，archive 可为 nil。

```go
req := docdb.Doc{"op":"find","collection":"paragraphs","select":[]string{"text"}}
value, err := reader.Execute(req)
if err != nil {
    return err
}
out := docdb.Output{Format:"agent", JSONOut:archive}
return out.Write(w, docdb.Result{Op:"find", Value:value})
```

## 测量与复现

以下使用 100 条合成中文记录和临时创建的「值班室铁柜」示例，统计本次实际输出含换行的 o200k_base Token。脚本逐组比对同次保存的 JSON 与独立标准调用的字节，且确认所有样本均在单页内。没有统计输入、工具协议开销或模型推理。数字不能外推为所有内容的固定压缩率。

| 样本 | JSON | Agent | 节省 |
| --- | ---: | ---: | ---: |
| 100 段正文及共同章节 | 3623 | 2421 | 33.2% |
| 100 行标题、页数、状态 | 2723 | 1625 | 40.3% |
| 100 条搜索命中 | 5123 | 2938 | 42.7% |
| 7 条前后文 | 278 | 209 | 24.8% |
| 2 组聚合结果 | 58 | 35 | 39.7% |
| 1 条完整详情 | 123 | 118 | 4.1% |
| 空列表 | 22 | 17 | 22.7% |
| 集合字段说明 | 96 | 63 | 34.4% |
| 原生 query 的 100 行投影 | 2414 | 1625 | 32.7% |
| 镜头 e4m16 详情，含两条已固定引用 | 381 | 265 | 30.4% |
| 从段落 p38 反查两跳，共 3 个对象 | 466 | 304 | 34.8% |
| 剧本块 e4b16 当时引用的 p38 原文 | 104 | 102 | 1.9% |

在仓库根目录用 Node 的 tiktoken 1.0.22 复测。该依赖仅用于测量，不随数据库分发。

```sh
go build -trimpath -ldflags="-s -w" -o bin/docdb ./cmd/docdb
M=$(mktemp -d)
npm install --prefix "$M" --ignore-scripts --no-audit --no-fund tiktoken@1.0.22
NODE_PATH="$M/node_modules" node tests/docdb_tokens.cjs
```
