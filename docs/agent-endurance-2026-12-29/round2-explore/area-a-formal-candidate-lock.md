# 区域 A 探索报告：正式版本 / candidate / rebind / 锁与权限

日期：2026-12-29。分支 `test/agent-endurance`，`bin/studio`（Linux 版）。
方法：只读了上一轮 `.agent-runs/2026-12-29-huisheng/report.md`（其未测项正是本区），
再读 `design/headless/formal-versions.md`、`management.md`、`delivery.md`、README 相关段、
`--help`、story-project Skill 的 cli.md。所有实验在 `/tmp` 下每个用例新建的 demo 合成项目中进行
（`bin/studio <tmp>/demo demo`，每用例全新副本、用完删除），原件 `projects/huisheng-dangpu`
未做任何测试/写入/清锁，仅在收尾做了一次只读 `handoff` 核对（见文末）。
单变量改条件 + 组合条件；每个异常都在另一个全新副本上复现过一次（REPRO1–5）。
证据已脱敏：对象/会话 ID 记为 `<id>`，不含 session 令牌。
分类标注：工具实现 / Skill·文档 / 流程 / 操作失误。

总览：finalize 的预览绑定、过期、权限、幂等做得扎实，未发现能绕过定稿审查的路径；
锁的过期/错 session/接手也全部正确拒绝。问题集中在**权限模型不一致**：
finalize 严格要求 human/* 或 agent/manager，但 adopt（尤其覆盖受保护手改）、release（签发未定稿草稿）、
snapshot（项目正式版）对 agent/editor 完全放行，且无警告。身份本是受信任本地标签
（formal-versions.md 明示不能替代 OS 认证），所以这不是安全边界被攻破，
而是流程护栏与文档承诺不一致——editor 无需改标签即可走完"提候选→自采用→签发→打正式版"全链。

---

## 发现 1（中高）：受保护手改可被 editor 提 candidate 后自采用覆盖，adopt 无权限/回避校验

- 影响：人类手改的保护（PROTECTED）只挡直改；同一 editor 两步即可覆盖，且采用后对象仍标
  `protected:true`，后续 editor 直改继续被挡、原 human 仍可直改——保护标记与实际作者脱节，
  交接时看不出手改已被 Agent 覆盖。candidate 的"经明确采用"在工具层退化为自己确认自己。
- 触发条件：human/* 持锁编辑某块 → unlock → agent/editor 持锁对同块 `mode=candidate` →
  同一 editor `adopt {confirm:true}`。
- 证据（全新副本复现 REPRO1）：
  ```
  human/director edit 对白        -> OK written[{protected:true, version:2}]
  agent/editor 直改               -> ERR PROTECTED: use a candidate and explicit adoption
  agent/editor candidate+self-adopt -> OK written[{protected:true, version:3}]，正文变为候选文本
  之后 editor 直改                -> ERR PROTECTED（仍受保护）；human/director 直改 -> OK version:4
  ```
- 规则出处：`design/headless/api.md` 错误表「PROTECTED：保留候选，交给有权采用的人」；
  `management.md`「同一 human/ 身份可以连续修订自己的手改，其他写入者需提候选并经明确采用」；
  Skill「未获覆盖授权…使用候选。未采用稿仍是提议。只有明确授权才采用或签发」。
  三处都暗示采用者应是"有权/获授权"的一方，工具未校验采用者与提议者不同、也未要求 manager/human。
  对照 finalize 有严格 APPROVAL_REQUIRED（见正常区），权限模型不一致。
- 对照结果：manager 采用 editor 的候选、editor 采用前任（锁过期后新 editor 采用旧候选）均正常放行；
  无锁 adopt 被 SESSION_REQUIRED 拒绝。问题只在"自提自采 + 受保护对象"这一组合无任何提示。
- 分类：工具实现（与流程承诺不一致）。注：身份是本地标签，editor 本可改用 human 标签领锁，
  故定级中高而非高；但 finalize 已按标签设防，adopt 不设防使护栏可被无意绕过且不留痕迹区分。
- 建议：adopt 时若候选触及 protected 对象，要求采用者为 human/* 或 agent/manager，
  或至少要求采用者 ≠ 提议者；回执/记录中标注 `overrodeProtected:true` 与提议者/采用者。
  若设计上确为"confirm 即授权"，请在 api.md/management.md 明示自采用受保护候选是允许的。
- 验证方法：按上触发条件在 demo 副本重跑；修复后 editor 自采用应被拒（或带明确警告字段），
  manager/human 采用仍成功。

## 发现 2（中）：editor 可 release 从未定稿 / 含未定稿改动的内容，manifest 无草稿标记、无警告

- 影响："签发"（release）本应是交付冻结件；现在 editor 可把从未 finalize 的分镜、
  或 finalize 后又改的草稿直接签发，manifest 里没有 `formalVersion`、没有 draft/warning 字段，
  接收方从清单看不出这是未定稿内容。另有未决 candidate 时签发也静默（handoff openCount=1 但 release 无提示）。
  同内容换 requestId 重复签发还会生成新 release ID、manifest.at 递增，无去重（finalize 对 unchanged 有去重）。
- 触发条件：agent/editor 持锁，`release {target:分镜ID, confirm:true, requestId}`，
  目标 latestFormalVersion=0；或 finalize V1 后改一镜再不带 formalVersion release。
- 证据（REPRO2 + 首轮 R2）：
  ```
  formal-versions latestFormalVersion=0
  editor release（从未定稿） -> OK id=<id> manifest{at:4, format:md, target:<id>}（无 formalVersion）
  改镜 visual="未定稿XYZ" 后 editor release -> OK manifest{at:6,...} formalVersion=None
  released 取回内容含"未定稿XYZ" -> True
  对照：release {formalVersion:1} 取回内容不含标记（正式版冻结正确）
  有 open candidate 时 editor release -> OK，无 warnings；handoff openCount=1
  同内容新 requestId 再 release -> 新 id，manifest.at 由 4 变 5
  ```
- 规则出处：README 交付行「release 加 confirm=true、actor 和 requestId。released 按签发 ID 返回文件与清单」
  未写权限与定稿要求；Skill「只有明确授权才采用或签发」；`project.md`「草稿允许不完整，标明未定稿。
  签发由明确操作指定范围和版本，保留交付文件与冻结清单」——"标明未定稿"在 manifest 中未实现。
  formal-versions.md 只说 release 接受 formalVersion，未说不带时签发的是工作稿。
- 对照结果：release 无 confirm 被拒（release requires confirm）；actor 与持锁人不符 OWNER_MISMATCH；
  formalVersion 不存在 NOT_FOUND、=0 报 choose only formalVersion…；shot/dialogue 不能 release；
  同 requestId 同参重试返回原回执、改参 REQUEST_REUSED——这些都正常。
- 分类：工具实现 + 文档（未声明 release 权限与草稿语义）。
- 建议：release 默认要求目标已有正式版或显式 `allowDraft:true`；manifest 增加
  `formalVersion`（草稿时为 0/null）+ `draft:true` + open candidate 警告；
  或至少要求 manager/human 才能签发未定稿内容。文档补 release 权限与不带 formalVersion 的语义。
- 验证方法：demo 中 editor 对未定稿分镜 release 应被拒或回执带 draft 标记；带 formalVersion:1 的签发内容不含草稿标记（已验证正常）。

## 发现 3（中）：editor 可 snapshot 创建项目正式版 v1，与"正式版本由管理方审查后创建"不一致

- 影响：对象级 finalize 严格限 manager/human，但项目级正式版（Git 快照 v1、versions 可见）
  editor 持锁 + review token 即可创建。管理方审查的承诺在项目级落空。
- 触发条件：agent/editor 持锁 → `review` 取 token → `snapshot {message, confirm:true, reviewToken}`。
- 证据（REPRO4）：`editor snapshot -> OK {created:true, version:"v1"}`；`versions -> items[{name:"v1"}]`。
- 规则出处：仓库 AGENTS.md「正式版本由管理方审查后创建」；management.md 正式版本节只写流程未写 actor 限制；
  formal-versions.md 的 manager/human 限制只覆盖对象 finalize。文档之间口径不一。
- 对照结果：同一 editor 做对象 finalize 被 APPROVAL_REQUIRED 拒绝（发现 1 对照）。
- 分类：工具实现 / 文档口径不一致。
- 建议：snapshot 与 finalize 对齐（human/* 或 agent/manager）；若有意放行，改 AGENTS.md 与 management.md 明示。
- 验证方法：editor snapshot 应被拒；manager snapshot 仍成功。

## 发现 4（中低）：no-op 操作制造版本 churn，并能刷出内容无变化的新正式版

- 影响：rebind 到同一 basis（updatedShots=[]）仍把分镜根 version 1→2；
  随后 finalize 预览 unchanged=false、changes=1，确认即产生正式版 V2，
  formal-diff 1→2 只有根对象一条、fields 相同、仅 refs 的 basis 元数据不同。
  同理：直改同值、candidate 同值采用，都会 version+1。正式版号因此可能被无内容变化的操作刷高，
  审查者要靠 diff 才能发现 V2 与 V1 正文等价。
- 触发条件：finalize V1 → `submit mode=rebind`（basis 为当前检出、baseAt 为当前 commit、confirm:true）
  → 再 finalize。或 edit set 与现值相同；或 candidate set 与现值相同后 adopt。
- 证据（REPRO3 + N1/N2）：
  ```
  finalize V1 -> formalVersion:1
  rebind 同一 basis -> OK {updatedShots:[], version:2}
  finalize 预览 -> unchanged:false changes:1；确认 -> formalVersion:2 created:true
  formal-diff 1->2 -> items 1 条：storyboard v1->v2，fields 相等，refs 不等（basis 元数据）
  noop edit 镜头同 visual -> written version:2；noop candidate adopt -> version:2
  ```
- 规则出处：formal-versions.md「相同内容再次确认返回 created=false 和已有正式编号，不写新事件」
  ——该承诺只在无中间写入时成立；management/cli 未提 rebind 同 basis 应否产生新版。
  cli.md「先 preview 检查 updatedShots」暗示 updatedShots 为空时本无事可做，但 submit 仍写入。
- 对照结果：不做中间写入直接再 finalize：预览 unchanged=true，确认 created=false（正常）。
  rebind 到真正新 basis 时 updatedShots 正确、版本递增合理。
- 分类：工具实现（缺少 no-op 短路）。
- 建议：rebind basis 未变且 updatedShots 为空时返回 unchanged 不写新版（或预览明确警告将产生新版）；
  edit/candidate-adopt 同值时同样短路或在回执标注 `unchanged:true`。
- 验证方法：上述序列修复后 rebind 回执 version 不变、finalize 预览 unchanged=true。

## 发现 5（低）：actor 标签空白不规范化，身份被静默拆分

- 影响：`human/director `（尾空格）能 finalize（被当 human），但改自己受保护手改时被 PROTECTED 拒绝
  （被当另一个写入者）；` agent/editor`（前导空格）、`human/a/b` 都可领锁。
  交接时 owner 显示近乎相同，实际是不同身份，易误判"还是同一人"。
- 触发条件：lock actor 带前导/尾随空格或多段斜杠。
- 证据（REPRO5 + F9/L7）：
  ```
  lock "human/director " -> OK；finalize -> OK（human 前缀成立）
  "human/director " 直改 human/director 的受保护块 -> ERR PROTECTED
  "human/director"  直改同一块 -> OK
  lock " agent/editor" -> OK owner=" agent/editor"
  lock "agent/manager " -> OK 但 finalize ERR APPROVAL_REQUIRED（manager 精确匹配，尾空格即失效）
  lock "human/"、"human"、"AGENT/MANAGER"、"agent/manager/extra" -> finalize 均 APPROVAL_REQUIRED（正常）
  actor 含换行 -> ERR invalid actor（正常）；actor 为空/缺失 -> missing actor
  ```
- 规则出处：management.md「actor 是本机声明的身份」未给格式约束；formal-versions.md「只有当前持锁的
  human/姓名 或 agent/manager 可以确认」——"human/director " 是否算"姓名"未定义。
- 对照结果：大小写、manager 后缀变体都被正确拒绝定稿；只有空白与多段斜杠被放行领锁。
- 分类：工具实现（校验过松）/ 文档（未定义 actor 格式）。
- 建议：lock 时 trim 并校验格式（如 `^(human|agent)/[^\s/]+$`），或至少拒绝首尾空白；
  文档写明 actor 命名规则。
- 验证方法：带空格 actor 领锁应被拒或被规范化为同一 owner。

## 发现 6（低）：limit=0 被当"不限"而非报错，与错误文案矛盾

- 影响：`formal-versions {limit:0}` 返回全部条目（3 条全回），`formal-diff {limit:0}` 同样全回；
  但 limit=-1/1001 报错文案是「limit 1..1000」。调用方传 0 本意若是"只要计数/空页"会拿到全量，
  分页逻辑易错。offset=99 返回空 items（正常），offset=-1 报错（正常）。
- 证据：N5：limit:1→1 条，limit:0→3 条，limit:1001→ERR limit 1..1000，offset:-1→ERR invalid offset。
- 规则出处：formal-versions.md「分页使用 limit、offset 和返回的 nextOffset」未定义 0 的语义。
- 分类：工具实现 / 文档。
- 建议：limit=0 要么报错与文案一致，要么文档明示 0=默认页大小；二选一。
- 验证方法：limit:0 行为与文档一致即可。

## 发现 7（低）：proposal / released 的标识语义与空错误信息易误用

- 影响：README「用 proposal 加 target 查候选」未说 target 是候选 ID；传对象 ID 得
  `NOT_FOUND: <对象ID>`，无提示应传候选 ID。`released {}` / 传错键名（如 id 而非 target）得
  `NOT_FOUND: `（空消息），排查时无从下手。Skill cli.md 写了「proposal 按候选 ID 读取」，
  但 README 与 --help 未同步。
- 证据：C1 proposal{target:对白ID} -> ERR NOT_FOUND；proposal{target:候选ID} -> OK state:open。
  R1/R3 released{} -> ERR NOT_FOUND:（空）；released{id:<签发ID>} -> ERR NOT_FOUND:（空）；
  released{target:<签发ID>} -> OK 且无需持锁可取全文。
- 规则出处：README 管理候选行、交付行；--help 未列 proposal/released 参数。
- 分类：文档 + 工具错误信息。
- 建议：README/--help 注明 proposal target=候选 ID、released target=签发 ID；
  NOT_FOUND 消息带上期望的标识类型，空 target 时报 missing target。
- 验证方法：传错标识时错误信息能指明应传什么。

## 发现 8（低/提示）：零散边界

- ttl 传小数/字符串时错误泄漏 Go 实现细节：`json: cannot unmarshal number 1.5 into Go value of type int`
  （L2）。建议统一为「ttl must be 1..3600 seconds」。分类：工具实现。
- finalize reason 无长度上限：5007 字（含换行）reason 被完整存入 formal-versions 记录（N7）。
  若 reason 会进交接摘要，建议设上限或截断展示。分类：提示。
- formal-diff 允许 from>to 反向比较（2→1 返回反向 items，F7），文档未提；行为本身自洽，
  建议文档注明或明确拒绝。分类：文档。
- read 子项 formalVersion（如镜头 formalVersion:1，而只有分镜定过稿）报
  `NOT_FOUND: unknown formal version`（F7），与"对象不存在"同码；独立编号下行为正确，
  消息可区分"该对象无此正式版"。分类：提示。

---

## 测了且正常（无发现）的区域

### finalize / formal-versions / formal-diff
- 权限：editor 确认被 APPROVAL_REQUIRED 拒；editor 在请求里冒充 actor=agent/manager 被 OWNER_MISMATCH 拒；
  无锁 SESSION_REQUIRED、错 session SESSION_INVALID；manager 与 human/director 均可确认；
  预览无需持锁（他人持锁时也可预览）。
- 预览绑定：预览后改子树内镜头 → PREVIEW_CHANGED；改上游对白（分镜 basis）→ 同样失效；
  改无关笔记 → 预览仍有效且确认成功（与文档「仅保存其他无关对象不会让预览失效」一致）；
  预览后 candidate 被采用 → 失效；跨目标串用 previewId（集/分镜互换）→ PREVIEW_CHANGED。
- 参数篡改：expectedFormalVersion 改大、base 改大、baseHash 置零 → VERSION_CONFLICT；
  previewId 置零 → PREVIEW_CHANGED；reason 空/纯空格 → INVALID_REQUEST missing reason；
  缺 requestId → missing requestId；篡改失败后用正确参数仍可确认（无副作用）。
- 幂等：同 requestId 同参重试返回原回执（created 仍 true、commit 不变）；
  同 requestId 改 reason → REQUEST_REUSED；内容未变再定稿 created=false 不写新事件。
- 版本链：改稿后再定稿得 V2；formal-versions 最新在前、含 actor/reason/members；
  formal-diff 1→2、1→工作稿（省略 to）只含变化成员；1→1 空 items；
  from=0/省略 from → INVALID_REQUEST；to=99 → NOT_FOUND；read formalVersion:1 取到冻结版、99 NOT_FOUND。
- 嵌套定稿：单集、分镜、剧本根可分别定稿互不加版；集定稿后分镜预览无多余警告。
- draftDependencies：自建资产 variant_of 指向未定稿资产时预览 blockers=[DRAFT_DEPENDENCY] 并给出
  warnings 明细；预览带 allowDraftDependencies:true 而确认不带 → PREVIEW_CHANGED；
  两边都带 → 成功且 draftDependencies=1；基资产定稿后变体预览 warnings 清空、unchanged 正确。
- 坏目标：不存在 ID、workspace 笔记路径 → NOT_FOUND unknown creative object；空 target → missing target；
  confirm 但不带预览字段 → 明确报错要求带 base/baseHash/expectedFormalVersion。

### candidate 提交 / adopt / reject
- 提交后正文不变、proposal state=open；adopt 无 confirm 被拒；adopt 后再 adopt/reject 均
  「proposal already resolved」；reject 后 adopt 同样被拒；bogus 候选 adopt/reject 均 NOT_FOUND。
- 旧基准：候选提交后目标被直改，再 adopt → VERSION_CONFLICT 且正文保持直改版，候选仍 open（可再处理）。
- 多编辑候选部分过期：两条 edits 中一条目标已变，adopt 整体拒绝，另一条未泄漏写入（原子性正常）。
- 声明 basis 过期：候选带 episode basis、其后对白被改，adopt → INPUT_CHANGED。
- baseHash 错误的候选提交即 VERSION_CONFLICT；同 requestId 同参重试返回原候选、改参 REQUEST_REUSED；
  adopt/reject 同 requestId 重试返回原回执；actor 与持锁人不符 OWNER_MISMATCH；无锁 adopt SESSION_REQUIRED。
- 与 finalize 组合：有 open candidate 时 finalize 预览 warnings 含 openCandidate ID（仅提示、不入正式稿，
  与文档一致）；定稿后 adopt 候选只影响工作稿，formal-diff 1→工作稿正确显示。
- 交锁接手：editor 提候选→unlock→manager adopt 成功；锁过期后旧 session adopt 被拒、
  新 editor 可采用前任候选。

### rebind
- 正常切换：对白改后 checkout 新 basis，preview updatedShots 只含受影响镜头；
  submit 无 confirm 被拒（confirm the change in input）；confirm 后分镜 basis 更新。
- 过期保护：读分镜后镜头被改（baseAt 过期）→ preview 与 submit 均 VERSION_CONFLICT；
  缺 baseAt / baseAt=0 / 9999 → INVALID_REQUEST；预览后改镜头再按旧 baseAt 提交被拒且改动保留。
- 错误 basis：小说/分镜自身/剧本根的 basis、跨项目 basis → INVALID_REFERENCE select the same episode；
  snapshot 篡改 → INPUT_CHANGED；basis.at 篡改为 0/9999 → INVALID_REFERENCE；
  试图 rebind 回更旧 basis（跳过最新对白）→ INPUT_CHANGED 拒绝（不能降级依据）。
- 定稿后 rebind：只影响工作稿，read formalVersion:1 仍是旧 basis，formal-diff 正确呈现。

### release / released（除发现 2 外）
- 无锁 SESSION_REQUIRED；无 confirm 拒绝；缺 target 拒绝；actor 冒充 OWNER_MISMATCH；
  坏 format 拒绝并列出合法格式；csv 签发分镜、md 签发单集/小说正常；
  shot/dialogue 不能签发；formalVersion 不存在/为 0 明确报错；
  带 formalVersion:1 签发的内容冻结、不含定稿后草稿标记；
  同 requestId 同参重试原回执、改 format REQUEST_REUSED；released 按签发 ID 取回全文与清单。

### 锁 / 交锁接手 / 权限
- 占用：持锁时第二把锁（同 actor 或 manager）均 PROJECT_LOCKED；持锁者自己再 lock 也被拒（无重入）。
- 错 session：renew/unlock/submit/finalize 用错 session 均 SESSION_INVALID，
  且错 unlock 不影响原锁（lock-status 仍 locked、owner 不变）。
- ttl：0/-1/3601 拒绝并给出 1..3600；默认 900；renew 从调用时重新计时
  （ttl=2、1.2s 后 renew、再等 1.2s 仍可写）；renew 不带 ttl 按默认 900 续；
  renew 非法 ttl 拒绝且原锁不受影响。
- 过期与接手：ttl=1 过期后 lock-status 显示未锁；旧 session 的 finalize/submit/renew/unlock 全部
  SESSION_INVALID；他人可领锁接手且可正常写入；接手后旧 manager session 仍被拒（无僵尸会话）。
  unlock 后旧 session 立即失效、double unlock 报错。
- 凭据不泄漏：lock-status/brief/handoff/status 均不含 session 令牌（只显示 owner 与过期时间）。
- session 传递：环境变量与请求顶层 session 字段均可（文档有述）；actor 字段与持锁人不符一律 OWNER_MISMATCH。
- actor 变体定稿权限：AGENT/MANAGER、agent/manager2、agent/manager/extra、human、human/、manager
  均被 APPROVAL_REQUIRED 拒（空白问题见发现 5）。

## 未测 / 说明
- HTTP 入口（allowFinalize、POST /v1/lock 等）本轮未测，属服务面，建议另开一轮。
- allowDraftDependencies 只测了 variant_of 一条；component 多依赖、pending 外部文件与定稿的
  FILE_CONFLICT 未构造（需手改磁盘文件，与本区权限主题关系较弱）。
- 并发真并行（两进程同时 lock/finalize）未测；以上均为顺序调用的逻辑边界。
- 上一轮已测卡点（compact 支持范围、ttl 上限、prepare sources/audio、search 噪声、durationMs 巨大值）
  本轮未重复。

## 原件核对
收尾只读 `bin/studio projects/huisheng-dangpu handoff`：
`commit=124`（与任务给定的原 commit 一致）、`pendingCount=0`、`lock.locked=false`、`openCount=0`。
原件未被测试、写入或清锁；实验副本均在 /tmp 且已删除。产品代码未改、未提交分支。
