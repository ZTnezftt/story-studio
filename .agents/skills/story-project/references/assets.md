# 受管作品的资产查询与登记

按[项目接手](../SKILL.md#接手)核实作品、版本和授权。管理方负责库内查询、检出、登记和审计。制作判断使用内置[资产提取与美术设计](../../asset-extraction/SKILL.md)，保留一份总体美术风格和角色、道具、场景三类设定。仅查已有记录时直接查库，不追加设计或写入。仅提取时交清单，不自动登记。

1. 先看 `asset overview` 和相关整卡。涉及分镜时核对 `asset boards`、`asset audit`、所选正式稿及其实际依据。交给创作方本次所需的选区、已定风格、已有卡片和必要的版本差异，保管完整检出与写会话。
2. 收回清单后核对真实对象、已有别名和版本。需要美术设计时，只补已确认的缺口。设计、备选和待核事项随形成直接交管理方存入[受管工作区](workspace.md)。独立来稿保留原来历，不能直接当作库内登记。只提方案时交可读文字即可。
3. 获准登记的风格与设定可先于分镜保存。逐镜选用只依据相应的正式分镜，由管理方核对后登记。保留上游小说、剧本和分镜，不通过资产任务修改正文。只处理 V4 设定与选用，旧版原样保留。角色声音随角色，特效、环境声和音效不另建卡或新增选用。

## 查询

在仓库根目录用 `bin/studio "$P" asset 操作 参数`，P 为作品目录。只查无需锁。Agent 直接阅读时先 `export STUDIO_FORMAT=agent`。程序消费输出时加 `--format json`。用 `bin/studio help asset` 列出操作，`bin/studio help asset uses` 只看反查参数，无需读取脚本。

用户提供素体图或声音样本时，按[媒体资产管理](../../../../design/headless/media-assets.md)办理。`bin/studio help media` 列出操作。给基础角色上传候选，供用户看图或试听，按明确决定选用。按集、场、镜做制作前检查用 `media-check`，只核对出镜人物的素体，角色文字卡和声音样本可独立维护。

```sh
bin/studio "$P" asset overview
bin/studio "$P" asset find 手电筒
bin/studio "$P" asset read torch
bin/studio "$P" asset read stairs --version 1
bin/studio "$P" asset uses 手电筒 --related
bin/studio "$P" asset uses --batch '[{"name":"甲","role":"visible"},{"name":"甲","role":"voice"}]' --exact --count
bin/studio "$P" asset shot 2 17 --expand recorded
bin/studio "$P" asset audit --summary
```

- `overview` 返回总体美术风格和三类设定目录。`data.style` 直接给出风格全文，为 `null` 表示尚未登记。
- `read` 返回单张原卡，加 `--version N` 读历史版。看完整造型时用 `resolve` 逐层读基础卡、造型差异和组成卡。
- 重名用 `show` 核对证据后指定短名。空结果看 `edition`，未登记不能证明没有出场。`why` 的派生依据仅供内部使用。
- `uses` 默认含派生，按镜去重。`--exact` 仅直接选用，`--related` 加入组合依赖。`--count` 给去重集数和镜数，`--episodes` 给分集小计，要看关联路径用 `--related --detail`。用途属于被选中的卡片，不能推定每个配件都可见。主拍摄空间查 `--role setting`，屏内场景查 `--role screen`。
- `shot` 按当前集、镜顺序从 1 查询，多稿用 `boards` 和 `--board`。展开时 `recorded` 读选用时绑定的各版，`current` 看当前组合。
- 看 `pendingFiles` 和 `audit` 的 `totalReviewShotCount`，已保存的待核数与未同步影响分别核对。需要清单时去掉 `--summary`，按[审计说明](../../../../design/headless/asset-extraction.md#外部改动)复核。

## 将设定对应到整卡

采用的总体画法写入 `style`，包含适用范围和切换条件。保留创作配置中的用户要求，未采用方案单列。单次出图的调整不回写全局设定。参见[总体美术风格](../../../../design/headless/asset-extraction.md#总体美术风格)和[同场设计示例](../../../../design/headless/asset-extraction.md#同场设计示例)。

每张卡是一个 JSON 对象。`key`、`kind`、`name` 和分组名固定。`profile`、`visual`、`voice` 和总体风格 `style` 各用一段多行文本。用自然语言，按需要加行标签，在 JSON 字符串中用 `\n` 换行。标签随设计内容选，优先沿用已有叫法，不必填满示例。整组连起来应能认出同一个人、物件或空间。

| 卡片 | 分组 | 常用行标签 |
| --- | --- | --- |
| 角色 | `profile`（可选） | 年龄、性别、身份 |
| 角色 | `visual` | 身形姿态、脸型轮廓、眉眼、发型、整体气质。造型可写上装、下装、配饰、穿着细节 |
| 角色 | `voice` | 音色、音调、说话习惯、情绪变化 |
| 道具 | `visual` | 外形尺寸、主体材质、部件位置、磨损痕迹、修补细节 |
| 场景 | `visual` | 建筑风格、空间结构、空间尺度、墙面设计、地面材质、门窗设计、采光条件、空间氛围 |

**默认用 `asset read 短名` 一次读完 `data`。** 行标签用来组织文字，读取或传给下游时保留整段和行序。读楼梯间时一起看结构、尺度、材质、光线和氛围，避免拆成多次字段查询。修订时保留未改动的组和行。

角色按已知事实写 `profile`、`visual` 或 `voice`，至少一组。无声角色不必编造音色，匿名来电可以只写声音。道具和场景填写 `visual`。按委托核对造型、配音需要的资料，区分未定、刻意留白和不适用。派生卡只写差异，组合用 `references` 说明关联物、位置和用途。

建卡前用 `asset find` 和 `asset show` 查重，核对名称、别名、上下文、版本和出处。角色用 `character`，道具用 `prop`，场景用 `location`。派生只选一个同类 `base`。新建派生或更换来源要填 `reason`，理由只在内部保存。组合的 `references` 按项给出 `asset`、`role` 和可选 `note`。核对来源和组成不缺失、不成环。

## 核实正式分镜的用途

先查所选稿的 [shot-context](../../../../design/headless/manual/shot-context.md)（`outline:true`），用 `sceneKey` 区分同名场。逐镜读已有的 `start`、`action`、`end`，按实际画面填写 `visible`。场次 `cast`、导演备注、画外发声或台词提名都不能证明现场可见。核对代词和省写。按 `audio[].speaker` 逐句核对 `voice`，换人复核声音资产，仅改时长也要核对版本。

作品明确采用的简称可写进 `aliases`。发声名按完整名称或别名核对，不从泛称或括号前的一段推定角色。重名只作查找线索。角色实际发声且身份明确时，镜头选用里的 `voice` 数组填角色短名。人也在场可见时，`visible` 另选本镜造型。找不到已确认的发声者时，先用 `asset find` 核对别名，可在同批 `elements` 建基础角色卡并在 `voice` 引用其 `key`。只闻其声就只登记发声，不推定出镜。台词仅提到某人时不据此登记发声或出镜。身份尚待揭晓时保留悬念。

每镜显式填写本镜取景空间 `setting`，双地分屏可填多项，确无空间填空数组。未核实先不登记该镜。屏内用途用 `screen`。临时状态及先后次序可写入 `detail`。不要将所有组成部件自动登记为可见。

## 准备、预览与保存

按[登记约定](../../../../design/headless/asset-extraction.md#agent-交回)和[批次格式](../../../../design/headless/manual/asset-plan.md)办理。核对同一作品和保存点的 `project`、`at`，使用新的 `requestId`。未同步手改先处理。写入前管理方领锁，重读依据，核对各版本。

- 单改风格交 `style` 全文，用 `overview` 的 `data.styleInfo.hash` 作 `styleBaseHash`。只改卡片交 `elements`。按[取键和依据](../../../../design/headless/asset-extraction.md#从稿件取键和依据)取正式来源的对象 ID 填入 `evidence`。获准先做设计时可用 `origin` 声明 `original`（原创）或 `commission`（委托指定）。不引用私有笔记或公开未授权内容。
- 一稿用 `board` 与 `shots`，以稳定镜头短名为键。多稿用 `assignments` 替代顶层的两项。按同一保存点核对每稿每镜，不用显示镜号替代短名。
- 修订优先用[现行底稿](../../../../design/headless/manual/asset-plan.md#从现行登记开始)，取 `asset read 短名 --for-plan` 或 `asset shot 集号 镜号 --for-plan`。手填时用 `read` 顶层 `hash` 或 `shot` 的 `data.hash` 作对应的 `baseHash`。按 `refs` 中 `kind=evidence` 的 `target` 核对来源。保留未改分组、用途和引用，防止重新提交时意外更新旧绑定。
- 用 `asset plan @批次文件 --format json` 准备请求。无改动跳过提交。有改动先 `preview`，逐项核对写入、依据和版本。只要求预览就停下。获准提交时用同一份请求 `submit`，核对回执并回读风格、整卡或镜头，执行 `asset audit`，结束释放会话。详见[提交和检索](../../../../design/headless/asset-extraction.md#提交和检索)。先核一集再扩展。改动后查 `uses` 和 `audit`，保留历史及已绑定版本。

## 复查与交付

只查数量可用 `asset overview --summary`。单卡用 `asset compare 短名 --text --summary`，分开看 mention、visible、voice 和 screen。多卡按[批量用料](../../../../design/headless/manual/assets.md#用料和正文各说了什么)取同一保存点。按同一份选稿处理漏登和版本差异，`referenceOnlyShots` 单列仅涉及旧引用的镜头，取材变化按 `evidenceChanges` 回看原依据。

逐集登记后用 `asset compare --all --board 分镜ID` 检查整稿，不能靠抽几镜推断全稿。交付核对用同一份 ZIP 预览执行 `asset audit --selection-file 预览.json`。先查 `registrationStatus` 和各稿 `coverage`，再看 `accuracy`。零镜不能报齐全，已登记也要核实用途。反查同一批稿用 `asset uses 名称 --selection-file 预览.json`。分开报告缺稿、未登记、无效绑定、版本待核和未选稿数，详见[按选稿核对](../../../../design/headless/manual/assets.md#只核交付所选的稿)。不得从别稿自动继承可见性。`accuracy` 列出明确发声者和登记的差异，核对旁白、匿名和别名。按同份选稿用 `asset compare --all --selection-file 预览.json` 取全表。需要查画面或剧本原文与用料的差异时加 `--text`，逐项核实否定、指代和遮挡。名单有人却缺少动作、发言和镜头依据时回看 `castGaps`，遇到 `ambiguousLabels` 先核对重名所指。全库统计不能代替入选稿的检查。

交付制作资产时另做一次画面复核。先按同份预览跑 `asset compare --all --text --summary --selection-file 预览.json`，再按集去掉 `--summary` 展开线索。即使发声差异为零，也要对照构图逐镜复查肩后机位、画面边缘、倒影和屏幕。画中可辨认的肩背可能需要登记，镜外人物仅被叫到名字不能算出镜。分别记录真漏登、合理例外和未决处，不能用疑点条数代替错误数。

1. 回看只闻其声、电话、门外、旁白和屏幕里的角色。逐镜区分发声、现场可见、屏内出现。台词提到的物件也要回看画面。
2. 逐项核对集、稿、镜、实际用途和触发依据。身份明确时核实对应的造型。疑点可能来自指代、别名、错绑或有意留白。按授权修订，保留待核项和合理例外。修订后重做预览，不把旧版清单当作新版。
3. 新建场景前按名称、别称和已有短名查重。楼层、走廊、闪回、时间变化若复用同一设计，优先沿用主场景并在镜头说明状态。独立布景另建卡。近名不能自动合并。
