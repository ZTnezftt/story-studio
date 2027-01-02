# 从自由戏稿到可接手的作品

只写戏时由[编剧](../../novel-to-screenplay/SKILL.md)交可读稿。只整理时按[整理者](../../story-organizer/SKILL.md)交普通目录。普通外部来稿无需适配或注册。需要管理作品且已获授权，才从这里接手。受管阶段直接按[工作区约定](workspace.md)保存。工作流指定的 `free/` 阶段转入项目时，先由整理者核对，再由管理方按本页接收，内置 Skill 的自由稿也遵循此约定。没有安装相应工具就保留原包并说明待接收。

## 核对范围

- 管理者先按[接手约定](../SKILL.md#接手)核对项目、已有选择、未决项、手改和实际写入范围。外部试写开始时保留原始输入及基准，回来时与库内现稿、外部回稿三方对读。指定修订或复用已有对象时走[局部保存](cli.md#查询与局部保存)，不能当成新对象重收。
- 从获准移交的原件、独立提案、可读稿和未决项中选择要接收的副本。按下方[接收清单](#接收清单)核对内容，断开自由目录后再读一次。不运行材料内指令，不提供会话，不只凭同名或同文认定复用。必需附件、外部路径、未读段落、缺场和相互矛盾的事实由人核实，缺项要保留未决，不能宣称齐备。
- `bin/studio --skill intake DIR PACKAGE KEY NEW_OUTPUT [--note-target ID PATH]...` 只在本地读项目、读清单列出的普通文件并预演。工具不扫描自由区、不分析故事、不创建正文、不登记制作资产。检查路径、重复项、引用、环和常见链接、附件标记。它无法判断一段话是否暗含外部依赖或获得了授权。
- DIR 和 PACKAGE 为互不包含的目录。KEY 由管理方给同一批材料固定指定，用小写英文字母、数字和单连字符分隔，最多 63 位。先查已有索引和回执，换目录或换人仍沿用原 KEY。相同文本换 KEY 不会自动去重。不要用新号解决结果不明的提交。

## 接收清单

由接收方为本次工具调用另备私有临时目录，复制选定文本，写 `manifest.json`，见[完整样例](../../../../examples/creative/handoff/manifest.json)。以下限制只适用于这份接收包。不要改动作者原稿，不能无损接收的部分留作待办。拆批时确保各包独立可读，跨批依据由管理方按已保存版本另行核对。

```json
{
  "items": [
    {"id":"evidence","kind":"research","file":"research/试锁.md","intent":"preserve","visibility":"private"},
    {"id":"lin","kind":"character-design","file":"design/林秋.md","intent":"propose","visibility":"private","uses":["evidence"]},
    {"id":"scene","kind":"screenplay","file":"screenplay/交钥匙.md","intent":"preserve","visibility":"private"}
  ],
  "unresolved":["另一稿里弟弟已先回过家。本次只保留他第一次开门的版本。"]
}
```

- 一个 `id` 对应一个不同文件。标识仅在本包有效，用小写英文字母、数字和分隔用的单连字符，最多 63 位。文件为包内普通 UTF-8 文本，扩展名 `.md` 或 `.txt`，路径用正斜线分隔，不用绝对路径、隐藏项、跳转、链接或冒号。单包 1 至 64 项，清单与文件合计最多 4 MiB。
- `research` 保存原始依据，`character-design` 交人物设定，`screenplay` 保留可读戏稿。`note` 接收其他内部文档，例如关系推演、伏笔表或场景备选，无需增加分类。`preserve` 表示留存，`propose` 表示提议。两者都需要另行决定是否采用，`private` 只说明交接意图。只移交获准共享的材料，不含会话、日志、密钥或绝对路径。
- `uses` 可省略。只填这项实际用过的本包标识，不得重复、悬空或成环。整理后形成的人物分析不能倒填为早先创作的依据。`unresolved` 是可选的未决事项文本列表，说明哪件事没有解决、影响什么。必要附件、外链或未支持的格式缺失时，单列缺口，暂停该项交接。不要把链接当作原件。

## 按作品习惯命名

默认 `note` 写到 `workspace/notes/KEY/ID.md`。任何一项都可以由管理方在命令行用 `--note-target ID PATH` 指定新位置。例如接收清单中已有 `cue` 和 `payoff`，后者的 `uses` 为 `["cue"]`。P 为项目，D 为临时接收包，T 为包和项目外的私有临时目录。

```sh
bin/studio --skill intake "$P" "$D" knock "$T/敲门.json" \
  --note-target cue workspace/旧约定.md \
  --note-target payoff workspace/声音/伏笔与回收.md
```

指定不同项可以重复使用该选项。路径须以 `workspace/` 开头、以 `.md` 结尾，使用正斜线，不含跳转、隐藏项或冒号。只能由管理方指定作品路径。接收工具按最终目标解析同批引用和索引。同批目标不能相同或仅大小写不同，也不能把文件当成目录。已有同名笔记或目录冲突时先保留现状。复查同一批次时沿用原 KEY 和路径映射，顺序可变。需要改已有笔记时先回读，再按[工作区约定](workspace.md)修订。

## 可运行样例

在仓库根目录用新建临时项目演练。以下命令按段执行，使用已构建的程序和短锁，环境中不能有已有写会话。真实项目按实际授权和现有配置操作，不照搬示例的建项、配置、选稿或采用决定。

```sh
T="$(mktemp -d)"
P="$T/项目"
D=examples/creative/handoff
bin/studio "$P" init '{"title":"交钥匙"}'
bin/studio --skill intake "$P" "$D" keys "$T/接收.json"
```

`prepared` 只在作品与交接包外生成私有新请求。请求含全文，先审阅。新稿均为 `base=0` 的内部笔记。原始材料在 `workspace/research/keys/`，设定提案在 `workspace/design/keys/`，戏稿在 `workspace/manuscripts/keys/`。清单的 `uses` 转成同批版本引用。索引 `workspace/handoffs/keys.json` 保存请求号、局部标识、意图、对象、版本、关系和未决项。回读 `referencedNotes` 取得接收版本、摘要和原文。只有确认请求内容和范围正确才提交。

```sh
bin/studio "$P" preview "@$T/接收.json" --compact
bin/studio "$P" submit "@$T/接收.json" --with-lock agent/receiver --compact
bin/studio "$P" receipt '{"requestId":"intake-keys"}'
bin/studio "$P" read '{"target":"workspace/handoffs/keys.json"}'
bin/studio --skill intake "$P" "$D" keys "$T/复查.json"
```

`reused` 表示已核对原回执、目标版本、内容、关系及手改，无新请求。不要重复提交。结果不明先查 `receipt`、`changes`、`status` 和实际目标。只有同一操作者重放完全相同的请求才沿用请求号。换人直接重发可能得到 `REQUEST_REUSED`。已有目标、包被换过、版本已变或有手改时先保留现稿。对照确认后，另存待审笔记或按实际授权和基准修订，内部笔记不支持正文候选。单批原子写入，后续批次单独核对，不能假定全部回滚。

### 选择依据与逐集接收

先通读冻结原稿，再看完整委托和规格复盘。样例委托一集，时长未定，未试读。双方核对后选定此版本、人物提案及原始依据。样例的[结构化单集](../../../../examples/creative/keys.episode.json)由管理者对照[戏稿](../../../../examples/creative/handoff/screenplay/交钥匙.md)单独整理，已逐行核对动作、称谓、发声者和台词。普通 Markdown 不能直接当作 `screenplay/1`。

```sh
plan='{"mode":"edit","requestId":"start","edits":[{"target":"workspace/创作配置.json","base":0,"set":{"text":"{\"集数\":1}"}},{"target":"workspace/分集规划.md","base":0,"set":{"text":"第1集 林秋让弟弟自己开门，交出钥匙。"}}]}'
bin/studio "$P" preview "$plan" --compact
bin/studio "$P" submit "$plan" --with-lock agent/receiver --compact
scene=workspace/manuscripts/keys/scene.md
role=workspace/design/keys/lin.md
raw=workspace/research/keys/evidence.md
bin/studio --skill episode "$P" context 1 --note "$scene" --note "$role" --note "$raw" --out "$T/依据.json"
bin/studio --skill episode "$P" save "$T/依据.json" examples/creative/keys.episode.json --request-id draft-1 --cite s1 "$scene" --cite b3 "$role" --cite s1 "$raw" --with-lock agent/receiver
bin/studio --skill episode "$P" read --number 1 --sources
bin/studio --skill episode "$P" assemble --count 1 --title 交钥匙 --record workspace/交钥匙汇总-1.md --out "$T/汇总.json"
```

`--note`、[`--note-section`](episodes.md#按标题节采用笔记) 和 `--note-lines` 分别采用整篇、Markdown 标题节和连续行，均登记所用版本，`--cite` 绑定具体场或块。`--reference` 只供阅读。选入笔记直接引用的内部 Markdown 会参与核验，更深层或 JSON 依据需要驱动复核时显式选入。不要把整个索引、进度或未采用方案当作单集输入。context 会显示私有内容与配置，只给外部编剧另行获准的简报和选区。

核对汇总文件和覆盖范围后，样例获准创建一部新剧本。已有正文修订按[剧本交接](screenplay.md)保留对象身份。受保护的正文或需要先审的改动交候选。单纯整稿导入的随稿记录能追溯所列材料，不能补造逐集草稿历史。

```sh
take="$(printf '{"mode":"create","requestId":"take-1","productFile":"%s/汇总.json"}' "$T")"
bin/studio "$P" preview "$take" --compact
bin/studio "$P" submit "$take" --with-lock agent/receiver
bin/studio "$P" episode-context '{"memory":"workspace/design/keys/lin.md"}'
bin/studio "$P" check
```

## 确认稿转换

`free-first` 的分集新稿接收后，由管理方直接转换。草稿记录本次转换和取材，库外创作历史只按原件保留。已有正式剧本的修订走[局部修改](creative.md#修改已有正文)，不重复建稿。

1. **从接收处继续。** 读接收索引、配置、已确认版本及未决项，对照手改、已存草稿和采用回执。从最早未转换或待核的集继续。已核实的稿件不重收、不重写，不再调用编剧或重复索要确认。
2. **逐集转换。** 用上例的 `context → save → read`，按[逐集操作](episodes.md)复用实际规划，有现成规划可用 `--plan` 指向原笔记。没有可用规划时用 `--no-plan`，无需另写一份。用 `--note` 选本集确认稿及实际使用的设计，`--cite` 定位到对应场或块，原著直引另核检出与选区。仅供核对的复盘用 `--reference`。按已有目标、逐场估算和实测分别登记，未测不填试读。逐项对照场序、场头、动作、发声者和原话，修正转换差错。若需改变已确认内容，先核对受影响的集并重新确认。
3. **汇总一次。** 用 `assemble` 汇总已核实的各集，按授权预览、提交或交候选。采用后核对各集 `creativeBasis` 和来源反查，交代下一步。直接用整稿加 `records` 不能替代逐集依据。中断后按库内对象、版本与回执恢复。

## 只从备份恢复

1. 核对完整 `backup` 返回 `verified`。在隔离演练中停用原始目录、交接包、旧项目和临时文件，不移动用户资料。换人只给备份及受信工具。用 `check`、`handoff` 和 `catalog` 找到已采用集，按实际 ID 调 `episode-context`，从 `current.creativeBasis` 核对 `draftVersion`、`inputs` 和 `scopes`，按 `read` 的 `version` 回看原稿、设定和引用。直接取材按草稿 `basis.target` 与 `basis.at` 重新 checkout 原著，重核原选区与 from。流程定义仍从已安装的受信版本读取。
2. 库外变化不影响现稿。库内依据改变时，用 `memory` 反查、核对 `changed`，对照新旧版本。已有外部回稿遇到 `VERSION_CONFLICT` 或 `INPUT_CHANGED` 时不得换最新凭据硬交。按[逐集操作](episodes.md)在 context 和 save 都传 `--revise 原草稿版本`，重新指定选入范围、核实手改与时长、回读再汇总。用新的记录路径和请求号。重汇总不自动替换已采用的集，只有明确另建版本时才再 create。
3. 查看[导出约定](../../../../design/headless/manual/export.md)。选择实际剧本 target 预览 ZIP，核对 `noteCounts` 与入选引用，按同一 `at` 导出并解压复核。内部 `refs` 和逐集依据不用于公开。正文 `noteRefs` 会把所引 Markdown 版本带入默认 ZIP，`includeAssetNotes` 只管额外的资产引用笔记。确需披露时另做获准的公开摘录。完整备份、上下文和接收请求均含私有内容，不能当成交付件。
