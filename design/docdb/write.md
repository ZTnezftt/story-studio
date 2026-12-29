# DocDB 写入指南

独立 DocDB 使用 `exec` 接受一份 JSON 请求。读用 `get`，写用 `save`。只有宿主显式选择管理权限 `--all` 时才能写入。`query` 和 `stream` 始终只读。StoryStudio 受管作品仍由 `bin/studio` 写入，才能保留业务事件、审核状态和取材记录。

## 改一段正文

下面在仓库根目录执行。用一个新的临时库测试，包含正式快照 v1。

```sh
go build -trimpath -ldflags="-s -w" -o bin/docdb ./cmd/docdb
T=$(mktemp -d)
P="$T/db"
bin/docdb -C "$P" demo
bin/docdb -C "$P" exec '{"op":"get","id":"p38","select":["text"]}' --format agent --json-out "$T/read.json"
```

读过正文再决定怎么改。将这次读取的 `data.revision` 原样放进 `ifMatch`，只写想改的字段。下例用 Python 复制摘要，避免手抄。保存决定必须沿用当时读到的版本，不能在写入前悄悄重读并换上最新摘要。

```sh
python3 - "$T/read.json" > "$T/edit.json" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    doc = json.load(f)["data"]
assert doc["id"] == "p38" and "柜门弹开" in doc["data"]["text"]
edit = {"op":"update", "id":doc["id"], "ifMatch":doc["revision"],
        "set":{"text":"抽屉滑出，里面只有一排空挂钩。"}}
print(json.dumps({"op":"save", "ops":[edit], "format":"agent"}, ensure_ascii=False))
PY
bin/docdb -C "$P" --all exec - --json-out "$T/receipt.json" < "$T/edit.json"
cat "$T/receipt.json"
```

一次执行产生两份回执。终端显示

```text
<save at="work" saved="true" indexReady="true" pathCount="1">
paths: ["novel/01.json"]
</save>
```

库外新文件保存完整 JSON，以下仅增加缩进。

```json
{
  "ok":true,
  "at":"work",
  "data":{
    "saved":true,
    "indexReady":true,
    "pathCount":1,
    "paths":["novel/01.json"],
    "hasMore":false
  }
}
```

`pathCount` 是实际变化的文件数，包含新产生的证据文件。它可以是零。回执不重复输出正文。上例实际输出按 o200k_base 计数，紧凑 JSON 含换行为 39 个 Token，Agent 为 32 个 Token。新增或修改对象后，下一次独立编辑要重新读取工作稿及其 revision。

### 回读和冲突

```sh
bin/docdb -C "$P" exec '{"op":"get","id":"p38","select":["text"]}' --format agent
bin/docdb -C "$P" exec '{"op":"get","id":"p38","at":"v1"}' --format agent
bin/docdb -C "$P" exec '{"op":"basis","from":"e4b16","to":"p38","kind":"adapted_from"}' --format agent
bin/docdb -C "$P" exec '{"op":"find","collection":"blocks","link":{"direction":"out","to":"p38","status":"changed"}}' --format agent
```

工作稿显示“抽屉滑出”。v1 与剧本块 e4b16 的原有依据仍显示“柜门弹开”。最后一次查询应命中 e4b16。保存只改变工作区。正式发布、审查和恢复继续用[现有版本命令](../../third_party/docdb/OPERATIONS.md)。

下面只在这个临时库里故意重放旧请求。预期退出码为 1，错误码为 `CONFLICT`，位置为 `/ops/0/ifMatch`。

```sh
bin/docdb -C "$P" --all exec - < "$T/edit.json"
```

## 一个批次里改正文并固定依据

只有在核对了新依据、确认改编内容与它一致之后才使用 `pin`。以下为请求形状，尖括号内是占位符。JSON 省略 format 时默认返回标准 JSON。

```json
{
  "op":"save",
  "ops":[
    {"op":"update","id":"e4b16","ifMatch":"<剧本文件原摘要>","set":{"text":"值班员转动钥匙，抽屉滑出。"}},
    {"op":"pin","id":"e4b16","ifMatch":"<剧本文件原摘要>","kind":"adapted_from","to":"p38","targetIfMatch":"<小说文件原摘要>"}
  ]
}
```

同一文件里的不同对象共享 revision。同一批次逐项执行，所有版本校验都基于批次开始前的文件。假如第一个动作更新 p38，后续 pin 仍用 p38 的原始文件版本校验，同时固定更新后的内容。任一步校验失败，整个批次不会发布。物理落盘时使用现有事务日志，外部编辑器不受 DocDB 的读写锁约束。

## 一次写入整章

