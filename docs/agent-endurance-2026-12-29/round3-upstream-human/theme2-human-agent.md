# 主题2 人机共创实测 2026-12-29

方法: 原件 `projects/huisheng-dangpu` 只读核对(commit124/lock=false/pending[]/open0);实验在 `cp -a` 副本 `/tmp/huisheng-theme2`(确认无锁)上。人=serve HTTP(`serve {"port":7357,"watch":true}`,loopback+Bearer,POST /v1/lock 领 human/ui 锁,PATCH /v1/objects/{id} 带 X-Studio-Session/base/baseHash/requestId,POST /v1/unlock);agent=CLI actor agent/editor。副本 commit 124→140。实验后 kill serve,端口关闭,副本与原件 lock 均 false。未改代码、未提交。已知问题(candidate 自 adopt、protected 归属不可达、actor 空白、kill serve 锁占)不重复,仅记共创语境新证据。
归因口径同第二轮:创作agent(提示词不足/上下文稀释/纯能力)/项目/中间地带。

## 闭环总评
半通。人改→agent 发现→candidate 提案→人 adopt 的骨架成立且防覆盖可靠;但人这一侧在 HTTP 上只有「改对象」一个动作:看不到提案内容、不能 adopt/reject、不能 rebind、不能改规划笔记、不能附改稿理由。凡涉及人审/人决的步骤都得绕回 CLI,前端照现有 API 做出来只能是单向编辑器,不是共创台。下游 impact 能定位过期镜头,但清除过期(rebind)被一镜 protected 整板堵死,agent 无路可走。

## 1. 人改后 agent 发现改了什么
操作: 人领锁 PATCH 第1集台词块 b1_2(text,commit125,version1→2,protected=true)+镜头 m1_1(action,commit126,v1→2,protected=true)→unlock。回执 written[] 直接带 protected:true。
- `changes {"after":124,"workspace":"both"}`(及 compact、actor=human/ui 筛选):只有对象级事件 actor/action/before/after/id/commit/requestId/reason(空)。无 key(b1_2)、无集/场归属、无字段、无文本、无 protected 标记。agent 必须逐 id 再 catalog/diff。
- `diff {target,from:1,to:2}`:内容级,before/after 全字段+protected,足够判断改了什么——但要 agent 自己知道查哪两个版本(changes 的 before/after 正好给)。
- `brief`:recent 同对象级;`changedReferences:1` 只给计数不给是谁。`handoff {"after":124}`:saved={commits:2,changes:{creative:2}},recent 同上,expand 指向 changes/project-diff/impact。两者都不突出「人改了」——与 agent 自己改动混排,靠 actor 字段自筛。
- `history {target:集ID,scope:tree,after:124}`:只报剧本块,不含分镜镜头(另一棵树),人改镜头在此不可见。
- protected 呈现:catalog item.protected=true、PATCH/adopt 回执 written[].protected、diff after.protected;changes/brief/handoff/history 事件里没有。
- 人附意图:HTTP PATCH 带 `reason` → 400 `unexpected field`(不报字段名),整笔拒绝。comments/ 批注只有 CLI submit 路径,HTTP 无入口。即人经前端改稿无法留「为什么改」,agent 只能从文本差猜意图(collaboration.md 设计的批注环节在 HTTP 层缺席)。
归因:[项目] changes/brief 事件无 key/字段/protected 摘要,发现成本随人改条数线性涨;reason 被 HTTP 拒是接口缺口。agent 侧只要按 skill 走 changes→diff 能闭环,非能力问题。

## 2. agent 接手续写同一集
- 直接 edit protected 块/镜头(preview 与 submit 一致):`PROTECTED use a candidate and explicit adoption`,details=对象ID。不静默覆盖,好。
- 正确路径 candidate:preview 给 before/after 全字段对照(可读性好);submit 得 candidate ID,commit+1;brief open[] 列出,changes 有 candidate 事件+reason(CLI 版)。
- 人如何审:HTTP 侧 `GET /v1/changes?after=` 只见 candidate 事件,且比 CLI 少 reason/requestId;`GET /v1/catalog?target=<candidate>` 404,`/v1/objects/<candidate>` 404,`/v1/proposal` 404,`POST /v1/adopt` 405,`/v1/brief` 404。**人经前端看不到提案内容、更不能采用/退回。**
- CLI `proposal {target:candidateID}`:record 只有 edits[].set+base/baseHash+reason+actor,state=open/adopt/reject;无 before 文本、无 key/集号,审者须自己 catalog 现行稿对照——preview 时的 before/after 没沉淀进 proposal。proposal 按被改对象 ID 查 → NOT_FOUND,只能按 candidate ID。
- 人不在场:候选 open 期间 agent 可继续 edit 同集未保护块(b1_12 成功,commit128),现行稿不变;无过期提醒/催办,候选可无限期挂着。adopt 只能整笔(无逐项挑选、无改后采用;不满意只能 reject 让 agent 重提,或 adopt 后人再改)。
- 人经 CLI(human/ui 领锁)adopt 成功(commit129,块 v2→3);adopt 后 protected 仍 true,agent 再直改仍 PROTECTED——**一次人改=该块永久 candidate 制**,每轮修订都要人审,无「采用后交还 agent」状态。history 里 adopt 版 actor=human/ui,agent 作者痕迹只在 proposal record。
- 粒度:人只改 tone 一个字段(b1_7,commit140),整块 protected,agent 改 text 也被拒。字段级意图与对象级保护错位。
归因:[项目] HTTP 无 proposal/adopt/reject 是共创闭环最大断点;protected 永不解除+整对象粒度是权限模型问题,长剧逐集人改后 agent 可直写面单调缩小,审稿负担全压人。[中间] proposal 无 before/key,审读靠人/agent 自拼对照。

