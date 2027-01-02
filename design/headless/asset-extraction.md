# 全局制作资产与逐镜选用 · V4

[资产提取与美术设计](../../.agents/skills/asset-extraction/SKILL.md) · [项目查询与登记](../../.agents/skills/story-project/references/assets.md) · [CLI 与 DocDB](asset-runtime.md) · [整卡操作手册](manual/asset-cards.md) · [角色素体与声音样本](media-assets.md)

先按简报、剧本或分镜提取需求，核对已有资产和版本。只提取时保留事实、缺口和待核项。需要设计时，同一个 Skill 先沿用或拟定一份**总体美术风格**，再按**角色、道具、场景**三类补齐缺失设计。风格记录默认画法和明确采用的分段、视角或媒介例外。具体形貌、用料、陈设等写在各自的卡片上。分镜用于确认某一镜选了哪些设定、各自处于什么状态。参见[同场设计示例](#同场设计示例)。

独立使用可直接交可读稿。以下操作用于受管作品，由管理方核对库内依据、保存和回读。只查时无需写锁。用 `bin/studio help asset` 查看操作，`bin/studio help asset uses` 查看单项参数。已知作品目录时也可用 `bin/studio "$P" asset` 和 `bin/studio "$P" asset uses --help`。

```sh
bin/studio "$P" asset overview
bin/studio "$P" asset find 长剑
bin/studio "$P" asset read stairs
bin/studio "$P" asset read youth --version 1
bin/studio "$P" asset uses 长剑 --related --count
bin/studio "$P" asset uses 长剑 --related --episode 2
bin/studio "$P" asset uses 长剑 --related --episode 2 --detail
bin/studio "$P" asset shot 2 17 --expand recorded
```

`asset` 是[本地业务命令](commands.md)。构建时嵌入[操作声明](../../cmd/studio/scripts/asset.json)，由[资产查询和计划生成](../../internal/asset/library.go)在同一进程调用 Studio 只读接口。每次查询固定保存号。

未设置 STUDIO_FORMAT 时查询默认返回紧凑 JSON，包含 `project`、`at`、`edition`、`pendingFiles` 和 `data`。其中 `at` 是本次读取的业务保存号。查询可加 `--format agent`，要保留同次 JSON 再加 `--json-out 项目外新文件`。只有 `plan` 直接返回编辑请求。预览和提交使用完整 JSON。通用 `assets`、HTTP 和 NDJSON 的操作集保持原样。

`asset read 短名` 一次返回一张设定卡。`data` 里有 `key` 和这张卡保存的全部字段。`id`、`version`、`hash`、`protected`、`refs` 与 `data` 同级。按短名、精确名称或别名读取，重名先查 `find` 再指定短名。`--version N` 读取这张卡的指定修订。需要原作摘录、直接关联时用 `show`，要连基础卡和部件一起读时用 `resolve`。

## 结构

| 项目内对象 | 正文 | 版本引用 |
|---|---|---|
| assets/art-style-v1/global.json | description 记录全作共用的美术风格 | 独立修订，设定卡和分镜无需逐个引用 |
| assets/element-v4/短名.json | name、kind、aliases、references，分组按类别填写，可选 origin、base | variant_of 指向唯一派生来源，component 指向每个组成资产，evidence 指向公开创作依据 |
| assets/shot-use-v4/s-稳定镜头ID.json | boardId、可选 detail | of_shot 指向镜头，其余按用途指向资产 |
| workspace/assets/derivations/短名-v版本.md | 选用该派生方案的简短依据 | about 指向同批次的派生版本，只在工作区可见 |

短名在项目的这一版资产库中唯一且稳定。名称与别名可重复。基础卡省略 base。派生卡只写相对 base 的差异。基础和派生都可以引用其他资产或造型，references 中每项给出 asset 短名、role 用途和可选的 note 局部说明。可多用途复用一个目标。公开 JSON 方便读取，CLI refs 保存对应版本。plan 自动同时生成二者。通过其他入口修改引用时也必须同步两处。展开依赖时检查正文与引用是否吻合。

本次新增资产只用角色 `character`、道具 `prop` 和场景 `location`。旧版特效和独立声音的卡片、选用和历史留在原目录。普通换装可派生人物，独立管理的衣服可用 prop。来源必须同类，组合可跨类。两类依赖一起校验缺失、自引或环，无固定派生层数。修订沿用短名并递增版本，多套并存的造型用不同短名。计划按依赖排序，同批引用指向本批提交后的版本。

总体美术风格用固定路径保存，不占用元素短名。第一次保存时由 plan 注册类型，未定时保留空缺。创作配置保留用户原始要求，采用的美术方案以资产库为准。改风格只修订这一份。用 `overview` 的 `data.style` 取风格全文，`data.styleInfo` 取版本信息，用 `bin/studio "$P" read '{"target":"assets/art-style-v1/global.json","version":1}'` 回看第一版。

### 分组文本

整张卡用 JSON，`profile`、`visual`、`voice` 和总体风格 `style` 各是一段文本。可按需给自然语言段落加行标签。在 JSON 字符串中用 `\n` 表示换行。行标签供人和模型阅读，按具体设计选择。程序只校验分组内容是非空文字，保留原有换行与顺序。默认整张读取，不需要猜测组内标签或逐行查询。

- `style` 写默认画法。若存在不同画法，注明适用范围和切换条件，例如回忆段用铅笔线，其他段落用平涂。可用具体物件举例。
- 角色至少写一个已知分组。`profile` 可写年龄、身份，`visual` 写可见特征，`voice` 写已确定的声音。无声角色和匿名来电都可保留未定项。造型可沿用基础卡声音。
- 道具和场景填写 `visual`，写能看见的材质、尺度或位置关系，不填 `voice`。交付前按实际委托核对需要的分组。
- 设定卡交付给美术与配音人员，生图提示词和模型参数留在下游。见[同场设计示例](#同场设计示例)。

每镜显式填写现场空间数组 `setting`。`visible` 表示现场可见，`screen` 表示屏内或画中画。用 `voice` 登记本镜实际发声的角色。用途可并存，同一主体可选择多个状态。detail 可保留镜内顺序、局部光态和连续性要求。镜头号改变不影响绑定。一个场景引用的布景不自动加入每镜出场清单。

## 提取步骤

先核对所选 `storyboard/2` 的 `shot-context`。`outline:true` 返回场次短名、全部已有画面段和实际声音。主空间按本镜所处位置判断，同名场可有不同布景。未写起幅仍须核对动作和落幅。`audio[].speaker` 提供发声线索，画外发言、对白提及或 `notes` 中“不要露出某人”均不能作为可见依据。复核 `durationOnly` 和 `speakerChange` 时分别核对改时长与换声，避免把版本过期直接判作换人。

普通镜头填写所处空间的 location 短名，双地分屏可并列多个现场空间。画面确无空间时显式填 `"setting":[]`，例如全黑来电。空间未核实时先不登记该镜，保留待核依据。plan 只准备请求，仍须用 Studio 的 preview 核验格式、引用和修订。

1. 由管理方独占写入。先核对 `brief`、`changes`、`asset overview`、`asset boards`、`asset audit`，检查 `edition`。用 `asset compare` 的画面、动作、声音、名单与登记差异作逐镜复核线索。同名场景候选不得自行合并。检出正式分镜，回看其依据版本的剧本、原著和双区笔记。对照上下镜和后续复现，避免提前揭露身份。有冲突先保留原稿，记录疑点。
2. **基础优先**。角色保留跨造型已确定的外貌或声音特征，场景保留空间结构，道具保留可辨识的外观。名称相同的不同物件可以分开。常规专属服装直接写在人物造型里。比如先在橱窗出现、后穿上身且要认出同一件的衣物，可以独立建为道具。
3. **派生沿用一个同类来源，只写差异，可选引用其他资产。** 服装、场景布置、道具配件都可以这样表达。基础卡和派生卡均可引用其他基础或派生卡，用 role 和可选 note 说明用途。能从基础直接完成时优先浅层派生。确实需继承已有复杂组合时可以继续派生。
4. 是否值得派生由你判断。考虑观众辨识、跨机位一致性、制作收益与维护成本。只出现一场也可能值得派生。临时动作、摆位、光线、持有关系或物品数量可留在当镜，不按镜数设阈值。新增派生时给一句可核对的创作理由，说明要固定什么，多级时说明为何选这个来源。直接使用无需理由。
5. 为每镜明确选用。区分现场可见、屏内出现、主空间和角色发声。预览若会意外改变绑定版本，先留该镜待核。同一主体可以以不同状态或用途出现。选用派生即可继承基础。组合中的配件只有当镜明确使用时才另列。用 detail 写必要的局部变化或状态先后，已有分镜表达充分时可省略。
6. 已核对的镜头可分集交回，也可按[批量登记](manual/asset-plan.md#只改卡和跨稿批量登记)用 assignments 合成一批，固定同一项目和保存号。按 plan、preview、submit、回读、audit 顺序保存，若只新增或改动工作区笔记，原读取位置仍可生成同一批次。创作数据变化后重读提示的对象并复核。手改保护、引用差异、缺失和间接影响分别检查，后续处理由人或 Agent 选择。只提出候选时停在预览。内部判断和未决事项留在项目工作区。

## Agent 交回

用 overview 返回的 project 和 at 替换占位。只定总体美术风格时，可在建好作品后单独交回以下批次。

```json
{
  "project":"项目ID","at":1,"requestId":"art-01",
  "style":"渲染方式：二维手绘平涂。\n线条表现：外轮廓用粗细有变化的墨线，内部线条在转折处断开。\n光影表现：每种底色配一档阴影，投影边缘清晰，高光用几笔短线点出。\n空间层次：近处笔触清楚，远处线条变淡、色块更简洁。"
}
```

有正式稿后用 catalog 返回的证据对象 ID，登记镜头另取 boards 返回的 board。下例中沈雁穿出行装说话，用造型卡登记画面，用角色基础卡登记发声。所有短名均须在本批或库内存在。基于正式记录建卡时用 `evidence` 列出可核实的对象。获准先做设定时用 `origin` 声明来源，原创设计填 `original`，委托指定填 `commission`。两者可与正式依据并用，不能引用内部笔记或泄露委托原文。引用只证明原稿实际写明的内容。原稿提到手电就可以设计它的外形，不能据此认定它会突然断电。只做设计提案时直接交付文字，不填批次，不编造出处。

```json
{
  "project":"项目ID","at":12,"requestId":"ep1-assets-01","board":"分镜根ID",
  "elements":[
    {
      "key":"yan","kind":"character","name":"沈雁",
      "profile":"性别：女",
      "visual":"身形姿态：身量修长，肩背挺直，习惯微抬下巴，看矮些的人时只垂眼。\n面部特征：额头宽，下颌收得尖，眼尾微微上挑。\n惯常神态：听到可疑之处，她常把左眉一扬，眉梢那颗小痣也跟着一动。",
      "voice":"音色：清亮圆润。\n音调：女声偏低。\n说话习惯：字头咬得实，尾音缓缓落下。\n情绪变化：越生气声音越轻，最后几个字之间各停半拍。",
      "evidence":["段落ID"]
    },
    {"key":"home","kind":"character","name":"沈雁·居家","base":"yan","visual":"衣着：米白色棉布交领寝衣，宽袖，腰间系同色布带。","reason":"匹配夜谈中反打的衣领和袖口。","evidence":["镜头ID"]},
    {"key":"tag","kind":"prop","name":"腰牌","visual":"外形：掌心大小的椭圆青铜牌。\n纹样：正面浮雕两只对飞的燕子。\n挂绳：顶端圆孔穿深棕编绳。","evidence":["段落ID"]},
    {"key":"trip","kind":"character","name":"沈雁·出行","base":"yan","visual":"发型：黑发高束。\n衣着：靛青窄袖长衫，黑色皮腰带，深褐布靴。","references":[{"asset":"tag","role":"信物","note":"佩在左腰"}],"reason":"追踪戏要认出同一套衣着和信物。","evidence":["镜头ID"]},
    {"key":"pier","kind":"location","name":"码头","visual":"空间布局：石岸沿河向北延伸，窄木栈桥从石阶底端向东伸入河面。\n桥面设计：灰褐木板铺到尽头，两边各立一根系船桩。","evidence":["场ID"]}
  ],
  "shots":{"m1":{"setting":["pier"],"visible":["trip"],"voice":["yan"],"detail":"中景只露出腰牌绳。"}}
}
```

- style、elements、shots 可分别提交，也可同批提交。修订风格时把 overview 返回的 `data.styleInfo.hash` 填到批次顶层的 `styleBaseHash`，用 `style` 交回完整文本。省略 style 保留原版。
- aliases 和 references 缺省为空数组。evidence 可用小说、章、段落、剧本、集、场、块、分镜根或镜头 ID。对照正式分镜实际采用的剧本版本，依据与现稿不符时先核对，避免把新版本误作证据。
- 新增派生或换 base 时填写 reason，工具在相同事务写入内部 Markdown。普通修订可选传新理由。理由本身不改变公开版本，补写笔记可单独用 CLI edit。查询内部依据用 why，命令从 workspace=both 的反向引用读取 about 笔记。
- 更新卡片时，从 `asset read` 的 `data` 开始，保留未改的组和行，顶层 `hash` 填到这张卡的 `baseHash`。根据 `refs` 里 `kind=evidence` 的 `target` 核对并填写 `evidence`。镜头用 `asset shot` 的 `data.hash` 作 `baseHash`，按整镜交回。重提会使用当前引用版本，先查明差异。未列的对象保持原样，完全相同的输入不生成编辑。人改保护沿用管理 CLI。
- 制作资产仅查写 V4（可显式指定 `--edition v4`）。不读取旧版卡片，不转换或删除旧目录。总体画风仍使用独立的 art-style-v1。

## 同场设计示例

原文只给出“主角是个在末日生存的普通青年”。假设正式分镜还写明他穿着蓝外套，拿着家用手电，身处旧居民楼的楼梯间。以下画法、长相、嗓音、衣物修补方式和环境细节均为设计补充。这里把“普通”落在他仍穿着日常衣服，把“生存”落在他怎样修东西。外套收不住的袖口和开裂的手电都还能凑合用。

### 总体美术风格

以下各组展示解析 JSON 后的文本，保留原有行序。读到每组末尾，再判断这张卡是否需要补充。

```text
渲染方式：三渲二。用三维形体保持透视和体积，着色接近二维平涂。
线条表现：外轮廓用略深于底色的细线勾出，内部只在遮挡和明显转折处落线。
光影表现：每种底色配一档阴影，明暗交界清晰，投影连成整块。
表面质感：高光收成几笔利落的亮色，省去细碎纹理。
空间层次：近处线条清楚，远处逐渐变细、变淡，明暗反差也随之减弱。
```

### 同一组资产换一种渲染方式

试用另一套方案时只替换 `style`，下方各张卡保持原样。

```text
渲染方式：写实三维渲染（PBR），以明度和色彩的变化区分轮廓。
光影表现：明暗沿曲面连续过渡，间接光保留暗部层次，接触处的阴影最深，向外逐渐散开。
表面质感：表面越光滑，高光越集中、边缘越清晰。细微起伏在掠射光下显现，正面受光时趋于柔和。
空间层次：远处的细节和色彩对比自然减弱。
```

### 人设卡 · 青年 `youth`

这是 `asset read youth` 返回的 `data` 示例。分组内的换行用 `\n` 保留。

```json
{
  "key": "youth",
  "kind": "character",
  "name": "青年",
  "profile": "性别：男\n年龄：22岁\n身份：末日里求生的普通城市青年",
  "visual": "身形姿态：瘦高个儿，窄肩往里扣，站着时头微微前倾。\n发型：黑色短发又粗又硬，左鬓角有一撮压不平，正好翘在向外支棱的左耳上方。\n脸型轮廓：圆脸，短下巴，脸颊上还留着一点婴儿肥。\n眉眼：两道浓眉到尾梢就耷拉下来，底下是一双深棕色的内双眼睛。\n整体气质：客气又警觉。打招呼时他总先收着下巴笑一下，嘴角还弯着，目光已经越过对方的肩头往后瞟。",
  "voice": "音色：细而亮，带一点鼻音。\n音调：偏高，稍一提嗓就有些尖。\n说话习惯：平时说话轻快，尾音收得很短。\n情绪变化：一紧张就结巴，开头那个字常常要重复两三遍，等说顺了，后半句又一口气冲出来。",
  "aliases": [],
  "references": []
}
```

#### 角色造型 · 青年穿蓝外套 `youth-blue`

从 `youth` 派生，沿用脸、身形和声音。造型卡的 `visual` 只写差异。

```text
上装：湖蓝色运动外套洗得有些发白，肩缝落在肩头外侧，袖子长了一截。两道细白滚边从领口沿袖缝走到手腕。
袖口：左袖口还箍得住，右边的松紧带已经失了弹性，用一截橘色鞋带扎紧，绳头掖在里面。
裤装与鞋：炭灰色直筒长裤的膝盖磨得发亮，裤脚搭在旧灰白跑鞋的鞋面上。
```

### 道具卡 · 家用手电 `torch`

`visual` 全文

```text
外形尺寸：长约十五厘米，筒身呈扁椭圆形，灯头比握柄宽一圈。
主体材质：深蓝色磨砂塑料，灯头外沿嵌着一圈乳白色塑料。
开关位置：握在手里时，拇指正好搭在灯头后方凸起的方形黑胶键上。
磨损痕迹：按键中央已经磨得发亮。
修补细节：灯圈下缘裂了条细缝，外面紧紧缠着两圈透明胶带，带尾翘起一个小角。
```

### 场景卡 · 楼梯间 `stairs`

`visual` 全文

```text
建筑风格：20世纪90年代中国老式单位住宅。
空间结构：封闭式双跑折返楼梯，两段楼梯之间是实体隔墙。在半层平台向左绕过墙角，才看得见上一段楼梯。
空间尺度：层高2.8米，梯段宽1.2米。
墙面设计：上半截为灰白色石灰墙面，浅绿色油漆墙裙跟着台阶一路升高。转角齐腰高处蹭掉了巴掌大的一片漆。
地面材质：灰色水磨石台阶，前沿磨得圆滑。
楼梯扶手：沿外墙安装的深墨绿色金属圆管扶手。
门窗设计：半层平台正对一扇高窄的钢框磨砂玻璃窗。
采光条件：自然光只照亮窗前几级台阶，楼层入口光线昏暗。
空间氛围：狭窄、陈旧、阴冷。
```

### 从设计到选用

假设第一镜青年按亮手电，轻声说“是我”。第二镜只见空平台，画外传来他的问话“三楼还有人吗？”

| 镜头 | 主空间 `setting` | 现场可见 `visible` | 角色发声 `voice` |
| --- | --- | --- | --- |
| 第一镜 | `stairs` | `youth-blue`、`torch` | `youth` |
| 第二镜 | `stairs` | 无 | `youth` |

手电开关状态留在第一镜。第二镜只登记青年发声，不推定青年或手电出镜。用 `shot --expand recorded` 可以回看镜头当时实际绑定的各版卡片。

需要跨集沿用的关键补设，在工作区简记原稿已知什么、设计补了什么。基础卡不填派生用的 `reason`。后文给出不同的明确描写时，核对已有设计和受影响的镜头，再决定是否修订。

## 后续生图如何使用设定

以下约定供以后接入适配器时使用。当前工具交付设定与选用记录。

以未来的 `h3-image-adapter` 为例，分镜先确认要画的角色与造型。下游让 LLM 结合**角色组成的视觉信息、总体美术风格和 H3 规则**写出一条可编辑的提示词。角色组成从基础人设逐层应用造型差异，再按引用用途和位置带入相关部件。例如沈雁的出行装包含佩在左腰的腰牌。青年的手电只是第一镜拿在手里的道具，单独做该造型的人设图时无需带上它。读取 `profile` 和 `visual` 全文，排除 `voice`、工作笔记和同镜其他对象。道具和场景同样按所选卡片及相关组成取材。

| 用户想改什么 | 修改位置 | 影响 |
|---|---|---|
| 青年的下巴应当更长 | 基础人设 `youth` | 查哪些造型和镜头要复核，保留原绑定 |
| 蓝外套右袖改用布条扎紧 | 造型 `youth-blue` | 其他造型沿用原样 |
| 整部作品从三渲二改用写实三维渲染 | 总体美术风格 | 单独修订风格版本，保留各卡 |
| 只想让这次生成时看清袖口 | 下游这条提示词 | 允许手动修改，保留全局设定 |

下游应记录生成时实际使用的卡片、风格及规则版本。上游修订后可以按新版重新生成一份候选，保留手动改过的稿件供比较和选择。只改提示词不回写设定。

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
bin/studio "$P" asset overview
bin/studio "$P" asset boards
bin/studio "$P" asset plan @"$T/batch.json" --format json > "$T/request.json"
bin/studio "$P" preview @"$T/request.json"
bin/studio "$P" submit @"$T/request.json"
bin/studio "$P" asset audit
```

| 查询 | 含义 |
|---|---|
| overview | 同一保存号下的总体美术风格 style 和角色 character、道具 prop、场景 location 三类目录。未定风格返回 null，派生归入原类 |
| read 短名 [--version N] | `data` 为单张完整设定卡，保留分组文本、派生来源和组成引用，省略来源摘录与反向关联 |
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

`review` 标出需复核制作影响的变化，原始引用变化另见 `referenceChanged`。复核时区分旧版依据、现行组合和直接出镜。旧镜头没有自动重绑，程序也不会改写上游。工具仅校验 plan 的业务结构，直接绕过它写入通用接口时，JSON Schema 和 CLI 负责通用校验，跨对象语义需再经 audit 核对。

交付逐镜用料时，将 `export` 的带索引预览交给 `asset audit --selection-file 预览.json`，反查同批稿件用 `asset uses 短名 --selection-file 预览.json`。按[逐稿结果](manual/assets.md#只核交付所选的稿)处理缺稿、漏登和待核项。选稿审计同时给出 `accuracy`，用 `asset compare --all --selection-file 预览.json` 对照已建人物、道具与直接登记，逐镜判断可见、屏内和发声。另用全库 audit 处理未使用卡与外部改动。

## 外部改动

`audit` 的 `reviewShots` 按分镜和镜号列出已登记镜头的待核原因，`uses --detail` 返回的单镜也带 `reasons`。已保存稿有三类统计。

| 原因 | 计数 | 核查内容 |
| --- | --- | --- |
| binding | directBindingShotCount | 绑定镜头的画面、发声者或直接选用的相关设计变化 |
| dependency | reviewShotCount | 上游派生、组合、取材或相关设计变化 |
| source | sourceChangedShotCount | 镜头指向的场次、画面、声音或字幕依据有变化 |

`impacts` 给出实际差异。只改别名、镜长、同一发声者的措辞，或只改静音画面所用角色的音色时，关联版本仍可查，分列于 `referenceOnlyShots`。单镜人工声音关联的改变记作 `audioLinks`，在该镜标记 `source`，不向整组地点使用者报告画面改变。独立音效字段改变记作 `sound`。`evidenceChanges` 按卡和依据列一次来源版本变化，适合先核对被多镜引用的同一条依据。`show` 和全库 `audit` 区分原始引用变化 `referenceChanged` 和需复核设计的 `review`。调整用料前仍要对照原版，工具不自动换版。

同一镜可有多种原因，`totalReviewShotCount` 按镜头去重。未登记的镜头看 `coverage.missing`。外部待同步的直接来源看 `pendingEdges`，沿派生和组合关系可达的范围看 `pendingReview` 与 `pendingReviewShotCount`。已保存和待同步的范围可能重叠。另查 `impact {"locate":true}`、`status` 和待处理文件。

只听到已知角色在门外说话，画面仍位于室内时，`setting` 填室内 location 卡，用 `voice` 登记该角色。缺少依据时先留待确认。`plan` 检查登记规则并构造请求，项目格式和写入前提仍由 `preview` 与 `submit` 校验。`find` 不区分大小写。`uses --episode` 从 1 开始，已有集未使用返回 0，缺集会报错。查询空结果先核对顶层 `edition`。