集合映射可以把一份嵌套 JSON 拆成可独立定位的书、章节和段落。新建时一次提交整个结构，已有内容用 ID 局部修改。下面是另一个独立空库的配置示例。

```json
{
  "version":1,
  "collections":{
    "books":{"files":"books/*.json"},
    "chapters":{"files":"books/*.json","path":"$.chapters[*]"},
    "paragraphs":{"files":"books/*.json","path":"$.chapters[*].paragraphs[*]"}
  }
}
```

在这个库中用 `--all exec` 提交以下请求，书、章、两段正文会同时建立。写入后可以按 p1 单独读取或编辑。

```json
{
  "op":"save",
  "ops":[{
    "op":"create","collection":"books","path":"books/1.json",
    "value":{"id":"book1","chapters":[
      {"id":"c1","title":"值班室","paragraphs":[
        {"id":"p1","text":"我把钥匙插进锁孔。"},
        {"id":"p2","text":"柜门弹开。"}
      ]}
    ]}
  }]
}
```

向已有书追加整章时，可用 `insert`，传入 `collection:"chapters"`、`parent:"book1"`、当时读取的 `ifMatch`，以及含段落数组的新章节 value。每个已映射的子对象都需要自己的唯一 ID。新引用在同批的后续动作中用 link 和 pin 建立，不能在子对象里直接填入依据摘要。

## 可用动作

用 `bin/docdb -C "$P" --all exec '{"op":"describe"}'` 查看操作和参数。每个已有文件的修改动作都需要 `ifMatch`。本批次前面刚创建的文件还没有旧版本，对它的后续操作省略对应摘要。空数组可以通过 `{"op":"revision","path":"lists/empty.json"}` 读取文件版本。

| 动作 | 定位及内容 |
| --- | --- |
| create | collection、path、value。新建根集合文件，value 必须提供唯一身份字段 |
| insert | collection、value、path 或 parent 二选一。可用 before 指定同数组成员。value 可包含新建的嵌套子对象 |
| update | id、set、unset。至少一个非空补丁。set 使用字段路径，unset 是路径数组。写入 null 保留字段 |
| move | id、可选 before。省略 before 移到当前数组末尾 |
| delete | id。物理嵌套的子对象需要 cascade 为 true。其他文件的逻辑子对象需先按各自版本显式删除。批次结束仍有入边会拒绝删除 |
| link | id、kind、to。添加一条未固定的直接引用 |
| unlink | id、kind、to。仅移除该条引用 |
| pin | id、kind、to、targetIfMatch。固定唯一匹配的已有引用 |

只允许依据确定的对象和文件写入。禁止 where 批量修改。普通补丁不能改身份、映射判别字段、父级、继承字段、子集合或受管引用。引用使用 link、unlink、pin 管理。未知操作和多余参数会报错。正文中的业务字段按集合 Schema 校验，开放对象允许增加新字段。新请求使用 `set`、`unset`、`to`。原生 `save` 命令的 `$set`、`$unset`、`target` 不可混入新请求。

## 会话与异常

多次调用需要独占写会话时，由可信宿主发起 `{"op":"session","action":"acquire","ttlSeconds":900}`。只在领取时返回 `data.sessionToken`。后续用环境变量 `DOCDB_SESSION` 传递，可用 `renew` 续期和 `release` 释放。`status` 不回显令牌。单次保存会自动取得短时写锁。请求内的 session、权限、文件输出路径和 at 都不能控制写入。回执可能含有敏感信息，请妥善保管。

| 结果 | 调用方处理 |
| --- | --- |
| CONFLICT | 重新读取受影响的文件，比较差异，重新决定补丁。不能只替换摘要后重放 |
| REFERENCE_IN_USE | 检查使用者，需要时在同批中显式 unlink 或调整删除计划 |
| BUSY 或 INVALID_SESSION | 核对租约和会话，保留原稿，不自动接管他人的会话 |
| RECOVERY_REQUIRED | 先处理未完成事务，受管读取不会开放半批数据 |
| saved 为 true 且 indexReady 为 false | 保存已完成。刷新索引再读取，禁止重放 |
| SAVED_OUTPUT_FAILED | 保存已完成，输出失败。核对工作区及已写完整的 JSON 回执 |
| hasMore 为 true | 用 `{"op":"receipt","receiptToken":"<回执令牌>","cursor":"<next>"}` 续查本次超长回执，不重复写入 |

响应丢失时先检查工作区、回执和历史。协议不承诺跨请求自动去重。Go 宿主可使用 `db.SaveRequest(session, request)`，其中 request 只含 op 与 ops。格式和输出位置由 [docdb.Output](output.md) 在执行后处理。
