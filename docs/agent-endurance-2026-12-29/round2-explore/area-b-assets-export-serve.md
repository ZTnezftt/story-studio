# 区域 B 探索报告：资产提取 / export ZIP / serve HTTP API

- 日期：2026-12-29；分支 `test/agent-endurance`；只探索，未改产品代码、未提交分支。
- 先读：`.agent-runs/2026-12-29-huisheng/report.md`（前轮未测资产提取、正式版本、rebind 等，本轮不重复其锁/search/duration 结论）、`.agents/skills/asset-extraction/SKILL.md`、`design/headless/asset-extraction.md`、`delivery.md`、`asset-runtime.md`、`content-api.md`、README 导出/serve 段。
- 实验场（全部 `/tmp/area-b/` 合成项目，无指向原件的链接，复制/创建前均无锁）：
  - `demo`：`bin/studio demo`（1 集 8 镜），提取 9 张资产卡（重名人物×2、重名道具×2、多级派生 yan→yan-home→yan-trip、组合引用 tag、未用道具、声音卡）+ 3 镜选用，随后修订资产、业务改分镜。
  - `multi`：自建 3 集剧本（第 3 集无分镜）+ 小说原件（BOM/CRLF/空行/尾随空格）+ 第 1/2 集分镜，跨集提取/选用；后加第二份剧本与第 1 集第二份分镜测歧义；HTTP PUT 改资产。
  - `empty` / `novelonly` / `sponly`：缺稿导出；`sponly` 另测引用笔记随包。
  - `fresh`：全新 demo 复现主要异常。
- 原件 `projects/huisheng-dangpu`：全程未对其运行测试/写入/清锁；结束时仅一次只读 `status --compact` 核对：`commit=124, pendingCount=0, files=[], changedReferences=0, lock.locked=false`。未动。
- serve 进程：全部测完 terminate/kill，结束 `ps` 确认无 `studio serve` 残留。报告中 token/session 均脱敏不录。

---

## 发现（按严重度排序）

### B1【中｜实现/流程】手改剧本/分镜未同步（pending）时 export 静默导出旧版，无任何警告

- 影响：用户在磁盘上改了分镜/剧本、未 sync 就导出 ZIP，拿到的是旧稿且预览与回执都不提示，容易把旧版当新版交付。引用笔记的同类情形却有明确警告（见对照），说明警告机制存在但未覆盖正文。
- 触发：`multi` 手改 `creative/storyboard/<board>.json` 一镜 action → `status` 显示 pending 文件、`changedReferences=3` → `export {"preview":true}` 与实际 ZIP。
- 证据：preview warnings 只有「第 3 集尚无分镜。」；ZIP `03-分镜.csv` 含旧 action「含逗号」、不含手改文本。换全新 `fresh` demo 手改 `画面1→手改画面1` 复现：status 有 pending，export preview warnings 仍只有原件缺失/起落幅两条，无 pending 提示。
- 规则出处：`delivery.md:3`「版本已过期或有未同步修改时给出警告」（语境为被引用笔记）；`asset-runtime.md` 文件与同步节「外部修改发生后，普通 API GET 仍返回最新已确认版本」——导出按已确认版本身合理，缺的是提示。
- 对照：`sponly` 手改被引用的 `workspace/persona.md` 后 export preview 明确警告「引用笔记 workspace/persona.md 有未同步的外部修改，导出仍按 pin 的第 1 版。」；资产 `plan` 在 pending 时直接拒绝「先核对未同步文件」；`audit` 有 pendingEdges/pendingReview。唯独 export 对正文 pending 沉默。
- 建议：export preview/ZIP 回执（及 HTTP `/v1/export`）在存在 pending 文件时加警告，列出 pending 路径数并说明「按已确认版导出」；至少覆盖 creative/ 与 assets/ 下文件。
- 验证：修复后在 `fresh` 同法手改分镜，preview 应出现 pending 警告；sync 后警告消失；无 pending 时 warnings 不变。

