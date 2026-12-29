# 脱敏复盘 2026-12-29 《回声当铺》60集委托
作品: projects/huisheng-dangpu (gitignore,未提交分支) 剧本根0b3330a26110813e1526ba5e
完成: 60集剧本(477块/60场) + 60集分镜(470镜) 每集durationMs合计60000 总3600000ms=60分钟
时长依据: 分镜durationMs均分估算,非实测;对白字数前段约110/集后段约70/集,后段实际可能偏短,均分掩盖密度差

## 调用链
读AGENTS/TASK->story-project SKILL+creative/cli/episodes->novel-to-screenplay SKILL
->重装Go1.26重建bin/studio->init->lock(ttl上限3600)->创作配置edit preview/submit/read
->自创原始材料import(shortKeys p1-p8)->checkout book.json->分集规划60行edit
->逐集 episode.py context(--plan-lines/--paragraphs/--seen)->写单集JSON->episode.py save(回读核验) x60
->assemble --count60 预览->preview/submit整稿create
->screenplay-to-storyboard SKILL->catalog 60集->逐集checkout单集->写镜头->prepare.py校验覆盖/时长
->preview/submit board create x60->catalog/handoff/export preview核实->unlock

## 卡点
1 init/export/search/impact不支持--compact,报错才知道,文档示例未标注
2 lock ttl>3600直接报错,长任务需renew,文档未写上限
3 episode.py context输出文件已存在即失败,重试需删旧文件
4 prepare.py: 对白块不能放sources只能audio;动作块不能放audio;漏覆盖逐块报错(好)但一次只报一块,批量修复需多轮
5 search命中workspace/drafts/*.json内部草稿JSON噪声,excerpt是basis凭据串,非正文
6 durationMs巨大值(99999999)无警告通过;0/重复key正确拦截
7 assemble报告82条取材396无取材:自创材料段落少,from关联稀疏,无取材占比高但无阈值提示

## 作品回顾
强:1集开场异常+反应+线索(门环自响/账本浮名);2/5/8/11客人单元闭环;27/36/53母亲线;60集回环首集请柬
弱:16集后单集字数从约240降到约130,后段节奏变薄;45-49众筹/作证解决偏便利;顾长庚转变(49)铺垫不足;
沈既白失忆恢复(51)靠疤中嘱托略机械;客人单元中段(13/15)与主线关联弱
最早偏差:规划阶段未给后段集预留足够事件量,30集后主线事件密度下降

## 过程回顾
顺:逐集save回读、prepare覆盖校验、receipt查重复、锁冲突PROJECT_LOCKED、pending手改检测+impact定位1块分镜
猜:compact支持范围、ttl上限、sources/audio分工靠报错试
无证据顺利:durationMs均分=60秒只是算术,无对白语速校验;assemble预览通过不等于质量

## 探索(副本/tmp,原件未动,pending0)
自由:并发锁拒绝/错session拒绝/search噪声/export preview(60集470镜3600000ms无警告)
边界:dur0拦截/重复key拦截/巨大时长放行/手改pending+impact准确
复现:prepare漏覆盖三例(6/7/15集)同因sources-audio分工,修复后全过
实际探索耗时约40分钟(非3小时,未凑时长);未测:正式版本签发/rebind/candidate采用/多Agent交锁/资产提取
