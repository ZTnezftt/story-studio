# 文件、DocDB 和本地 API

本页记录已实现的行为。测试用例在 `internal/studio/assets_test.go` 与 `cmd/studio/serve_test.go`。示例从仓库根目录运行。下例演示通用自定义类型。制作资产的 `art-style-v1`、`element-v4` 和 `shot-use-v4` 见[资产登记约定](asset-extraction.md)。新建一份独立作品可用下列命令。

```sh
P=./projects/my-demo
bin/studio "$P" init '{"title":"雪地敲门"}'
STUDIO_SESSION=$(bin/studio "$P" lock '{"actor":"agent/extract"}' --raw)
export STUDIO_SESSION
bin/studio "$P" preview @examples/assets/seed.json
bin/studio "$P" submit @examples/assets/seed.json
bin/studio "$P" unlock
unset STUDIO_SESSION
bin/studio "$P" types
bin/studio "$P" assets '{"type":"prop","field":"quantity","value":1}'
bin/studio "$P" refs '{"target":"assets/prop/mallet.json","workspace":"both"}'
```

## 新增一种功能

每种公开类型由项目里的 JSON Schema 定义。类型名和短名以小写英文字母开头，后接小写英文字母、数字、下划线或短横线，最长 80 个字符。公开对象的顶层必须设置 `additionalProperties: false`，至少有一个字段。支持本地 `$defs` 和 `#/` 引用，不联网取定义。定义发布后不可就地修改，破坏性调整使用新类型名。以下例子定义收音记录并创建一条数据。先在同一事务内注册类型，再写实例。

```sh
STUDIO_SESSION=$(bin/studio "$P" lock '{"actor":"agent/sound"}' --raw)
export STUDIO_SESSION
bin/studio "$P" submit '{
  "mode":"edit","actor":"agent/sound","requestId":"take-register-1",
  "edits":[
    {"target":"types/take.json","base":0,"set":{"data":{
      "type":"object","additionalProperties":false,
      "properties":{"clip":{"type":"string"},"durationMs":{"type":"integer","minimum":1}},
      "required":["clip","durationMs"]
    }}},
    {"target":"assets/take/gate.json","base":0,"set":{"data":{"clip":"gate.wav","durationMs":2400}}}
  ]
}'
bin/studio "$P" unlock
unset STUDIO_SESSION
bin/studio "$P" assets '{"type":"take"}'
```

同一协议可保存角色、场景、道具、收音、画布参数等项目自定义记录。真实媒体可存放在 `media/`。示例中的 clip 是普通字段，系统不会假定文件存在。要登记可追溯的依赖，在编辑项中放入 `refs`，目标可为其他资产或已登记的作品对象。关联的版本取自本次提交时的目标，显式传 version 可固定旧版。

**自由笔记与公开字段**　创作方可以在 `workspace/` 维护任意 Markdown 结论。Agent 负责选择需要结构化的部分并写入经校验的公开资产。内部笔记可以用 `refs` 标注它讨论的公开资产。公开对象（资产、剧本等）也可以用 `refs` 引用 `workspace/*.md` 笔记（如复杂人设、世界观、风格指南），引用按 version 锁定、可带 hash 校验；引用经过业务保存且证据有效后，该笔记才随之公开，未引用的内部笔记仍不可见。笔记改动后引用方进入 impact/changedReferences，编辑引用方须先重新 pin（再交 refs），否则报 INPUT_CHANGED。同批编辑笔记也不能跳过已有版本过期检查。笔记引用不能占用产品来源的 basis 类型。运行时没有模型调用，不会把未引用的内部 Markdown 自动公开。

## UI 对接

[锁、恢复和备份](management.md) · [创作数据接口](content-api.md) 可在同一提交号下读取原生内容和自定义资产，包括子项顺序、单项历史、整集变更和引用版本。下表的单对象与单资产入口也支持 version。

```sh
bin/studio "$P" serve '{"port":7357,"watch":true}'
```

仅监听 127.0.0.1。端口 0 表示由系统分配。启动时输出一行 JSON，含 address 和临时 token。也可预设 `STUDIO_TOKEN`，此时不回显。浏览器跨域接入时用 `STUDIO_ORIGIN` 指定单一来源。按 Ctrl+C 停止。在另一终端中将 TOKEN 设为本次口令。

