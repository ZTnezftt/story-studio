# 08　导出与核对

## 单项导出

从 `asset boards` 的 `data[].board` 选分镜根。导演分镜表用 `md`，表格用 `shotlist`（CSV）。单项不传 `preview`。

```sh
bin/studio "$P" export '{"target":"BOARD_ID","format":"md"}'
bin/studio "$P" export '{"target":"BOARD_ID","at":7,"format":"md"}' --raw > "$T/board.md"
```

先查 `data.content`、`durationMs`、`warnings`、`coverageIssues`。把 7 换成 `data.at`，输出到新文件。`--raw` 将正文写到标准输出，警告或错误写到标准错误，核对退出码后使用文件。

- 剧本更新后，分镜仍按[采用版](sources.md)导出。
- `missingCue` 看 `channel`、`key` 和 `shots`。文字相同也可能缺少 `{"use":"b8"}` 这样的显式引用。

## 项目 ZIP

```sh
bin/studio "$P" export '{"format":"zip","preview":true}'
bin/studio "$P" export '{"format":"zip","at":7,"output":"/作品外已有目录/交付.zip"}'
```

先核对预览的稿件、文件清单和警告。多稿时指定剧本根 `target` 和 `boardByEpisode`（单集 ID 映射到分镜根 ID）。沿用选稿条件和实际 `data.at`，`output` 必须是新路径。签发另需授权。