### B2【中｜实现】export/serve 请求 JSON 宽容解析：未知字段、类型错误被静默忽略并照常执行（拼写错误会真的写文件/起服务）

- 影响：Agent/脚本把 `preview` 拼错或传错类型时，本想只预览却在当前目录生成 ZIP；serve 参数拼错则按默认端口 7357 启动，可能与预期端口/实例混淆。无数据破坏（ZIP 用未占用名、600 权限），但副作用与意图相反且无提示。
- 触发与证据（`multi`/`fresh` 均复现）：
  - `export {"bogus":1}` → exit 0，生成 `StoryStudio-3.zip`；
  - `export {"preveiw":true}` → exit 0，生成 `StoryStudio.zip`（本意预览）；
  - `export {"preview":"yes"}` / `{"preview":"yes","output":"x.zip"}` → 字符串被忽略，当作非预览导出成功；
  - `serve {"bogus":1}` → 正常启动，监听默认 `127.0.0.1:7357`；
  - `serve {"watch":"yes","port":0}` → 正常启动（watch 被忽略为 false）；
  - `STUDIO_ORIGIN="not a url"` → 正常启动，CORS 永不匹配，无提示。
  - 对照：`export {"at":"6"}` 却报错（Go unmarshal），`serve {"port":"abc"}` 报 `invalid port`——同类错误处理不一致，说明是逐字段手写解析的宽容面不一。
- 规则出处：README 调用约定与 `delivery.md` 命令行节均以精确 JSON 为契约；未声明忽略未知字段。
- 建议：export/serve 请求做严格解码（未知字段报错、类型不符报错），或至少对 `preview/watch` 这类布尔与未知键报错；`STUDIO_ORIGIN` 启动时校验为合法 origin。
- 验证：上述 6 例应 exit≠0 且不产生文件/不监听；合法请求行为不变。

### B3【中低｜文档+实现提示】资产 plan：每镜 `setting` 实际必填但文档未明说；`shots:{}` 报错误导；setting 错误不指明哪一镜

- 影响：按文档写批次的 Agent 第一次大概率踩中（本轮首批即踩），且批量多镜时不知是哪镜缺 setting，只能逐镜排查——与前轮 prepare.py「一次只报一块」的摩擦同类。
- 触发与证据：
  - 批次中一镜只有 `visible` 无 `setting` → `asset-extraction: 每镜需要一个拍摄空间`，不带镜号 key；
  - `setting:[]`、同一镜 `setting:["pier","pier"]` → 同一报错；
  - `elements` 与 `shots` 均可单独提交（文档），但传 `"shots":{}`（空对象）→ `shots 应按镜头短名给出`，而省略 `shots` 字段则成功；`elements:[]` 则报清楚的「没有选定资产或镜头」。即「空集合」两种写法的待遇不一致，报错文案指向短名而非空集合。
- 规则出处：`asset-extraction.md` 结构节「每镜只登记一个主空间 setting」只说了上限（一个），未说必填；SKILL 第 5 步「区分现场、屏内、空间……」也未说每镜必须有空间。纯屏内/纯声音镜（如黑场旁白）是否被迫编造一个 setting，文档未交代。
- 对照：其他 plan 校验报错质量高（见正常区），如循环依赖给出完整路径、派生跨类/缺理由/缺引用均指明资产路径。
- 建议：文档明说 setting 必填及纯声音/屏内镜的登记办法（或放宽为可选）；报错带镜 key；`shots:{}` 与 `elements:[]` 统一报「没有选定资产或镜头」。
- 验证：无 setting 批次报错含镜 key；`shots:{}` 与省略 shots 行为一致或报错可懂。

### B4【低｜实现提示】歧义/缺失类报错不给候选清单，Agent 需再跑一轮 catalog/boards 才能选

