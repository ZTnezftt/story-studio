# StoryStudio 创作数据接口

[对象正式版本](formal-versions.md) 介绍独立定稿、历史分组、正式版对比及可选的 HTTP 审批入口。

当前版本提供 CLI 和本机 HTTP 两种读取方式。两者在同一项目、同一提交号下读取同一份公开创作数据。本机 CLI 另有内部工作区权限。将来前端可以按类型显示内容。节点位置、外观和选择状态由前端另行设计。

导出页面、只读下载凭据、`GET /v1/export?preview=1` 与按版本下载 ZIP 见[作品导出](delivery.md)。`storyboard/2` 交换稿按 `scenes[].shots` 排列。局部读取时根对象有 `scenes`（key、scene、count 及可选 scriptScenes），镜头按子项顺序定位。镜头的 data 可含任意非空画面段 start、action、end，时长用可选的整数 durationMs。

[结构化查询和局部保存](language.md)支持 `POST /v1/query` 和 `POST /v1/save`。查询正文直接使用 `op`、`collection`、`where`、`select`、`groupBy`、`metrics` 等参数。完整目录、历史、导出和定稿仍有专用入口。

## 从一集分镜开始

下面的示例适用于工具仓库根目录和全新的演示目录。已有作品直接设置 P 并跳过 demo。demo 的回执给出 data.board 和 data.lastShot。后续命令中的 BOARD、SHOT 请替换成相应 ID。

```sh
P=./projects/read-demo
bin/studio "$P" demo
bin/studio "$P" list '{"target":"BOARD","limit":3}'
bin/studio "$P" catalog '{"kind":"storyboard","limit":10}'
bin/studio "$P" catalog '{"parent":"BOARD","limit":20}'
bin/studio "$P" catalog '{"target":"SHOT","version":1}'
bin/studio "$P" history '{"target":"BOARD","scope":"tree","after":0}'
bin/studio "$P" refs '{"target":"SHOT"}'
bin/studio "$P" schema '{"format":"catalog/1"}'
```

只想看子项顺序和文字摘要时用 `list`。从 `data.items` 读取 `position`、`key` 和 `excerpt`。续页把 `nextOffset` 传给 `offset`。要完整数据和版本摘要用 `catalog`。

## 接入本地客户端

运行 `bin/studio "$P" serve '{"port":0}'`，读取首行的 address 和 token。address 已包含 /v1。若自行设置了 STUDIO_TOKEN，请用该值。请求带 `Authorization: Bearer <token>`。浏览器跨源访问时，启动前把 STUDIO_ORIGIN 设置为准确的来源。watch 默认关闭。serve 启动时不自动升级。详见[项目独占与写入约定](management.md)。

下面两条 POST 请求使用 `Content-Type: application/json`。路径相对服务根目录，已有 `address` 时直接追加 `/query` 或 `/save`。

| 路径 | 请求体 |
| --- | --- |
| `/v1/query` | `{"op":"find","collection":"shots","select":["key","durationMs"],"limit":20}` |
| `/v1/save` | `{"op":"save","preview":true,"ops":[{"op":"update","id":"SHOT","ifMatch":"从 get 取得","set":{"durationMs":3500}}]}` |

先查 `{"op":"get","id":"SHOT"}`，保留 `data.ifMatch`。编辑使用 `POST /v1/lock` 返回的 `data.session` 作为 `X-Studio-Session`。确认时移除 `preview`，增加唯一 `requestId`，沿用原始 `ops`。只改字段时省略 `refs`，含内部引用的列表只能从本机 CLI 维护。查询结果顶层 `at` 表示读取时点，`commit` 表示最新业务保存号。带 `data.next` 的响应使用 `cursor` 翻页。

下表所有入口均为 GET。ID 取自接口，作为查询值时按 URL 参数编码。不要从文件名或展示文本推算 ID。

| 路径 | 用法 |
| --- | --- |
| `/v1/catalog` | 公开内容根目录。传 kind 可跨层级列举一个内置种类。传 type 选择自定义资产类型，如 prop |
| `/v1/catalog?parent=BOARD` | 按当前页选定时点的原始顺序取直接子项，含 position 和内容 |
| `/v1/catalog?target=SHOT` | 取单项。可传 version 精确选版，或传 at 选项目时点。两者互斥 |
| `/v1/history?target=SHOT` | 当前对象各版的版本号 `version`、提交号 `commit`、作者 `actor`、动作 `action` 和时间 `time`，按提交号及项序倒序 |
| `/v1/history?target=BOARD&scope=tree&after=3` | 仅列出第 3 次提交后该对象及其下属对象的新版本。跨资产的引用不算父子关系 |
| `/v1/refs?target=SHOT` | 直接依据 sources 与使用者 users，可选 version 和 at。按对象版本筛选引用 |
| `/v1/diff?target=SHOT&from=1&to=2` | 返回两份原始对象 before、after，比较对象自身的版本。镜头正文在 fields，通用资产在 fields.data |
| `/v1/schema?format=catalog%2F1` | catalog/1、history/1 对应成功回执中的 data。novel/1、screenplay/1、storyboard/2 对应完整的交换产物 |
| `/v1/types` | 项目注册的通用资产 JSON Schema。按 type 对应 catalog 里的自定义数据 |
| `/v1/changes?after=3` | 获取创作区的正式变更，包括候选和签发事件。多页需保留 through |
| `/v1/objects/ID?version=1`、`/v1/assets/prop/mallet?version=1` | 既有单项接口也可按对象版本读取 |

