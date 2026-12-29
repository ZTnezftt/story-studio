# 逐集改编与复盘

适用于同一小说原始检出的连续新稿。新建项目先按[新作启动](creative.md#新作启动)保存配置、导入并检出原著。已有项目先核对 handoff、已保存稿、双区变更和待同步文件。只读或试写不提交。

由持锁管理方在仓库根目录运行。P 指向项目，T 是项目外的私有临时目录，book.json 存放原始 checkout 回执，配置和分集规划已保存。所有作品操作都通过 `bin/studio`。示例假定第一集计划在第 2 至 3 行，取材为全书第 1 至 11 段。按实际范围替换，可改用 `--chapters`。行号未知时先定位规划，省略 `--plan-lines` 会读完整规划。必要的跨集笔记用 `--note 路径` 逐份指定，每轮都传仍需跟踪的笔记。

```sh
FLOW=.agents/skills/story-project/scripts/episode.py
python3 -B "$FLOW" "$P" context "$T/book.json" 1 --plan-lines 2 3 --paragraphs 1-11 --out "$T/c01.json"
```

每次 context 和 save 的 `--out` 都要指定项目外的新文件，保留前一次回执。核对原文、规划、人工修改和未决事项。由剧本创作方写本集，`01.json` 仅含一个 episode 对象，保留全剧唯一的集、场、块 key 和实际取材 from。管理方确认允许新建本集内部草稿后执行。

```sh
python3 -B "$FLOW" "$P" save "$T/c01.json" "$T/01.json" --request-id draft-01 --out "$T/v01.json"
```

save 校验检出、选区和已读依据，核对单项预览后提交。再查回执，按保存号回读并比对完整 JSON 字符串、引用和版本，核对现行稿。只显示核验结果与库内整集正文。行首 + 表示未附原文，△ 表示动作，〔〕标声音来源，（）标语气。逐项复盘人物、物件、节奏、改编新增和结尾。发现问题先处理。程序无法替代这一步。

同一对话刚读完上集时可用 `--seen` 传上集核验文件，只省略没变的配置、指定笔记和已读上集结尾。换人、恢复或上下文压缩后省略该参数。规划版本变化要重核选区和行号。若有诊断、待同步、候选或人工改动，用 status、episode-context、changes 和原稿核对。这里的 `--after` 只筛相关人工变化，不推进项目读取位置。

```sh
python3 -B "$FLOW" "$P" context "$T/book.json" 2 --plan-lines 4 5 --paragraphs 12-22 --seen "$T/v01.json" --out "$T/c02.json"
```

复盘已有稿用 `read --number 1`，已采用稿用 `read --target 单集ID`。定位加 `--keys`，修订用原始 read 或 checkout。save 只新建。发生中断先查 receipt，同一请求号和原稿重跑只核对原保存，不覆盖。核验文件仅供当前管理方临时使用，不能替代库内草稿、取材依据或创作判断。

定长项目可给 save 和 read 加 `--target-ms 60000 --chars-per-second 4`。这里的 60 秒和每秒 4 字仅为示例，按委托和试读结果填写，两项可独立省略。read 会显示剧本对白和旁白字数。已采用单集只有一份分镜时还会核对该稿的实际音轨片段，多稿请指定 `--board 分镜ID`。若分镜仍用旧剧本，分别看现行剧本与旧依据下的估时，再决定是否换版。

```sh
python3 -B "$FLOW" "$P" read --target 单集ID --board 分镜ID --target-ms 60000 --chars-per-second 4
```

整部逐集核对后用原检出汇总。示例按第 1 至 60 集读取，检查缺集、短名、选区和来源。汇总包用一份新的内部记录绑定每集实际使用的版本和哈希。命令只生成标准包并预览，审查后按[整稿交回](creative.md#交回单份新稿及其笔记)和实际授权选择 create 或 candidate。若输入来自不同检出、需要保留旧依据或已有草稿待修订，先核对差异，按[恢复流程](creative.md#分阶段保存与恢复)处理。

```sh
python3 -B "$FLOW" "$P" assemble "$T/book.json" --count 60 --title "剧名" --record workspace/汇总-1.md --out "$T/script.json"
```

要单独检查新建请求可用 `prepare.py 检出文件 单集文件 新请求文件 --draft-request 1 --request-id draft-01 --chapters 1`，再逐步 preview、submit、read。已有稿必须按原 base 和 baseHash 修订。
