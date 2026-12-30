# 03　资产反查

要读一张人设卡、区分造型和基础人设，或对照镜头绑定的版本，见[整卡操作](asset-cards.md)。

制作资产用 `asset`，通用类型记录用 `assets`。用 `asset overview` 看总体美术风格和三类卡片目录。按名称或别名找卡，重名用 `show` 核对依据，再按短名查询。用 `read` 一次读完 `data` 里的整张设定卡，独立查看指定修订可加 `--version N`。查看完整的派生和组合关系用 `resolve`。

```sh
bin/studio "$P" asset find 小铜笛
bin/studio "$P" asset read whistle
bin/studio "$P" asset show whistle
bin/studio "$P" asset resolve whistle
bin/studio "$P" asset uses whistle --exact
bin/studio "$P" asset uses whistle
bin/studio "$P" asset uses whistle --related --detail
```

| 口径 | 计入的镜头 |
|---|---|
| `--exact` | 直接选用原卡 |
| 默认 | 再含派生卡 |
| `--related` | 再含组合依赖 |

`data.count` 按镜去重，默认 `data.groups` 分集、分稿列镜号。加 `--episode 1` 限定集，`--detail` 看 `via` 路径。`--role visible` 筛直接选用卡的用途。救生包可见，不能推断包内铜哨也可见。

## 看绑定与漏登

```sh
bin/studio "$P" asset shot 1 4 --expand recorded
bin/studio "$P" asset audit
```

集号和镜号从 1 起，多稿加 `--board BOARD_ID`。`recorded` 展开当时绑定，`current` 看当前组合。镜头正文是现稿，原修订看 `usedShotVersion`。`picture` 按选中稿返回本镜已有画面段、声音和场次。`durationOnly` 表示只改了估时，仍需核对所绑版本。`speakerChange` 的 `before`、`after` 给出发声者变化，复核声音资产。画外发声、对白提名和导演备注不能单独证明可见。

`data.coverage[].missing` 列出漏登记的镜号，`reviewShots` 列待核原因。未登记不能证明未出场。[补登记](asset-plan.md)前核对 `pendingFiles`。`asset why` 的内部说明勿对外交付。

新卡的类型为角色 `character`、道具 `prop`、场景 `location`。`asset find --kind` 还可查历史服装 `costume`、特效 `effect` 和声音 `sound`，这些类型不能用来新建卡。主场景是用途，先用 `asset find --kind location` 找卡，再用 `asset uses 门厅 --role setting` 找镜头。

全库审计只检查结构与登记。即使没有漏登，仍要核对可见、屏内和发声。按稿用 `asset compare --all --board BOARD_ID`，不要按演员表顺序填充用途。

## 只核交付所选的稿