- 证据：
  - 多剧本 export：`AMBIGUOUS 项目有多份剧本，请指定要导出的剧本。`——不列剧本 ID/标题；
  - 同集多分镜 export：`AMBIGUOUS 第 1 集存在多份独立分镜，无法自动确定采用稿。`——不列 board ID（且 ZIP 无法指定采用哪份分镜，`target` 只能选剧本；只能单独 shotlist 导出某份分镜，整包导出被堵死直至删/改数据，文档未说明此后果）；
  - `assets.py shot 3 1`（集存在但无分镜）、`shot 99 1`（集不存在）、`shot 1 1`（同集多稿）三者同一句「没有匹配的单集或存在多稿。先用 boards，再指定 --board。」——三种原因不可区分。
- 规则出处：`delivery.md`「多个独立剧本可在 ZIP 请求中传 target 指定……同一集有多份独立分镜时会报告歧义，可指定分镜 ID 单独导出」；SKILL「多稿传 --board」。
- 建议：AMBIGUOUS 报错附候选 `[{id,title}]`；shot 报错区分「无此集/该集无分镜/多稿（列 board ID）」；文档补一句多分镜时整包 ZIP 无选稿入口。
- 验证：三类 shot 错误文案可区分；export 歧义回执含候选 ID，可直接拼下一次请求。

### B5【低｜实现/文档】plan 通过 ≠ 可提交：aliases 重复/空串、detail 空白 plan 放行，preview 才被 schema 拒

- 证据：`aliases:["x","x"]`、`aliases:[""]`、`detail:""`、`detail:"  "` 四例 plan exit 0 并生成 request，`preview` 才报 `INVALID_FORMAT jsonschema validation failed … /aliases items equal` 等。plan 对 description 空/空白、kind 非法是当场拒的（`核对元素数据`），唯独这几项漏检。
- 规则出处：`asset-extraction.md` 提交节「工具仅校验 plan 的业务结构……JSON Schema 和 CLI 负责通用校验」——分工有文档依据，故定低；但 SKILL 流程是 plan→preview→submit，Agent 易把 plan 成功当批次合格。
- 建议：plan 顺手校验 aliases 唯一/非空、detail 非空（或自动丢弃空 detail）；或在 plan 输出中标注未做 schema 校验。
- 验证：四例 plan 当场报错或自动修正，preview 不再出现同类 INVALID_FORMAT。

### B6【低｜实现提示】多处报错为原始异常/Go 文案，无 JSON 信封或不可操作

- 证据集：
  - plan 缺字段：`asset-extraction: 'evidence'` / `'requestId'` / `'board'`（Python KeyError repr，无说明）；对照 `requestId:""` 报清楚的「缺 requestId」。
  - plan `kind:"costume"`（V2 无此 kind）、description 空 → 笼统「核对元素数据 assets/element-v2/new1.json」，不指字段；find 的 `--kind` 却含 costume（V1 遗留，见 B8）。
  - plan 镜头选用不存在资产 `visible:["nope"]` →「角色或资产类型不匹配 visible …/nope.json」，实为资产不存在，与真类型不匹配（setting 放人物）同文案，误导排查方向。
  - plan evidence 不存在 ID → 透传整段 studio JSON 错误串；项目路径是文件 → 透传 `STORAGE_ERROR lstat …/project.sqlite`（还暴露了已不存在的 sqlite 旧名）。
  - export `output` 已存在 → stderr 裸文案 `open StoryStudio.zip: file exists`，无 JSON 信封（其他 export 错误均有信封）；`output:"sub/dir.zip"` → `open sub/dir.zip: no such file or directory`。
  - serve 不存在项目 → `project is unavailable: {NO_PROJECT run init first <nil>}`（Go struct 透传）。
  - export `at:"6"` → `json: cannot unmarshal string into Go value of type int`。
- 影响：Agent 靠文案自愈时成本高；信封不一致使脚本需双路解析。
- 建议：统一错误信封与字段级定位；不存在资产与类型不匹配分开报；缺字段报「缺 evidence」式文案。
- 验证：上述各例报错含字段名/原因且格式统一。

