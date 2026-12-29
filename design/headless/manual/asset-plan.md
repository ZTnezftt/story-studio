# 04　资产登记

`asset plan` 只生成编辑请求。用 `asset overview` 核对已有风格和卡片。单独保存[总体美术风格](../asset-extraction.md#agent-交回)无需分镜。登记镜头时先查该镜和已有卡，避免重复建卡。需 Python 3.9+，新登记使用 V3，旧版只读。

```sh
bin/studio "$P" asset shot 1 8
bin/studio "$P" asset find 工牌
bin/studio "$P" asset find 值班室
```

首次建卡可用[整卡读写练习](practice.md#整卡读写练习)。已有卡片见[只改一行人设](asset-cards.md#只改一行人设)或[只换总体美术风格](asset-cards.md#只换总体美术风格)。

## 填写批次

从同一份 `asset shot` 回执复制顶层 `project`、数字 `at` 和 `data.board`。`SHOT_ID` 取 `data.shotId`，`SHOT_KEY` 取 `data.key`。有待同步修改先停下核对。示例复用场景短名 `room`。替换实际值和新请求号后存为 `$T/batch.json`。

```json
{
  "project":"PROJECT_ID","at":7,"requestId":"NEW_ID","board":"BOARD_ID",
  "elements":[{"key":"badge","kind":"prop","name":"工牌","visual":"外形：白色塑料卡。\n挂孔：顶端开有长圆孔。","evidence":["SHOT_ID"]}],
  "shots":{"SHOT_KEY":{"setting":["room"],"visible":["badge"]}}
}
```

- 每镜 `setting` 只放一个主场景短名。无场景卡时看 `bin/studio help asset plan`，JSON 帮助的 `fileExample` 可直接取模板。
- 每张卡写 `visual`。基础人设再写 `voice`，可加 `profile`。每组用一段多行文本，每行写“中文标签：描述”，JSON 中用 `\n` 换行。总体风格 `style` 也用同样的文本格式，见[完整示例](../asset-extraction.md#同场设计示例)。
- 屏内用 `screen`，镜头选用的 `voice` 是发声角色的短名数组。
- 更新卡片先用 `asset read 短名` 读整张 `data`，保留未改的分组和字段。把顶层 `hash` 填入 `baseHash`，核对 `refs` 里 `kind=evidence` 的 `target` 后填入 `evidence`。派生带同类 `base`，新增或更换来源时加内部 `reason`，组合用 `references`。
- 修改镜头选用先用 `asset shot` 取 `data.hash` 作为 `baseHash`，保留原有用途，按整镜提交。

## 先预览，再按授权保存

```sh
bin/studio "$P" asset plan "@$T/batch.json" --format agent --json-out "$T/request.json"
bin/studio "$P" preview "@$T/request.json"
```

逐条检查退出码。核对 `data.plan.written` 的卡片、`evidence`、`of_shot` 和用途。只要求预览就到此为止。

获准写入时[领锁](save.md)后重读、生成并预览。将同一份 `request.json` 交给 `submit`，回读 `asset shot`、`asset audit`，最后解锁。
