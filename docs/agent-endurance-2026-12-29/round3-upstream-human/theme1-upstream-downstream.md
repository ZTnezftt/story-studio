# 第三轮探索·主题1 上游修改后下游如何调整（2026-12-29）

方法：原件 `projects/huisheng-dangpu` 只读（始末核对 commit=124、changedReferences=0、lock=false）；全部实验在 /tmp 的 cp -a 副本上，每条路径独立副本，业务写入持锁、actor=agent/editor，preview→submit。已读第一轮 report 与第二轮 summary，已知问题（impact 定位手改、字段拼错静默、pending 未 sync 时 export 静默旧版、protected 模型等）不重复，仅在下游调整语境有新证据时引用。
基线：60 集剧本 477 块 + 60 集分镜 470 镜，impact total=0；第 1 集 12 块↔12 镜一一对应（sources/audio 各引一块，每镜另引 scene）。

## 结论先行

闭环**部分走通**：单块实质改动能被 impact 精确标记到镜，`edit 单镜 + rebind` 是唯一能把标记清零的局部路径；但 rebind 本身不校验镜头内容是否跟上，**单独 rebind 即可让系统全绿而镜头语义仍旧**。增块、改规划、改纯笔记设定三类上游变更，下游要么被 scene 引用噪声淹没、要么完全无感知；整集重拆没有「替换采用稿」通道，create/candidate-adopt 都产生第二份独立分镜并使 export 报 AMBIGUOUS。

---

## 1. 改单集一个内容块（台词实质改动）

操作：第 1 集 checkout 后短名 edit 台词块 b1_5（加「婚戒一起烧了…明天就去把婚房卖了」，长度与信息量实质变化），preview→submit，commit 124→125，分镜未动。

各查询查到什么：

| 查询 | 结果 | 定位粒度 |
|---|---|---|
| 上游 edit 的 preview | 仅 changes=1 + 该块 before/after，**不提示下游受影响** | — |
| status / brief / handoff | changedReferences 0→1，handoff expand 含 impact | 计数 |
| `impact {workspace:both}` | total=1，唯一项即镜 m1_5，changed=[{kind:audio,status:changed,to:b1_5}]，带 key/parent/pointer | **镜级，精确** |
| `graph {target:b1_5}` | 深度1 唯一使用者 m1_5，status=changed | 镜级 |
| `graph {target:m1_5,direction:outgoing}` | scene=current、b1_5=changed、再上游段落 current | 镜级 |
| `evidence {target:m1_5,source:b1_5}` | 返回**绑定时旧台词** + reference.status=changed | 可对照新旧 |
| `history {target:集,scope:tree,after:124}` | 只有 {id,version:2,action:edit}，**无 key、无字段 diff**，须再 diff 块 1→2 | 集级线索 |
| `refs {target:b1_5}` / `refs {target:m1_5}` | users/sources 仍写 usesVersion/version=1，**无 status 字段**，须自己与当前 version=2 比对才知过期 | 无标记 |
| catalog 分镜根 | refs basis version=1、observedVersion=1、at=64 不变（集对象版本未涨）——**根级看不出过期** | 无标记 |
| catalog 镜头列表 | m1_5 refs audio version=1、observedVersion=2，其余镜 1/1 | 镜级（须逐镜扫） |
| `read {target:m1_5}` | 正常返回旧镜头，**无过期提示** | 无标记 |
| export preview | warnings=[「第 1 集剧本已改动，分镜仍按原依据呈现。」] | 集级 |

即：**自动标记存在且是镜级的**（impact/graph/evidence/catalog-observedVersion），但标记只活在「引用关系」层；分镜根本身、read、refs 都不带过期状态。只看分镜稿或只读单镜的 agent 不会知道。

三条修复路径（各在独立副本实测）：

