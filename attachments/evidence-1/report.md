# 盲测取证报告 evidence-1（2026-12-30）

项目 projects/evidence-1，分支 test/clean 915263c（合并 dev 9b8f63f）。6集剧本+6集分镜+资产登记，commit 到 17，锁已释放。只报观察事实与数据。

## 1. 锁中断（ttl=60s 实测，原始记录 lock-test-raw.txt，凭据已脱敏）
- A（agent/a）lock ttl60 成功；lock-status 显示 locked=true、owner=agent/a、expiresAt=2026-12-30T11:13:40.62Z。
- 过期前 B（agent/b）lock：exit=1，code=PROJECT_LOCKED，message="busy: another writer holds the project"，无 expiresAt/owner 细节。
- A renew ttl60 成功，expiresAt 更新为 11:13:40.76Z（约顺延 0.14s，因立即续期）。
- A 不 unlock 模拟异常退出；每10s轮询 lock-status，50s 时仍 locked=true，60s 时 locked=false（无 owner/expiresAt 字段）。
- 过期后 B lock ttl300 成功，expiresAt=11:18:40.95Z。
- A 旧凭据 renew / unlock / submit 写笔记：三者均 exit=1，code=SESSION_INVALID，message="expired or invalid session"，details 含当前 owner=agent/b 与 expiresAt。旧凭据未释放 B 的锁、未写入（lock-status 仍 owner=agent/b）。
- 另测：无会话 renew（他人持锁时）exit=1，code=PROJECT_LOCKED，details 含 expiresAt/owner；lock ttl=9999 exit=1，code=INVALID_REQUEST，message 指明 1..3600 与续期/解锁建议。

## 2. 错误码同码不同处理（原始记录 error-probes.txt）
- NOT_FOUND 出现 6 次：read 不存在ID、read 不存在笔记路径、catalog 不存在parent（message="unknown parent"）、checkout 不存在集、refs 不存在、export 不存在target、find 坏collection（message="not found"）。恢复动作分别为：核对ID、核对路径、核对parent、查collection名；message 有时是原样回显输入、有时是泛化词，无 path/details 字段区分触发点。
- INVALID_REFERENCE 1 次：edit refs 指向不存在对象，message="missing or private reference"，不指明哪条 ref。
- SCRIPT_ERROR 2 次：asset read 不存在短名（message 含纠正指引：先 asset find 再指定短名）；asset plan 坏 evidence（message="catalog NOT_FOUND unknown content"，内嵌另一错误码文本）。同码一为用户输入问题、一为内部目录问题，恢复动作不同。
- INVALID_REQUEST 2 次：asset uses --kind setting 误用（exit=2，message 给出 --role setting 与 --kind location 两条纠正路径）；lock ttl 超限（exit=1）。同码退出码不同（2 vs 1）。
- 其他单例：UNKNOWN_FIELD（find 坏字段，带 path=/where/nopeField 与 describe 指引）、BASE_REQUIRED（save 不存在id 且 ifMatch 占位，message 要求用 get 的 ifMatch）、VERSION_CONFLICT（base=99，details actual=1/expected=99）、REQUEST_REUSED（同 requestId 异内容）、PROJECT_LOCKED、SESSION_INVALID。
- 非错误但易误读：asset find 不存在返回 exit=0、returned=0；prepare 坏 audio 引用 exit=1 纯文本"m1 的 audio 不能引用 b999"，无错误码。