## 3. 冲突
基线:agent checkout 第1集(commit129)。人改 A 块 b1_3(commit130,v1→2,protected)。
- 不同块:agent 以旧 base/hash ID-edit B 块 b1_4 → 成功(commit131)。对象级合并,无警告说同集 A 已被改——语义连贯性(人改了上文、agent 按旧上文写下文)系统不管,靠 agent 提交前自查 changes。
- 同块旧 base edit → `VERSION_CONFLICT {expected:1,actual:2}`(先于 PROTECTED 判定);不静默覆盖,好。
- 同块旧 base candidate → **被接受**(commit132,open)。人 adopt 时才 VERSION_CONFLICT,proposal/brief 均无「已过期」标记,人审完才发现白审;reject 后 state=reject。候选创建时不校验 base 新鲜度。
- 过期 checkout:basisFile(commit129)+key 编辑未被改的 b1_5 → `INPUT_CHANGED`,整树校验,同集任一对象变过就全拒;locate 批量查 b1_3+b1_5 同样整批失败,拿不到未改块的定位。错误 details 只有一个对象 ID(且 preview/submit 两次报的 ID 还不一致,b1_4/b1_3 交替),无 key、无 actor、无「改了什么」,agent 须另跑 changes 定位。
归因:[项目] stale candidate 入库无标记;basisFile 整树一票否决+错误信息单 ID 不稳定,与 ID-edit 的对象级合并粒度不一致——同一共创场景两条写路径两种冲突语义,agent 选错路径就全集重检出。[中间] 不同块静默合并的语义风险:skill 要求提交前核对,但工具不给「你依据的集已变」提示(ID-edit 无 basis 声明,系统无从知道——可由 candidate/编辑附 basis 解决,属设计取舍)。

## 4. 交锁
- 人持锁不放:agent 只读全通(lock-status/brief/changes/checkout/catalog);CLI lock → PROJECT_LOCKED(不报持有者/到期);candidate submit 无会话 → PROJECT_LOCKED 且 details 带 owner=human/ui+expiresAt。**无排队提案通道**:人编辑期间 agent 连 candidate 都存不下,只能等或把提案留项目外。锁是全项目单写者,人改一集=agent 全剧停写(只读)。
- 锁过期接手:人 ttl=2 领锁未提交任何改动,过期后 GET /v1/lock=locked:false;人用过期 session PATCH → 403 SESSION_INVALID;agent 领锁改同一块成功(commit139);人重新领锁以旧 base 重交未保存稿 → 409 VERSION_CONFLICT。未提交改动在服务端无任何痕迹(无草稿/自动保存概念),过期=人本地稿与现行稿冲突自理;系统不通知任何一方「锁曾过期/已被接手」,agent 也不知道人有未落稿意图。
归因:[项目] 单写者全项目锁+无提案队列,共创只能严格轮流;过期无痕迹无通知。[中间] 前端若做自动续期/本地草稿可缓解,但 API 无草稿端点可依托。