公开目录省略类型声明和内部资料。HTTP 不接受 workspace 切换。CLI 读取内部笔记历史时要显式给 history 传 `workspace:"both"` 或 `workspace:"internal"`。内部笔记仍由 read 读取。

## 如何读一页内容

下面是一条镜头记录的简化示例。根级 commit 是请求读取时最新的业务保存号。data.at 是实际选定的项目时点。item.commit 是该对象最后一次形成当前版本的提交号。

```json
{
  "api": 1,
  "ok": true,
  "commit": 12,
  "data": {
    "project": "7d2a8165fce1431972bac504",
    "title": "示例",
    "at": 10,
    "items": [{
      "id": "354e4358e9b370b076d273bb",
      "kind": "shot",
      "type": "shot",
      "key": "m1",
      "root": "048e09c7f9a59c710f852d39",
      "parent": "048e09c7f9a59c710f852d39",
      "position": 1,
      "childCount": 0,
      "version": 2,
      "commit": 8,
      "protected": false,
      "hash": "73de5d789fb9df758970f90ae4fc6ec2e570d4889424908d09d031d873c4631b",
      "data": {"start":"门前空地","action":"人走到门前","end":"停步","durationMs":3000},
      "refs": [{
        "kind": "scene",
        "target": "164744731384aa7832553314",
        "at": 5,
        "version": 1,
        "observedVersion": 2
      }]
    }]
  }
}
```

- `catalog` 总是返回 items 数组。target 模式成功时只含一项。parent 模式下 position 从 1 开始。parent、target、分类筛选三种方式分开使用。根目录和跨层列表按登记顺序返回，作品内的排列以 parent 查询为准。
- 本机 CLI 可用 `fields` 选列。例如 `{"parent":"剧本ID","fields":["id","key","position","title"]}`。可选 id、root、parent、kind、type、key、version、commit、hash、protected、childCount、position、data、refs、title。position 只在 parent 查询中提供。includeFormal 仍可单独追加正式版本概览。选列和 `--compact` 都是精简输出，`catalog/1` 描述完整响应。按 ID 写回前须取得完整 version 和 hash。
- `catalog` 和 `history` 支持 limit、offset、at。`catalog` 列剧本的子集或按 `kind` 查 `episode`、`storyboard` 时默认 100 条。其余默认 40 条，最多 1000 条。收到 nextOffset 时，保留本次 data.at 和原筛选条件，以 nextOffset 作为下一次的 offset。传入 version 时 data.at 固定为该版生成时的提交号。读取某个后续时间点的完整分镜，直接传 at。
- 原生内容的 kind 和 type 相同，data 为本级字段。通用资产的 kind 为 asset，type 为项目自定义类型，data 为经类型验证的对象。父子内容按需展开。protected 是手改保护标记，实际可写性由提交时的检查决定。
- 引用的 version、at 记录使用时的版本与时点。observedVersion 是 data.at 所见的目标版本。目标自身版本相同也可能有下属内容变化。查一集从取材至今是否改过，可用 `history`，target 设为该集 ID，scope 为 tree，after 用引用的 at，at 用页面的 data.at。系统只提供修改事实。
- `history` 的默认 scope 为 object。tree 返回各对象的具体版本记录，同一个提交可有多行。after 为开区间下界，at 为闭区间上界。候选和签发请查 changes。历史页面先取提交号，再用 catalog 读取具体内容。
- 工作区外部改动未确认前，GET 仍给出最近一次确认保存的版本。CLI 用 status 或首次 `changes {"workspace":"both"}` 查看 pendingFiles。新入口仅提供读取，不创建画布、不提交修改、不执行 Git 提交。
- 常见 HTTP 状态码包括 400 参数错误、401 缺失口令、404 未找到对象或版本、422 参数组合或范围无效。解析失败时检查 ok 和 error。写接口先 POST /v1/lock 并在写请求中传 X-Studio-Session，`/v1/save` 编辑使用 `ifMatch`。单对象 PUT 或 PATCH 使用 version 和 hash 作为 base 与 baseHash。保存需另带 requestId。

## 定位搜索结果

`search` 以 `q` 匹配已保存内容，区分大小写。`kind` 限类型，`root` 限稿件，跨页保留首屏 `data.at`，把 `nextOffset` 传给 `offset`。作品定位见 `location`。段落的 `paragraphNumber` 为全书序号，`inChapter` 为章内序号。块返回集、场、场内块序和 `shotCount`，`shots` 最多列八个引用镜头，`shotsTruncated` 时用 `refs` 补齐。独立稿分列，`olderVersion` 表示镜头绑定的块版本与命中版有差异。镜头所属场按分镜依据定位，已存剧本集序按查询时点定位。内部草稿按路径给 `draftNumber`。

`duplicates:true` 仅支持 `kind:block` 的相同对白原文或 `kind:shot` 的相同画面文字，`q` 可省略。比较不含说话人、时长和音轨。`total` 计重复组，每组列 count、excerpt 和至多八条 examples。examplesTruncated 时用全文查询核对原对象，不能把相同台词直接判作错误。
