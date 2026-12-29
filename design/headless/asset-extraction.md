# 全局制作资产与逐镜选用 · V2

[提取 Skill](../../.agents/skills/asset-extraction/SKILL.md) · [项目管理](../../.agents/skills/story-project/SKILL.md) · [CLI 与 DocDB](asset-runtime.md)

项目用两个自定义 JSON 类型，沿用管理 CLI 的版本、引用、独占写入与历史读取。程序只做结构检查和依赖检索。当前 Skill 只设计和提取角色、道具和场景。交付可复用的全局资产卡和逐镜选用。参见[三类资产卡示例](#同场设计示例)。

## 结构

| 项目内对象 | 正文 | 版本引用 |
|---|---|---|
| assets/element-v2/短名.json | name、kind、aliases、description、可选 base、references | variant_of 指向唯一派生来源，component 指向每个组成资产，evidence 指向公开创作依据 |
| assets/shot-use-v2/s-稳定镜头ID.json | boardId、可选 detail | of_shot 指向镜头，其余按用途指向资产 |
| workspace/assets/derivations/短名-v版本.md | 选用该派生方案的简短依据 | about 指向同批次的派生版本，只在工作区可见 |

短名在项目的这一版资产库中唯一且稳定。名称与别名可重复。基础卡省略 base。派生卡的 description 只写相对 base 的差异。基础和派生都可以引用其他资产或造型，references 中每项给出 asset 短名、role 用途和可选的 note 局部说明。可多用途复用一个目标。公开 JSON 方便读取，CLI refs 保存对应版本。plan 自动同时生成二者。通过其他入口修改引用时也必须同步两处。读取时检查正文与引用是否吻合。

本次新增资产只用角色 `character`、道具 `prop` 和场景 `location`。底层仍支持 `effect` 和 `sound`，已有特效和独立声音的卡片、选用和历史都保留。普通换装可派生人物，独立管理的衣服可用 prop。来源必须同类，组合可跨类。两类依赖一起校验缺失、自引或环，无固定派生层数。修订沿用短名并递增版本，多套并存的造型用不同短名。计划按依赖排序，同批引用指向本批提交后的版本。

卡片的 `description` 存可复用的视觉描述。角色基础卡另起一段写【声音】。这是文字约定，无需新增字段。作品全局画风由项目单独维护。生图辅助按需查卡，见 [image-prompt](../../.agents/skills/image-prompt/SKILL.md)。换画风或换展示角度不产生新的资产修订。

每镜只登记一个主空间 `setting`。`visible` 表示现场可见，`screen` 表示屏内或画中画。用 `voice` 登记本镜实际发声的角色。用途可并存，同一主体可选择多个状态。detail 可保留镜内顺序、局部光态和连续性要求。镜头号改变不影响绑定。一个场景引用的布景不自动加入每镜出场清单。

## Agent 交回

用 boards 返回的 project、at、board 和 catalog 返回的证据对象 ID 替换占位。下例中沈雁穿出行装说话，用造型卡登记画面，用角色基础卡登记发声。所有短名均须在本批或库内存在。每张卡的 `evidence` 至少指向一条能确认该资产或其使用情境的正式记录。引用只证明原稿实际写明的内容。原稿提到手电就可以设计它的外形，不能据此认定它会突然断电。只做设计提案时直接交付文字，不填批次，不编造出处。

```json
{
  "project":"项目ID","at":12,"requestId":"ep1-assets-01","board":"分镜根ID",
  "elements":[
    {"key":"yan","kind":"character","name":"沈雁","description":"身量修长，肩线平直。额头宽，下巴尖，眼尾微挑，左眉尾有痣。下颌微抬。\n\n【声音】音调偏低，音色清亮，语速稍慢，字头咬得实，句末缓缓落调。","evidence":["段落ID"]},
    {"key":"home","kind":"character","name":"沈雁·居家","base":"yan","description":"米白色棉布交领寝衣，宽袖，腰间系同色布带。","reason":"匹配夜谈中反打的衣领和袖口。","evidence":["镜头ID"]},
    {"key":"tag","kind":"prop","name":"腰牌","description":"掌心大小的椭圆青铜牌，正面浮雕两只对飞的燕子，顶端圆孔穿深棕编绳。","evidence":["段落ID"]},
    {"key":"trip","kind":"character","name":"沈雁·出行","base":"yan","description":"黑发高束，靛青窄袖长衫，黑色皮腰带，深褐布靴。","references":[{"asset":"tag","role":"信物","note":"佩在左腰"}],"reason":"追踪戏要认出同一套衣着和信物。","evidence":["镜头ID"]},
    {"key":"pier","kind":"location","name":"码头","description":"石岸沿河向北延伸，窄木栈桥从石阶底端向东伸入河面。桥面灰褐木板，尽头两根系船桩。","evidence":["场ID"]}
  ],
  "shots":{"m1":{"setting":["pier"],"visible":["trip"],"voice":["yan"],"detail":"中景只露出腰牌绳。"}}
}
```

- elements、shots 均可单独提交。aliases 和 references 缺省为空数组。evidence 可用段落、章、块、场、集、分镜根或镜头 ID。对照正式分镜实际采用的剧本版本，依据与现稿不符时先核对，避免把新版本误作证据。
- 新增派生或换 base 时填写 reason，工具在相同事务写入内部 Markdown。普通修订可选传新理由。理由本身不改变公开版本，补写笔记可单独用 CLI edit。查询内部依据用 why，命令从 workspace=both 的反向引用读取 about 笔记。
- 更新已有对象按整张卡、整镜提交，传 show 或 shot 给出的 hash 作为 baseHash。保留仍需要的字段与依据，特别是原有的 `sound`、`effect` 和其他范围外的绑定。重提会使用当前引用版本，先查明差异再交回。未列的对象保持原样，完全相同的输入不生成编辑。人改保护沿用管理 CLI。
- 旧 V1 数据自动识别，只读兼容，原有 costume 仍可查。推荐从提取前的干净备份重提。若须在同一作品保留两套数据，首次明确使用 --edition v2 plan 写入新类型，后续有 V2 卡时默认读 V2。用 --edition v1 查旧库。参数放在作品路径和子命令之间。两个目录都不会自动删除或合并。

## 同场设计示例

原文只给出“主角是个在末日生存的普通青年”。假设正式分镜还写明他穿着蓝外套，拿着家用手电，身处旧居民楼的楼梯间。以下长相、嗓音、衣物修补方式和环境细节均为设计补充。资产卡只固定作品世界里的特征。

### 人设卡 · 青年 `youth`

二十出头，瘦高窄肩，肩头微向内收。短下巴，脸颊稍圆，浓眉尾端下弯，深棕色内双眼睛，左耳略向外张。黑色短发粗硬，左鬓角有一小撮向外翘。嘴角微微上扬，待人客气，说话时习惯收着下巴，时常留意对方身后的动静。

【声音】中音偏亮，带一点鼻音。开口轻，前几个字常常连在一起，碰到人名或数字就放慢，逐字咬清。句尾收得短，像是说完就得腾出耳朵听对方的动静。

### 造型卡 · 青年穿蓝外套 `youth-blue`

从 `youth` 派生，沿用脸、身形和声音。只在造型卡的描述里写以下差异。

褪色的湖蓝色运动外套，细白滚边从两侧领口沿袖缝延伸到手腕。左袖口自然收拢，右袖口用一截橘色鞋带扎紧，绳头掖在里面。炭灰直筒长裤，膝盖处磨得发亮，旧灰白跑鞋。

### 道具卡 · 家用手电 `torch`

长约十五厘米，深蓝色磨砂塑料筒身，截面呈扁椭圆，头部比握柄略宽。乳白色灯圈下缘有一道细裂纹，两圈透明胶带沿灯圈外侧缠紧，边缘微卷。灯头后方的筒身上侧有一枚凸起的方形黑色胶键，中央磨得发亮。

### 场景卡 · 楼梯间 `stairs`

旧居民楼，两段楼梯绕中央实墙折返，在半层平台相接。灰色水磨石台阶宽约一米二，边沿磨圆，靠外墙装深绿漆铁扶手。平台外墙正中是一扇高窄的磨砂玻璃窗。墙面上半截灰白，下半截是沿台阶升高的浅绿墙裙。中央隔墙转角齐腰处，绿漆磨出一块扇形的灰白底层。

### 从设计到选用

假设第一镜青年按亮手电，轻声说“是我”。第二镜只见空平台，画外传来他的问话“三楼还有人吗？”

| 镜头 | 主空间 `setting` | 现场可见 `visible` | 角色发声 `voice` |
| --- | --- | --- | --- |
| 第一镜 | `stairs` | `youth-blue`、`torch` | `youth` |
| 第二镜 | `stairs` | 无 | `youth` |

手电开关状态留在第一镜。第二镜只登记青年发声，不推定青年或手电出镜。用 `shot --expand recorded` 可以回看镜头当时实际绑定的各版卡片。

需要跨集沿用的关键补设，在工作区简记原稿已知什么、设计补了什么。基础卡不填派生用的 `reason`。后文给出不同的明确描写时，核对已有设计和受影响的镜头，再决定是否修订。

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
A=.agents/skills/asset-extraction/scripts/assets.py
python3 "$A" "$P" boards
python3 "$A" "$P" plan "$T/batch.json" > "$T/request.json"
bin/studio "$P" preview @"$T/request.json"
bin/studio "$P" submit @"$T/request.json"
python3 "$A" "$P" audit
```

| 查询 | 含义 |
|---|---|
| find 词、show 短名 | 名称与别名检索，直接派生、深度、组合使用者、来源摘录、版本差异 |
| why 短名 | 从内部笔记读取各次派生依据和对应资产版本。无记录时返回空列表 |
| resolve 短名 | 按依赖先后展开当前各卡描述、版本与引用用途，相同卡同版只展开一次 |
| resolve 短名 --version N | 从指定版本逐层读取原始绑定版本，同一对象的不同版本可以共存 |
| shot 集号 镜号 --expand recorded | 查看选用时的组合，current 则用当前各卡。镜头正文显示现稿，原始镜头版本号见 usedShotVersion |
| uses 短名 | 当前登记中直接使用该卡或其派生的镜头，按镜去重。--exact 限定直接选择该卡 |
| uses 短名 --related | 连同经组合引用的镜头，via 给出一条依赖路径。--role 筛选镜头所选卡的用途，不推定配件可见。可用 --episode 和 --summary 缩小输出 |
| audit | kinds 仅统计基础卡，variants 单列派生数。selections 统计逐镜用途条数。分集覆盖、孤立映射、未用资产、直连版本变化、需要查看的依赖路径、最大深度和组合引用数 |

review 只提示存在版本差异。复核时区分旧版依据、现行组合和直接出镜。旧镜头没有自动重绑，程序也不会改写上游。工具仅校验 plan 的业务结构，直接绕过它写入通用接口时，JSON Schema 和 CLI 负责通用校验，跨对象语义需再经 audit 核对。

## 外部改动

`audit` 的 `reviewShots` 按分镜和镜号列出已登记镜头的待核原因，`uses` 返回的单镜也带 `reasons`。已保存稿有三类统计。

| 原因 | 计数 | 核查内容 |
| --- | --- | --- |
| binding | directBindingShotCount | 使用记录绑定的镜头或元素版号已过期 |
| dependency | reviewShotCount | 选中的卡片或其上游派生、组合、取材关系有变化 |
| source | sourceChangedShotCount | 镜头指向的场次、画面、声音或字幕依据有变化 |

同一镜可有多种原因，`totalReviewShotCount` 按镜头去重。未登记的镜头看 `coverage.missing`。外部待同步的直接来源看 `pendingEdges`，沿派生和组合关系可达的范围看 `pendingReview` 与 `pendingReviewShotCount`。已保存和待同步的范围可能重叠。另查 `impact {"locate":true}`、`status` 和待处理文件。

已登记的每镜只有一个主空间。只听到已知角色在门外说话，画面仍位于室内时，`setting` 填室内 location 卡，用 `voice` 登记该角色。缺少依据时先留待确认。`plan` 检查登记规则并构造请求，项目格式和写入前提仍由 `preview` 与 `submit` 校验。`find` 不区分大小写。`uses --episode` 从 1 开始，已有集未使用返回 0，缺集会报错。查询空结果先核对顶层 `edition`。
