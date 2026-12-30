# 对照实测 B路 studio + A路命令组（accept-v3, 8集121镜, commit25）

A=rg/jq/python解析结构化JSON（creative/*节点数组+assets/shot-use-v3 refs），一脚本2587字节输出答全部。B=bin/studio命令。

|题|A命令组|B studio|判定|
|---|---|---|---|
|1沈栀出镜|visible54镜逐集镜号全列，voice24，正文提及64镜，三口径分开|asset uses count54 episodeCount8分组镜号，754B；search沈栀40条18863B（提及口径，分页）|平。A一次给三口径，B uses更紧凑但search刷屏|
|2对白定位|羡慕就能偷=e2镜7沈栀，另2条羡慕一并列|search kind=shot精确定位e2镜7+basisAt，562B|平，B带basis语义|
|3道具|蓝钻项链visible6镜、黑色宾利4镜逐镜列|asset uses项链count6分组，338B|平|
|4场景去重|剧本场location计数（陆家客厅5等8类）+分镜场标题8条|asset overview location目录3494B，boards给集镜数|平。A计数更直接，B给资产目录|
|5正式稿vs草稿|文件内无formal字段，只能见version1/commit12，答不了定稿状态|formal-versions：latestFormalVersion0、hasDraft true、contentChanged true|B独占。定稿语义不在明文文件|
|6资产疑点|A近似算出visible无全名16、aliases34/34空（噪声根因）|compare --all finding22（visibleWithoutPicture16/voiceWithoutSpeaker3/speakerVisible3）+castGaps6，6414B|A补齐大半：16条简称噪声可复现；B多6条跨口径+castGaps，规则权威|
|7对白量|A speaker条数+字数+每集字数全算（陆媛29条633字，沈栀21条365字，每集155-333字）|aggregate只能count/sum整数（镜数/时长），audio文本长度无聚合，find逐页拉121镜自己算|A胜。全文聚合studio仍缺|
|8改句影响|A只有basis at/commit，pendingScriptChanges文件0命中，算不出受影响镜|impact当前items[]（换版已confirm无待处理），机制存在：pending定位镜号（V3验收实测镜12/14）|B独占机制；当前状态两路都报无待处理|

## 命令组补齐的单grep缺口
- 出镜语义：解析shot-use refs kind=visible/voice/setting，提及64≠出镜54≠发声24，集号镜号可拼（children顺序）
- 对白定位集镜说话人、道具次数镜头、场景去重计数、speaker字数统计：全补齐
- 疑点大半：visible无全名16与compare一致，aliases全空定位根因
- 输出量：A一脚本2.6KB vs B逐题0.3-18.9KB，search类B刷屏

## 仍补不了
- 正式稿/草稿/定稿版本语义（formal不在文件明文，.docdb快照需逆向且无权威解释）
- 换版影响定位（basis只有at/commit，受影响镜靠studio links/impact计算）
- compare跨口径规则（voiceWithoutSpeaker/speakerVisible/castGaps需复刻业务规则，复刻即重写studio）
- 版本权威与锁：A读的是文件现状，无法证明是当前正式状态、无法防并发改稿；status显示uncommittedFiles1329，A无从判断

## 结论
命令组（非单grep）后，文本与登记查询A基本追平甚至聚合胜出；studio独占收窄为：定稿语义、换版影响、业务规则判定、版本/锁权威。字段删减后grep优先级提高成立，但权威类问题仍须studio。
