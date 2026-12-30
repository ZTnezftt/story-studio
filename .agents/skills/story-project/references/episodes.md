# 逐集创作与复盘

每集从项目已保存的创作方案和记忆开始。新建项目先按[新作启动](creative.md#新作启动)保存配置，有原著时再导入并检出。已有项目先核对 handoff、已保存稿、双区变更和待同步文件。只读或试写不提交。

## 本集需要什么

在仓库根目录操作。P 是作品目录，T 是作品外已有的私有临时目录，`book.json` 是管理方保存的原始 checkout 回执。写入前持锁。先把本集计划和影响后文的事实保存到 `workspace/分集规划.md` 并回读。长篇先确定总集数、各阶段到哪一集、待补范围，再滚动细化近期几集。每次跨阶段核对剩余集数、未分配原文、缺集和重复取材。`handoff` 的 `planProgress` 显示编号覆盖、重复和缺口。配置中的“用户要求.集数”明确为正整数时才按总集数核查尾段。只有标题也计为已编号，已写稿另看 `draftProgress`。

```text
# 第01集 交钥匙。取材 1–11 段，以甲收下钥匙收尾
@约束 3,6 第 1 集末钥匙交给甲。第 3 集核对交接，第 6 集核对谁能进门
# 第02集 发现门上有新划痕。取材 12–22 段
```

- 行首用“第数字集”，可加 Markdown 标题或列表符。取到下一个集标题前。标题前的总纲不会自动进入单集。`@约束 3,6` 只在第 3、6 集带出，`3-6` 表示连续四集，`*` 每集都带出。写明事实、出处、范围，计划或推测要标清。约束按整份规划解析，所在行不限适用集。
- 采用的方案或人物设定用 `--note workspace/人物.md`，可重复。只供阅读用 `--reference workspace/备选.md`，这份材料不因本次阅读进入提交依赖。笔记里的路径不会自动打开。自动带出的相关笔记、手改、候选每类只列前八项，笔记最多摘 120 字。按提示补查，不要把样本数当总数。无编号的自由规划才需按已核对的 `--plan-lines 首行 末行` 截取，省略会读取整份。编号缺失、重复或传了错行时先核对规划。
- 原著用全书从 1 开始的段序或章序。查锚点可用 `search` 的 `kind=paragraph`、`root=原著ID` 和原检出 `at`，看 `location.paragraphNumber`。`--paragraphs 1-3,7` 允许不连续取材，整章用 `--chapters`。

## 连续新稿

所有剧本共用同一条命令。默认加载配置、本集规划、跨集约束和上集结尾。以下例子假定人物设定已经保存。无需其他记忆时省略 `--note`。仅参考的内容后来决定采用时，重新取本集上下文，将该路径放到 `--note`。

```sh
FLOW=.agents/skills/story-project/scripts/episode.py
python3 -B "$FLOW" "$P" context 1 --note workspace/人物.md --out "$T/c01.json"
```

先消化原著，把改编取舍与原始出处写入计划或记忆。需要核对章段时可给 context 增加检出文件和选区，例如 `context "$T/book.json" 1 --paragraphs 1-11`。只对确需追溯的直接取材填 `from`，其余省略或填空数组。读过小说但未直引时，草稿不绑定小说。

每次 context 和 save 的 `--out` 都要指定项目外的新文件，保留前一次回执。核对原文、规划、人工修改和未决事项。由剧本创作方写本集，`01.json` 仅含一个 episode 对象，保留全剧唯一的集、场、块 key 和实际取材 from。管理方确认允许新建本集内部草稿后执行。

```sh
python3 -B "$FLOW" "$P" save "$T/c01.json" "$T/01.json" --request-id draft-01 --out "$T/v01.json"
```

默认每份采用的记忆作用于整集。可在上面的 save 命令追加 `--cite s1 workspace/人物.md` 将范围限定到场次 s1，或指定某个内容块的短名。可重复指定多个短名，必须属于本集。修订沿用原范围，传新范围会替换这份记忆的旧范围。改为整集时用本集短名。笔记路径和范围只存入私有草稿，勿将内部设定放进公开 noteRefs。

save 校验规划、采用的记忆和直引出处，核对单项预览后提交。再查回执，按保存号回读并比对完整 JSON 字符串、引用和版本，核对现行稿。只显示核验结果与库内整集正文。△ 表示动作，〔〕标声音来源，（）标语气。逐项复盘人物、物件、节奏、改编新增和结尾。发现问题先处理。程序无法替代这一步。

同一对话刚读完上集时可用 `--seen` 传上集核验文件，只省略没变的配置、指定笔记和已读上集结尾。换人、恢复或上下文压缩后省略该参数。本集内容和适用的跨集约束每次都显示。别集改动后按集号重新定位。若有诊断、待同步、候选或人工改动，用 status、episode-context、changes 和原稿核对。这里的 `--after` 只筛相关人工变化，不推进项目读取位置。

```sh
python3 -B "$FLOW" "$P" context 2 --seen "$T/v01.json" --out "$T/c02.json"
```

## 中断、补读与修订

先看 `handoff` 的 `draftProgress`。`firstMissing` 是按路径找到的第一个缺号，`review` 列需要重核的草稿，截断时按集查 `episode-context`。若一集的 `from` 超出选区，先区分短名不存在和未选。只补读有权查阅的缺段，核实引用文字，按原范围和确认新增的段落重取 context。保留旧卡和原草稿，避免用全书跳过检查。

复盘草稿用 `read --number 1 --keys` 看版本、原笔记路径、选区和每块的来源。加 `--sources` 对照原本的段落摘录，按首次引用列出，最多 100 段、每段 160 字。标明 stale、pending 或 truncated 时回到原检出核查。段号合法仍可能指错原文。确认要修订或核实依据后沿用原文时，context 与 save 同时指明原草稿版本。仍用原笔记就带 `--note`，明确放弃某份原笔记才用 `--drop-note 路径`。核对旧稿、手改和新依据后再写，保留历史。已采用稿另用 `read --target 单集ID` 和原检出修订。

```sh
python3 -B "$FLOW" "$P" context 1 --revise 1 --note workspace/人物.md --out "$T/c01-v2.json"
python3 -B "$FLOW" "$P" save "$T/c01-v2.json" "$T/01-v2.json" --revise 1 --request-id draft-01-v2 --out "$T/v01-v2.json"
```

发生中断先查 receipt，同一请求号和原稿重跑只核对原保存，不覆盖。核验文件仅供当前管理方临时使用，不能替代库内草稿、取材依据或创作判断。

定长项目可给 save 和 read 加 `--target-ms 60000 --chars-per-second 4`。这里的 60 秒和每秒 4 字仅为示例，按委托和试读结果填写，两项可独立省略。read 会显示剧本对白和旁白字数。已采用单集只有一份分镜时还会核对该稿的实际音轨片段，多稿请指定 `--board 分镜ID`。若分镜仍用旧剧本，分别看现行剧本与旧依据下的估时，再决定是否换版。

```sh
python3 -B "$FLOW" "$P" read --target 单集ID --board 分镜ID --target-ms 60000 --chars-per-second 4
```

## 查创作依据与修改影响

```sh
python3 -B "$FLOW" "$P" read --number 1 --sources
python3 -B "$FLOW" "$P" read --target 已采用集ID --sources
bin/studio "$P" episode-context '{"memory":"workspace/人物.md","limit":20}'
```

回读展示当时的规划和采用记忆的版本、范围及节选。反查按 `nextOffset` 传回 `offset` 翻页，核对每页保存号一致。分开看草稿和已采用稿，`needsReview` 表示对应依据需要复核。关联分镜仅供定位，逐镜核对后再决定是否修订。

## 汇总与采用

没有任何原文直引时，汇总不传小说文件，提交也省略 `basisFile`。下面以两集为例。先审查汇总包，确认采用后再提交。

```sh
python3 -B "$FLOW" "$P" assemble --count 2 --title "剧名" --record workspace/汇总-1.md --out "$T/script.json"
bin/studio "$P" submit "{\"productFile\":\"$T/script.json\",\"mode\":\"create\",\"requestId\":\"script-take-1\"}"
```

若有内容块填了非空 `from`，汇总传同一份原检出，提交时用对应 `basisFile`。示例按第 1 至 60 集读取，检查缺集、短名、选区和来源。汇总包用一份新的内部记录绑定草稿、配置、规划及有关笔记的实际版本。若缺少依据或依据变化，按最早受影响的集开始逐集核对。只变动其他编号段落不会让本集失效。命令只生成标准包并预览，审查后按[整稿交回](creative.md#交回单份新稿及其笔记)和实际授权选择 create 或 candidate。若输入来自不同检出、需要保留旧依据或已有草稿待修订，先核对差异，按[恢复流程](creative.md#分阶段保存与恢复)处理。

```sh
python3 -B "$FLOW" "$P" assemble "$T/book.json" --count 60 --title "剧名" --record workspace/汇总-1.md --out "$T/script.json"
```

按版本修订可增加或移除直接取材，原稿与原有出处留在历史中。离线 prepare.py 仅做格式转换，逐集保存和汇总使用上面的项目流程。