### B7【低｜实现】查询参数边界静默吞错：`uses --episode 0` 等于不过滤、`--episode 99` 静默空结果

- 证据：`uses yan --episode 0` 返回全部 3 镜（0 被当作未传）；`--episode 99` 返回 `count:0` exit 0（与「该集确实没用过」不可区分）。对照 `shot 0 0`、`shot 99 1` 是报错的。
- 附带小不一致：未登记镜头 `shot 1 4 --expand recorded` 返回 `linked:false, assets:[]` 但无 `expansion` 字段、无提示（已登记镜有 expansion）；无 detail 的镜头 `shot` 返回 `"detail":""`，与有 detail 时同字段，空串与缺失不分。
- 建议：`--episode` 小于 1 报错；集号不存在时报错或在结果中标注；未登记镜 expand 时给 `expansion:null` 或提示。
- 验证：`--episode 0/-1/99` 行为明确且与 shot 一致。

### B8【低｜文档/语义】audit 的 review 计数与 uses 的 review 标记口径不同，易误读为返工量

- 证据：`demo` 修订基础卡 yan v1→v2 后：`audit.review=["yan-home","yan-trip"], reviewShotCount=2`；但 `uses yan` 三镜（m1 voice:yan、m2 visible:yan-home、m3 visible:yan）全部 `review:true`。即 reviewShotCount 只数「选用了待核派生卡」的镜（m1/m2），直接选用已变更基础卡的 m3 不计入，却在 uses/shot 里标 review。改分镜 m1 后 review 扩到所有以 m1 为 evidence 的卡（含从未被直接选用的组合配件 tag），reviewShotCount=3。
- 规则出处：SKILL 已警告「两个 ShotCount 只统计选用了待核资产的镜头，各自去重，不能相加当作返工量」——有文档，但 `review` 列表含未被选用的 tag、且与 uses 标记口径差一镜，仍易误读。
- 建议：audit 输出中区分「直接绑定过期」与「派生待核」两类计数，或在字段旁给口径说明键。
- 验证：同一状态下 audit 与 uses 的待核镜数可互相推导。

### B9【低｜实现/文档】`--edition v1` 在只有 V2 的项目上静默返回空库；find 大小写不敏感未 documented

- 证据：`multi`（只有 V2）`--edition v1 audit` exit 0，`roots:0, kinds:{}, coverage 全 missing`，与「真空库」无区别，Agent 可能误判未提取而在 V1 重提一套。`--edition` 放在项目路径前也生效，文档说「参数放在作品路径和子命令之间」，实际 argparse 两处都可（无害）。`find YAN` 能命中 key `yan`（大小写不敏感，文档未提，正面行为）；`find --kind costume` 在 V2 项目返回空（costume 是 V1 kind，help 未标注版本）。
- 建议：v1 查询无 V1 数据时在结果中标注 `editionEmpty:true` 或警告；文档补 find 匹配规则（短名/名称/别名子串、大小写不敏感）。
- 验证：v1 空库结果可与真空库区分。

### B10【低｜实现/文档】export 细节不一致：preview+target 返回 md、标题口径、文件编号漂移、ZIP 时间戳为零

- 证据：
  - `export {"preview":true,"target":"<剧本ID>"}`（无 format）返回的是 md 正文信封而非 ZIP 预览，`preview` 被忽略；须同时传 `"format":"zip"` 才是 ZIP 预览。对照 `preview+output` 是明确报错的。
  - 多剧本时指定第二稿导出：preview `title` 为小说/项目题「多集合成」，ZIP 内 fountain `Title: 第二稿`，两处标题口径不同。
  - 缺小说时文件编号前移：`01-剧本.fountain`（delivery.md 表格写死 02-剧本/03-分镜）；preview 有列实际文件名，故仅下游按固定名取文件时踩坑。
  - ZIP 内条目时间戳为 `1980-00-00 00:00:00`（月/日为 0，非法 DOS 日期）；`unzip -t` 通过、Python zipfile 可读，但严格解压工具可能警告。疑似为可复现构建故意清零，未在文档说明。
