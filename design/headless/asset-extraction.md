# 全局制作资产与逐镜选用 · V2

[提取 Skill](../../.agents/skills/asset-extraction/SKILL.md) · [项目管理](../../.agents/skills/story-project/SKILL.md) · [CLI 与 DocDB](asset-runtime.md)

项目用两个自定义 JSON 类型，沿用管理 CLI 的版本、引用、独占写入与历史读取。程序只做结构检查和依赖检索。身份判断、派生深度、组合选择和变更取舍交给创作方。资产可以只用文字。

只查时无需写锁。用 `bin/studio help asset` 查看操作，`bin/studio help asset uses` 查看单项参数。已知作品目录时也可用 `bin/studio "$P" asset` 和 `bin/studio "$P" asset uses --help`。

```sh
bin/studio "$P" asset find 长剑
bin/studio "$P" asset uses 长剑 --related --count
bin/studio "$P" asset uses 长剑 --related --episode 2
bin/studio "$P" asset uses 长剑 --related --episode 2 --detail
bin/studio "$P" asset shot 2 17 --expand recorded
```

`asset` 是[本地业务命令](commands.md)。构建时嵌入[操作声明](../../cmd/studio/scripts/asset.json)和[资产脚本](../../cmd/studio/scripts/asset.py)。查看帮助无需 Python。执行时使用 Python 3.9+ 标准库，通过同一个 Studio 进程的 NDJSON 接口读取。

查询默认返回紧凑 JSON，包含 `project`、`at`、`edition`、`pendingFiles` 和 `data`。其中 `at` 是本次读取的业务保存号。查询可加 `--format agent`，要保留同次 JSON 再加 `--json-out 项目外新文件`。只有 `plan` 直接返回编辑请求。预览和提交使用完整 JSON。通用 `assets`、HTTP 和 NDJSON 的操作集保持原样。

## 结构

| 项目内对象 | 正文 | 版本引用 |
|---|---|---|
| assets/element-v2/短名.json | name、kind、aliases、description、可选 base、references | variant_of 指向唯一派生来源，component 指向每个组成资产，evidence 指向公开创作依据 |
| assets/shot-use-v2/s-稳定镜头ID.json | boardId、可选 detail | of_shot 指向镜头，其余按用途指向资产 |
| workspace/assets/derivations/短名-v版本.md | 选用该派生方案的简短依据 | about 指向同批次的派生版本，只在工作区可见 |

短名在项目的这一版资产库中唯一且稳定。名称与别名可重复。基础卡省略 base。派生卡的 description 只写相对 base 的差异。基础和派生都可以引用其他资产或造型，references 中每项给出 asset 短名、role 用途和可选的 note 局部说明。可多用途复用一个目标。公开 JSON 方便读取，CLI refs 保存对应版本。plan 自动同时生成二者。通过其他入口修改引用时也必须同步两处。读取时检查正文与引用是否吻合。

角色 character、场景 location、道具 prop、特效 effect、声音 sound 共用同一结构。普通换装可派生人物，独立管理的衣服可用 prop。来源必须同类，组合可跨类。两类依赖一起校验缺失、自引或环，无固定派生层数。修订沿用短名并递增版本，多套并存的造型用不同短名。计划按依赖排序，同批引用指向本批提交后的版本。

每镜只登记一个主空间 setting。visible 表示现场可见，screen 表示屏内或画中画，voice 表示角色或播报发声，sound 和 effect 表示音效与画面特效。用途可并存，同一主体可选择多个状态。detail 可保留镜内顺序、局部光态和连续性要求。镜头号改变不影响绑定。一个场景引用的布景不自动加入每镜出场清单。

## 提取步骤

每条镜头选用必须在 setting 数组填一张主空间 location 卡。只有声音的镜头也填画面所处的主空间，另用 sound 或 voice 标记声源。若空间仍不明确，保留为未登记并记录待核依据。plan 只准备请求，仍须用 Studio 的 preview 核验格式、引用和修订。

