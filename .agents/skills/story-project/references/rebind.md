# 上游剧本修订后更新已有分镜

只获准修改剧本时保留原分镜，报告影响。已获准更新分镜时，在原项目持锁分集办理，历史版本用于对照。故障或失败用例另在独立临时项目验证。

## 找到应该看的内容

先用 [shot-context](../../../../design/headless/manual/shot-context.md) 指定分镜稿，核对已采用依据、当前剧本和 `pendingScriptChanges`，包括新增而未登记引用的块。需要改稿时仍重新检出。

用 handoff 和双区 changes 核对手改、候选与并发。读取分镜 checkout 的 data.object.basis，按其 target 和 at 回读旧剧本；另取当前同一集。查询 history 时传 scope=tree、after 为旧依据的 at，按对象版本用 diff 回看。根对象版本不代表子树。impact 分页查直接命中，另查新增块、反应镜、未改字面的物件、前后集的动作和信息差。对新旧版仍为同一含义的 key 才沿用。

仅交给分镜方所需的正文、镜头和约束，完整回执留给管理方。独立复做时不把上一轮改稿当答案交给导演。传回后逐镜核对，尤其要逐字拼回跨镜对白，确认说话人、声音来源、句读和停顿。

换版不改分镜根引用的笔记。核对 `warnings`，笔记有新版或未同步修改时，沿用的版本也会列出。若任务要求更新笔记，另行核实完整引用和授权。交付前按同一选稿对照原话、场次、目标和镜长。

## 同一次保存改镜头和剧本依据

B 是分镜根 ID，E 是已采用的剧本集 ID。T 是私有临时目录。请在交给导演前保存两份完整检出。若中间交锁，重新领锁后核对变化，不用新检出掩盖基线冲突。

```sh
bin/studio "$P" checkout "{\"target\":\"$B\"}" --compact --full-out "$T/board.json"
bin/studio "$P" checkout "{\"target\":\"$E\"}" --compact --full-out "$T/episode.json"
```

将 `board.json` 中的 `data.product.scenes` 按顺序展开所有镜头（如 `jq '[.data.product.scenes[].shots[]]' "$T/board.json" > "$T/shots.json"`）。在该数组上合并经审查的改动。该文件是完整数组，缺少可选字段表示删除。每个原镜头 key 恰好出现一次。可按获准的顺序重排，原场次镜数仍界定各场，跨场时注意重新核对场次和依据。不要交局部字段数组或未采用的候选。

```sh
python3 -B .agents/skills/story-project/scripts/rebind.py "$P" "$T/episode.json" "$T/board.json" "$T/shots.json" "$T/request.json" --request-id "$RID"
```

如需同时插镜，另传 `--insert "$T/insert.json"`。例如 `{"scene":"前厅短名","before":"原镜短名","shots":[{"action":"门灯熄灭。","duration":1.2}]}`。先按数组重排，随后在重排后的指定场次和锚点前插入，省略 before 则追加到该场末尾。

工具核实两份原件，`boardBasis` 固定原分镜，按原 key 分辨修改与移位。按同一检出分批 locate（每批至多 1000 项）生成仅含差异的 edits，合在一次请求中，输出预览并另存未确认请求。核对 plan.written、updatedShots 和 scriptChanges。对照旧文、新文及现有分镜。换依据保留本镜台词，按需在同一请求明确修改 audio 和人工 links。交回完整镜头时，仍列出的 links 会随 audio 一起送审，哪怕目标短名没有变化。要撤销人工关联，请按新稿列出要保留的其余关联。有结构变化时核对 `orderChanges` 的原镜号、移位后序号、最终镜号和场次，核对 `inserted` 的落点。漏交或重复原镜头会被拒绝，拆合另存备选稿。受保护手改按下文审议。

按 [声音复核](storyboard.md#声音复核)逐场对照新剧本，特别查新增、删去的整句和没有定位到镜头的变化。逐镜重读受影响的声音与相邻反应，确认自然拆句、有意省略和回放。保留有意改动时可传 `--reason` 说明。提交后读完整 `shot-context` 确认绑定和实际台词。

若报 PROTECTED，核对 details.blockers 中的镜头、修订和归属。代同步的外部手改归 human/files，不能自行切换身份。获得授权后可加 `--candidate` 重做预览，核对 plan.proposed.protectedTargets。以新请求号提交该候选文件，不加 confirm。用 proposal 的 target 查询返回的 candidate ID，核对原件、conflicts 和保护对象。经授权审阅后再用另一请求号 adopt，填写 candidate、confirm=true 和 reason。若版本已变，重读并重新准备，旧候选可保留。

直接换版时，确认在授权范围内且审查通过后，只给普通请求增加顶层 confirm=true，另存 confirmed.json，再执行下列命令。失败先查 receipt，原请求重试保持请求号。无须自动签发正式版本。

```sh
bin/studio "$P" submit "@$T/confirmed.json" --compact
bin/studio "$P" checkout "{\"target\":\"$B\"}" --compact
```

检查单集回执、绑定的剧本版本、镜头数与顺序、听到的对白和画面文字、接戏和预计时长。用 history 的 tree 范围确认换版和改镜同一提交、每镜至多一个新修订。最后重新查 impact 与导出预览。零条差异只能说明已登记的引用跟上了，不能证明表演和语义正确。

换版准备时可给 rebind.py 加 `--target-ms` 或 `--short-drama`。已有新稿单镜连读实测时，可加 `--shot-trial-ms 镜头短名 毫秒`，按重排、插镜后的稿子核对。预览中的 `timing` 汇总拟采用的镜长与字数，[试读与核对](creative.md#逐镜试读与逐场核对)结果只供复盘，不写入换版请求。