```sh
API=http://127.0.0.1:7357/v1
curl -H "Authorization: Bearer $TOKEN" "$API/assets?type=prop"
curl -H "Authorization: Bearer $TOKEN" "$API/assets/prop/mallet"
# 从 POST /lock 的 data.session 设置 SESSION。随后重读目标，替换版本与摘要。
curl -X POST -H "Authorization: Bearer $TOKEN" "$API/lock"
curl -H "Authorization: Bearer $TOKEN" "$API/assets/prop/mallet"
curl -X PUT -H "X-Studio-Session: $SESSION" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  --data '{"base":1,"baseHash":"本次读取的hash","requestId":"ui-mallet-1","data":{"name":"棒槌","quantity":2,"continuity":"补备一件"}}' \
  "$API/assets/prop/mallet"
curl -X POST -H "X-Studio-Session: $SESSION" -H "Authorization: Bearer $TOKEN" "$API/unlock"
```

| 入口 | 用法 |
| --- | --- |
| GET /v1/types | 公开类型定义 |
| GET /v1/assets | 按 type 筛选，field 和 value 同传，按原样匹配一级字段和 JSON 值，支持中文键名，点号不表示嵌套路径。limit 上限 1000，offset 从 0 起。value 优先按 JSON 解读 |
| GET /v1/assets/{type}/{key} | 读取当前结构化资产，可传 at 查询历史提交 |
| PUT /v1/assets/{type}/{key} | 传 base、baseHash、requestId、完整 data 和可选 refs。首次创建 base 为 0，省略 refs 会保留原关联 |
| GET /v1/objects | 作品根目录，可传 kind |
| GET /v1/objects/{id} | 按 24 位对象 ID 读取，入口对象可传 as=novel/1、screenplay/1 或 storyboard/2 |
| PATCH /v1/objects/{id} | 传 base、baseHash、requestId、set 和可选 refs。同一 human/ui 可连续改稿 |
| GET /v1/assets/{type}/{key}/refs 或 /v1/objects/{id}/refs | 公开依据和公开使用者 |
| GET /v1/changes?after=0 | 创作区增量，按 next 返回的 after、through、limit、offset 续读 |

API 的 GET 读取 DocDB 当前已确认的业务数据。外部待确认文件回读原先版本。HTTP PUT/PATCH 使用 human/ui，重复同一请求返回原回执，过期版本或磁盘冲突返回 409，校验失败返回 422。写入返回回执，随后 GET 刷新。API 无私有笔记、任意命令、签发或 Git 写入入口。本机持有数据库或 Git 目录的人可读内部资料，交付他人时使用公开导出。

## 文件与同步

| 位置 | 处理 |
| --- | --- |
| `types/`、`assets/` | 结构化文件带 version、data。修改只改 data，版本由程序递增。新建文件用 version 0 |
| `creative/` | 按章、集或分镜组保存，另有作品目录。可改 fields 和已有 children 顺序。保留 ID、版本、引用和记录顺序 |
| `workspace/`、`comments/` | 内部和公开文档。保留 Markdown 的首行元数据，JSON 笔记的 text 字符串须为合法 JSON |
| `source/`、`media/`、`exports/` | 保留原始字节，变化登记为内部文件事件。[角色原件](media-assets.md)位于 `media/originals/`，仅用 `media-upload` 写入或修复。导出稿可能丢失稳定 ID，修改它不会反向覆盖正文 |
| `studio/meta/`、`studio/files/` | 事件链、文件摘要、回执、候选、签发、原件和版本定位。不要手改 |
| `.docdb/snapshots/`、`.git/` | 对象证据及正式版本。保留隐藏目录 |

```sh
bin/studio "$P" status
bin/studio "$P" changes '{"workspace":"both","after":0}'
bin/studio "$P" sync
bin/studio "$P" sync '{"confirm":true,"previewId":"本次预览ID","requestId":"disk-1"}'
```

`changes` 的双区首次查询同时返回 `pendingFiles`，可传 scan=false 省去这份清单。未同步修改独立于已确认的 items，不计入 through。`sync` 缺少 confirm 时只预览。可通过 paths 数组缩小同步范围。serve 可选 watch，每 2 秒检查已接入目录并提示变化，不自动写入，默认关闭。扫描需要读取媒体文件，较大的素材库适合手动同步。缺失文件、错误版本或非法内容会阻止本批同步，冲突时先保留文件并核对差异。外部修改发生后，普通 API GET 仍返回最新已确认版本。

## 本地历史与恢复

`read` 与 `catalog` 面向已确认数据，`live` 和 `impact` 检查未同步工作稿。`rebuild` 重建 DocDB 视图并检查项目。`backup` 对无待同步文件的作品做独立可打开的完整备份。正式版本和异常恢复见[存储约定](storage.md)。

