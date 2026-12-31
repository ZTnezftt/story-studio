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

新卡的类型为角色 `character`、道具 `prop`、场景 `location`。V4 的 `asset find --kind` 只查这三类。环境与音效留在分镜 `sound`，衣物可作角色造型或道具。主场景是用途，先用 `asset find --kind location` 找卡，再用 `asset uses 门厅 --role setting` 找镜头。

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

核对 `missingBoards`、每稿 `coverage` 的 `missing`、`invalid` 和 `review`。数字为该保存点从 1 起的镜号。`excludedBoardCount` 是这个项目未选入的稿数。`status` 和 `registrationStatus` 一致。`incomplete` 表示缺稿、漏登、登记有误或部分稿为空，`noShots` 表示有稿但无镜可核，`emptyBoards` 列出空稿。选稿合计和各稿 `coverage` 的 `emptySceneCount` 包含有镜稿内的空场。空场位置在 ZIP 预览的 `review` 中查看。`needsReview` 表示需复核绑定、依赖或来源版本。`registered` 只说明登记齐全且未检出影响选用的版本变化，仍须查实际用途。全库同名提示只对基础场景卡比较，选稿时限于入选镜头已用的主卡及派生所属主卡，最多显示 20 对。修订入选稿后重新预览、复核并用新文件打包。用料结果留在管理方，文字交付可独立进行。

### 逐项核实用途

查看 `accuracy` 的 `checkedShots`、`skippedShots`、`suspectShots` 和 `findingCount`。无登记或镜头归属不符的镜头跳过用途判断，另按覆盖问题处理。每镜每张基础卡一行，按明确发声者核对。`suspectShots` 按镜去重，`counts` 按原因统计，二者不能相加。审计只展示前 8 条并标出 `omittedFindings`。`--summary` 不给明细。

`asset compare --all` 扫描当前范围的已建角色与道具卡，合并同一基础卡的派生，组合关系不推断可见。按名称和别名匹配，跨基础卡的重名词跳过，只列出在本次核对中命中的词，见 `ambiguousLabelCount` 和 `ambiguousLabels`。回到原画面和剧本逐项判断。缺卡、指代、遮挡、同名、否定句和画面省写均可能影响结论。Agent 终端最多显示 20 行，完整 JSON 用 `--format json` 或 `--json-out`。可用 `--episode`、`--board` 缩小范围，不得借此切换到未入选稿。

场次名单有此人，剧本无其动作或发言，所查镜头也没有相关画面、发声或登记时，`castGaps` 每稿每场每人记一次。场中有未登记或绑定不符的镜头就暂不下此结论。`castGapCount` 统计名单疑点，和重名词数量分开，两者均不计入 `suspectShots`。这两类示例在审计及 Agent 显示中各最多 8 条，完整明细见 `asset compare --all` 的 JSON。

默认只对照角色发声与登记。发声者与角色卡名或明确别名须完整对应，不截掉括号后缀。只命中跨角色的重名词时留待辨认，不据此推断多登或漏登。`speakerWithoutVoice` 表示发声者有对应卡而该镜未登记该角色发声，`voiceWithoutSpeaker` 则表示已登记发声却未找到对应的发声名。先核对声音切分、别名、旁白和身份是否公开。匿名、未建卡或重名的声音仍需逐句核对。发声差异、名单和文字线索独立列出，均不改写登记状态。

需要比对文字时使用 `asset compare --all --text --selection-file 预览.json`。`textCounts`、`textItems` 分开列出文字与登记的差异。单卡用 `asset compare 短名 --text --summary` 同看 counts 的 mention（画面或对白正文含无歧义名称或别名，同镜只计一次）、visible（直接可见登记）、voice（直接发声登记）和 screen（屏内登记）。缺失的计数为零。发声者栏、名单和剧本动作不计入 mention。去掉 --summary 展开 examples。`pictureNameOnly` 指画面出现该名称、未登记现场或屏内。`visibleNoName` 指登记了现场而画面未写名称。`actionNameOutsideCast` 指剧本动作提及，名单无对应姓名。逐项回看原句和上下镜，例如“门口没有钥匙”也能匹配“钥匙”，代词可能对应真实出镜者。切勿按匹配结果批量改卡。

每一行给出 `episode`、`board`、`basisAt`、`no`、`key`、`asset`、`bindings`、`evidence` 和 `reasons`。复核后再决定修改登记、修订画面或保留例外。此操作只读，不修改稿件和登记。

`asset uses --batch` 每一项只写一个 `name` 和可选的 `role`。重复键会报错，需要查两张卡就分别列两项。

单卡 `asset compare 短名 --text --summary` 中的 `mention` 统计完整范围内画面或台词含名称、别名的镜头，一镜多处命中只计一次。两镜都写“钥匙”，其中一镜未登记，仍为两次提及。`visible`、`voice` 则按各自登记计算，补一条场景登记不会改变提及数。

## 用料和正文各说了什么

```sh
bin/studio "$P" asset overview --summary
bin/studio "$P" asset uses --batch '[{"name":"甲","role":"visible"},{"name":"甲","role":"voice"},{"name":"钥匙"}]' --exact --count
bin/studio "$P" asset uses 钥匙 --count
bin/studio "$P" asset uses 钥匙 --episodes --format agent
bin/studio "$P" asset compare 钥匙 --summary
bin/studio "$P" asset compare 甲 --episode 3 --board BOARD_ID
bin/studio "$P" asset compare 手机 --literal
```

`asset overview --summary` 只看画风是否登记及三类卡片数量。查某类名单用 `asset find --kind location` 等。多项反查用 `asset uses --batch` 代替单个名称，传 1 至 100 项 JSON 数组。每项填 name，可单独填 role，或统一传 --role，两处不能同时指定。共用保存点、--selection-file、--episode、派生范围和输出方式。data 按输入顺序逐项返回单查结果及 role（不限时为 null）。任一项无效整批报错。按角色核对时分别查 visible、screen、voice，再用 search 或 compare 查看词面，两类计数不能互相替代。

`uses` 的 count 按镜头 ID 去重，episodeCount 按单集 ID 去重。`--episodes` 逐集列 episodeId、集号、镜数、独立稿数。默认含派生，同集多稿各计镜数。同序号的不同剧本分开统计。`--format agent` 按分镜或单集分行，需要分组 JSON 时另加 `--json-out 新文件`。

`asset compare` 默认按当前卡片名称与别名匹配，登记只算本卡直接绑定。`--literal` 仅按原文子串检索，涵盖名单和发声者字段，不匹配任何登记。单卡 `ambiguousLabels` 提示这张卡与其他基础卡共用的名字，`--all` 只列本次命中的重名词。`--episode` 和 `--board` 可限范围。`--summary` 只看计数。每类最多列八个例子，truncated 标出未列完的类别。场次名单按场统计，动作来自本镜 sources，声音按分镜实录读取。画面文字、现场 visible、屏内 screen、声音 voice 和说话人分别看。场次名单里有名、台词里提到或只听见声音都不能直接当作可见。

先查 `audit --summary` 的 missingShotCount、totalReviewShotCount、locationCandidateCount。需要时再看 `audit` 的 locationCandidates。名称或别名相同的基础场景会列为候选，最多二十组。逐项核对场地、用途和派生关系，再决定是否处理。

地点切换按实际画面核对 `setting`。标点不决定空间数量。另看 `referenceOnlyShots` 的镜长、别名、未使用的声画分组等变化，查 `evidenceChanges` 核对卡片的依据。旧引用不会自动更新。详见[版本变化](../asset-extraction.md#外部改动)。