- 建议：preview 与 target/format 组合要么报错要么按 ZIP 预览；preview title 与 fountain Title 统一或标注来源；文档说明编号随缺项前移与时间戳清零。
- 验证：四例行为与文档一致。

### B11【低｜流程】serve 进程被杀后其 HTTP 锁仍占用项目至过期（约 15 分钟）；watch 只报进入 pending、不报恢复

- 证据：serve2 中 `POST /v1/lock`（human/ui）后直接 terminate serve，CLI `lock-status` 仍 `locked:true, owner:human/ui`，expiresAt 约 15 分钟后；期间其他写入方只能等过期（无 session 无法 unlock）。watch 模式手改文件约 2 秒内 stdout 打印 `pending external changes; preview with sync`（好），但恢复文件后 3 秒内无「已恢复」行（可能更久才扫或只报进入边沿，未等更久验证，标注为观察）。
- 规则出处：`asset-runtime.md`「serve 可选 watch，每 2 秒检查……并提示变化，不自动写入」；锁 TTL 文档未在 serve 段说明。
- 建议：serve 退出时尽力释放自己持有的 human/ui 锁；或文档明说杀 serve 不释放锁、等 TTL；watch 状态变化双向提示。
- 验证：kill serve 后 lock-status 立即 unlocked，或文档有明确说明。

### B12【低｜实现】serve 杂项：HEAD 405、Host 头不校验、错误信封两种格式

- 证据：`HEAD /v1/types` → 405（GET 路由不支持 HEAD，健康检查类客户端会误判）；带 `Host: evil.example` + 合法 token → 200（无 Host 校验，靠 token+loopback+CORS 防护，DNS rebinding 下仍需 token，故仅记录）；401/404 未知资源/400 参数错误用简信封 `{"error":{"message":…},"ok":false}`（无 api/code），业务错误用完整信封 `{"api":1,"error":{"code":…}}`，客户端需双路解析。`GET /v1/types?bogus=1` 忽略未知 query（与 B2 同源）。
- 建议：支持 HEAD 或文档注明；统一错误信封。
- 验证：HEAD 与 GET 头一致；所有错误同信封。

---

## 正常区域（测了什么、结果如何）

### 资产提取 asset-extraction

