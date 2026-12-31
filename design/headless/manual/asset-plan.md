# 04　资产登记

`asset plan @batch.json` 只生成编辑请求。使用 UTF-8 文件，不直接传 JSON 正文。报错 /file 时先检查文件路径、编码和格式，NOT_FOUND 表示未找到文件，INVALID_REQUEST 会提示修正方法。用 `asset overview` 核对已有风格和卡片。单独保存[总体美术风格](../asset-extraction.md#agent-交回)无需分镜。登记镜头时先查该镜和已有卡，避免重复建卡。需 Python 3.9+，只处理 V4。旧作品目录原样保留，不回退或转换。

每镜按实际画面核对，合批和拆批采用相同规则。可用 `detail` 补充画面依据。画外发声用 `voice`，屏内人物用 `screen`。需要从文字查漏时用 `asset compare --all --text`。只有工作区笔记改动时可沿用原 `at`，创作数据变化或手改待同步时先核对。

```sh
bin/studio "$P" asset shot 1 8
bin/studio "$P" asset find 工牌
bin/studio "$P" asset find 值班室
```

卡片来源用已核实的 `evidence` 对象 ID 数组。获准先做设计，尚无正式稿时，可单独交 `{"key":"visitor","kind":"character","name":"来电者","voice":"低沉","origin":"commission"}` 作为 `elements` 中的一项。`origin` 表示委托指定（`commission`）或原创（`original`）。内部笔记不能充当公开来源。

首次建卡可用[整卡读写练习](practice.md#整卡读写练习)。已有卡片见[只改一行人设](asset-cards.md#只改一行人设)或[只换总体美术风格](asset-cards.md#只换总体美术风格)。

例如门口的人留在画外，镜中只见收信人时，用 `{"setting":["hall"],"visible":["reader"],"voice":["visitor"]}`。若镜头改成双人背影且画面没有写人名，可用 `{"setting":["hall"],"visible":["reader","visitor"],"voice":["visitor"],"detail":"收信人居左，来客在右侧门框内露出背影"}`。短名按实际卡片填写。

如果来客尚无卡，先用 asset find 排除别名。同批 elements 可加入下列角色，镜头 voice 填 ["visitor"]。替换依据 ID，未露脸时保留外貌未定，不用 detail 代替登记。

```json
{"key":"visitor","kind":"character","name":"来客","voice":"音色：低沉","evidence":["SHOT_ID"]}
```

## 从现行登记开始

已登记的 V4 卡片和镜头可先生成可编辑的批次底稿。下例每次只选择需要的一项，两个输出相互独立。

```sh
bin/studio "$P" asset read stairs --for-plan --format agent --json-out "$T/"
bin/studio "$P" asset shot 1 8 --for-plan --format agent --json-out "$T/"
```

标准错误给出私有文件路径。回读后填入新的 `requestId`，核实并修改目标字段，再把文件交给 `asset plan`。卡片会带回全部分组、原始 `evidence` 和 `baseHash`。已有镜头保留各用途、`detail` 和登记的 `baseHash`。新镜头给空对象，核实后手填 `setting`。多稿用 `--board` 指定。不会自动把另一稿的登记套过来。

不能与历史卡片 `--version` 或展开视图 `--expand` 同用。存在待同步文件、卡片依赖链上任一引用变化、镜头依据或绑定变化时，先用普通 `asset read`、`asset show` 或 `asset shot` 核对，再按下节准备批次。明确引用的内容块还会核对实际所属场次 `sourceScenes`。只有标题或文字定位的变化列入 `sourceSuggestions`，请核实相关性。生成底稿不会预览、写项目或授权更新。

底稿只管理相应的证据或选用关系。原卡、风格和逐镜登记另有笔记等引用时，计划保留其目标、版本和摘要。例如道具卡另附一份着色说明，只改 `visual` 后仍附原版说明。原样交回时会得到空的 `edits`，无需提交。要变更附注的版本，明确核对整份引用后再编辑。

## 填写批次

从同一份 `asset shot` 回执复制顶层 `project`、数字 `at` 和 `data.board`。`SHOT_ID` 取 `data.shotId`，`SHOT_KEY` 取 `data.key`。有待同步修改先停下核对。示例复用场景短名 `room`。替换实际值和新请求号后存为 `$T/batch.json`。

```json
{
  "project":"PROJECT_ID","at":7,"requestId":"NEW_ID","board":"BOARD_ID",
  "elements":[{"key":"badge","kind":"prop","name":"工牌","visual":"外形：白色塑料卡。\n挂孔：顶端开有长圆孔。","evidence":["SHOT_ID"]}],
  "shots":{"SHOT_KEY":{"setting":["room"],"visible":["badge"]}}
}
```

- 每镜显式填写 `setting`。单场通常填一张场景卡，现场并列可填多张，无空间填 `[]`，尚未确定的镜头先不登记。用 `bin/studio help asset plan` 的 JSON 帮助取 `fileExample` 模板。
- 角色写已知的 `profile`、`visual` 或 `voice`，至少一组。道具和场景写 `visual`。各组和总体风格用自然语言，可加行标签。见[完整示例](../asset-extraction.md#同场设计示例)。
- 屏内用 `screen`，镜头选用的 `voice` 是发声角色的短名数组。
- 更新卡片先用 `asset read 短名` 读整张 `data`，保留未改的分组和字段。把顶层 `hash` 填入 `baseHash`，核对 `refs` 里 `kind=evidence` 的 `target` 后填入 `evidence`。派生带同类 `base`，新增或更换来源时加内部 `reason`，组合用 `references`。
- 修改镜头选用先用 `asset shot` 取 `data.hash` 作为 `baseHash`，保留原有用途，按整镜提交。

## 先预览，再按授权保存

```sh
bin/studio "$P" asset plan "@$T/batch.json" --format agent --json-out "$T/request.json"
bin/studio "$P" preview "@$T/request.json"
```

大批次可以先用 `T=$(mktemp -d)` 为本次运行创建私有目录，把完整 JSON 写进新文件。用 `bin/studio "$P" asset plan "@$BATCH" --json-out "$T/request.json" > /dev/null` 避免把全批重复送入会话。BATCH 指向事先核对好的批次。预览同样可留存到独立文件，按稿件逐项核对后再决定提交。出错先查回执，切勿在旧文件上重试。

逐条检查退出码。核对 `data.plan.written` 的卡片、`evidence`、`of_shot` 和用途。只要求预览就到此为止。

获准写入时[领锁](save.md)后重读、生成并预览。将同一份 `request.json` 交给 `submit`，回读 `asset shot`、`asset audit`，最后解锁。

## 只改卡和跨稿批量登记

| 任务 | 保留 project、at、requestId 后另填 |
|---|---|
| 只改风格 | style 全文，更新带 styleBaseHash |
| 只改卡 | elements 填完整卡和来源，更新用 asset read 的顶层 hash 作 baseHash。省略 board 和 shots |
| 新建派生或换来源 | 卡片同时填 base 和 reason，理由只记入内部笔记 |
| 一稿逐镜 | board、shots。每镜明确填写 setting 数组。修改已有选用带该选用的 baseHash |
| 多稿 | 用 assignments 替代顶层 board、shots。相同分镜合成一组，卡片共用顶层 elements |

```json
{
  "project":"PROJECT_ID","at":7,"requestId":"season-1",
  "assignments":[
    {"board":"BOARD_A","shots":{"m1":{"setting":["room"],"visible":["key"]}}},
    {"board":"BOARD_B","shots":{"m3":{"setting":["room"],"voice":["actor"]}}}
  ]
}
```

替换为本项目同一时点的真实值。`asset plan @批次文件` 用默认 JSON，审阅请求后一次 preview、一次 submit。任何一项失败先核对回执和现行版本，不能把整批当成已写。脚本操作使用本地 `asset` 子命令。NDJSON 只接受原生命令，可以逐行发送已生成的 preview 与 submit 请求，不能把 `asset uses` 填成 op。
