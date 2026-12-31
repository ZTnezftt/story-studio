# 导入原文与导出作品

项目和创作 Skill 仍用版本化 JSON。对外按选稿范围交付，数据库、候选和版本凭据留在项目内。公开对象明确引用的 `workspace/*.md` 笔记仅按本次范围、引用时的版本交付。未引用的内部笔记不随包交付。

第一阶段只要求能从结构化稿生成交付文档。剧本和分镜可以分别转换，未请求文件时无需执行导出。以下打包和下载是现有的可选方式。分镜表中的起止时间来自设计稿，实际片长以剪辑为准。

## 一次下载

在仓库根目录运行下列命令，把作品目录换成实际路径。

```sh
bin/studio 作品目录 serve '{"port":0}'
```

打开回执中的 `exportURL`，核对提交号、集数、镜数和提醒，点击「导出 ZIP」。页面按预览时的提交下载，刷新可看新提交。此链接含本机临时只读下载凭据。请勿转发。关闭服务后链接失效。

| 文件 | 内容 |
| --- | --- |
| 01-小说原文.txt | 导入时保留的 UTF-8 原件，含原来的空行、缩进、换行符和 BOM。编辑工作本不会覆盖它 |
| 02-剧本.fountain | 各集按剧本顺序合并，集间分页。中文人名用 @，场号按集、场顺序生成 |
| 03-分镜.csv | 一行一镜。18 列 UTF-8 CSV，带 BOM。各集镜号从 1 开始。按选中分镜的实际台词和预估镜长输出 |

表内序号按三项都交付时举例。剧本包默认含剧本与入选分镜，缺分镜时按集提示。只有明确附送小说时才包含原文。无原始 TXT 的小说按最初导入的章节和段落排版为「小说正文（结构化导入版）.txt」。

下载页遇到多稿会列出选择。CLI 将待选剧本或单集分镜列在 `AMBIGUOUS` 的 `error.details` 中。用 `target` 指定剧本 ID，`boardByEpisode` 以单集 ID 对应分镜 ID。选择只对本次导出有效，不能跨集选稿。预览和实际交付沿用同一稿件、保存号和附件选项。

- 原著关联只说明依据。预览的 `sourceNovelId` 为剧本登记的原著，`novelChoices` 列出当时的小说供选择。核对授权后，传 `novelId` 附送其中一本。若选择了与已登记原著不同的小说，回执和清单给出提示。只归档小说用 `format:"zip"` 和小说根 `target`。库内没有剧本且只有一本小说时可以省略 `target`，多本时先从 `error.details.novels` 选。
- 默认只收录所选作品及其下级明确引用的笔记。勾选附送全局资产引用笔记或传 `includeAssetNotes:true` 才增加全库资产公开引用的笔记。按路径及修订去重。`noteCounts.selected` 是作品直接引用的份数，`assetAvailable` 和 `assetIncluded` 分别是全局资产另有和本次实附的份数。

当前剧本或分镜有外部修改待同步时，导出已保存的稿件，预览和回执给出提示。分镜的依据落后于剧本时也会提示。单对象或 ZIP 使用 `--raw` 时，提示写入标准错误，无需从正文剔除。`checklist:true` 可在 ZIP 中附核对清单。当前引用已过期或有未同步修改时，清单只汇总受影响的笔记份数，逐份版本和路径在管理方回执中核对。历史包保留当时引用，不带今天的状态。文件序号按实际交付顺序连续排列。

ZIP 预览、导出回执和单份分镜导出在有结构缺项时返回 `review`，包括空场、缺画面、缺镜长和发声者未明。按 `episode`、`shot`、`key` 或 `sceneKey` 定位。`episodeIndex` 中已选分镜的 `reviewCount` 为缺项数。交付前按同一保存号和选稿读[分镜对照](manual/shot-context.md)，逐场对照原文、逐镜试读台词，另核对换版、版本和资产疑点。

`release` 只签发一个对象。清单 `manifest.source` 标明 `work` 工作稿、`historical` 指定保存点或 `formal` 指定正式版。`hasDraft` 表示所选内容尚未定稿，`openCandidateCount` 和 `staleReferenceCount` 分别统计所选范围在当时的未决编辑候选和仍用旧修订的引用。`warnings` 与文件一起冻结，候选内容不会自动写入。工作稿仍可送审。用 `released` 的 `target` 传签发回执里的 `id`，可回读原文件和清单。重试提交沿用原请求号、身份和参数。

## 只用命令行

预览仅适用于 ZIP。给 `target` 时请显式传 `format:"zip"`。单对象默认是 Markdown。下例中的 ID 要替换为预览中列出的真实值。

```sh
bin/studio 作品目录 export '{"format":"zip","preview":true,"target":"剧本ID","boardByEpisode":{"单集ID":"分镜ID"},"checklist":true}'
```

