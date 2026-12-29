# DocDB 操作语言草案 0.1

**读写原型已实现，完整语言仍在评审。** 已接入 7 个只读操作、8 个保存动作及 JSON 和 Agent 两种输出，实际支持范围和可运行示例见[操作指南](output.md)和[写入指南](write.md)。本文定义独立的 JSON 请求语言。数据库由连接或进程选定，调用者身份和凭据由宿主提供。以下示例使用假设的文档集合。第 8 节的版本管理请求仍是提案。语言版本、磁盘格式、数据库快照分别编号。

## 1. 一页入门

假设一个资料库有资料条目 `sources` 和报告 `reports`。报告可引用条目，也可以引用另一篇报告。现在要回答「哪些已发表报告仍在使用旧资料？」

先了解可查询的字段，再找出直接依据有变化的报告，最后核对当时的原文。下方每行是一个独立请求。

```jsonl
{"op":"describe"}
{"op":"describe","collection":"reports"}
{"op":"find","collection":"reports","where":{"state":"published"},"link":{"direction":"out","kind":"cites","status":"changed"},"select":["title"]}
{"op":"refs","id":"r1","direction":"out","kind":"cites"}
{"op":"basis","from":"r1","to":"s1","kind":"cites"}
{"op":"get","id":"s1"}
```

| 想回答的问题 | 入口 | 返回单位 |
| --- | --- | --- |
| 能做什么、有哪些字段 | describe | 能力或集合定义 |
| 一个对象写了什么 | get | 一个对象及读取凭据 |
| 哪些对象符合条件 | find | 每个对象最多一行 |
| 它前后写了什么 | context | 有序的同级对象 |
| 哪些对象与它相关 | refs | 可达对象及一条路径 |
| 当时引用了什么 | basis | 指定边固定的证据 |
| 有多少、如何分布 | aggregate | 每组一行 |
| 哪次正式提交动过它 | history、diff | 正式版本或对象差异 |
| 如何保存、发布、撤回 | save、review、commit、restore | 批次回执或审查结果 |

**只记四条规则**。用 `op` 选动作，用 `id` 或 `collection` 定位，用 `at` 选读取时点，用 `where` 写字段条件。没有命中返回空列表，写错请求返回带准确位置的错误。

### 为什么选择这种形式

- 固定 `op` 让调用者在解析其余参数前就能选择对应的请求定义。同一个请求出现 `find` 和 `get` 两个动词键会直接报错。
- 等值直接写值，比较写符号。字段、关系、全文、统计各有独立位置，避免把用户字段名当作操作符。禁止执行任意脚本。
- 列表只查一个集合。跨集合沿引用走，避免同名字段在不同集合里有不同类型和单位。多集合全文搜索留待单独评估。
- 标量条件保留常用写法。复杂运算以明确的 JSON 对象表达，不增加字符串表达式解析器。代价是少数复合条件较长。

## 2. 数据模型和字段发现

集合从受管 JSON 或 Markdown 文件映射而来。一个文件可以包含多个对象。对象 ID 是库内全局唯一的非空字符串，顺序、文件位置和显示名称均不能当作 ID。每个对象有一个所属集合、可选父对象、文档字段和零条或多条有向引用。

集合、文件规则、映射路径、父级、继承、可见范围和 Schema 继续由 `docdb.json` 声明。下面是最小配置摘录，文件内每个根对象一份报告。

```json
{
  "collections": {
    "reports": {"files":"reports/*.json","schema":"schemas/report.json"},
    "sources": {"files":"sources/*.json"}
  }
}
```

配置声明和查询分开。普通查询不能改映射、注册集合或读取任意路径。字段契约从选定视图里的 Schema、映射和继承声明编译。单位是可选的显式注解，不能从字段名猜测，更不能自动换算。封闭与开放两种字段策略由系统根据声明判断，调用方不能关闭检查。

`describe` 不带集合时返回语言版本、可用操作及其参数、授权集合、运算符、限制和默认值。带集合时返回字段契约。示例为成功响应的 data 部分。

```json
{
  "collection":"reports",
  "coverage":"closed",
  "fields":{
    "id":{"type":"string","required":true,"writable":false},
    "title":{"type":"string","required":true},
    "state":{"type":"string","enum":["draft","published"]},
    "pages":{"type":"integer","unit":"page","required":false},
    "tags":{"type":"array","items":"string"}
  }
}
```