1. 由管理方独占写入。先核对 `brief`、`changes`、`asset boards`、`asset audit`，检查 `edition`。检出正式分镜，回看其依据版本的剧本、原著和双区笔记。对照上下镜和后续复现，避免提前揭露身份。有冲突先保留原稿，记录疑点。
2. **基础优先**。人物素体保留跨造型身份特征，场景保留空间结构，道具保留可辨识的外观。名称相同的不同物件可以分开。常规专属服装直接写在人物造型里。比如先在橱窗出现、后穿上身且要认出同一件的衣物，可以独立建为道具。
3. **派生沿用一个同类来源，只写差异，可选引用其他资产。** 服装、场景布置、道具配件都可以这样表达。基础卡和派生卡均可引用其他基础或派生卡，用 role 和可选 note 说明用途。能从基础直接完成时优先浅层派生。确实需继承已有复杂组合时可以继续派生。
4. 是否值得派生由你判断。考虑观众辨识、跨机位一致性、制作收益与维护成本。只出现一场也可能值得派生。临时动作、摆位、光线、持有关系或物品数量可留在当镜，不按镜数设阈值。新增派生时给一句可核对的创作理由，说明要固定什么，多级时说明为何选这个来源。直接使用无需理由。
5. 为每镜明确选用。区分现场、屏内、空间、语音、音效和特效。同一主体可以以不同状态或用途出现。选用派生即可继承基础。组合中的配件只有当镜明确使用时才另列。用 detail 写必要的局部变化或状态先后，已有分镜表达充分时可省略。
6. 每集交回一批。按 plan、preview、submit、回读、audit 顺序保存，项目变动后重新读取。手改保护、引用差异、缺失和间接影响分别检查，后续处理由人或 Agent 选择。只提出候选时停在预览。内部判断和未决事项留在项目工作区。

## Agent 交回

以 boards 返回的 project、at、board 和真实证据对象 ID 替换占位。下面展示单批次的不同组合写法。所有短名均须在本批或库内存在，evidence 至少指向一条支持描述的正式记录。

```json
{
  "project":"项目ID","at":12,"requestId":"ep1-assets-01","board":"分镜根ID",
  "elements":[
    {"key":"yan","kind":"character","name":"沈雁","description":"左眉尾有痣。","evidence":["段落ID"]},
    {"key":"home","kind":"character","name":"沈雁·居家","base":"yan","description":"米白棉睡衣。","reason":"匹配夜谈中反打的衣领和袖口。","evidence":["镜头ID"]},
    {"key":"tag","kind":"prop","name":"腰牌","description":"双燕青铜牌。","evidence":["段落ID"]},
    {"key":"trip","kind":"character","name":"沈雁·出行","base":"yan","description":"束发，靛青窄袖。","references":[{"asset":"tag","role":"信物","note":"佩在左腰"}],"reason":"追踪戏要认出同一套衣着和信物。","evidence":["镜头ID"]},
    {"key":"pier","kind":"location","name":"码头","description":"右侧木栈桥。","evidence":["场ID"]}
  ],
  "shots":{"m1":{"setting":["pier"],"visible":["trip"],"detail":"中景只露出腰牌绳。"}}
}
```

- elements、shots 均可单独提交。aliases 和 references 缺省为空数组。evidence 可用段落、章、块、场、集、分镜根或镜头 ID。对照正式分镜实际采用的剧本版本，依据与现稿不符时先核对，避免把新版本误作证据。
- 新增派生或换 base 时填写 reason，工具在相同事务写入内部 Markdown。普通修订可选传新理由。理由本身不改变公开版本，补写笔记可单独用 CLI edit。查询内部依据用 why，命令从 workspace=both 的反向引用读取 about 笔记。
- 更新已有对象按整张卡、整镜提交，传 show 或 shot 给出的 hash 作为 baseHash。保留仍需要的字段与依据。重提会使用当前引用版本，先查明差异再交回。未列的对象保持原样，完全相同的输入不生成编辑。人改保护沿用管理 CLI。
- 旧 V1 数据自动识别，只读兼容，原有 costume 仍可查。推荐从提取前的干净备份重提。若须在同一作品保留两套数据，首次明确使用 `asset --edition v2 plan` 准备新类型，后续有 V2 卡时默认读 V2。用 `asset --edition v1 find` 查旧库。参数放在 `asset` 和子命令之间。两个目录都不会自动删除或合并。

## 从稿件取键和依据

用 boards 选择本次分镜的 board，交给 catalog 的 parent，照录返回的 items[].key 作为 shots 的键，例如 e4m1。evidence 使用对应的 items[].id，不能填镜号或短名。沿 refs 里的 target 和 version 回看镜头绑定的历史场、块、原著段落。遇到 nextOffset 按同一 at 继续翻页。