- 空库：`boards/audit/find` 正常（audit coverage 列全部未登记镜号）；`show/resolve/why/uses` 不存在资产 exit 1 提示用 find 指定短名；`shot 99 1 / 1 99 / 0 0 / -1 1 / abc 1` 分别报错（镜号越界文案清楚）。
- 提取提交：plan（只读、无需锁）→ preview（无锁也可预览）→ 持锁 submit → audit 全链通；同 requestId 重提幂等返回原回执、commit 不增；16 个对象（2 类型+9 卡+2 派生笔记+3 镜选用）一次落库，派生理由自动写入 `workspace/assets/derivations/<key>-v1.md`。
- 重名：同名人物/道具各两张卡可并存；`find 沈雁/阿雁/腰牌` 返回全部候选（含 parent/depth）；`show/uses 沈雁` 因重名拒绝并提示指定短名；按短名/唯一全名（沈雁·居家）查询正常；find 子串匹配名称与别名（`find 值班` 命中别名值班员）。
- resolve/why：多级派生+组合引用按依赖序展开、去重；`resolve --version 1` 在基础卡修订到 v2 后仍展开旧绑定（yan v1），current 展开 v2；`--version 0/-1/99` 报错「资产版本超出范围」；`why` 基础卡返回空 reasons、派生卡返回理由全文与路径。
- uses：默认含后代（yan→3 镜）、`--exact` 仅直接（2 镜）、组合配件 tag 默认 0 镜、`--related` 命中 1 镜并给 via 路径；`--role visible/screen/setting` 筛选正确（screen 的同名另一人不串）；`--summary/--episode` 正常（边界见 B7）；未用资产 count 0，audit `unused` 列出。
- shot：`--expand recorded/current` 在资产修订后分别展开选用时/当前版本；多稿时无 `--board` 拒绝、传 board 正常；未登记镜 `linked:false`（SKILL「未登记不等于没有出场」有据）。
- 跨集：`multi` 第 1 集提取、第 2 集仅登记选用同一资产，`uses --summary` 跨集分组（ep1:[1,2], ep2:[1]），audit coverage 分集统计；无分镜的第 3 集不出现在 boards/coverage（export 则警告缺分镜）。
- plan 校验（单变量约 45 例，绝大多数正确拦截且文案可操作）：无 evidence/空 evidence/evidence 用镜号 key 或资产短名/不存在 ID、批次内重 key、base 不存在/跨类/自引、派生环 A↔B、引用不存在/自引/成环、派生无理由/空理由、基础卡带理由、短名大写/中文/81 字符（80 字符放行）、description 空/空白、未知字段、setting 放人物、visible 放场景、voice 放道具、同角色重复选用、镜头 key 不存在、未知 role、at 过期/未来、project/board 不对、更新已有卡不带 baseHash；同资产多 role（visible+voice+screen）放行；同卡两条不同 role 引用同一配件放行、完全相同引用拦截；更新内容与现卡完全一致时 plan edits=0（SKILL「edits 为空跳过提交」可执行）。
- 提取后改动再 audit：业务修订基础卡 → audit review 列派生卡、changes 列 variant_of/voice/visible 过期边；业务改分镜一镜 → 所有以该镜为 evidence 的卡进 review、`usedShotVersion=1` vs 当前 version=2、`sourceChanges` 与 changes 分工可见；手改分镜文件 → audit `pendingFiles:true, pendingReview=[pier,yan], pendingEdges` 精确到 owner→target，shot 仍读已确认版，plan 被拒「先核对未同步文件」；手改资产卡 → pendingEdges 列全部选用该卡的镜，show/resolve 仍读旧版且信封标 pendingFiles。恢复文件后 pending 干净消失。

### export ZIP / 单对象格式

- preview 与实际 ZIP 对照一致：files/episodes/shots/durationMs/warnings 在 preview、默认导出、指定 output、HTTP 下载四路一致；默认名 `StoryStudio.zip`，重名自动 `StoryStudio-2.zip` 递增；指定已占用 output 拒绝（文案见 B6）；绝对路径 output 可用；`at` 指定历史提交预览/导出正确（at=2 时无分镜文件、逐集警告），at=0 报 NO_CONTENT、at=999/-1 报 invalid at。
- 内容保真：小说原件字节级一致（BOM/CRLF/空行/缩进/尾随空格全保留，`01-小说原文.txt` 与导入文件逐字节相同）；无原件时文件名标明「小说正文（结构化导入版）」并警告；fountain 集间 `===` 分页、中文人名 `@沈雁`、场号 `#1-1#`、EXT/INT 按内外景；分镜 CSV 19 列、UTF-8 BOM、逗号/引号/多行对白正确引号转义、每集镜号与时间从 0 重起、声音列含对白原文与自写音效、字幕列正确；旧 visual 镜头在动作列保留并警告未标起落幅。
- 缺稿：空项目 preview/ZIP 均 NO_CONTENT 不产生文件；只有小说→只出 txt+警告；只有剧本→只出 fountain+逐集缺分镜警告；缺一集分镜→警告指明集号、其余照常导出；不存在的项目目录 export 报 NO_PROJECT 且不创建目录。
- 歧义：多剧本无 target → AMBIGUOUS；指定 target 后可导；同集多分镜 → AMBIGUOUS 指明集号；指定分镜 ID 可单独 shotlist 导出（候选清单问题见 B4）。
- 单对象格式矩阵（novel/screenplay/episode/board/shot × md/fountain/csv/shotlist/json/zip/bogus）：合法组合全通（剧本 md/fountain/json、单集同、分镜 md/八列 csv/19 列 shotlist/json、小说 md/json）；非法组合统一 INVALID_REQUEST 并说明期望组合；无 target 的非 zip 格式报 missing target；不存在 target 报 NOT_FOUND；shot 级对象拒绝导出。分镜 md 表格含起止秒/景别机位运镜/画面拼接/台词 `<br>`。
- 引用笔记：被剧本 refs 引用的 `workspace/persona.md` 以 `02-引用笔记-persona.md` 随包，未引用的 `secret.md` 不入包；笔记手改未同步时警告并按 pin 版导出（与 B1 对照）。

