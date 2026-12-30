# 上游剧本修订后更新已有分镜

只获准修改剧本时保留原分镜，报告影响。已获准更新分镜时，在原项目持锁分集办理，历史版本用于对照。故障或失败用例另在独立临时项目验证。

## 找到应该看的内容

先用 [shot-context](../../../../design/headless/manual/shot-context.md) 指定分镜稿，核对已采用依据、当前剧本和 `pendingScriptChanges`，包括新增而未登记引用的块。需要改稿时仍重新检出。

用 handoff 和双区 changes 核对手改、候选与并发。读取分镜 checkout 的 data.object.basis，按其 target 和 at 回读旧剧本；另取当前同一集。查询 history 时传 scope=tree、after 为旧依据的 at，按对象版本用 diff 回看。根对象版本不代表子树。impact 分页查直接命中，另查新增块、反应镜、未改字面的物件、前后集的动作和信息差。对新旧版仍为同一含义的 key 才沿用。

仅交给分镜方所需的正文、镜头和约束，完整回执留给管理方。独立复做时不把上一轮改稿当答案交给导演。传回后逐镜核对，尤其要逐字拼回跨镜对白，确认说话人、声音来源、句读和停顿。

## 同一次保存改镜头和剧本依据

B 是分镜根 ID，E 是已采用的剧本集 ID。T 是私有临时目录。请在交给导演前保存两份完整检出。若中间交锁，重新领锁后核对变化，不用新检出掩盖基线冲突。

```sh
bin/studio "$P" checkout "{\"target\":\"$B\"}" --compact --full-out "$T/board.json"
bin/studio "$P" checkout "{\"target\":\"$E\"}" --compact --full-out "$T/episode.json"
```

将 `board.json` 中的 `data.product.scenes` 按顺序展开所有镜头（如 `jq '[.data.product.scenes[].shots[]]' "$T/board.json" > "$T/shots.json"`）。在该数组上合并经审查的改动。该文件是完整数组，缺少可选字段表示删除。保持 key 与顺序。不要交局部字段数组或未采用的候选。

```sh
python3 -B .agents/skills/story-project/scripts/rebind.py "$P" "$T/episode.json" "$T/board.json" "$T/shots.json" "$T/request.json" --request-id "$RID"
```

工具核实两份原件，调用 locate 生成仅含差异的 edits，输出预览并另存未确认请求。核对 plan.written、updatedShots、scriptChanges 和 coverageChanges。对照旧文、新文及现有分镜。换依据保留本镜台词，按需在同一请求明确修改 audio 和人工 links。增删镜头、换序和受保护手改需另行处理。

unmatchedDialogue 和 reviewAudio 提示复核未匹配的原文和实际声音。未匹配不能证明没有表现。按 gap 和 overlap 给出的 Unicode 区间检查新增对白与跨镜切点。`outOfOrder` 表示同一块按镜头和栏内顺序播放时起点倒退，核对前一段和当前段。保留创作上有意的省略或重播时可传 `--reason '审阅理由'`。提交后查导出预览的 coverageIssues，它包含沿用的缺口和分步改镜留下的问题。

若报 PROTECTED，核对 details.blockers 中的镜头、修订和归属。代同步的外部手改归 human/files，不能自行切换身份。获得授权后可加 `--candidate` 重做预览，核对 plan.proposed.protectedTargets。以新请求号提交该候选文件，不加 confirm。用 proposal 的 target 查询返回的 candidate ID，核对原件、conflicts 和保护对象。经授权审阅后再用另一请求号 adopt，填写 candidate、confirm=true 和 reason。若版本已变，重读并重新准备，旧候选可保留。

直接换版时，确认在授权范围内且审查通过后，只给普通请求增加顶层 confirm=true，另存 confirmed.json，再执行下列命令。失败先查 receipt，原请求重试保持请求号。无须自动签发正式版本。

```sh
bin/studio "$P" submit "@$T/confirmed.json" --compact
bin/studio "$P" checkout "{\"target\":\"$B\"}" --compact
```

检查单集回执、绑定的剧本版本、镜头数与顺序、听到的对白和画面文字、接戏和预计时长。用 history 的 tree 范围确认换版和改镜同一提交、每镜至多一个新修订。最后重新查 impact 与导出预览。零条差异只能说明已登记的引用跟上了，不能证明表演和语义正确。

换版准备时可给 rebind.py 加 `--target-ms` 或 `--chars-per-second`。预览中的 `timing` 按新依据和拟采用的全部镜头计算，[时长提示](creative.md#核对时长与覆盖)只供复盘，不写入换版请求。