- **A 局部修订单镜**：checkout 分镜根、短名 edit m1_5（action/end 改为摘婚戒、durationMs 5000→8000）提交成功，镜头 v2；但 **impact 仍 total=1、changedReferences 仍 1、export 警告仍在**。想在 edit 里显式带 refs 把 audio pin 到块 v2，被拒：`INVALID_REQUEST shot links are bound to their input`（cli.md 未写此限制）。补做 rebind 后 impact=0、export 警告消失、总时长 3603000ms。→ 正确闭环是 **edit + rebind 两步**，文档只分别写了两件事，未写「改镜不清标记、必须再 rebind」。
- **B 只 rebind**：preview 给 changes=2、updatedShots=[m1_5 的 ID]（只有 ID，无 key、无内容 diff、无「镜头未改」提示）；confirm 提交后 m1_5 v2（仅引用版本 1→2）、分镜根 v2，impact=0，export warnings=[]。但镜头 action/end/durationMs 与改台词前**完全相同**（更长的新台词仍 5000ms、无婚戒动作）。系统全绿，语义过期不可见。这是本主题最危险的一点：rebind 是「确认已核对」的声明动作，工具不做任何内容跟随校验，agent 在长任务里图省事或误判「台词改动不影响画面」时，一键抹掉全部过期证据。direct.md 写了「检查旧键仍对应同一处内容和切分位置」，属提示词层约束，无工具护栏。
- **C 整集重拆**：新 checkout 第 1 集 → 改好的 12 镜草稿过 prepare.py（coveredBlocks=12、durationMs=60000、warnings=[]）→ `mode:create` 提交成功，但 storyboard 60→61、shot 470→482，旧分镜仍在，impact 仍报旧 m1_5，export preview 直接报错 `AMBIGUOUS 第 1 集存在多份独立分镜，无法自动确定采用稿`。`mode:candidate` 整稿同理：preview/submit 正常，adopt（须 candidate 字段 + confirm=true，editor 可采用）后同样变成第 61 份分镜、export AMBIGUOUS。→ **没有「整集替换采用稿」通道**；结构性重拆只能靠逐镜 edit（增删镜同样受限，见 §2）或制造双稿后人工处置，而双稿处置（删旧稿/指定采用稿）未见工具入口。export 的 AMBIGUOUS 拦截本身是好护栏（不静默选一份），但它把问题推给一个不存在的解决通道。

prepare.py 覆盖校验对定位的帮助：它只校验「草稿 vs 本次 checkout」——漏引 b1_5 时报「尚未落镜或说明略过理由 b1_5」，audio span 按旧台词长度 [0,28] 时报「b1_5 最后一个片段没有覆盖结尾」，这两类**结构性**过期能定位到块。但把**未改的旧草稿**对新 checkout 跑 prepare，rc=0、warnings=[]（key 覆盖没变，台词变长、语义变了它不管，durationMs 也不校验与台词长度关系）。即 prepare 帮定位「覆盖/切分」问题，不帮定位「内容是否跟上」。

归因：标记机制本身 [项目·做得好]；edit 不清标记且文档未串联、refs/read/根无状态 [中间：agent 易以为改完即清 × 项目不提示下一步]；rebind 无内容校验 [项目护栏缺失 + 创作 agent 判断，中间偏项目]；整集替换无通道 [项目]。

## 2. 场次级增删内容块

增块：edits 里没有文档化的「新增块」形态，试探后确认唯一可行写法是 edit 场次 `set.blocks=[现有全部块对象…, 新块对象]`（只给新块或给 key 数组分别报 `insertion requires the existing sequence plus new blocks` / Go unmarshal 错误）。在第 1 集末尾加对话块 b1_13 后：

- 场次 v1→v2，于是**全集 12 镜全部进 impact**（changed kind 全是 scene），changedReferences=12。真正的新增块 b1_13 **不在 impact 里**（无人引用它），refs users=[]、graph total=0。impact 的 12 条与「改了场次地点」产生的 12 条长得一模一样，无法从 impact 区分「新增了未覆盖内容」与「场次字段变了」。
- export preview 只有集级警告一句，不提未覆盖块。
- 唯一能报出 b1_13 未覆盖的是 prepare.py：旧分镜草稿对新 checkout 跑，报「尚未落镜或说明略过理由 b1_13」——但这要求 agent 主动重跑整集 prepare，系统不触发。
- 对未覆盖状态直接 rebind：成功，12 镜引用全更新，impact=0，export warnings=[]，**b1_13 无人覆盖这件事被静默抹掉**，此后任何查询都不再提示（除非再跑 prepare）。

