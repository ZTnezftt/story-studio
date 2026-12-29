# 04　资产登记

`asset plan` 只生成编辑请求。用 `asset overview` 核对已有风格和卡片。单独保存[总体美术风格](../asset-extraction.md#agent-交回)无需分镜。登记镜头时先查该镜和已有卡，避免重复建卡。需 Python 3.9+，V1 只读。

```sh
bin/studio "$P" asset shot 1 8
bin/studio "$P" asset find 工牌
bin/studio "$P" asset find 值班室
```

## 填写批次

从同一份 `asset shot` 回执复制顶层 `project`、数字 `at` 和 `data.board`。`SHOT_ID` 取 `data.shotId`，`SHOT_KEY` 取 `data.key`。有待同步修改先停下核对。示例复用场景短名 `room`。替换实际值和新请求号后存为 `$T/batch.json`。

```json
{
  "project":"PROJECT_ID","at":7,"requestId":"NEW_ID","board":"BOARD_ID",
  "elements":[{"key":"badge","kind":"prop","name":"工牌","description":"白色工牌","evidence":["SHOT_ID"]}],
  "shots":{"SHOT_KEY":{"setting":["room"],"visible":["badge"]}}
}
```

- 每镜 `setting` 只放一个主场景短名。无场景卡时看 `bin/studio help asset plan`，JSON 帮助的 `fileExample` 可直接取模板。
- 屏内用 `screen`，角色发声用 `voice` 指向角色卡。保留已有的 `sound`、`effect` 绑定。
- 更新时提交整张卡或整镜选用，保留既有依据和用途，分别用 `asset show` 或 `asset shot` 的 `data.hash` 作 `baseHash`。派生带同类 `base` 和内部 `reason`，组合用 `references`。

## 先预览，再按授权保存

```sh
bin/studio "$P" asset plan "@$T/batch.json" --format agent --json-out "$T/request.json"
bin/studio "$P" preview "@$T/request.json"
```

逐条检查退出码。核对 `data.plan.written` 的卡片、`evidence`、`of_shot` 和用途。只要求预览就到此为止。

获准写入时[领锁](save.md)后重读、生成并预览。将同一份 `request.json` 交给 `submit`，回读 `asset shot`、`asset audit`，最后解锁。
