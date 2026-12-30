# 09　临时样例练习

在仓库根目录分别运行，需要 `bin/studio`、`jq`，资产练习还需 Python 3.9+。每段都新建临时样例，打印目录。仅在这些样例上自动确认。

## 试剪并恢复一个字段

8 镜合计应为 24,000 → 24,500 → 24,000 毫秒。比较两次预览读取目标时长的位置。

```sh
(
  set -eu
  export STUDIO_FORMAT=json
  unset STUDIO_SESSION
  T=$(mktemp -d)
  P="$T/demo"
  echo "$T"
  bin/studio "$P" demo > "$T/demo.json"
  ID=$(jq -er '.data.lastShot' "$T/demo.json")
  show_studio_ms() { bin/studio "$P" aggregate '{"collection":"shots","metrics":{"ms":{"sum":"durationMs"}}}' --format agent; }
  STUDIO_SESSION=$(bin/studio "$P" lock '{"actor":"agent/practice"}' --raw)
  export STUDIO_SESSION
  trap 'bin/studio "$P" unlock >/dev/null' EXIT
  show_studio_ms
  bin/studio "$P" get "{\"id\":\"$ID\"}" > "$T/shot.json"
  jq -e '.data | .version==1 and .durationMs==3000' "$T/shot.json"
  jq '{preview:true,ops:[{op:"update",id:.data.id,ifMatch:.data.ifMatch,set:{durationMs:3500}}]}' "$T/shot.json" > "$T/edit.json"
  bin/studio "$P" save "@$T/edit.json" > "$T/check.json"
  jq -e '.data.plan.written | length==1 and .[0].after.durationMs==3500' "$T/check.json"
  jq 'del(.preview)+{requestId:"try"}' "$T/edit.json" > "$T/save.json"
  bin/studio "$P" save "@$T/save.json" --format agent
  show_studio_ms
  jq -n --arg id "$ID" '{target:$id,version:1,base:2,field:"durationMs"}' > "$T/back.json"
  bin/studio "$P" restore "@$T/back.json" > "$T/plan.json"
  jq -e '.data.plan.written | length==1 and .[0].source.fields.durationMs==3000' "$T/plan.json"
  jq --slurpfile back "$T/back.json" '$back[0]+{confirm:true,previewId:.data.previewId,requestId:"undo"}' "$T/plan.json" > "$T/confirm.json"
  bin/studio "$P" restore "@$T/confirm.json" --format agent
  show_studio_ms
  bin/studio "$P" get "{\"id\":\"$ID\"}" --format agent
)
```

## 取帮助模板，只预览资产登记

示例卡片仅用于演练。用真实回执填入模板，检查只预览时保存号和登记状态都不变。

```sh
(
  set -eu
  export STUDIO_FORMAT=json
  unset STUDIO_SESSION
  T=$(mktemp -d)
  P="$T/demo"
  echo "$T"
  bin/studio "$P" demo > "$T/demo.json"
  bin/studio "$P" asset shot 1 8 > "$T/shot.json"
  bin/studio help asset plan --format json > "$T/help.json"
  jq --slurpfile shot "$T/shot.json" '
    $shot[0] as $s | .fileExample
    | .project=$s.project | .at=$s.at | .board=$s.data.board | .requestId="practice"
    | .elements[].evidence=[$s.data.shotId]
    | .shots={($s.data.key):.shots.SHOT_KEY}
  ' "$T/help.json" > "$T/batch.json"
  bin/studio "$P" asset plan "@$T/batch.json" > "$T/request.json"
  bin/studio "$P" preview "@$T/request.json" --format agent
  bin/studio "$P" asset shot 1 8 > "$T/after.json"
  jq -e --slurpfile before "$T/shot.json" '.at==$before[0].at and .data.linked==false' "$T/after.json"
)
```

## 整卡读写练习

