# 媒体资产管理 · 第一版

用 `bin/studio help media` 查看命令。第一版管理基础角色的素体图和可选声音样本，支持本地上传、预览或试听、选用和历史回读。全程离线，无需模型或密钥。

## 什么时候能开始制作一场戏

**本场所有出镜人物都有已选用且可读取的素体图，就满足媒体准备条件。** 场景、道具和服装可以沿用文字描述。声音样本和其他参考图均可缺省。

例如宴会厅里，沈栀穿礼服，沈母在她身边说话，沈父只在画外发声。只需确认沈栀和沈母各自的素体，就能开始制作这场戏。若后续加上沈父回头的镜头，下一步检查时再补查沈父。

素体用于确认长相、骨相和身材。建议单人正面全身、自然站立、贴身基础服装、纯色背景。用户选用时判断形象是否满意，系统检查文件是否可用。拍摄时仍按文字造型安排服装。

## 从上传到选用

每个基础角色有两组候选，各自独立单选。

| 用途 | 候选 | 当前选用 | 对制作的影响 |
| --- | --- | --- | --- |
| 素体图 | A、B | A | 满足该角色的媒体准备条件 |
| 声音样本 | 甲、乙 | 未选 | 可以继续制作 |

1. 给沈栀上传素体 A、B。两张都进入候选，首次上传也不自动选用。
2. 预览后选用 A。再上传 C，当前仍用 A。选用 B 后仍可重新选回 A。
3. 可单独上传、试听和选用声音，也可以跳过。换声音不会改变素体。
4. 清空选用保留候选。清空素体后，下次制作检查会提示该角色缺图。

## 制作前检查

文字分镜完成后，用 `media-check` 检查本次要做的范围。后续制作入口可复用同一检查。

1. 按任务范围取集、场、镜中 `visible` 和 `screen` 登记的出镜人物。仅发声、仅提名的角色不计入。空镜直接通过。
2. 复用[文字资产派生关系](asset-extraction.md)，沿 `base` 逐级找到基础角色，按稳定 ID 去重。日常、宴会和受伤造型都查同一份素体，不在派生卡重复上传。
3. 检查每位基础角色的素体选用记录和对应原件。返回缺图角色、涉及的镜头和原因，区分未上传、未选用、文件缺失和内容异常。
4. 只暂停依赖缺图人物的任务。补齐后重新检查。查看、上传、选用、修复、文字创作和历史回读始终允许在无素体时进行。

三视图、特写、独立造型图等留作后续优化。第一版不创建视图目录，不要求提前规划或登记这些图片。

## 数据与版本

复用[受管附件](storage.md)和[资产版本与引用](asset-runtime.md)。通过基础角色稳定 ID 关联媒体，沿用现有文字卡和逐镜登记格式。项目内有三类记录。

| 记录 | 内容 |
| --- | --- |
| 原件 | 项目内 ID、受管路径、文件版本、摘要、大小、格式、图片尺寸或音频时长 |
| 候选 | 候选 ID、基础角色 ID、上传时卡片版本、用途、原件引用、原文件名、可选说明 |
| 选用 | 基础角色 ID、用途、单个候选 ID 或空值、确认时卡片版本。按角色和用途分别修订 |

原件保留在 `media/originals/` 下，路径由系统按内容摘要和格式分配。原文件名只供显示。同一角色同一用途重复上传相同内容返回已有候选。同名不同内容保留为不同候选。不同角色可在项目内复用原件，选用互不影响。

上传和选用不修改文字卡或分镜。文字卡换版保留选用并显示依据变化。新任务读取当前选择，已有任务按已记录的选用版本和原件版本回读。换素体只提示实际依赖旧图的下游复核，不触发重新制作。

## 用命令行上传和选用

在仓库根目录执行。`P` 指向作品目录。示例中的角色短名、版本、路径和各类 ID 换成实际值。先用 `asset read` 确认基础角色。`owner` 填基础角色的稳定短名，`purpose` 填 `body` 或 `voice`。

