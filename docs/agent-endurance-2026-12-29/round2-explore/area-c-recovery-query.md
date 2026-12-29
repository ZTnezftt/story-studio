# 区域C 探索：中断恢复 + search/impact/graph/refs/changes/history 边界

日期 2026-12-29。授权：用户“再继续探索，收集一批再提交”，只探索不改产品代码不提交分支。
方法：`bin/studio` 在 /tmp 新 demo 合成项目及副本上运行（副本无指向原件链接，`find -type l` 为 0）；
原件 `projects/huisheng-dangpu` 未测试/未写入/未清锁，仅只读其 `studio/meta/project.json` 与 `.docdb` 目录名做确认。
先读上一轮 `.agent-runs/2026-12-29-huisheng/report.md` 避免重复（search 噪声、compact、ttl 上限等不重报），
再读 `design/headless/storage.md`、`management.md`、`content-api.md` 作为规则出处。
证据为脱敏摘要（ID 截断、会话凭据不记录）；异常均换新副本复现过（注明处）。

## 发现（按严重度）

### C1【中·实现/流程】agent 代为 sync 的手改，protected 归属不可达，直接 restore/edit 全员被拒
- 影响：外部手改经 agent 同步后，该对象进入 protected，但没有任何身份能直接 restore 或 edit 它；
  只能走 candidate+adopt 绕行，且 adopt 后的新版仍 `protected:true`。管理方想“恢复旧版”时预览阶段就被拒，
  报错不给归属人、不提示 candidate 出路。
- 触发：副本外改剧本块文本 → `agent/c-test` 持锁 `sync` 确认（written `protected:true, version:2`）→
  分别以 `agent/c-test`、`human/alice`、`human/c-test`、`agent/manager` 持锁 `restore {version:1}`。
- 证据：四种身份预览/确认均 `PROTECTED: hand edit requires its human owner`。对照组：同一外改由
  `human/alice` sync 后，`human/alice` restore 预览+确认成功（version 3，内容回旧版），check verified。
  绕行验证：`agent/c-test` 提 candidate（改回旧文本）→ `human/alice` adopt confirm 成功（version 3），
  但 written 仍 `protected:true`，impact 仍报该镜 changed（见 C8）。
- 规则出处：storage.md“创作内容由 Agent 代为同步也保留手改保护”；management.md“同一 human/ 身份可以
  连续修订自己的手改，其他写入者需提候选并经明确采用”“手改保护……会阻止不安全写入”。
- 对照/判断：保护意图符合文档，但 agent-sync 时归属记在 agent 身上、校验却要求 human owner，
  形成无主保护——文档未声明此后果，属实现/流程缺口，非操作失误（新副本复现两次一致）。
- 建议：agent 代 sync 时归属应可指定/可认领（如 sync 参数声明 human owner，或 adopt 后解除/转移保护），
  或 PROTECTED 报错带 owner 与 candidate 出路提示；文档补一句 agent 代 sync 的后果。
- 验证：修复后重跑本触发，四身份中至少声明的 owner 能 restore；adopt 后 protected 状态符合声明。

### C2【中·实现/文档】recover 冲突时项目整体封锁且无 CLI 解法，unlock 也被拒
- 影响：pending 批次期间有人外改了已落盘文件（或预占了未落盘目标路径），recover 拒绝且保留 journal
  （数据保全正确），但 status/check/brief/lock-status/unlock 全部 `RECOVERY_REQUIRED`；
  唯一出路是人工把文件精确还原/删除占位文件后，持原会话再 recover——会话丢了只能等租约到期（最长 3600s）。
  被外改覆盖的已落盘内容原件只在 tx journal 里，操作者需自行挖掘比对。
- 触发：3000 笔记批量 submit，workspace 落盘约 100 个时 kill -9 制造 pending → 外改已落盘 `n0000.md`
  并预写未落盘 `n2999.md` → `recover {confirm:true}`（持原会话）。
- 证据：`RECOVERY_REQUIRED ... conflict: content changed: workspace/n0000.md has third-party edits;
  keep journal and both versions`；精确还原 n0000 后再 recover，冲突点推进到 n2999（逐个报）；
  unlock 同样 `RECOVERY_REQUIRED`。新副本复现一致。删除占位文件后因会话已不在手边，
  recover 报 `PROJECT_LOCKED`，只能等 TTL。
- 规则出处：storage.md“若有人另改过同一文件，先保全新内容，再核对日志和冲突。恢复后执行 check……
  不要手删恢复日志”——只给了原则，没有可执行的冲突处置命令或还原指引。
- 对照：无冲突时 recover 完成整批（见正常记录 N2）；冲突保全行为本身正确，缺的是处置通道。
- 建议：提供 recover 冲突详情（冲突文件清单一次给全、journal 中对应新版内容的导出方式），
  或 `recover` 的显式处置选项（保全冲突副本后继续/放弃批次），并允许冲突期 unlock；
  文档补冲突处置步骤。
- 验证：修复后按文档步骤可在不手挖 journal 的情况下解封，check verified，外改内容有保全副本。

