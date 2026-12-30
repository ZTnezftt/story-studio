# 分镜V3验收+长流程盲测报告（2026-12-31）

底座：projects/accept-v3，test/clean aacfce1（合并dev 8c4986e remove coverage），原著保姆女儿。8集剧本逐集串行（对白253/202/205/130/270/252/290/286字，均值236，含旁白276/210/205/133/270/252/290/286）+8集分镜121镜（20/15/14/10/16/16/15/15）+资产34卡121镜登记+ZIP 27941字节。锁已释放，未切分支未改代码未提交git。

## 1. coverage移除【通过】
8稿 shot-context review全0、pendingScriptChanges全0（正常状态）、输出无coverage字段。正常拆句（ep1镜3-4、ep3镜6-7、ep4镜3-4、ep6镜6-7等跨镜承接）零pending噪声。仅hints castMention 4条（ep2三条、ep3一条，名单提及提示），量级可接受。

## 2. 语音估读移除/时长判定【部分通过】
判定方式：prepare --target-ms给spokenChars、knownDurationMs、differenceMs和警告"分镜比单集目标多X毫秒，请核对节奏"；不换算语速、不逐镜overrun。逐集导演镜长合计95.5/64.5/59.5/43.5/83/80.5/81/79秒，6/8集超60秒目标，警告均正确触发（多35.5/4.5/0/0/23/20.5/21/19秒）。
试读流程可执行：逐镜试读定duration、逐场串读对照，我实际按此定镜长，拥挤在整集层面暴露（differenceMs）。但两个缺口：
- 逐镜拥挤无系统提示：单镜塞长对白只要duration填大就不报，靠创作Agent自觉；duration填小同样不报（无字数/秒校验）。
- 低于目标无警告：ep4仅43.5秒（-16.5秒）warnings为空，短集不暴露。
根源仍在剧本侧：对白均值236字/集，按自然语速约52秒纯对白+动作必然超60，剧本save只报字数不拦截。

## 3. 审核层故意改词删对白【不通过-系统零发现】
ep2镜7"羡慕就能偷？"改"算了，我原谅你。"、镜8删整句对白，preview/submit reviewCount=0，shot-context review[]、pending[]，仅spokenChars 210→187、voicedShots 12→11可察。coverage取消后系统不再对账，唯一防线是创作Agent逐场串读对照（流程要求），工具不兜底。已恢复原稿。

## 4. 换版影响定位【通过】
改剧本ep3 b54/b57两句，shot-context pendingScriptChanges精确定位镜12/14（before/after对照、scope=shots），pendingShots=2。rebind.py预览scriptChanges/updatedShots正确，confirm提交后pending清零、basisAt更新至24。无coverage仍可定位（文本匹配）。

## 5. visible/资产/compare【通过，噪声仍在】
34卡（角色16/场景8/道具10），audit mapped121/missing0、setting121/visible212/voice109、issue0。compare --all finding22（first3/review19）：voiceWithoutSpeaker3（旁白登记沈栀voice）、visibleWithoutPicture16多为简称噪声（宾利vs黑色宾利、旗袍vs墨绿色定制旗袍）、speakerVisibleWithoutPicture3；castGaps6。登记负担仍逐镜手填（本次121镜批量assignments一次提交）。

## 6. 导出【通过】
ZIP 27941字节三文件（原文/fountain/分镜csv），8集121镜586.5秒warnings空；单稿text/json/csv/md四格式齐全。注：ZIP落在仓库根 deliveries/StoryStudio.zip 而非项目内。

## 7. 长流程数据/新卡点
镜数10-20/集，场景1-3/集，密度前低后高（ep4 130字、ep7-8约290字），后段事件密集对白超量。卡点：①时长超标6/8集，试读只能暴露不能解决，剧本侧无预算；②改词删对白系统零发现；③短集无警告；④compare简称噪声22条；⑤ZIP输出路径在仓库根易污染。