| 字段状态 | 处理 |
| --- | --- |
| 封闭对象的未知字段 | UNKNOWN_FIELD，列出可见候选 |
| 开放对象已声明字段 | 按声明验证，未出现在本批数据中也可查询 |
| 开放对象未声明字段 | 普通路径返回 UNDECLARED_FIELD，附带当前可见样本观察到的候选 |
| 已声明的可选字段在某行缺失 | 不报错，按缺失规则计算 |

开放文档允许显式探索。比如 `{"op":"find","collection":"sources","inspect":"meta.rank"}` 只返回该路径的可见覆盖数、缺失数和类型分布，不读取值。实际筛选需在请求中同时声明 `"expect":{"meta.rank":"integer"}`。仅开放路径可声明，所有可见对象中存在的值均须匹配，零个存在值报告 UNOBSERVED_FIELD。该断言只对本次请求有效，不改 Schema。空库、样本统计和正式字段定义必须区分。开放字段支持列入第二阶段。

## 3. 请求和返回契约

每个请求是 UTF-8 JSON 对象。拒绝重复键、未知参数、错误类型、多余操作和不允许的参数组合。禁止字符串转数字、隐式选取第一个候选或静默更正拼写。验证顺序为语法 → 操作及参数 → 授权视图 → 字段及类型 → 执行。即使集合为空，错误字段也必须先被发现。

- `at` 只允许 `"work"` 或 `"vN"`，N 是正整数。支持 describe、get、find、context、refs、basis、aggregate。省略时用 work。一次请求内的索引、Schema、引用和文档必须来自同一只读视图。不存在的时点不得回退到工作区。
- `revision` 是文件内容的并发校验凭据。同文件多个对象共享它。它不能用于历史读取。正式快照是整个库的提交。边上的 `basis` 固定目标内容，即使它从未成为正式版本也应能回读。
- 权限由连接授予。先确定可见对象和边，再求命中、上下文、遍历、分组和计数。无权读取的 ID 与不存在的 ID 同样返回 NOT_FOUND。候选、游标和错误中不暴露隐藏内容。
- `id` 是规范身份字段，始终返回。文档投影放在 `data` 下，集合、文件凭据、路径证据和命中摘要放在文档字段之外。读取凭据仅在授权的工作稿 get 或 revision 操作中提供。

成功响应示例：

```json
{"ok":true,"at":"work","data":{"items":[{"id":"r1","data":{"title":"水质简报"}}],"total":1,"next":null}}
```

错误响应示例：

```json
{"ok":false,"error":{"code":"UNKNOWN_FIELD","path":"/where/page","message":"reports 没有声明 page","suggestions":["pages"],"expected":"integer","unit":"page"}}
```

错误位置用 JSON Pointer。仅在候选唯一且契约明确时附预期类型或单位。语法错误无法定位字段时返回字节偏移。正常无匹配返回 `items:[]`、`total:0`、`next:null`。数据损坏导致无法保证结果完整时返回 INCOMPLETE_VIEW 并指向 check，不能报告零命中或部分统计。

### 分页

find、context、refs、aggregate、history、versions、diff 共用 `limit`、`maxBytes`、`cursor`。limit 是每页最大行数，默认 20，范围 1–500。maxBytes 约束完整响应的 UTF-8 字节数，默认 24576，范围 1024–1048576。total 是可见结果行数，聚合后为组数。单行超过预算时报 ROW_TOO_LARGE，提示缩小投影或增加预算。

把非空 next 原样传给同一请求的 cursor。游标固定规范化请求、解析后的视图身份和授权范围，工作区、权限或查询变化时返回 CURSOR_INVALID，从第一页重查。页内和跨页不得重复或漏行。JSON 对象键顺序不参与身份计算，数组顺序参与。

## 4. 查询

```jsonl
{"op":"get","id":"r1","at":"v2"}
{"op":"find","collection":"reports","where":{"state":"published","pages":{">=":5,"<":30}},"select":["title","pages"],"sort":["-pages","title"],"limit":10}
{"op":"find","collection":"reports","search":"水质","select":["title"]}
{"op":"context","id":"p12","before":2,"after":1,"select":["text"]}
```