```sh
bin/studio 作品目录 export '{"preview":true}'
bin/studio 作品目录 export
bin/studio 作品目录 export '{"at":16,"output":"作品.zip"}'
bin/studio 作品目录 export '{"target":"剧本或单集ID","format":"fountain"}' --raw
bin/studio 作品目录 export '{"target":"分镜ID","format":"text"}' --raw
bin/studio 作品目录 export '{"target":"分镜ID","format":"shotlist"}' --raw
```

CLI 不指定输出路径时写到 `deliveries/StoryStudio.zip`，重名追加序号。指定 `output` 时须用作品外的已有目录和未占用的文件名。CLI 的 `episodeIndex`、`selectionFile` 工作流见[项目 ZIP](manual/export.md#项目-zip)。下载页修改稿件或附件后会重新预览。HTTP 下载可用 `novelId` 和 `includeAssetNotes=1`，沿用相同的预览参数。`at` 可填预览返回的提交号。导出为只读操作。ZIP 使用 `format=zip`，没有参数时默认导出 ZIP。单项导出格式按对象类型选择，见下方的分镜说明。

包标题沿用项目名，剧本正文保留所选稿的标题。为使归档可重复，条目日期固定为 1980 年 1 月 1 日 UTC，实际版本以回执为准。参数有误返回 `INVALID_REQUEST`，指定输出文件已存在等写盘失败返回 `OUTPUT_ERROR`，原文件保持不变。两类错误都以非零状态退出。普通调用读标准输出中的 JSON，`--raw` 保留标准输出给文件内容，错误读标准错误流。

## 小说原件

持有项目写锁时，在以下导入方式中选择一种，同一请求重试保持 requestId 和内容一致。

```sh
bin/studio 作品目录 import '{"title":"雪地敲门","novelFile":"原著.txt","requestId":"source-1"}'
bin/studio 作品目录 import '{"productFile":"分章小说.json","novelFile":"原著.txt","requestId":"source-2"}'
```

二者同时提供时，结构化稿的段落须按顺序出现在原文中。原件写入 DocDB 的不可变导入记录，可用 `original` 加小说根 ID 和 `--raw` 读取。仅传 TXT 时按非空行建段，默认一章。

已有单小说项目只存了结构化稿时，可把经过确认的原始 TXT 放入 `source/原著.txt`，按项目的 sync 预览并确认登记。导出时检查登记摘要和段落匹配。早期未启用文件登记的 v1 项目按段落顺序核对同名原件。没有原件时无法复原已丢失的排版。

## 分镜

单稿导出和签发按所选版本读取场次、镜头、实际声音和整集依据。按[格式](formats.md#4-文字分镜-storyboard2)保留原来的标点、断句、画面和公开制作说明。剧本换字不会改写已存分镜。仅交文字稿不要求资产登记齐全。未公开的审阅记录与资产证据不出现在正文中。

| format | 结果 |
| --- | --- |
| `json` | `storyboard/2`，按 `scenes[].shots` 保留分段画面、声音数组、预估秒数和显式关联 |
| `text` | 按场逐镜。标题依次写镜号、景别、机位、运镜和约几秒，空项省略。单项标“画面”，多项按起幅、动作、落幅分行。对白如“沈母（画外）：穿上这身衣服，”，声音与备注另列 |
| `md` | 每场一表。镜号、预估起止（秒）、预估时长、景别 / 机位 / 运镜、画面、对白 / 旁白、声音、备注。非空画面段按顺序以箭头连接，换行和竖线转义 |
| `csv` | 简表在上述八列前加场次，共九列。两种 CSV 均转义单元格，防止内容被当成公式 |
| `shotlist` | 与 ZIP 共用十八列制作表。起止和镜长均为预估秒数，接戏信息取自 `extra.continuity.in/out` |

```text
集号,场号,镜号,场次,预估开始秒,预估结束秒,预估时长秒,景别,机位,运镜,起幅,动作,落幅,对白 / 旁白,声音,备注,接戏入,接戏出
```

每集从零开始累加导演填写的计划镜长。表头“预估”表示拍摄安排，程序不根据台词填秒数。首个缺项及后续镜头留空起止，后面各镜已填的镜长照常保留。`estimatedShots`、`missingDurations`、`knownDurationMs` 分别是已填镜数、缺项数和已知合计。`voicedShots` 是含对白或旁白的镜数。镜长齐全才有 `durationMs`，整季缺某集分镜时不报全季总时长。按集查看可用 ZIP 预览的 `episodeIndex`。空场按标题在文字稿和 Markdown 中保留，表格不补造镜头。

分镜的稿名和内容来自其实际依据，单份和整季的集号按同一次选稿。引用笔记的过期状态以该保存号为准。分镜不全时按 `knownDurationMs` 看已知值。核对样例见[导出与核对](manual/export.md)。

## 本地 HTTP

使用现有服务的 Bearer 凭据。GET /v1/export?preview=1 返回 data.at、files、warnings、episodes、shots、durationMs。GET /v1/export?at=提交号 返回 application/zip。可选 target 为剧本 ID。导出链接的独立凭据只允许读取 /v1/export。请求不接收磁盘路径。