删块：`set.blocks` 少给一块报同样的 insertion 错误；order 必须 permutation；delete/remove 字段报 empty edit；空 text 被 schema 拒。**edits 通道内未找到删块（及删镜）的合法形态**，文档亦未写。想删一块台词，agent 只能改写它或走候选整稿（又撞 §1C 双稿问题）。

改场次字段（location/cast 加人）：同样 12 镜全进 impact（scene 引用），与增块不可区分；哪一镜真正受地点/演员变化影响，工具不分，agent 须逐镜判断——12 镜一集尚可，长集或多场时是纯人工扫描。

归因：[项目] scene 引用使场次级任何变化都放大为整集标记（信号噪声比差）；新增块无覆盖报警、rebind 可抹掉未覆盖状态 [项目]；增删块形态未文档化、删块无通道 [项目/中间]。

## 3. 改人物设定 / 资产

前提：原件**没有任何资产卡**（types 为空、audit coverage 60 集全 missing）。即当前作品里人物设定只存在于规划笔记与正文文本中，下游感知先天为零（见下「纯笔记」）。

资产路线（副本内新建 linwan 人物卡 + dangpu 场景卡，登记第 1 集前 3 镜 visible/setting，plan→preview→submit 成功）后改卡 description（湿发贴脸→银白短发+泪痣+黑风衣）：

- impact total=3，但三项是 **shot-use 资产对象**（id 为资产文件路径、kind=asset、无 key/集号/镜号），changed kind=visible。agent 须从文件名里解析镜头 ID 再映射回集/镜，才能知道哪几镜要改。
- `assets uses 林晚` 最好用：count=3，按集分组，逐镜 review=true、roles 齐全。
- `assets audit`：review=[]、reviewShotCount=0，**与 uses 的 3 镜 review 矛盾**；真正的变化藏在 audit.changes（len=3）里。只看 audit 头部字段的 agent 会以为没事。（与第二轮 B8「audit 与 uses 口径差一镜」同族，本次差 3 镜且 reviewShotCount 为 0。）
- `assets show linwan`：version=2 但 review=false、referencedBy=[]——卡本身不显示谁在用旧版。
- `assets shot 1 1 --expand recorded/current`：能分别展开旧/新描述，assets[] 给 used=1/current=2/review=true，定位与对照都够。
- refs/graph 对资产卡能列出 shot-use 使用者；export preview **不警告**资产过期（warnings=[]，导出物本就不含资产）。
- 修复：重跑 plan 登记同 3 镜，第一次被拒「已有数据不同，先核对后明确提供 baseHash」；给每镜补 baseHash（取自 assets shot 的 mapping hash，batch 格式文档未给示例）后 plan→submit 成功，impact=0、uses review 全 false。同样地，re-pin 不校验镜头画面文字是否改了发型描述——与 rebind 同型风险。

纯笔记路线：新建 workspace/人物设定.md 并改版，或改已有规划/配置笔记，impact=0、refs users=[]、export 无警告。原因是集/分镜对这些笔记**没有任何 refs 登记**（refs 集与分镜根 both 查询确认：只有 basis 关系）。asset-runtime.md 写了公开对象可 refs 引用 workspace 笔记、改笔记会进 impact，但本作品的创作流程没有建立这种登记，skill 也未要求。→ 设定感知完全取决于事前是否建了资产卡/引用登记；没建，就是零感知，且系统不提示「这份设定无人引用」。

归因：[中间] 资产机制存在且 uses 定位好，但原件未提取资产是创作流程选择；audit 口径与 uses 矛盾、impact 项不可读、re-pin 的 baseHash 格式未文档化 [项目]；笔记引用登记无流程要求 [提示词不足/中间]。

## 4. 改分集规划（workspace 笔记）

把 workspace/分集规划.md 改为「第 30 集起方向变更，31–60 集规划作废」并提交：

