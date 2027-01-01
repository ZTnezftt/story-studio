# 08　导出与核对

## 单项导出

从 `asset boards` 的 `data[].board` 选分镜根。逐镜文字稿用 `text`，分镜表用 `md` 或 `csv`，制作表用 `shotlist`（CSV）。单项不传 `preview`。

```sh
bin/studio "$P" export '{"target":"BOARD_ID","format":"md"}'
bin/studio "$P" export '{"target":"BOARD_ID","at":7,"format":"md"}' --raw > "$T/board.md"
```

先查 `data.content`、`durationMs`、`warnings`、`review`。把 7 换成 `data.at`，输出到新文件。`--raw` 将正文写到标准输出，警告或错误写到标准错误，核对退出码后使用文件。

- 剧本更新后，分镜仍按[采用版](sources.md)的标题和内容导出。单项和整季的集号均取选稿时的位置。调集后 `basisEpisodeNumber` 为原集号，`episodeNumber` 为本次集号，`warnings` 提醒差异。正式版与已签发文件保留当时的集序。
- `review` 有缺项才返回。`missingPicture`、`emptyScene`、`unknownSpeaker`、`missingDuration` 分别提示缺画面、空场、发声者未明、缺镜长。镜长不齐时查看 `estimatedShots`、`missingDurations`、`knownDurationMs`，后续起止留空。按同一选稿读完整 [shot-context](shot-context.md)，逐场核对原话并逐镜试读。

## 项目 ZIP

预览不接受 `output`。要保留预览，在命令末尾加 `--format agent --json-out "$T/review.json"`。实际打包时才用 `output` 指定作品外的新文件名，省略时自动命名。

```sh
bin/studio "$P" export '{"format":"zip","preview":true}'
bin/studio "$P" export '{"format":"zip","at":7,"output":"/作品外已有目录/交付.zip"}'
```

先核对预览的稿件、文件清单和警告。多稿时指定剧本根 `target` 和 `boardByEpisode`（单集 ID 映射到分镜根 ID）。沿用选稿条件和实际 `data.at`，`output` 必须是新路径。签发另需授权。

- 剧本包默认不附小说。即使有 `sourceNovelId`，仍须按本次授权从 `novelChoices` 选择 `novelId` 才附送。只归档小说时把小说 ID 作为 `target`，显式传 `format:"zip"`。
- 默认只附选稿公开引用的笔记。全局资产另有 `noteCounts.assetAvailable` 份公开引用可附，明确需要时加 `includeAssetNotes:true`。`noteCounts.selected` 和 `assetIncluded` 分列两类实附数，按路径和版本去重。
- 加 `checklist:true` 可随包提供脱敏清单。管理方按 `warnings` 核对具体笔记版本，交付仍保留引用时的内容。

```sh
bin/studio "$P" export '{"format":"zip","target":"SCREENPLAY_ID","novelId":"NOVEL_ID","includeAssetNotes":true,"checklist":true,"preview":true,"episodeIndex":true}' --json-out "$T/with-attachments.json"
```

整季 `durationMs` 只在每集都有非空分镜、每镜都填了镜长时给出。缺稿、空稿或未定镜长只计已知部分 `knownDurationMs`，例如首集 2 秒、第二集空稿，已知 2000 毫秒，整季总长仍未知。

引用笔记按所选保存号判断是否过期，附件始终使用引用时的版本。选稿时已有新版就保留警告，选稿后才改的笔记不会改写旧清单。未同步的磁盘修改只能在当前视图提示。正式版不带后续笔记状态。

### 让检查和交付使用同一批稿

`episodeIndex` 仅用于剧本 ZIP 预览（`preview:true`）。正式导出时省略这个字段，传 `false` 也会报错。已有带索引的预览时，直接传 `selectionFile`，可另加 `output` 指定新文件。

```sh
bin/studio "$P" export '{"format":"zip","preview":true,"episodeIndex":true}' --json-out "$T/review.json"
# 只在委托逐镜用料时核对
bin/studio "$P" asset audit --selection-file "$T/review.json"
# 若有用途疑点，列出入选稿的逐镜依据
bin/studio "$P" asset compare --all --selection-file "$T/review.json" --format agent --json-out "$T/"
bin/studio "$P" export '{"selectionFile":"REVIEW_PATH"}'
```

先替换 REVIEW_PATH 为实际文件路径。首次返回 AMBIGUOUS 时，使用错误详情的 episodes[].episode 和该集 boards[].id 填 `boardByEpisode`，重新预览并换新的输出文件。集号和 e2 这样的短名不能当键。`episodeIndex` 逐集列出选稿、依据、镜数、时长、缺稿和结构缺项数 `reviewCount`。还要查看 warnings 和 review。全季检查不能代替逐镜复盘。

`selectionFile` 只用于本地 CLI，读取上述成功预览的完整回执，可额外指定新文件 `output`。它复用保存号、剧本、分镜选择、附件范围和 checklist，并按 `editHead` 校验该保存号的历史。备份分叉后即使保存号和对象 ID 相同也要重新核对。要纳入后续修改就重新预览。预览与索引留在管理方。省略 output 时在作品外的当前目录创建 `deliveries/StoryStudio.zip`，后续自动编号。单 Skill 安装版禁止在安装包内保存 ZIP。请在安装包和作品库外执行，或用 `output` 指定两者之外已有目录中的新文件。