```sh
bin/studio "$P" asset read shen-zhi
bin/studio "$P" media-list '{"owner":"shen-zhi","purpose":"body"}'
```

记下返回的 `data.ownerVersion`（当前文字卡版本）和 `data.selection.version`（这个用途的选用版本，初始为 0）。`candidateCount` 为候选总数，`items` 按上传顺序排列。可带 `limit`，翻页把返回的 `at` 原样带回、`nextOffset` 填入 `offset`。

### 上传本地文件

```sh
bin/studio "$P" media-upload '{"owner":"shen-zhi","ownerVersion":3,"purpose":"body","file":"body.png","note":"正面全身"}'
```

`file` 是相对于命令执行目录的路径或绝对路径，`note` 为可选说明。只按内容识别格式并检查可解码性。单文件最大 64 MiB，保留原始字节。

- `body` 接收静态 PNG、JPEG、WebP，最多 33,554,432 像素。返回 `format`、`width`、`height`。
- `voice` 接收 WAV（整数 PCM 或浮点 PCM）和 MP3（MPEG-1/2 Layer III）。`durationMs` 按采样数和采样率计算，MP3 包含编码填充。

预览不会写入。对照 `data.plan.original` 的 `digest`、`size` 和媒体信息。`reused` 表示已有同一候选，复用时保留首次上传的文件名和说明。`reusedOriginal` 表示复用项目内同一原件。`repaired` 表示将按原摘要恢复异常原件。确认后在原请求中加上 `confirm`、本次 `data.previewId` 和新的 `requestId`，可加 `reason` 说明原因。

```sh
bin/studio "$P" media-upload '{"owner":"shen-zhi","ownerVersion":3,"purpose":"body","file":"body.png","note":"正面全身","confirm":true,"previewId":"UPLOAD_PREVIEW_ID","requestId":"upload-shen-1"}' --with-lock agent/editor
```

### 看图或试听

从回执或列表取 `candidate`。用 `output` 另存到作品外的新文件，再用本机看图工具或播放器打开。已有文件不会被覆盖。换成声音候选时按 `original.format` 选择后缀。

```sh
bin/studio "$P" media-read '{"candidate":"CANDIDATE_ID","output":"preview.png"}'
bin/studio "$P" media-read '{"candidate":"VOICE_CANDIDATE_ID","output":"preview.wav"}'
```

省略 `output` 时，`--format json` 的 `data.content` 是 Base64。`--format agent` 只显示摘要。`--raw` 可将原始字节送到标准输出。`output` 和 `--raw` 仅用于本地单条命令，两者互斥。媒体命令不开放给公开 HTTP 接口，作品 ZIP 不会自动附带角色候选。

### 选用、改选或清空

```sh
bin/studio "$P" media-select '{"owner":"shen-zhi","ownerVersion":3,"purpose":"body","expectedVersion":0,"candidate":"CANDIDATE_ID"}'
bin/studio "$P" media-select '{"owner":"shen-zhi","ownerVersion":3,"purpose":"body","expectedVersion":0,"candidate":"CANDIDATE_ID","confirm":true,"previewId":"SELECT_PREVIEW_ID","requestId":"pick-shen-1"}' --with-lock agent/editor
```

`expectedVersion` 填上一次读到的 `selection.version`。校验归属、用途、版本和原件完整性。检查预览中的 `selection` 和 `affected` 后再确认。清空时明确传 `"candidate":null`，省略字段或传空串会被拒绝。清空也有版本。重复确认相同选择和相同依据不增加版本。

上传与选用都遵循[写会话](management.md)。示例为单笔短锁。已有 `STUDIO_SESSION` 时去掉 `--with-lock`。文件、卡片或选用已变时，重新读取并预览。原件和候选在一次事务中生效。中断后按[恢复步骤](management.md)处理，查 `receipt` 或以相同作者重发原确认请求。已保存的请求可在源文件移走后重发。若预览 `changes` 为 0，确认只返回现有结果，不新增保存或回执。