```sh
bin/studio "$P" catalog '{"parent":"分镜根ID","at":12,"limit":100}'
bin/studio "$P" catalog '{"target":"剧本块ID","version":1}'
bin/studio "$P" catalog '{"kind":"paragraph","at":12,"limit":100}'
```

## 提交和检索

在仓库根目录执行，P 指向作品目录，T 为临时目录。管理者先按[写入约定](../../.agents/skills/story-project/references/cli.md)取得唯一会话。每批重新读取版本，核对预览后提交。若 edits 为空，跳过预览与提交。回执丢失用 receipt 核对 requestId。

```sh
bin/studio "$P" asset boards
bin/studio "$P" asset plan @"$T/batch.json" > "$T/request.json"
bin/studio "$P" preview @"$T/request.json"
bin/studio "$P" submit @"$T/request.json"
bin/studio "$P" asset audit
```

| 查询 | 含义 |
|---|---|
| find 词、show 短名 | 名称与别名检索，直接派生、深度、组合使用者、来源摘录、版本差异 |
| why 短名 | 从内部笔记读取各次派生依据和对应资产版本。无记录时返回空列表 |
| resolve 短名 | 按依赖先后展开当前各卡描述、版本与引用用途，相同卡同版只展开一次 |
| resolve 短名 --version N | 从指定版本逐层读取原始绑定版本，同一对象的不同版本可以共存 |
| shot 集号 镜号 --expand recorded | 查看选用时的组合，current 则用当前各卡。镜头正文显示现稿，原始镜头版本号见 usedShotVersion |
| uses 短名 | 直接使用该卡或其派生的镜头，按镜去重。默认返回 count 和分集、分稿的镜号列表，等同 --summary。--exact 限定直接选择该卡 |
| uses 短名 --related | 加入经组合引用的镜头。--role 筛选镜头所选卡的用途，不推定配件可见。--episode 限定单集 |
| uses 短名 --count | data 仅含 key 和 count，省略全部镜号 |
| uses 短名 --detail | 展开每镜的 ID、用途和待核原因。搭配 --related 时，via 给出一条依赖路径 |
| audit --summary | 只看统计。missingShotCount 为未登记镜数，issueCount 为登记问题数。去掉 --summary 查看逐项清单 |
| audit | kinds 仅统计基础卡，variants 单列派生数。selections 统计逐镜用途条数。包括分集覆盖、孤立映射、未用资产、直连版本变化、需要查看的依赖路径、最大深度和组合引用数 |

review 只提示存在版本差异。复核时区分旧版依据、现行组合和直接出镜。旧镜头没有自动重绑，程序也不会改写上游。工具仅校验 plan 的业务结构，直接绕过它写入通用接口时，JSON Schema 和 CLI 负责通用校验，跨对象语义需再经 audit 核对。

## 外部改动

`audit` 的 `reviewShots` 按分镜和镜号列出已登记镜头的待核原因，`uses --detail` 返回的单镜也带 `reasons`。已保存稿有三类统计。

| 原因 | 计数 | 核查内容 |
| --- | --- | --- |
| binding | directBindingShotCount | 使用记录绑定的镜头或元素版号已过期 |
| dependency | reviewShotCount | 选中的卡片或其上游派生、组合、取材关系有变化 |
| source | sourceChangedShotCount | 镜头指向的场次、画面、声音或字幕依据有变化 |

同一镜可有多种原因，`totalReviewShotCount` 按镜头去重。未登记的镜头看 `coverage.missing`。外部待同步的直接来源看 `pendingEdges`，沿派生和组合关系可达的范围看 `pendingReview` 与 `pendingReviewShotCount`。已保存和待同步的范围可能重叠。另查 `impact {"locate":true}`、`status` 和待处理文件。

已登记的每镜只有一个主空间。只听到门外声音时，画面仍位于室内，`setting` 填室内 location 卡，另用 `sound` 或 `voice` 登记声源。缺少依据时先留待确认。`plan` 检查登记规则并构造请求，项目格式和写入前提仍由 `preview` 与 `submit` 校验。`find` 不区分大小写。`uses --episode` 从 1 开始，已有集未使用返回 0，缺集会报错。查询空结果先核对顶层 `edition`。
