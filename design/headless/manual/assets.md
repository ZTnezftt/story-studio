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
