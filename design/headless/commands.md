# Studio 命令目录与业务命令接入

## 查找操作

需要填写完整请求或核对回执时，按任务查[操作手册](manual/README.md)。制作资产的输入结构见[登记批次示例](manual/asset-plan.md)。新增、改名或移除参数时，同步[参数与命令对照表](parameters.md)。

本地创作工具另用 `bin/studio --skill help`。例如 [intake](../../.agents/skills/story-project/references/intake.md) 按管理方给出的批次和可选笔记路径预演库外文本接收，在项目外输出新请求，仍由管理方通过原生 preview 和 submit 核对、保存。`--skill` 不进入 HTTP 或 NDJSON。

`help` 从二进制里的目录读取命令与示例，不打开作品。`describe` 查询具体作品在指定时点、权限范围内的字段。把 P 换成已有作品目录。

```sh
bin/studio help
bin/studio help data
bin/studio help find
bin/studio help asset
bin/studio help media
bin/studio help asset uses --format json
bin/studio help asset plan --format json
bin/studio "$P" describe '{"collection":"shots"}' --format agent
```

帮助默认返回文本。`--format json` 提供分组、参数名、权限、处理方式、示例和输出能力。`--format agent` 提供紧凑标签。也可用 `bin/studio "$P" find --help` 和 `bin/studio "$P" asset uses --help`。业务操作的 `arguments` 列出位置参数、具名选项、值域和互斥组。

需要输入文件时，`example` 展示调用方式，`fileExample` 可提供 JSON 文件模板。例如 `bin/studio help asset plan --format json | jq '.fileExample'`。先按实际回执替换模板中的标识、保存号和素材，再生成编辑请求。见[完整练习](manual/practice.md)。

| 用途 | 调用 | 执行范围 |
|---|---|---|
| 通用查询 | `bin/studio "$P" find '{"collection":"shots","limit":2}'` | CLI、NDJSON 和受限的公开查询 |
| [按保存范围对照分镜](manual/shot-context.md) | `bin/studio "$P" shot-context '{"after":5,"at":8,"summaryOnly":true}'` | 与 `change-summary`、`batch-refs` 同为本地原生只读命令，支持 NDJSON |
| 批量反查 | `bin/studio "$P" asset uses 长剑 --related --count` | 本地命令，内部组合多次读取 |
| 核对修改 | `bin/studio "$P" preview @request.json` | 原生校验和试算，不保存 |
| 保存 | `bin/studio "$P" submit @request.json` | 持锁提交，保留版本和回执 |

`read` 表示查询或试算，`write` 表示能保存业务变更，`manage` 涉及建项、写锁、维护、快照或本地服务。写命令的预览与确认条件见单项帮助。权限由 Studio 核心执行。HTTP 继续使用公开查询和保存各自的白名单，无法通过命令名运行脚本或访问内部笔记。详见[查询与保存](language.md)和[资产登记](asset-extraction.md)。

查询与业务命令默认输出 JSON。Agent 直接阅读时在本次 Shell 设置 `export STUDIO_FORMAT=agent`，单次命令、业务脚本的终端输出和帮助就默认用 Agent 标签。显式 `--format json`、`--format agent`、`--raw`、`--compact` 或请求的 `view` 优先，同一调用内仍须满足互斥规则。可设 `STUDIO_FORMAT=json` 或 `unset STUDIO_FORMAT`。NDJSON、HTTP、demo 和 serve 不继承显示偏好，NDJSON 仍可逐行指定 view。使用 `--format agent --json-out NEW_FILE` 可同时查看标签和保存本次 JSON，新文件必须位于作品目录外。读取退出状态后再消费文件，失败时文件可能是错误回执。`asset plan` 的成功 JSON 可直接交给 `preview`。`--raw`、`--compact` 及其配套选项只用于单项帮助中列出的命令。

