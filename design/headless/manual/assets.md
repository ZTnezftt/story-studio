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

集号和镜号从 1 起，多稿加 `--board BOARD_ID`。`recorded` 展开当时绑定，`current` 看当前组合。镜头正文是现稿，原修订看 `usedShotVersion`。

`data.coverage[].missing` 列出漏登记的镜号，`reviewShots` 列待核原因。未登记不能证明未出场。[补登记](asset-plan.md)前核对 `pendingFiles`。`asset why` 的内部说明勿对外交付。

## 只核交付所选的稿

按[导出与核对](export.md#让检查和交付使用同一批稿)保存 `episodeIndex=true` 的 ZIP 预览。以下命令不写作品。

```sh
bin/studio "$P" asset audit --selection-file "$T/review.json" --summary
bin/studio "$P" asset audit --selection-file "$T/review.json"
bin/studio "$P" asset uses 门厅 --role setting --selection-file "$T/review.json" --episodes
```

不带 `--selection-file` 时，全库查询会把同集的不同稿分别统计。带文件时，程序复核保存号、历史摘要、剧本和选稿，在预览的 `at` 读取卡片、镜头顺序与登记。`currentThrough` 和 `pendingFiles` 提示当前项目状态。不要用新稿的登记倒推旧版交付齐全。

核对 `missingBoards`、每稿 `coverage` 的 `missing`、`invalid` 和 `review`。数字为该保存点从 1 起的镜号。`excludedBoardCount` 是这个项目未选入的稿数。`incomplete` 表示缺稿、漏登或登记有误，`needsReview` 表示存在需复核的绑定、依赖或来源版本。`registered` 仅说明查到的登记通过这些检查，仍需按画面和声音核实。修订入选稿后重新预览、复核并用新文件打包。用料结果留在管理方，文字交付可独立进行。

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