- **get** 取单个完整逻辑对象，默认不展开子集合或引用目标。支持 select。
- **find** 必须有 collection。可选 parent 限定直接子项。parent、where、search、link 求交集。名称区分大小写。文档路径相对对象根，点号进入嵌套对象。首版只支持无歧义的路径段，含点的字面键、以减号开头的段及空段返回 UNSUPPORTED_PATH。
- **select** 是非空路径数组。返回嵌套对象并保留数组结构，不把点路径变成新键。禁止祖先和子路径同时选择。缺失字段省略，显式 null 保留。find 省略 select 时只返回 ID 和命中摘要，避免无意展开大字段。
- **sort** 是有序字段数组，减号表示降序。末尾补 ID 升序打破同值，无指定排序时按 ID 升序。只接受可比较的单值字段，字符串按 Unicode 码点，数字按数值。两个方向都将 null、缺失依次排在正常值后。
- **search** 的字符串形式是对可搜索文本的原文子串匹配。返回命中路径和从 0 起算的字符区间，左闭右开。高级形式用 `{"all":["河流"],"any":["水质","水样"],"exclude":["模拟"]}`，三个条件求交，列表非空。全文索引不包含文件名、系统元数据和隐藏字段。
- **context** 按集合、父级及底层顺序取可见邻居，含中心对象。无父级时限定同文件同集合。before、after 各默认 2，范围 0–50。缺乏稳定顺序时返回 NO_ORDER。不能同时指定 sort。

### where

```jsonl
{"op":"find","collection":"reports","where":{"pages":{"exists":false}}}
{"op":"find","collection":"reports","where":{"tags":{"has":"水质"},"title":{"contains":"简报"}}}
{"op":"find","collection":"reports","where":{"$or":[{"state":"draft"},{"pages":{">":20}}]}}
```

| 写法 | 语义 |
| --- | --- |
| `"state":"draft"` | 标量等值，等价于 `"state":{"=":"draft"}` |
| `=`、`!=`、`>`、`>=`、`<`、`<=` | 同字段多条件求交。范围只允许数字或字符串 |
| `in` | 字段标量属于非空候选数组 |
| `contains`、`startsWith`、`endsWith` | 字符串操作 |
| `has`、`elem` | 数组包含标量，或某一个对象成员满足完整子条件 |
| `exists` | 参数是布尔值，null 仍算存在 |
| `$and`、`$or`、`$not` | 前两者接非空条件数组，后者接一个条件。逻辑键保留在条件根，普通字段默认求交 |

缺失值不满足任何值比较，包括 !=。null 只能用等值、不等值或 exists 判断。$not 对整个真假结果取反，可能包含缺失行。禁止穿过数组隐式拼接多个成员的条件。空 where 等价于不筛选。空运算符对象报错。模糊、同音、正则与同义词搜索留作独立能力，未声明支持时明确拒绝。

## 5. 引用、证据和影响范围

一条引用由 `from + kind + to` 唯一标识，方向从使用者指向依据。假设 `r2 → r1 → s1`。条目 s1 变了，r1 尚未更新，r2 固定的 r1 内容仍一致。

```jsonl
{"op":"refs","id":"s1","direction":"in","depth":2}
{"op":"find","collection":"reports","link":{"direction":"out","to":"s1","kind":"cites","status":"changed"}}
{"op":"basis","from":"r1","to":"s1","kind":"cites","at":"v2"}
```

- refs 必须显式给方向，in 找使用者，out 找依据。depth 默认 1，最大 32。可选 kind 限制每一跳。广度优先，根不返回，每个可达 ID 一次，返回最短路径。同深度按整条路径的边三元组字典序取第一条。隐藏边不可用于中转。第一条查询返回 r1 和 r2。
- find.link 只判断是否存在**同一条直接边**满足所有条件。out 可填 to，in 可填 from，颠倒时报 INVALID_ARGUMENT。多条匹配边不会重复计数对象。第二条只返回 r1。
- status 区分 current、changed、untracked、dangling、basis_missing。没有固定依据不等于已变化。能确认边状态且允许披露时可报告异常，无法可靠求值时返回 INCOMPLETE_VIEW。
- basis 必须给全三元组，先按 at 选择那一刻的边，再取该边固定的内容。未固定时报 UNPINNED，证据丢失报 BASIS_MISSING。不得用当前目标补齐证据。第三条可能与 `get s1 at v2` 不同。

## 6. 统计

```json
{
  "op":"aggregate",
  "collection":"reports",
  "where":{"state":"published"},
  "groupBy":["state"],
  "metrics":{"documents":{"count":true},"totalPages":{"sum":"pages"}},
  "sort":["-totalPages"]
}
```

复用 find 的输入筛选规则，不接受 select。先授权和筛选，再分组计算，最后排序分页。groupBy 省略时为全局一组。metrics 至少一个命名指标，每个指标只含一个运算。输出行示例为 `{"group":{"state":"published"},"metrics":{"documents":2,"totalPages":25}}`。排序按指标别名，平局按 groupBy 声明顺序比较组键。