## 5. 人改剧本→分镜过期传导
- 人改台词 b1_2 后 impact 立即报镜头 m1_2(audio 引用旧版)changed;brief changedReferences 计数同步。定位准。
- impact 不区分 actor 来源:累计 5 条里人因(m1_1/m1_2/m1_3)与 agent 因(m1_4 改 b1_4、m1_12 改 b1_12)混排,条目只有 from/to 对象 ID+kind+status,无 actor/commit/版本差/文本,agent 须逐条 history 反查是谁改的、要不要紧。
- agent 修分镜:edit 镜头 m1_2 action 成功(commit134),但**镜头引用版本不刷新,impact 仍报 m1_2 过期**;人自己再 PATCH protected 镜头 m1_1(commit136)同样不刷新。改内容≠确认依据,清除过期只有整板 rebind 一条路,文档未点明「改镜头不清 impact」。
- rebind:agent preview 在 m1_1 未过期时可过(updatedShots 4 镜);人改 b1_1 使 protected 镜头 m1_1 过期后,agent rebind preview/submit → `PROTECTED cannot rebind protected shot`,**整板 5 条过期全堵死**,无逐镜 rebind/ack。人经 CLI human/ui rebind preview 可过(updatedShots 5);HTTP 无 rebind 入口(POST /v1/rebind 405)。即:人改剧本+人改过任一相关镜头 ⇒ 分镜过期状态 agent 永远清不掉,只能等人在 CLI 操作;impact 从提示退化为永久噪声,changedReferences 计数失去意义。
- rebind 本身是整板一揽子确认(updatedShots 全列),无逐镜「已核对」——agent 为清一条会顺带确认未细看的镜头。
归因:[项目] 本主题最重:protected×rebind 互锁使下游传导闭环断裂;impact 无 actor/版本信息。[中间] 改镜头不清 impact 文档未写,agent 易误判已处理(提示词可补,但治标)。

## 6. 人改规划/设定笔记→agent 下一集感知
- HTTP 无法读/写 workspace 笔记:catalog?kind=note 返回空,objects/workspace 路径 404(公开 API 设计如此)。人改规划只能 CLI 或改磁盘文件待 sync——前端用户无此能力。
- 人经 CLI 改 workspace/分集规划.md 追加指令(commit137,v1→2,written protected=false):`changes workspace=both` 可见(actor=human/ui,workspace=internal);默认 creative changes **完全看不见**(items 空但 through 前进,agent 若只查默认区会以为无事并推进水位)。brief/handoff recent 有该条(不突出)。
- `episode-context {target:第2集}` 是亮点:plan 全文(含人工指令行)+humanChanges/humanChangeCount 专门列人改。但 humanChanges 只含剧本块+内部笔记,**不含人改分镜镜头**(commit126/136 两次镜头手改不在列,count=5 与实际人改次数不符),且仍是对象级无文本;plan 指令行无高亮,靠 agent 通读全文发现——60 集规划全文每集都喂,指令埋在末行易被上下文稀释(与第二轮密度衰减同因)。
- 笔记无 protected:agent 随后 edit 同笔记追加成功(commit138),即 agent 可改写/删除人刚下的规划指令而不触发任何保护或候选——与正文块的强保护完全不对称,最该防误改的「人的指令」反而裸奔。
归因:[项目] 笔记无保护、HTTP 不可达、默认 changes 漏 internal。[创作-上下文稀释/提示词] episode-context 已给 plan+humanChanges,agent 若不逐集读/读了不落实是 agent 侧问题;但指令无结构化突出使稀释概率大增,属中间地带偏项目。

## 缺口清单(严重度)
1. [项目] HTTP 无 proposal 查看/adopt/reject、rebind、workspace 笔记、reason/批注:人侧共创动作除改对象外全缺,前端无法闭环(§2/5/6)。
2. [项目] protected 镜头过期→整板 rebind 被拒,agent 无法清除任何 impact;改镜头内容不刷新引用,无逐镜确认(§5)。
3. [项目] protected 永不解除+整对象粒度(tone 一字改动锁全块),人改越多 agent 直写面越小、人审负担越重(§2)。
4. [项目] 全项目单写锁+无提案队列:人编辑期间 agent 只能只读,候选都存不下;锁过期未提交改动无痕迹无通知(§4)。
5. [项目] stale candidate 可入库且无过期标记,人 adopt 才爆 VERSION_CONFLICT 白审(§3)。
6. [项目] 规划笔记无 protected,agent 可直改人指令;默认 changes 不含 internal 且 through 照常推进(§6)。
7. [中间] changes/brief/handoff/impact 事件均对象级:无 key/字段/文本/actor(impact)/protected,发现与归因成本靠 agent 逐条 diff/history 补;episode-context humanChanges 漏分镜手改(§1/5/6)。
8. [中间] basisFile 整树 INPUT_CHANGED 与 ID-edit 对象级合并语义不一致;错误只给单个不稳定 ID(§3)。
9. [创作-稀释] 规划指令靠 plan 全文通读、无变更高亮,长任务中易漏;episode-context 已提供 humanChanges,skill 应强制逐集先读并复述落实(§6)。

## 正常区域
人 PATCH 回执带 protected、版本冲突/过期 session/持锁拒绝均明确不静默覆盖;diff 内容级完整;candidate preview before/after 可读;impact 定位过期镜头准确及时;episode-context 聚合 plan+humanChanges;adopt/reject 状态可查;锁过期可接手无僵尸。