### serve HTTP API

- 启动：`port:0` 系统分配，首行 JSON 含 address（已含 /v1）/token/exportURL/watch；`ss` 确认只绑 `127.0.0.1`；预设 `STUDIO_TOKEN` 时首行不回显 token 且只能用预设值鉴权；非法端口（-1/99999/字符串）exit 1 `invalid port`；不存在项目 exit 1（文案见 B6）；同端口第二实例 exit 1 `bind: address already in use`；双 serve 同项目不同端口可并存；Ctrl+C（SIGINT）与 SIGTERM 均能停（退出码为信号码）。
- 鉴权：无 token/错 token/空 Bearer/token 放 query 均 401；exportURL 的 fragment 是独立只读凭据：可读 `GET /v1/export?preview=1` 与下载 ZIP，对 types/assets/catalog/changes/POST lock 全部 401——权限范围与 delivery.md「只允许读取 /v1/export」一致；导出页 `/export` 本身无凭据可打开（凭据在 fragment 不上送服务器，页面 JS 再带凭据请求）。
- 端点（带主 token）：`GET /v1/types, /assets, /assets?type=, /assets/{type}/{key}, /objects, /catalog(+kind), /changes?after=, /export?preview=1, /lock` 全 200 且与 CLI 同 commit 数据一致；不存在资产/对象 404、未知资源 404、DELETE/POST 到只读端点 405；`limit=abc/-1` 400、`limit=99999` 422（上限 1000）、`after=abc` 400。
- 导出下载：`GET /v1/export?at=N` 返回 `application/zip` + `Content-Disposition: attachment; filename="StoryStudio-N.zip"`；at 非法 422；target 非法 400；`output` 参数不被接受（400，不写磁盘，符合「请求不接收磁盘路径」）。
- 写入流：无 session PUT → 403 SESSION_REQUIRED；`POST /lock` 拿 session 后 PUT 资产成功 version+1；同 requestId 重复 PUT 幂等 200；过期 base → 409 VERSION_CONFLICT 带 actual/expected；非法 data → 422 schema 详情；畸形 JSON → 400；错 session unlock → 403；正确 unlock 后 lock 状态干净。CLI 持锁时 HTTP `POST /lock` → 423 PROJECT_LOCKED，GET 不受影响。
- CORS：设 `STUDIO_ORIGIN` 后该 origin 预检 204 且回 `Access-Control-Allow-Origin/Methods/Headers`；非指定 origin 预检 401、实际请求无 CORS 头（浏览器侧会被拦，curl 带 token 仍可读，符合预期）。
- watch：`watch:true` 手改资产文件约 2 秒内 stdout 提示 pending 且不自动写入，GET 仍返回已确认版；默认 watch 关闭。

---

## 未测/说明

- V1 旧库真实数据（无现成 V1 项目，未伪造）；正式版本签发/rebind/candidate（非本区）；export 引用笔记的「pin 过期（业务更新后未 re-pin）」警告只测了手改未同步一种；watch 恢复提示未等超过 3 秒（B11 已标注）；非 loopback 接口实连因环境 TCP 限制未做，以 `ss` 绑定地址为准。
- 本轮合成项目留在 `/tmp/area-b/`（demo 因 B11 锁至约 13:59 CST 自动过期，均为临时数据）；仓库内无新增文件（assets.py 产生的 `__pycache__` 已清除），`git status` 干净（本报告所在 `.agent-runs/` 除外）。