首版支持 count 计对象数、sum 累加有符号 64 位整数。输入为空时全局计数和求和为 0，显式分组则返回零组。组键必须是已声明的非空标量，缺失或 null 报 MISSING_VALUE。sum 遇缺失、null、非整数或溢出均报错，不默认为 0。不得只统计第一页。边出现次数与文档数是两种口径，首版不提供边计数。

## 7. 写入与事务

只有 save 接受常规数据修改。顶层只有一次保存边界，ops 内每个动作写明 op。通过确定的 ID 或集合文件路径定位，不接受 where 批量覆盖。正文、引用和证据同批校验。原型使用 `--all exec`，请求本身无法授予写权限。

```json
{
  "op":"save",
  "ops":[
    {"op":"update","id":"r1","ifMatch":"<报告文件摘要>","set":{"pages":13},"unset":["tags"]},
    {"op":"pin","id":"r1","to":"s1","kind":"cites","ifMatch":"<报告文件摘要>","targetIfMatch":"<资料文件摘要>"}
  ]
}
```

尖括号为占位符，必须替换成读取所得的真实值。顶层 save 不接受 at，历史内容只能通过恢复操作应用到工作区。

| 子操作 | 参数和约束 |
| --- | --- |
| create | collection、path、value。仅新建符合映射的文件，value 含唯一 ID，路径已存在则失败 |
| insert | collection、value、parent 或 path 二选一，可传 before 指向同数组成员。默认追加 |
| update | id、set 或 unset，至少一项非空。set 的键为点路径，unset 为路径数组。拒绝重复、祖先交叉、身份、映射判别字段、父级、继承字段和证据摘要修改 |
| move | id、可选 before。只在同一数组内重排，省略 before 表示末尾 |
| delete | id。物理嵌套的子对象须显式 cascade:true。同一容器之外的逻辑子对象需单独提交带版本的删除动作。整批结束后仍有悬空入边则拒绝，不自动级联删除使用者 |
| link、unlink | id、kind、to。新边初始为 untracked。重复建立或移除不存在的边报错。普通补丁不得改受管引用 |
| pin | id、kind、to、targetIfMatch。只固定一条已存在的边，不默认为全部引用 |

**校验时点**。每项改动已有文件的操作都须带批次开始前的 ifMatch。工作稿 get 返回 revision，空数组使用 `{"op":"revision","path":"lists/empty.json"}`。同文件内不同对象也可能冲突。批内按顺序执行，pin 固定执行到它时的目标内容，targetIfMatch 仍核对批次开始前的目标文件。本批新建文件没有旧摘要，仅在对应文件由前序 create 创建时免去其旧摘要。

**失败语义**。落盘前校验失败拒绝整批，错误定位到具体子操作，例如 `/ops/1/targetIfMatch`。写入中断后，受管读取必须拒绝半批结果并报告 RECOVERY_REQUIRED。外部编辑器仍可能看到逐文件替换。成功保存但刷新失败时返回 `ok:true`、`data.saved:true`、`data.indexReady:false`，下一步刷新，不能重放。响应丢失时先核对状态、回执和实际内容，草案不承诺跨请求自动去重。

**写会话**。多次调用可用 `{"op":"session","action":"acquire","ttlSeconds":900}` 领取租约，另有 status、renew、release。会话凭据通过调用上下文传递。写会话不代替文件版本校验，不会阻止外部编辑器。普通读取不需要领锁。

## 8. 正式版本与恢复

```jsonl
{"op":"versions"}
{"op":"history","id":"r1","subtree":true}
{"op":"diff","from":"v1","to":"v2","id":"r1"}
{"op":"review"}
{"op":"diff","from":"v2","to":"work","reviewToken":"<审查令牌>"}
{"op":"commit","reviewToken":"<审查令牌>","message":"核对监测来源并更新简报"}
{"op":"restore","id":"r1","from":"v1"}
{"op":"restore","id":"r1","from":"v1","previewToken":"<恢复令牌>"}
```