- impact total=0、changedReferences=0、export warnings=[]、handoff 无任何提示（expand 里连 impact 都没有）。
- refs 规划 users=[]：已写 60 集与规划之间无引用登记。
- 唯一发现途径：changes {after:旧commit} 能看到规划 v1→v2 这条记录；episode-context 查第 30 集会带 config 与当前集信息，但**不提示规划已变更、更不提示本集与新规划冲突**。
- 即规划变更对已写集数零感知，靠接手 agent 主动读 changes + 重读规划 + 自己比对。长任务上下文稀释时，这是最容易被吞掉的一类上游变更：改规划的人以为「写进规划了」，写下游的人（或同一 agent 的后半程）没有任何信号。

归因：[中间偏项目] 规划是自由 Markdown 且无引用登记是设计选择，但「规划版本变化」连一条 handoff/brief 级提示都没有；创作 skill 未要求规划变更时登记影响范围或给已写集打标记 [提示词不足]。

## 5. 上游已改、下游不改时的交付警告

与第二轮 B1 区分：本次是**已正式提交的上游变更 + 下游 basis 过期**（无 pending 文件）。

- export preview 与实际 ZIP 导出**都有警告**：warnings=[「第 1 集剧本已改动，分镜仍按原依据呈现。」]，实际导出不拦截、正常写 ZIP（40609 字节），回执带同一 warnings。ZIP 内部：02-剧本.fountain 是新台词，03-分镜.csv 的声音列是**旧台词**——同一交付包内剧本与分镜不一致，警告只存在于导出回执，**ZIP 内没有任何文件记录这条警告**，拿到 ZIP 的人无从知晓。
- 警告粒度是集级：不说是哪块/哪镜、几处。60 集全改时 warnings 是 60 条同句式（见 §6），可用但噪声大。
- shotlist/fountain 单格式导出（--raw）：直接输出旧依据内容，**无警告通道**（raw 输出无 warnings 字段）。
- release preview 需先持锁且带 requestId（无 requestId 报 missing requestId），本次未走完签发；review 能看到 changedReferences=1。正式版签发是否拦截过期 basis 未测完，列为未测。
- 一旦 rebind（哪怕镜头没改，§1B）或增块后 rebind（§2），警告即消失——警告的存续完全系于引用版本差，不系于内容一致性。

归因：[项目·部分做得好] ZIP 导出有警告是真护栏；警告不入包、raw 导出无警告、集级粒度 [项目]。

## 6. 多集批量上游修改（全剧主角改名）

把剧本侧「林晚→林晚晴」：含名的块 196/477、场次 cast 60/60、分镜文本含旧名 258/470。

- 定位范围：search 默认只回 40 条且第一页全是笔记+段落（note 38 + paragraph 2），**看不到一块一镜**；带 limit=500 才回全（block 196/shot 181/note 61/scene 60…，另有 nextOffset）。不翻页的 agent 会误判改名范围只有笔记。catalog kind=block limit=500 一次拿全 477 块（含 version/hash/data），是更可靠的批量定位方式。
- 批量写入：256 个 edits（196 块 + 60 场次）一个请求 preview 约 0.3s、submit 约 0.9s，一次成功。批量改上游本身工具支持良好。
- impact 爆炸：total=**470（全部镜头）**。因为每集 cast 都含主角名，60 个场次全涨版，每镜的 scene 引用全过期——真正文本含旧名的镜是 258，只引改名块的镜更少，但 impact 无法区分，信号饱和。changedReferences=470。
- 分页：默认回 20 条；limit=50 回 50；**limit=500 只回 51 条**（疑似响应预算截断）且 hasMore=true，cursor 分页可用（next 原样回传），全量要翻约 10 页，顺序近似哈希序、非集/镜序。无聚合：传 collection/kind/groupBy 等筛选字段被静默忽略（total 不变；与第二轮字段静默同族，此处表现为「以为在聚合其实没聚合」）。agent 想按集统计只能自己拉全量再 group by parent。
- export warnings=60 条（每集一条）。
- 善后工作量：逐集 rebind 60 次（每集 checkout+preview+submit）才能清标记；实测 rebind 第 1 集后 total 470→458。且 rebind 完分镜文本里仍是旧名（第 1 集 12 镜中 9 镜文本含旧名）——改名真正要改的是 258 镜的 start/action/end 文本，工具没有批量改镜文本的语义支持，只能 agent 自己 catalog 全镜、逐镜 edit（可批量 edits）再逐集 rebind。impact 在此全程只提供「全都过期」这一个 bit。
- 附带实测（误操作复现）：一批 set 值与现值完全相同的 edits（256 条）同样全部涨版、impact 同样饱和 470、但 export warnings=[]（内容没变所以集级警告不触发）——即 no-op 批量写能制造与真改名同规模的 impact 噪声且与 export 口径不一致（第二轮 A4 no-op churn 在下游语境的放大证据）。

