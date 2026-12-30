# baomu-g 测试报告（test 0848926，第一单）

项目 projects/baomu-g，commit 200，锁已释放。bin 按 AGENTS 要求重建（父任务称已重建，实际时间戳旧，已自行 go build）。

## 交付对账
- 剧本60集960块（候选采用版），分镜60集480镜+第2集备选8镜，每集8镜约57秒，总时长约57分钟
- 资产47卡（角色16/道具6/场景25）+总体风格，assignments一批登记61稿
- audit全库 mapped=488 missing=0；选稿audit mapped=480 excludedBoardCount=1 registrationStatus=registered
- export ZIP按选稿打包成功（deliveries/）；改编方案/人物/规划/简报/交接/索引/感受入库
- 密度每10集均值：207.4/201.3/196.9/194.5/200.1/201.8字；三段约204/196/202

## 四项新改动验证
1. 保存回执summary：准确。笔记created=1 notesOnly；导入created=648；剧本submit created=1002；候选created=0 status=candidate；adopt created=1082；分镜shotsCreated=8/boardCount=1/episodeNumber正确；换序orderChanged=true shotsMoved=2 durationChanged=0。未发现误报漏报。局限：objectCount口径需理解（分镜9=1稿+8镜）。
2. 按交付选稿核查：对齐。export不选剧本报AMBIGUOUS并列两稿；选备选后audit boardCount=60 excluded=1 mapped=480，compare --all --selection-file给accuracy明细（castGaps31、findingCount1499）。accuracy疑点全480镜源于模板登记（visible取cast前4、voice前2与实际说话人不符），工具如实暴露。
3. 短剧复盘：可执行且有效。save --short-drama当集timing+低于180警告；第10/20集paceWindow十集均值133报警，促使加长对白并修订前20集；assemble全稿估读+逐十集+收尾段（--tail-from 52）齐全。事件容量已进skill（规划含26事件/34集/缺口43%）。
4. 单次写入短锁：--with-lock单笔submit自动领120秒锁、完成释放（lock-status locked=false）；持锁时短锁报PROJECT_LOCKED不抢占。好用。摩擦：unlock/renew不支持--raw，报错明确但与lock --raw不一致。

## 卡点
- renew/unlock --raw不支持（lock支持），首次续期失败险误判锁死
- 修订前20集密度后第21集起逐集链式待核，须逐集--revise确认到60集才能assemble（40集确认成本）
- checkout --full-out文件名复用被拒（老问题）
- 两稿并存catalog episode=100，须按root筛选；export AMBIGUOUS拦截正确

## 打折
- 剧本台词模板轮换、每集一景；分镜规则生成非逐镜手写，8镜/集偏少
- visible/voice模板登记，accuracy疑点全量，登记精度未治
- 场景25个偏碎；from直引0处靠规划出处