从空白资产库登记一套风格、青年和他的蓝外套、手电、楼梯间，再核对第 1 集第 1 镜。下面的设定是练习数据，演示项目只提供真实的镜头 ID。真实作品要以实际稿件为依据。整段复制运行，只写新建的临时项目。

```sh
(
  set -eu
  export STUDIO_FORMAT=json
  unset STUDIO_SESSION STUDIO_TOKEN
  T=$(mktemp -d)
  P="$T/demo"
  bin/studio "$P" demo > "$T/demo.json"
  STUDIO_SESSION=$(bin/studio "$P" lock '{"actor":"agent/practice"}' --raw)
  export STUDIO_SESSION
  trap 'bin/studio "$P" unlock >/dev/null' EXIT
  bin/studio "$P" asset shot 1 1 > "$T/shot.json"
  jq '. as $s | {
    project,at,requestId:"cards-01",board:.data.board,
    style:"渲染方式：三渲二。\n光影表现：明暗分成两档，投影边缘清晰。",
    elements:[
      {key:"youth",kind:"character",name:"青年",
       profile:"年龄：22岁\n身份：普通城市青年",
       visual:"身形：瘦高，肩膀往里扣。\n脸型：圆脸，短下巴。",
       voice:"音色：细亮，带一点鼻音。\n说话习惯：一紧张就结巴，开头的字常重复两三遍。"},
      {key:"youth-blue",kind:"character",name:"青年·蓝外套",base:"youth",
       visual:"上装：洗得发白的湖蓝运动外套。\n袖口：右袖口用橘色鞋带扎紧。",
       reason:"固定跨镜头出现的袖口和鞋带。"},
      {key:"torch",kind:"prop",name:"家用手电",
       visual:"筒身：深蓝色磨砂塑料。\n修补痕迹：灯圈下缘缠了两圈透明胶带。"},
      {key:"stairs",kind:"location",name:"老旧居民楼楼梯间",
       visual:"空间结构：两段楼梯绕中央实墙折返。\n墙面设计：灰白墙面下半截刷浅绿漆。\n采光条件：半层平台的磨砂窗只照亮窗前几级台阶。"}
    ],
    shots:{(.data.key):{setting:["stairs"],visible:["youth-blue","torch"],voice:["youth"]}}
  } | .elements[].evidence=[$s.data.shotId]' "$T/shot.json" > "$T/cards.json"
  bin/studio "$P" asset plan "@$T/cards.json" > "$T/request.json"
  bin/studio "$P" preview "@$T/request.json" > "$T/preview.json"
  jq -e '.data.plan.written | length > 0' "$T/preview.json"
  bin/studio "$P" submit "@$T/request.json" > "$T/saved.json"
  bin/studio "$P" asset overview > "$T/library.json"
  jq -e --slurpfile batch "$T/cards.json" '.data |
    .style==$batch[0].style and (.character|length)==2 and
    (.prop|length)==1 and (.location|length)==1' "$T/library.json"
  bin/studio "$P" asset read stairs > "$T/stairs.json"
  jq -er '.data.visual' "$T/stairs.json"
  bin/studio "$P" asset read youth > "$T/youth.json"
  jq -e --slurpfile batch "$T/cards.json" '.version==1 and
    .data==($batch[0].elements[0] | del(.evidence) + {aliases:[],references:[]})' "$T/youth.json"
  bin/studio "$P" asset shot 1 1 --expand recorded > "$T/used.json"
  jq -e '.data | (.assets | map(select(.role=="voice").key))==["youth"] and
    (.expansion.nodes | map(.key) | sort)==["stairs","torch","youth","youth-blue"]' "$T/used.json"
  printf 'P="%s"\n' "$P"
)
```

成功时会看到楼梯间的三行设定，所有判断都返回 `true`。复制末尾的 `P="…"` 在当前 Shell 执行，即可继续[预览人设和风格修订](asset-cards.md#只改一行人设)。演示项目共八镜，这里只登记了第一镜，另外七镜会列为漏登。