按[导出与核对](export.md#让检查和交付使用同一批稿)保存 `episodeIndex=true` 的 ZIP 预览。以下命令不写作品。

```sh
bin/studio "$P" asset audit --selection-file "$T/review.json" --summary
bin/studio "$P" asset audit --selection-file "$T/review.json"
bin/studio "$P" asset uses 门厅 --role setting --selection-file "$T/review.json" --episodes
bin/studio "$P" asset compare --all --selection-file "$T/review.json" --format agent --json-out "$T/"
bin/studio "$P" asset compare 钥匙 --selection-file "$T/review.json" --episode 1
```

不带 `--selection-file` 时，全库查询会把同集的不同稿分别统计。带文件时，程序复核保存号、历史摘要、剧本和选稿，在预览的 `at` 读取卡片、镜头顺序与登记。`currentThrough` 和 `pendingFiles` 提示当前项目状态。不要用新稿的登记倒推旧版交付齐全。

核对 `missingBoards`、每稿 `coverage` 的 `missing`、`invalid` 和 `review`。数字为该保存点从 1 起的镜号。`excludedBoardCount` 是这个项目未选入的稿数。`registrationStatus` 区分 `incomplete`（缺稿、漏登或登记有误）、`needsReview`（需复核绑定、依赖或来源版本）和 `registered`（登记齐全）。综合 `status` 还会在登记齐全但有用途疑点时给出 `needsReview`。全库近名提示只对基础场景卡比较，选稿时限于入选镜头已用的主卡及派生所属主卡，最多显示 20 对。修订入选稿后重新预览、复核并用新文件打包。用料结果留在管理方，文字交付可独立进行。

### 逐项核实用途

查看 `accuracy` 的 `checkedShots`、`skippedShots`、`suspectShots` 和 `findingCount`。无登记或镜头归属不符的镜头跳过用途判断，另按覆盖问题处理。每镜每张基础卡一行，可能有多条原因。`suspectShots` 按镜去重，`counts` 按原因统计，二者不能相加。审计只展示前 8 条并标出 `omittedFindings`。`--summary` 不给明细。

`asset compare --all` 扫描当前范围的已建角色与道具卡，合并同一基础卡的派生，组合关系不推断可见。按名称和别名匹配，跨基础卡的重名词跳过，只列出在本次核对中命中的词，见 `ambiguousLabelCount` 和 `ambiguousLabels`。回到原画面和剧本逐项判断。缺卡、指代、遮挡、同名、否定句和画面省写均可能影响结论。Agent 终端最多显示 20 行，完整 JSON 用 `--format json` 或 `--json-out`。可用 `--episode`、`--board` 缩小范围，不得借此切换到未入选稿。

场次名单有此人，剧本无其动作或发言，所查镜头也没有相关画面、发声或登记时，`castGaps` 每稿每场每人记一次。场中有未登记或绑定不符的镜头就暂不下此结论。`castGapCount` 统计名单疑点，和重名词数量分开，两者都能触发 `needsReview`，不计入 `suspectShots`。这两类示例在审计及 Agent 显示中各最多 8 条，完整明细见 `asset compare --all` 的 JSON。

全量比较和选稿审计的 accuracy 按 priorityCounts 统计疑点条目。同一条命中多个原因只计一次。priority 为 first 的条目先列，含 speakerWithoutVoice、voiceWithoutSpeaker 或 mentionVisibleWithoutPicture。其余为 review，检查简称、指代、动作和场景。两级均需复核，均影响交付状态。摘要按全量计数，审计示例优先列前 8 条。

| 疑点 | 如何核对 |
| --- | --- |
| `pictureWithoutVisible` | 画面提到但未登记现场或屏内，确认是否露出 |
| `speakerVisibleWithoutPicture`、`mentionVisibleWithoutPicture` | 区分只闻其声、台词或字幕提到的人物和物件，检查是否误登现场 |
| `visibleWithoutPicture` | 已登现场，检查画面是否省写或绑错 |
| `speakerWithoutVoice`、`voiceWithoutSpeaker` | 核对实际发声者、旁白及原稿切分 |
| `actionWithoutCast`、`actionWithoutVisible` | 按原依据的动作与场次核对名单和本镜取景，避免把整场名单套给每一镜 |

每一行给出 `episode`、`board`、`basisAt`、`no`、`key`、`asset`、`bindings`、`evidence` 和 `reasons`。复核后再决定修改登记、修订画面或保留例外。此操作只读，不修改稿件和登记。

## 用料和正文各说了什么

```sh
bin/studio "$P" asset uses 钥匙 --count
bin/studio "$P" asset uses 钥匙 --episodes --format agent
bin/studio "$P" asset compare 钥匙 --summary
bin/studio "$P" asset compare 甲 --episode 3 --board BOARD_ID
bin/studio "$P" asset compare 手机 --literal
```

`uses` 的 count 按镜头 ID 去重，episodeCount 按单集 ID 去重。`--episodes` 逐集列 episodeId、集号、镜数、独立稿数。默认含派生，同集多稿各计镜数。同序号的不同剧本分开统计。`--format agent` 按分镜或单集分行，需要分组 JSON 时另加 `--json-out 新文件`。

`asset compare` 默认按当前卡片名称与别名匹配，登记只算本卡直接绑定。`--literal` 仅查文字，不匹配任何登记。`--episode` 和 `--board` 可限范围。`--summary` 只看计数。每类最多列八个例子，truncated 标出未列完的类别。场次名单按场统计，动作来自本镜 sources，声音和字幕按分镜原依据展开。画面文字、现场 visible、屏内 screen、声音 voice 和说话人分别看。场次名单里有名、台词里提到或只听见声音都不能直接当作可见。

先查 `audit --summary` 的 missingShotCount、totalReviewShotCount、locationCandidateCount。需要时再看 `audit` 的 locationCandidates。相同名称或别名及部分首尾相近的基础场景会列为候选，最多二十组。逐项核对场地、用途和派生关系，再决定是否处理。

复合地点出现 compoundSettingReview 时，按该镜画面核对 setting，确认是否切换地点。名称未出现仅提示人工复核。