## 3. 分镜缺拍（6集，逐集串行；开场=ep1，中段=ep3/4，结尾=ep6）
镜数/总镜长/对白字数（工具估读 4字/秒）：
- ep1：13镜，60000ms，对白267字，估读66750ms；prepare 警告 9 镜估读超镜长，最甚 m2 估读11000/镜长4500（需9.78字/秒）。
- ep2：10镜，48000ms，对白199字；5镜超镜长，m18 10750/6000、m22 11000/7000。
- ep3：10镜，48000ms，对白178字（低于180参考线）；3镜超，m28 14250/6500（两句长台词同镜）。
- ep4：11镜，58000ms，对白274字；8镜超，m36 12250/6000。
- ep5：10镜，57000ms，对白286字；7镜超，m50/m53 各13000/6500与6000。
- ep6：14镜，77500ms（超单集目标17500ms），对白330字；7镜超，m55 12750/5500、m62 13500/6500。
逐镜核对观察：
- 揭晓镜均有具体动作与落幅：ep1 m8「谁是陆媛小姐」刘叔不敢再说；ep4 m38 全家福物证、m44 门外声先到；ep5 m47 认女、m49 监控平板；ep6 m64 公告字幕。
- 转场：ep1 校门→校门（十分钟后）→玄关，m6 大灯扫入、m10 手机特写过渡；ep3 m33 别墅区道路转场钩子；ep6 客厅→教室/校门→校门口，m64 公告字幕承担时间跳跃，无过渡镜交代次日。
- 跨镜对白：本样本对白均整句落单镜，未使用 span 跨镜切分；长句同镜是估读超镜长的主因（上列 m2/m28/m36/m50/m55 均为两句或长句同镜）。
- 景别分布：中景27、近景21、中近景8、全景8、特写2（共68镜）；特写仅 ep1 m10、ep2 m20 均为手机屏幕。
- 无对白镜：ep1 m3/m6/m10、ep3 m24/m25/m33 等承担动作/转场；prepare 另报 ep2/ep4/ep5/ep6 各有1–4镜「比有声试读多出>0.8秒」。

## 4. 台词模板（前=ep1/2，中=ep3/4，后=ep5/6）
- 每集场景数：ep1=3（校门口×2场+玄关）、ep2=3、ep3=3、ep4=1（客厅）、ep5=1（客厅）、ep6=3（客厅+教室/校门+校门口）。转场次数=场景数-1，ep4/ep5 全集单场景。
- 可换名复用的台词结构观察：示弱搬情分句式在 ep1 陆媛「我妈在你家干了那么多年」、ep2 陆媛「我和我妈也没少照顾你」、ep4 吴秀莲「是我把你照顾大的」、ep6 吴秀莲「吴姨从小看着你长大」四次出现，说话人/场合不同、功能同为以照顾换让步。
- 身份贬低句式：ep1「靠我家资助的远房亲戚」「寄人篱下」、ep2「陆家资助的亲戚」、ep4「我们家资助她读书」「受人照顾就该懂规矩」，三次由不同人说出。
- 关键词频次（对白行）：陆家5、照顾4、小姐4、资助3、羡慕3、情分2、保姆2、嫉妒1、寄人1。
- 未改变筹码的争执观察：ep3 社团场陆媛造谣→办公室班主任偏袒，沈栀筹码未变、仅留「很快你们就知道了」；ep2 洗手间对质后论坛帖使沈栀处境变差（筹码变化在场外发生）。
- 筹码改变的争执：ep1 电话召回宾利（刘叔改口）、ep4 全家福物证使周母动摇、ep5 文件+监控使周家倒戈、ep6 清单+报警使母女求饶。

## 5. 场景卡近名候选（登记10张场景卡，audit locationCandidateCount=0）
- 陆家系4张：陆家别墅玄关（lu-entry，用1集）、陆家花园（lu-garden，1集）、陆家侧楼走廊（side-corridor，1集）、陆家主宅客厅（lu-living，3集30镜）、陆家别墅区道路（villa-road，1集）。判断依据：玄关与客厅相连但对峙功能不同（ep1玄关/ep4-6客厅）分开；侧楼走廊是母女住处一侧与主宅空间属性不同；花园仅朋友圈蒙太奇；别墅区道路仅转场。
- 学校系5张：学校门口（school-gate，2集15镜，ep1两场+ep6校门两场复用同一卡）、学校洗手间、学校社团活动室、班主任办公室、学校教室（classroom，登记后未被 setting 选用，ep6 s13 实际 setting 登了 school-gate，教室画面在 m64）。
- 近名风险观察：学校门口/校门口（剧本 s13 location 写「学校教室/校门口」复合名）、陆家别墅玄关/陆家主宅客厅/陆家别墅区道路三名共享前缀；audit 未报近名候选（locationCandidateCount=0）。
- 登记准确性数据：68镜 setting 全登记，visible 317条（按场次 cast 批量填），voice 67条；asset compare ep1：findingCount=20，visibleWithoutPicture=14、mentionVisibleWithoutPicture=2、pictureWithoutVisible=4，suspectShots=11/13。unusedCount=7（6张道具卡未登记 visible + classroom 未用）。