### C3【中低·实现】查询类命令静默忽略未知字段，offset 写错/用错等于永远第一页
- 影响：graph/impact 的分页参数是 `cursor`（回执 `next`），但传 `offset` 不报错、被忽略，
  每次都返回第一页且 `hasMore:true`——按 offset 翻页的 agent 会无限重复或误判已读完。
  同类：任意拼错字段（`bogusField`、`limt` 类）都被静默接受。
- 触发/证据：graph outgoing depth2 limit1，offset 分别 1/-1/999，三次均返回同一首项、total 3、hasMore true；
  impact 脏副本 limit2 offset2 返回与第一页相同两项；search/history/changes/refs/impact 加 `bogusField:1` 均 ok。
  对照：changes/history/search 的 offset 是真参数且负值报错（`cursor offset`/`invalid history range`/`offset`）；
  graph/impact 的 cursor 篡改/跨参数复用则严格报 `CURSOR_INVALID`。
- 规则出处：content-api.md 只声明 catalog/history 的 limit/offset 与 nextOffset；
  storage.md 提 graph depth、impact 分页但未写 cursor 参数名——参数名靠回执 `next` 猜。
- 建议：未知字段报错（或至少 offset 这类近义参数报错并提示 cursor）；文档写明 graph/impact 用 cursor/next。
- 验证：传 offset/bogusField 应 INVALID_REQUEST；文档示例可直接翻到第二页。

### C4【低·实现】impact 的 collection 拼错静默返回 total 0
- 影响：`collection:"shotz"` 与“真的没有影响”不可区分，改稿影响检查可能假阴性。
- 证据：脏副本（10 块外改）impact both total 9，collection shots total 8，collection bogus/shotz total 0 ok；
  collection blocks total 0（按使用者集合过滤，语义本身合理）。
- 规则出处：storage.md 示例 `impact {workspace:"both",collection:"blocks",limit:5}`，未列合法集合名。
- 建议：未知 collection 报错并列合法值；文档补集合名清单。验证：拼错报错、合法值结果不变。

### C5【低·实现/文档】0/负值哨兵语义不一致，报错文案与实际不符
- 证据：graph depth 0 返回默认深度结果（ok），depth -1/33/100000 报 `depth must be 1–32`（0 其实可用）；
  graph/impact/search/history/changes limit 0 均按默认执行，limit -1 报 `limit 1..1000`/`1–500`；
  refs version 0/-1 静默按当前版返回（sources 3），version 999 才 NOT_FOUND；
  refs at -1/99999 报 invalid at，at 0 报 NOT_FOUND。
- 影响：低。agent 无法从文案推断 0 的含义，refs 负 version 假装成功最易误读。
- 建议：统一哨兵规则并写进文档，或让 0/负一律报错、文案与范围一致。验证：边界表逐项与文档一致。

### C6【低·实现】recover 回执不区分“无事可做”与“完成整批”
- 证据：无 pending 时 recover confirm 返回 `{files:[],recovered:true}`；
  完成 3000 文件 pending 批次后同样 `{files:[],recovered:true}`（commit 4→5、workspace 2→3002）。
  agent 必须再查 receipt/check 才能知道刚才发生了什么（文档确实要求查 receipt，故仅低）。
- 规则出处：storage.md“恢复后执行 check 并按 requestId 查 receipt”。
- 建议：回执带 recoveredCount/commit 前后或 `noop:true`。验证：两种场景回执可区分。

### C7【低·实现】kill 在 journal 落盘前残留空 tx-* 目录，recover/status/check/rebuild 都不清不报
- 证据：批量写入约 2.5–3s 时（tx 目录刚出现、pending.json 未落）kill -9，`.docdb/tx-<id>` 空目录残留；
  之后 status/check 正常、recover `recovered:true`、rebuild verified、backup 成功且备份不含 tx 目录，
  但原目录 tx-* 仍在。两次复现一致。长期反复中断会累积空目录，且与真 journal 外观相似易误判。
- 规则出处：storage.md“`.docdb/` 下的进程锁、写会话和未完成批次不会作为作品版本保存”——备份排除符合，
  但残留清理未提。
- 建议：recover/rebuild 清理空 tx-* 或 status 提示。验证：kill 后 recover，.docdb 无 tx 残留。

### C8【低·语义提示】restore 回与依据完全相同的文本，impact 仍报 changed
- 证据：C1 绕行 adopt 把块文本改回旧版原文后，impact 仍 total 1（该镜 source changed），check verified。
  原因是 basis 证据含版本，内容相同但版本已变。语义可辩护（版本确实变了），但“改回去就消警”的直觉不成立，
  文档未点明。建议：storage.md impact 一节补一句“内容恢复原样但版本变化仍计 changed，需重新取材/确认”。
- 验证：文档补充后按文操作可预期结果。

### C9【低·文档】search 的可见范围在三份文档中未声明
- 证据：demo 中 search 命中创作区（“画面”8 镜、nextOffset 翻页正常）；
  workspace 笔记词（“接手”“单集”“试读”）0 命中；外改 pending 未 sync 的新词（“改”）0 命中，
  即 search 只读已保存创作区。特殊字符 `%_.*[]()\`、`'" ; DROP`、NUL、换行、5000 字 query 均安全返回 0；
  空/空格 q 报 missing q；limit -1/100000 报 limit 1..1000，offset 越界返回空页。
  excerpt 含原始 JSON 片段（如 `画面1\n[{"text":"声音 1"}]...`），与上一轮噪声观察同类，不重复计。
