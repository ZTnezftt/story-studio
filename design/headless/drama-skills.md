# Drama Skills 调研与 StoryStudio 适配

本次采用 [zenstory-ai/drama-skills](https://github.com/zenstory-ai/drama-skills/tree/590755059d9d0d32c05a06effdabe6a25adc5869) 的 `590755059d9d0d32c05a06effdabe6a25adc5869` 版本。原仓库采用 [MIT 许可](https://github.com/zenstory-ai/drama-skills/blob/590755059d9d0d32c05a06effdabe6a25adc5869/LICENSE)。项目保留[版权声明和完整许可](../../third_party/drama-skills/LICENSE)。下述两套 Skill 按 StoryStudio 的项目结构重新编写，运行时无需上游仓库、插件或联网服务。

## 抽取范围

| 读过的上游方法 | 在本项目中怎么做 |
| --- | --- |
| [开发](https://github.com/zenstory-ai/drama-skills/blob/590755059d9d0d32c05a06effdabe6a25adc5869/skills/short-drama-develop/SKILL.md) · [原著改编](https://github.com/zenstory-ai/drama-skills/blob/590755059d9d0d32c05a06effdabe6a25adc5869/skills/short-drama-develop/references/adaptation-craft.md) · [分集组织](https://github.com/zenstory-ai/drama-skills/blob/590755059d9d0d32c05a06effdabe6a25adc5869/skills/short-drama-develop/references/episode-architecture.md) | 先找到人物选择和后果，再确定选区、集尾与下一集的起点。检查删并后谁还能提供关键证据。保留原著事实、改编新增和待证疑点的区别 |
| [编剧](https://github.com/zenstory-ai/drama-skills/blob/590755059d9d0d32c05a06effdabe6a25adc5869/skills/short-drama-write/SKILL.md) · [场次](https://github.com/zenstory-ai/drama-skills/blob/590755059d9d0d32c05a06effdabe6a25adc5869/skills/short-drama-write/references/script-craft.md) · [对白](https://github.com/zenstory-ai/drama-skills/blob/590755059d9d0d32c05a06effdabe6a25adc5869/skills/short-drama-write/references/dialogue-craft.md) | 同一位编剧把改编方案写成能表演的动作和能听懂的对白。用角色行动、信息差和物件推进冲突，按实际取材关联原段落 |
| [分镜](https://github.com/zenstory-ai/drama-skills/blob/590755059d9d0d32c05a06effdabe6a25adc5869/skills/short-drama-storyboard/SKILL.md) · [镜头](https://github.com/zenstory-ai/drama-skills/blob/590755059d9d0d32c05a06effdabe6a25adc5869/skills/short-drama-storyboard/references/shot-craft.md) · [调度](https://github.com/zenstory-ai/drama-skills/blob/590755059d9d0d32c05a06effdabe6a25adc5869/skills/short-drama-storyboard/references/blocking-playbooks.md) | 按观众看到的变化拆镜。设计站位、首尾动作、切点和时长。原句可跨镜，字幕与音轨各自核对，记录影响下一镜的状态 |

上游将开发、编剧和导演分开。仓库随附 [novel-to-screenplay](../../.agents/skills/novel-to-screenplay/SKILL.md) 和 [screenplay-to-storyboard](../../.agents/skills/screenplay-to-storyboard/SKILL.md) 作为没有外接编剧或导演时的内置实现。自有方法用 [studio-adapter](../../.agents/skills/studio-adapter/SKILL.md) 一次性接入。项目按[交付物选择创作者](../../.agents/skills/story-project/references/creative.md#选择与保存)。同一个编剧可以自由组合多种技巧。项目自己的决定、原稿与版本随作品保留。

未移植上游的项目目录、独立进度表、模型接入和图像视频生产环节。分集可以跨章，集长按作品需要决定。外部 Skill 仍可以提交原生的 [screenplay/1 和 storyboard/1](formats.md)。

## 一次创作只输出一种正文

项目管理方根据委托选择一个创作 Skill。剧本和分镜各自负责本类正文的新增与修订。只有在需要两类正文时才安排两次调用。两次可以由同一位 Agent 完成，也可以由 A 写剧本、B 接手拆镜。只有 A 释放独占权后 B 才能领取。

两次调用通过项目里已采用的剧本和相关记录交接。分镜设计从重新检出剧本之后开始。不能预制共用稿再拆成两份，也不能在修订分镜时顺手提交剧本修改。发现跨类型影响时可以记录判断，是否另开创作任务由用户授权和实际需求决定。

## 一次任务怎样交接

1. 项目管理 Agent 领取写会话，核对 brief、待同步文件、已有版本和用户批注。只给创作方选中的小说或剧本和必要约束，保管原 checkout。长任务在锁到期前续期。
2. 小说改编先明确已阅读范围。多集任务确定分集落点后，管理方先存内部 Markdown。编剧逐集交回可续写的草稿，管理方按[分阶段保存与恢复](../../.agents/skills/story-project/references/creative.md#分阶段保存与恢复)主动提交。from 记录输入段落短名。准备工具将其转为 adapted_from。未直引原文的块计入 unlinkedBlocks。剧本创作依据按项目内保存的规划和记忆独立核对。
3. 管理者审阅草稿和笔记，预览后提交。正式回执的 keys 指向刚生成的集、场和内容块。候选需单独采用，临时对象不可当作下一步的输入。
4. 仅当需要分镜时，结束编剧调用并从已采用的单集重新 checkout。通过 refs 配合 workspace=both 找改编记录，再用 read 读正文和版本。导演用当前集里的 key 排镜。管理者可将影响本次拆镜的笔记作为 uses 加入分镜记录。
5. 分镜按集提交，回读核对本集计划时长和引用。用户需要文档时才转换交付格式。任务结束时检查 pendingFiles 并释放会话。下一位 Agent 从项目恢复上下文。

[可执行步骤](../../.agents/skills/story-project/references/creative.md) · [草稿准备工具](../../.agents/skills/story-project/scripts/prepare.py) · [剧本草稿](../../examples/creative/script.draft.json) · [分镜草稿](../../examples/creative/board.draft.json)

## 内容和内部记录如何分开

准备工具只做本地转换与一致性检查。用 `--format screenplay/1` 或 `--format storyboard/1` 核对目标格式，省略时从检出类型推断。提供稿件的 Skill 名称不参与校验。工具能发现混合草稿，无法根据两份独立文件判断 Agent 的实际创作顺序。它消费一份完整 checkout 和人或 Agent 写好的草稿。使用 --chapters 或 --paragraphs 可以只交给创作方选中的材料。该选区不改变底层范围凭据，小说仍按整本核对，选区以外的内容变动也可能要求重新检出。

| 交回包字段 | 用途 |
| --- | --- |
| product | 标准剧本或分镜，可单独导出。起幅、动作、落幅在镜头顶层。目的与连续性信息可放在公开 extra 中 |
| links | 可选。把本次剧本的内容块精确关联到原文段落。镜头则使用原生 scene、sources、audio 和 subtitles |
| sourceBasis | 准备工具记录的输入凭据。CLI 将它和管理者提供的 basisFile 对比，用于发现拿错项目、集或版本。仍需管理者核对实际创作内容 |
| records | 可选。仅允许新增 workspace/ 下的 Markdown。每篇带 path 和 text，可用 sources、outputs 关联本次输入和产物，用 uses 指向实际读过的旧对象及其 version、hash |

同一批新稿与记录一起登记。已有笔记走带 base 与 baseHash 的 edit。来源不存在、笔记路径已占用或复用的对象已变化都会使本批失败。候选只保存拟议内容，采用时重查依据，拒绝不发布笔记。默认的 proposal 隐藏附带记录，管理方用 workspace=both 审核。工作区区分展示范围。持有本地文件、CLI 和数据库访问权限的人仍可主动读取内部资料。

## 核对一个具体镜头

以测试草稿为例，镜 1 引用前七个字符，镜 2 接后六个字符。两镜引用同一条对白，起止为 `[0,7]` 和 `[7,13]`。以后如果改了这句话，查询该块的使用者可直接找到两个镜头。

准备工具校验同一原句的片段按 Unicode 码点计数、顺序完整、没有重叠。整块不拍需在 omit 写理由，说明只进入笔记。连续性检查只比较显式填写的同名状态，跨场引用仅提示复核。估时、镜头美感、取舍是否合理仍要由人或 Agent 判断。独立音效或字幕在相应数组内新增 text 项。原句需要有意重播或重复字幕时，可直接使用原生格式，另行核对。

如果人将末镜从「钥匙留在锁孔里」改为「拔走钥匙」，系统能指出上一版和相关剧本块。是否要改下一集、是否回写剧本、是否保留小说差异由人或 Agent 决定。没有自动重写和传播规则。

## 离线复现

在仓库根目录使用 Python 3.9+ 和已构建的 bin/studio。以下命令在新临时项目上验证两次交接。第二条命令另将两份可读稿保存到指定的新目录。使用固定输入即可复现，运行中不调用模型。

```sh
python3 tests/creative.py
python3 tests/creative.py --export test-preview
```

样例涉及五段原文、一集十二个内容块、八个镜头及两份内部记录。检查包括同一 Agent 的分步创作、换人接手、混合草稿拒绝、局部修改隔离、重复请求、候选和正式内容隔离、字幕略过理由、跨镜对白与输出保护。Go 测试另验证错误回滚、磁盘冲突以及采用阶段的依据变化。
