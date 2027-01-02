# 10　读整张资产卡、改人设和换画风

以“青年穿蓝外套，拿手电走进旧楼梯间，开口问话”为例。在仓库根目录执行，`P` 指向作品。新项目可先跑[整卡读写练习](practice.md#整卡读写练习)，用打印出的目录继续查询。以下示例给程序传 JSON，用 `jq` 展示换行或挑出要核对的内容。

## 从分镜找到设定

```sh
bin/studio "$P" asset overview
bin/studio "$P" asset shot 1 1
bin/studio "$P" asset find 楼梯间 --kind location
bin/studio "$P" asset read stairs
```

`overview` 的 `data.style` 是默认渲染风格和已采用的局部例外，未登记时为 `null`。`data.character`、`data.prop`、`data.location` 是三类目录。`shot` 的 `data.assets` 给出这一镜的短名和用途。没有分镜也可以从目录或 `find` 开始。

`read` 支持短名、精确名称或别名。重名时从 `find` 的候选中选短名，用 `show` 核对来源。返回的 `data` 是完整原卡，例如下面这张场景卡。

```json
{
  "key": "stairs",
  "kind": "location",
  "name": "老旧居民楼楼梯间",
  "visual": "空间结构：两段楼梯绕中央实墙折返。\n墙面设计：灰白墙面下半截刷浅绿漆。\n采光条件：半层平台的磨砂窗只照亮窗前几级台阶。",
  "aliases": [],
  "references": []
}
```

```sh
bin/studio "$P" asset read stairs --format json | jq -r '.data.visual'
bin/studio "$P" asset read youth --format json | jq -r '.data | .profile, .visual, .voice'
```

准备整卡修订用 `asset read stairs --for-plan`，修改选用用 `asset shot 1 8 --for-plan`。[按现行登记取底稿](asset-plan.md#从现行登记开始)会保留原依据和版本前提。

`jq -r` 把 JSON 里的 `\n` 显示为换行。每组是一段文本，中文标签由创作者安排。读楼梯间时可以一次看清空间、墙面和采光。DocDB 可以选取 `data.visual`，其中的“空间结构”只是一行文字。

## 一张造型卡能读到什么

| 想看什么 | 在 `bin/studio "$P" asset` 后接 | 读哪里 |
|---|---|---|
| 蓝外套这张卡保存了什么 | `read youth-blue` | `data.base` 指向 `youth`，`data.visual` 写穿着差异 |
| 这套造型连同人设和配件 | `resolve youth-blue` | `data.nodes` 依次给出基础卡、相关部件和造型，保留各自版本 |
| 青年第一版的嗓音 | `read youth --version 1` | `data.voice`。这里的 1 是卡片修订号 |
| 原文依据与直接派生 | `show youth` | `data.evidence` 和 `data.variants` |
| 哪些镜头要复核 | `uses youth --detail` | `data.groups` 按集和分镜稿列出镜号、用途和待核原因 |

基础人设用 `profile` 写年龄、身份等信息，用 `visual` 写能看见的特征，用 `voice` 写音色和说话习惯。只填写已知的组，至少一组。无声角色可省略声音，未露脸的来电者可先只写声音。换装沿用基础声音。角色卡里的 `voice` 是文字描述。实际录音和素体图按[媒体资产管理](../media-assets.md)上传到基础角色。道具和场景把可复用的外观、位置关系写进 `visual`。详见[三类卡示例](../asset-extraction.md#同场设计示例)。

登记这一镜时，`setting` 选 `stairs`，`visible` 选 `youth-blue` 和 `torch`，`voice` 选 `youth`。**镜头的 `voice` 是发声角色短名数组，角色卡的 `voice` 是声音设计文本。** 如果下一镜只见空平台，画外仍是青年说话，就保留 `setting` 和 `voice`，省略 `visible`。

## 只改一行人设

青年换装后也要认得出同一张脸，所以把“短下巴”改在基础卡 `youth`。如果只改右袖口，改 `youth-blue`。先读原卡，核对 `refs` 中的来源版本，确认仍采用这些依据。下面只生成预览，使用练习里的第一版人设。

```sh
(
  set -eu
  T=$(mktemp -d)
  bin/studio "$P" asset read youth --format json > "$T/card.json"
  jq -e '.pendingFiles == false and .protected == false and
         (.data.visual | contains("短下巴")) and
         all(.refs[]; .version == .observedVersion)' "$T/card.json"
  jq '{project,at,requestId:"revise-chin-01",elements:[
    .data + {baseHash:.hash,evidence:[.refs[] | select(.kind=="evidence") | .target]}
    | .visual |= sub("短下巴";"下巴较长")
  ]}' "$T/card.json" > "$T/batch.json"
  bin/studio "$P" asset plan "@$T/batch.json" --format json > "$T/request.json"
  bin/studio "$P" preview "@$T/request.json" --format agent
)
```

确认预览只改一张卡，`profile`、`voice`、别名和关联仍在。预检未通过时先核对手改、依据版本或实际措辞。修订要交回整张卡，保留未改动的段落。

## 只换总体美术风格

首次定风格时填写 `project`、`at`、新 `requestId` 和 `style` 即可。已有风格时再带上 `styleBaseHash`。以下示例预览从三渲二换到写实三维渲染。

```sh
(
  set -eu
  T=$(mktemp -d)
  bin/studio "$P" asset overview --format json > "$T/overview.json"
  jq -e '.pendingFiles == false and .data.styleInfo.hash != null' "$T/overview.json"
  jq '{project,at,requestId:"revise-style-01",styleBaseHash:.data.styleInfo.hash,
       style:"渲染方式：写实三维渲染。\n光影表现：明暗沿曲面连续过渡，接触处阴影最深。"}' \
       "$T/overview.json" > "$T/batch.json"
  bin/studio "$P" asset plan "@$T/batch.json" --format json > "$T/request.json"
  bin/studio "$P" preview "@$T/request.json" --format agent
)
```

核对只修订 `assets/art-style-v1/global.json`，具体衣料、手电外壳和楼梯间墙面都留在各自卡片中。只调整某次出图的提示词时，无需修订全局资产。

## 保存后核对哪一版

获准保存时，按[资产登记](asset-plan.md#先预览再按授权保存)领锁重读、换新请求号、重新预览并提交。卡片用 `read` 顶层 `hash` 作 `baseHash`，风格用 `overview` 的 `data.styleInfo.hash` 作 `styleBaseHash`，镜头选用用 `shot` 的 `data.hash` 作 `baseHash`。出现冲突先比较新旧内容。结束时[释放写锁](save.md#释放自己的锁)。

```sh
bin/studio "$P" asset read youth
bin/studio "$P" asset shot 1 1 --expand recorded
bin/studio "$P" asset shot 1 1 --expand current
bin/studio "$P" asset audit --summary
```

看两次 `data.expansion.nodes` 中 `key=youth` 的 `version` 和 `visual`。改完基础卡后，`recorded` 仍能读到原先绑定的“短下巴”，`current` 展开为“下巴较长”。`audit` 的 `totalReviewShotCount` 是去重后的待核镜数。只有决定重新选用时才更新镜头绑定。