- 规则出处：storage.md 三时间点表未列 search；content-api/management 未写 search 参数（q 靠报错试出）。
- 建议：文档补 search 的 q/limit/offset、只读已保存创作区、不含 workspace 与 pending。
- 验证：按文档可预期命中范围。

## 正常记录（已验证无异常）

- N1 中断·journal 前：大单文件（1000 万字）与 3000 文件批量在落盘前多时点 kill -9（0.15–3.5s），
  status/check/brief 均正常、commit 不变、receipt NOT_FOUND、无半批数据；recover 无 confirm 报
  `recovery requires confirm`，无会话报 PROJECT_LOCKED，持原会话 recover ok。
- N2 中断·落盘中：workspace 落盘 22/805/2509 个文件时 kill -9，均留 `pending.json`+`tx-*`，
  status/check/brief/catalog 一律 `RECOVERY_REQUIRED`（不把半批当成功，符合 storage.md 第 4 条）；
  持原会话 recover 完成整批（3002 文件、commit 5、check verified、receipt 可查、journal 清除）。
- N3 recover 中再 kill：recover 启动 0.05s 后 kill -9，仍 RECOVERY_REQUIRED，再 recover 成功完成整批。
- N4 租约过期恢复：ttl 3s 制造 pending、等过期后无会话 recover 成功（符合“无会话凭据时等待租约到期”）。
- N5 sync 预览后文件再变：confirm 旧 previewId 报 `PREVIEW_CHANGED` 且不落盘；新预览 confirm 成功
  （commit 4→5、10 块 version 2 protected）；同 requestId 重试幂等返回同一结果；sync 预览无锁可读。
- N6 restore 边界：version 0/-1 invalid version、999 NOT_FOUND、version+at 同传报错、at 越界 invalid at、
  恢复当前版 NO_CONTENT_CHANGE；预览后改同一对象 confirm 报 PREVIEW_CHANGED；新预览恢复成功追加新版
  （note v3→v4 内容回 v1，历史保留），同 requestId 重试幂等，check verified。
- N7 restore 旧版引用完整性（human sync 对照组）：块恢复 v1 内容后 refs/graph/impact/check 一致，
  引用边仍指向原 basis 版本，无悬空引用。
- N8 backup：正常备份 verified 且独立可开（brief/check commit 一致、不继承锁）；
  目标已存在报 EXISTS、目标在项目内报 INVALID_REQUEST、pending 未确认时报 BACKUP_INCOMPLETE 且不发布半成品、
  他人持锁无会话报 PROJECT_LOCKED、持会话可备份；源后续修改不影响已发布备份；
  相对路径 destination 按当前工作目录解析（与 management.md 示例一致）；父目录不存在会自动创建。
- N9 graph 环引用：同批创建互引笔记 a↔b（refs about），graph incoming/outgoing depth 32 均终止、total 1；
  refs 默认不含 workspace 使用者、workspace:"both" 时包含（与 content-api 公开范围一致）；
  depth 33/-1/极大值、direction 非法、target 缺失/不存在均明确报错；cursor 翻页三页完整，
  篡改/跨 depth/跨 direction/跨 limit 复用均 CURSOR_INVALID，数据变化后旧 cursor 失效（impact 同）。
- N10 impact 分页截断提示：limit 1/2 时 hasMore true、total 给全量、next cursor 可翻页，
  不会把截断页误报为全部；sync 后 impact 仍列 9 个直接使用者（依据已变、待重新取材，语义正确）。
- N11 changes/history 边界：after 未来值/负值报 CURSOR_INVALID 或 invalid history range，
  after=当前 commit 返回空页，through 未来值报错，limit 越界报错、offset 越界空页、offset 负值报错；
  changes next 游标可直接回传翻页（through 锁定区间），history limit/offset 翻页完整且有 nextOffset；
  scope 非法报错，at 未来/负值报错。
- N12 组合边界：graph depth 极大+limit 极大、search 长 query+越界 offset、refs version+at、
  changes after+through 逆序等组合均明确报错或空页，无超时/崩溃（单命令均 <1s，批量写入除外）。

## 操作失误（非产品问题，已排除）
- 探索中 /tmp（tmpfs 512M）被自建大副本撑满，一次批量 submit 报 STORAGE_ERROR 写 tx 失败；
  清理后同流程正常。该错误下项目保持 commit 不变、check verified，顺带验证了磁盘满不落半批。

## 原件确认
- `projects/huisheng-dangpu/studio/meta/project.json` seq=124（commit=124），events 124 份；
  `.docdb` 无 pending.json、无 write-session.json（pending=0）。全程未对原件运行 studio、未写入、未清锁。
- 仓库 HEAD 2a9f0f1，未改产品代码、未提交分支；git status 仅既有 `__pycache__` 未跟踪项。