归因：批量写 [项目·好]；scene 引用放大、impact 无聚合/筛选/排序、limit 静默截断 [项目]；search 默认分页误导 [中间]；改名善后靠 agent 自行全量扫描 [创作 agent 工作量，工具未提供按集/按 kind 的影响摘要]。

---

## 缺口清单（按严重度，带归因）

1. **[中高·项目/中间] rebind / 资产 re-pin 无内容跟随校验**：单独 rebind 即可清零 impact 与 export 警告，镜头语义过期从此不可见（§1B）；增块未覆盖也能被 rebind 抹掉（§2）。过期证据的存续系于 agent 自觉。
2. **[中高·项目] 整集重拆无替换通道**：create 与 candidate-adopt 都产生第二份独立分镜，export AMBIGUOUS 且无删旧/指定采用稿入口（§1C）；删块/删镜在 edits 内无合法形态（§2）。
3. **[中·项目] 场次级变化信号饱和**：增块/改 cast/改地点都使整集（乃至全剧 470 镜）进 impact，与真正受影响镜头不可区分；新增未覆盖块本身不进 impact、无覆盖报警（§2、§6）。
4. **[中·中间] 规划与纯笔记设定零感知**：改分集规划、改人物设定笔记，impact/handoff/export 全无提示，已写集数不感知；引用登记机制存在但创作流程未建立、skill 未要求（§3、§4）。
5. **[中·项目] impact 无聚合与筛选**：不能按集/parent/kind 汇总，筛选字段静默忽略，limit=500 静默截到 51 条，顺序非集镜序；批量场景 agent 须全量拉取自行聚合（§6）。
6. **[中低·中间] 标记只在引用层**：分镜根、read 单镜、refs 都不带过期状态；edit 单镜不清标记、必须再 rebind，文档未串联；显式 refs pin 被拒且未文档化（§1A）。
7. **[中低·项目] 资产 audit 口径矛盾**：uses 显示 3 镜 review=true 时 audit review=[]/reviewShotCount=0，变化藏在 changes；impact 资产项无集/镜标识；re-pin 的 baseHash batch 格式未文档化（§3）。
8. **[中低·项目] export 警告不入包**：ZIP 内剧本新、分镜旧且无警告文件；raw 单格式导出无警告；警告仅集级（§5）。
9. **[低·中间] 增块形态靠试探**：set.blocks 全序列写法未文档化，错误信息含 Go 内部文案；search 默认 40 条第一页全是笔记，易误判批量范围（§2、§6）。

## 正常区域（证据扎实）

单块改动的 impact/graph/evidence 镜级定位精确且能对照绑定时旧文；catalog observedVersion 可逐镜判过期；prepare.py 对漏覆盖与 span 切分过期定位到块；export ZIP 对 basis 过期有集级警告、双分镜时 AMBIGUOUS 拦截不静默选稿；资产 uses 按集分组逐镜 review、shot expand recorded/current 可对照新旧卡；批量 edits（256 条）一次提交成功且快；impact cursor 分页可用。

## 未测

release 正式签发对过期 basis 的拦截（只测到需锁+requestId 与 review 可见 changedReferences）；candidate 局部修订（单镜候选）的采用路径；多场次集的增块噪声规模；资产派生/组合（variant/component）下的 review 传播；手改文件 sync 增删块的下游表现（与第二轮 pending 语境重叠，未重复）。