`--json-out DIR/` 或 `--compact --full-out DIR/` 在已有的作品外目录中生成唯一文件，路径用标准错误输出，详见[单次写入与私有输出](../../.agents/skills/story-project/references/cli.md#单次写入与私有输出)。本地 `save`、`submit`、`import` 和[媒体管理](media-assets.md)的 `media-upload`、`media-select` 的帮助标明 `withLock`，可在核对后用 `--with-lock ACTOR` 领取本次短锁。该开关只在单次 CLI 生效。

`asset` 子操作在本地 CLI 运行，通过进程内只读接口查询。用户侧不要把 `asset uses`、`asset plan` 作为 op 发送。跨稿登记可用[多稿 assignments](manual/asset-plan.md#只改卡和跨稿批量登记)，查询差异用 `asset compare`。ZIP 的 `selectionFile` 仅读本地成功预览的选版字段。在 Agent 会话里给程序传输出时显式加 `--format json`。不要按 actor、会话凭据或是否重定向猜测接收方。

## 新增业务命令

在 [cmd/studio/scripts](../../cmd/studio/scripts/) 下放置 JSON 声明，在 [businessHandlers](../../cmd/studio/script.go) 按文件名注册 Go 函数后重新构建。新增子操作时扩展现有声明和实现。准备交付的命令和子操作还要按[功能关联与维护清单](../maintenance.md)登记权限、补操作说明和实测用例，核对相关 Skill。以下是[扩展测试](../../tests/command_registry.py)使用的临时命令的简化例子，仅在临时构建中生效。

`probe.json`

```json
{
  "description": "试验镜头统计",
  "example": "shots --limit 2",
  "actions": [
    {
      "name": "shots",
      "description": "列出部分镜头及总数",
      "example": "--limit 2",
      "arguments": [{"name": "--limit", "type": "positive", "description": "返回行数"}]
    }
  ]
}
```

在 `cmd/studio` 包增加以下函数，在 `businessHandlers` 中登记 `"probe": probe,`。

```go
func probe(read asset.Read, action string, args studio.M) (studio.M, error) {
    limit := 2
    if n, ok := args["limit"].(int); ok {
        limit = n
    }
    reply := read("find", studio.M{"collection": "shots", "select": []string{"key"}, "limit": limit})
    if reply["ok"] != true {
        return nil, fmt.Errorf("%v", reply["error"])
    }
    return reply["data"].(studio.M), nil
}
```

```sh
go build -trimpath -o bin/studio ./cmd/studio
bin/studio help probe shots
bin/studio "$P" probe shots --limit 2 --format agent
```

- 声明的 `options` 为全组共用选项，`actions[].arguments` 为单项参数。名称以 `--` 开头的是具名选项，其余按声明顺序取值。可选位置参数加 `optional: true`。
- 单项操作可在 `actions[].fileExample` 直接放 JSON 模板。仅这项操作的帮助展示它，运行脚本时仍须调用方提供真实文件。
- 默认类型为字符串。`positive` 接受正整数，`flag` 表示无值开关，`choices` 限制字符串取值。同一 `exclusive` 组最多选一项。参数不可重复。格式选项由 Studio 统一处理。
- Go 函数接收只读接口、已校验的操作名和参数。具名选项去掉前导 `--`，省略的参数不出现在字典里。返回可序列化的 JSON 对象和错误。标准输出留给运行器。
- `read` 只调用已登记的只读原生操作，返回完整回执。一次命令复用同一个 Store。跨请求读取先固定 `at`，按各自的 `next` 或 `nextOffset` 继续取页。示例只展示一页。需要写入时返回计划，由调用者审查后经原生接口保存。
- 注册的 Go 函数是编译时受信代码。只读接口拒绝传入会话和覆盖操作名。运行时不扫描作品目录、不从请求加载可执行代码。为兼容既有帮助消费者，业务命令保留 `handler=script` 标识。

[命令注册](../../cmd/studio/commands.go)汇总原生命令和编译时声明。DocDB 的查询参数由底层校验器提供，Studio 补充时点、版本和工作区选项。业务命令使用同一份声明生成帮助并校验参数。新增原生命令还需实现相应的核心操作，按原有权限边界审查。