## 按范围检查与回读

```sh
bin/studio "$P" media-check '{"target":"EPISODE_ID"}'
bin/studio "$P" media-check '{"target":"BOARD_ID","sceneKey":"sc1"}'
bin/studio "$P" media-check '{"target":"BOARD_ID","shotKey":"m2"}'
bin/studio "$P" media-check '{"target":"SHOT_ID"}'
```

`target` 可填集、分镜稿或镜头 ID。同一集有多稿时指定分镜稿。场短名 `sceneKey` 与镜短名 `shotKey` 二选一，只与分镜稿搭配。按逐镜登记实际引用的造型版本和派生链查基础角色，再检查该角色在当前保存点的选用。

- `ready` 只回答已登记的出镜人物是否都有可读素体。`unregisteredShots` 单列没有逐镜登记的镜头，需核对是否漏登。它们与已明确登记的空镜分开。检查不从台词或画面文字猜测人物。
- `available` 和 `missing` 各按角色列出 `shots`。缺图原因 `notUploaded` 表示从未上传，`notSelected` 表示已有候选但尚未选用。`missingFile` 表示原件丢失，`invalidContent` 表示内容与登记不符或无法读取。检查本身成功时看 `data.ready` 和具体原因。
- `basisChanged` 提示文字卡版本变化，保留原选用。已有制作记录需要固定依据时，在内部记录的 `refs` 中用 `selection.id` 作 `target`、`selection.version` 作 `version`，例如 `{"kind":"body","target":"media-selection/shen-zhi/body","version":1}`。改选时 `affected` 只列直接引用该用途旧候选的记录。只引用文字卡的逐镜登记不会计入。

```sh
bin/studio "$P" media-list '{"owner":"shen-zhi","purpose":"body","version":1}'
bin/studio "$P" media-read '{"candidate":"CANDIDATE_ID","at":12,"output":"old-body.png"}'
```

`media-list` 可传正整数 `version` 回到该次选用，也可传业务保存号 `at`，两者互斥。`media-read` 和 `media-check` 同样支持 `at`。历史候选指向原文件版本，读取时仍核对实际原件。

原件异常时保留选用，不自动换图。找到与 `original.digest` 相同的文件后重新预览上传，核对 `repaired`、`previousDigest` 再确认。修复对共用该原件的候选都生效，不改选用版本。也可明确改选可用候选并复查当前镜头，旧原件仍需修复。不要手改 `media/originals/` 或用 `sync` 代替修复。`check` 和 `backup` 同时核对已选、未选原件。

有角色媒体时，`check` 与 `backup` 的 `data.media` 返回候选总数 `candidates`、已选候选数 `selectedCandidates`，以及按摘要去重的 `originals`、`selectedOriginals` 和 `unselectedOriginals`。两人共用同一张图时，已选原件只计一次。备份会在独立重开并验证通过后发布。

## 验收场景

以下场景只在新建的独立临时项目中验证。源码开发者可在构建后运行 `python3 -B tests/media_assets.py`。

1. 不上传任何媒体，仍可完成文字分镜和造型登记。只上传素体未选时提示未选。选用后，其他媒体全部为空也能通过本场检查。
2. 同一人多层造型只查一次。其他场次缺图不影响当前场。纯画外音不要求素体，改成屏内出现后须检查。
3. 追加候选、换声、清空声音不改变素体。清空素体后重新检查能发现缺图。旧版按原引用回读。
4. 同名异图分别保留，重复上传不增加候选。移走本地源文件仍能看图、试听。写入中断后可安全重试。
5. 拒绝跨角色选用、错误用途和过期请求。损坏原件不自动换图。从备份恢复后可核对已选及未选原件。全过程无需网络或模型密钥。