- save 只改工作区。commit 才创建新的正式快照。versions 按版本倒序分页列快照，history 列指定对象发生变化的正式快照，按版本倒序，可含当时的子树。无法据此还原两次正式提交之间的每一次临时保存。
- diff 必须指定两端，允许正式快照和 work。首次审查允许 from 为 empty。省略 id 比较所有授权对象。review 固定基线和当前工作区，返回 from、to、计数及令牌。带令牌的 diff 必须与审查范围一致。调用方应读完所有页再提交，令牌本身不证明有人读过。
- restore 不带 previewToken 时只预览。返回影响范围、冲突与分页信息，末页发放令牌。带令牌且选择条件不变才应用到工作区。保留原正式历史，未提交的工作稿可能被替换，预览必须列出。恢复不自动 commit。
- 令牌绑定数据库、操作、授权、基线与工作区指纹。任何变化令其失效，返回 STALE_TOKEN 并重新预览。提交和恢复令牌不能互换。
- recover 只继续已记录的中断批次，和 restore 的用途分开。发现未知外部修改时保留现场。check、refresh、rebuild、配置修复及原始文件诊断作为维护能力单独声明，普通数据请求不具有这些权限。

## 9. 最小验收样本

样本为逻辑对象和边，实际文件布局可独立选择。reports 的契约见第 2 节。工作区有以下对象。

| id | 集合 | title | state | pages |
| --- | --- | --- | --- | --- |
| s1 | sources | 河流监测记录 | 无此字段 | 无此字段 |
| r1 | reports | 水质简报 | published | 12 |
| r2 | reports | 季度报告 | published | 13 |
| r3 | reports | 备忘 | draft | 缺失 |

v1 时 s1 的 text 为「样本 10 份」，r1 固定 s1，r2 固定 r1，边均为 cites。v2 仅将 s1 的 text 改为「样本 12 份」。工作区与 v2 一致。下表各行独立运行，额外条件只影响对应行。

| 验证 | 预期 |
| --- | --- |
| 第 1 节的 find | 只命中 r1，v1 时为空 |
| 第 5 节两跳反查 | 先 r1 后 r2。隐藏 r1 及其边后，不能经它暴露 r2 |
| 在 v2 分别取 basis 与目标 get | 证据为 10 份，目标为 12 份 |
| pages 不存在、pages 大于 100、字段错写 page | 依次为 r3、零行、UNKNOWN_FIELD |
| 把 pages 的比较值写为字符串 "12" | TYPE_MISMATCH，错误路径指向比较值 |
| 将 select 写成 selet 或发送两个同名 op | 分别为 UNKNOWN_ARGUMENT 和 DUPLICATE_KEY |
| 第 6 节统计，再去掉 state 筛选 | 先得到 2 份共 25 页，后因 r3 缺页数报 MISSING_VALUE |
| 按 pages 降序，每页一行 | r2、r1、r3。首屏后修改工作区，旧 cursor 失效 |
| r1 与 r3 改为同文件，读 r1 后改 r3，再持旧摘要保存 r1 | CONFLICT，保留 r3 修改，r1 不变 |
| 第 7 节第二步的目标摘要过期 | 整批冲突，r1 仍为 12 页，旧证据不动 |
| 仅修改一条引用的目标文件中无关的兄弟对象 | 文件 revision 变化，目标内容未变时该边仍为 current，前提是修改前为 current |
| restore 预览后工作稿又变化 | STALE_TOKEN，不应用恢复 |

## 10. 实现顺序与待评审问题

[0.5.0 的读取实现](../../third_party/docdb/reader.go)、[过滤器](../../third_party/docdb/filter.go)、[写入实现](../../third_party/docdb/write.go)和[操作约定](../../third_party/docdb/OPERATIONS.md)是能力基线。本文没有要求重建磁盘格式，也不建议为验证语法修改真实资料库。

| 阶段 | 可复用的现有机制 | 需要新增或改变 |
| --- | --- | --- |
| 先验证读取 | 集合映射、Reader、字段条件、文本命中、分页、上下文 | 统一解码、拒绝重复键、describe、声明字段检查、缺失语义、嵌套投影、非对称上下文 |
| 再验证分析 | 引用索引、依据读取、可见性和历史视图 | 同边过滤、确定的路径选择、开放字段探查、全量统计、资源限额 |
| 最后验证写入 | 文件摘要、写会话、批次日志、审查和恢复 | 统一请求与错误，显式增删边、删除保护、令牌约束与失败注入测试 |

首轮对照实验应让首次使用者只看第 1 节，通过 describe 完成样本任务。分别记录首次正确率、最终结果正确率、修正次数、输入输出字节数。**把错误请求误判为零命中、把旧依据误当现值、把部分统计当全量结果**均单独记为失败，不用平均调用次数掩盖。

优先评审三项取舍。第一，开放集合是否值得强制 expect，还是只在字段从未出现时拒绝。第二，find 默认只返回身份与摘要是否导致过多二次 get。第三，直接边过滤加单独遍历，能否覆盖常用关系查询。收集失败实例后再决定是否增加跨集合查询或管道语法。
