# 09　临时样例练习

在仓库根目录分别运行，需要 `bin/studio`、`jq`，第二段还需 Python 3.9+。每段都新建临时样例，打印目录。仅在这些样例上自动确认。

## 试剪并恢复一个字段

8 镜合计应为 24,000 → 24,500 → 24,000 毫秒。比较两次预览读取目标时长的位置。

```sh
(
  set -eu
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
