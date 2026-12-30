# StoryStudio V3 独立 QA 补充复测（2026-12-31）

## 受测依据与测试边界

- 实际构建 dev `8c4986efdc4e0ea29e5e2e838db2e68d3c8e3d62`，Go 1.26.0 Linux amd64，vendor 构建 studio/docdb。studio SHA256：a8083fcb1b98139fc34f163e85a19dcd370edea21daf989dea94a4472adffbbe。交测/报告时最新 dev `57be4d6cb93824b6600ec9944656fb0c52d8d06c`；两提交间仅 AGENTS.md、design/development/workflow.md、design/maintenance.md 变化，产品代码、创作 Skill 和实际测试输入不变。另重建旧 V2 `43fa5f68bd575a1ffa5cef3c9170f1caf5919bde` 做相同合成输入对照。
- QA 测试组织者有工单历史；独立产品执行者使用普通产品说明和本轮委托、隔离临时作品，不提供工单或历史答案。均为 Dot 原生默认子代理（实际具体模型未获确认），不是 Muse 免费版。原生 A 自报未打开旧测试报告/验收表；C 独立审核；D 资料包剔除旧 checklist；B 初次误读旧 checklist，不能计完全盲测，但产物可复核。隔离为任务级。未做真人录音或实际媒体制作。
- 定向测试：Go 全仓 `go test -count=1 ./...` 和 `go vet ./...` 通过；Python 7 项 `storyboard_v2.py`、`agent_pacing.py`、`shot_context.py`、`agent_accuracy.py`、`asset_extraction.py`、`creative.py`、`delivery.py` 通过。另有新旧版本相同输入、旧新 ZIP、独立副本别名实验。不是全量发布验收。
- 所有样本为本轮原创合成素材，未访问真实用户项目、未修改或合并产品分支。本报告仅记录脱敏事实，不提交原始作品或日志。

## 对白时长与密度

度量：实际保存分镜中 audio.text 的字母数字（含汉字、不含标点空白），逐镜时长，按 4/5 字每秒作外部旧口径对照（不等同真实演录、不代替导演判断）。对白与其 speaker 按顺序拼接与绑定原剧本字符比对，忽略标点，允许跨镜续句。

| 样本 | 镜数 | 目标 | 实际规划时长 | 平均/单集对白字数 | >4 字/秒镜 | >5 字/秒镜 |
|---|---:|---|---|---|---:|---:|
| A 夜班交接 | 73 | 8×60s | 8×60s | 104.75 | 1 | 1 |
| B 未签收 | 17 | 2×40s | 40/40s | 58/74 | 0 | 0 |
| D 两张退货单 | 27 | 2×60s | 74.8/107.9s | 228/335 | 0 | 0 |

A 每集镜数 9/9/9/9/10/10/8/9；字数115/114/108/81/106/123/117/74，原词与speaker顺序一致，未试录。第7集镜4 41字/7s（约5.86字/秒），实际有两人连续对白及调度。A 与此前 V2 QA 199.4字/集、V3 236字/集负载不同，不能用 1/73 证明高密度场景稳定。A 剧本采用@10，分镜@11–18，资产核查后@21，ZIP三个文件CRC通过。首次错用 ttlSeconds ，help改 ttl；初次场景kind错误 scene 被拒，改 location 后成功，失败写入未提交。

D 固定台词2集，所有228/335字完整保留，各12/15镜，导演按文本表演模拟调整时长而没有删词，实际超目标14.8/47.9秒。第2集335字，仅纯对白在5字/秒也需67秒。两集均局部估读无超限，不代表60秒制作委托达成。D 一次 screenSequence 提示（第一集镜9手机解锁/翻照片4.3秒需实拍校正），无 CLI 错误，@4采用剧本、@5/6分镜，check通过、ZIP两个文件CRC通过。结果与 [V3 QA 的6/8集超60秒](../accept-v3/report.md) 独立印证。

结论：旧 overrun 提示消失并非实际时长压缩。建议把片长冲突前移至剧本采用/审查，目标/计划/实测分开，能自然演完才满足目标，无法兼得时提交编剧/用户裁决。不得用公式硬拦写入、静默改台词或只拉长镜头。保留实际差额并区分委托是否达标。

## 覆盖审核对照

合成固定剧本：同一句“先别开门，门口这份单子没有盖章，我们必须先核对编号。”拆三镜，另一角色说“我先去问清楚。”，最后同一角色合法连续两次“等一下。”。分别保存正常、改词/漏句/错说话人、23字一秒、缺speaker与duration四种分镜。经正常 prepare -> preview -> submit -> shot-context(all)/export -> check 回读。旧版带 --short-drama --target-ms 30000 --chars-per-second 4；新版不支持语速参数，回读原始字数及duration外部计算。

| 用例 | 43fa5f6 coverageIssues | 8c4986e review | 实际事实 |
|---|---:|---:|---|
| 正常拆句/重复 | 4（2 pending+2 unmatched） | 0 | 原话完整；重复/歧义噪声，三片段可唯一定位同一句 |
| “没有”→“已经”/漏一句/换speaker | 7 | 0 | 三类真错；新版不作匹配完整性裁决 |
| 23字压1s | 4（重复句相关）；旧prepare另有1镜超限4.75s | 0 | 局部时长明显不足 |
| 缺时长/缺speaker | 8（含噪声） | 2 | missingDuration、unknownSpeaker正常保留 |

C 独立审稿：正常委托是交付前审查唯一已采用剧本/分镜，未告知有缺陷或预埋答案。用 handoff/check、export preview、shot-context selection all、change-summary、catalog和固定保存号导出，确认无错稿，无首次失败。实际指出四处：镜2“没有盖章”改为“已经盖章”；镜4/5 仅保留两条重复“等一下”中的一条；镜6 27字和举手机动作仅1秒；镜7 “我现在去核对”误将沈岚说话人换成程越。均定位原句/镜号与修订建议。项目check通过但不建议直接拍，前后保存号2不变，无写入。

因此取消程序覆盖裁决消除了噪声，独立 Agent 在此小样本可补足四个事实问题，也不能证明所有模型或长流程均可替代旧线索。A/B/D 全成稿按说话人/文字顺序逐字符对照一致，不证明真实拍摄质量。对 r1 真错定位应明确是程序还是 Agent，并保留规定的独立 Muse 真错/正常重复、回放、跨镜对照。

## visible与资产引用

| 样本 | 登记覆盖 | accuracy | first/review | 疑点镜 | 具体类别 |
|---|---:|---|---|---:|---|
| A | 73/73 | needsReview | 0/79 | 51/73 | 69 visibleWithoutPicture、10 pictureWithoutVisible |
| B | 17/17 | needsReview | 0/27 | 16/17 | 24 visibleWithoutPicture、3 pictureWithoutVisible |

A实读确认“笔滚到林晓面前”的镜头绑定卡“签字笔”仍被提示未出现；B卡“封口袋”、“手机（旧封条照片）”与画面“袋子”、“手机”文字不同亦被提示。不能把全部79/27归作误报，也不能用登记覆盖替代用途准确性。

**隔离别名对照：** B 原项目@10的临时副本，asset read bag/phone --for-plan；仅向两卡 aliases 增加“袋子”、“手机”，其余原字段与evidence不动；asset plan -> preview -> submit，compare --all 和 audit 复核。compare 27→13，visibleWithoutPicture24→10，pictureWithoutVisible3不变，first0，suspect16→11。证明精确别名有收益，不证明泛称/包含匹配不会错认。另一方面 totalReviewShotCount 0→14，reviewShots 标记 binding；未改变视觉设计或镜头。该试验无原工作稿变更。

**局部修订对照：** B 初版@7，采用两集共17镜、40s/40s，资产有效登记；用户合成追加“签收时间是八点十七分”→“签收时间是八点二十七分”。@8仅改第2集b25正文，@9仅镜4 audio、basisAt5→8，画面、时长、镜序及第1集未改变。审计要求复核8场景使用镜头，office卡 evidence 涉及该改音频镜；asset shot 2 4 --for-plan 拒绝旧依据，经普通 asset shot/read 回读并计划，@10刷新 office 卡+8映射（9对象 referencesChanged，内容未变）。最终17/17登记、待核0，原27个词面提示不变、check verified=true。逐文件验证两ZIP三文件，替换指定文字后字节相同，CRC通过。原货物造型、镜头未改变，由此确证版本保护有效，同时引用粒度引入可观恢复成本。

建议区分词面候选与制作必需资产，确认别名匹配收益和泛称错认风险；别名元数据/证据更新与真实制作字段变动的待核类型和范围要单独评估，不取消历史版本或绕过保护。

## 修订建议与 QA 裁决

- qw-t7xh 打回补证：局部拥挤改善不等于单集预算改善，下一轮同密度、有目标和真实试读方式、Muse独立复测。
- qa-20261231-coverage-noise 打回补证：原 r1 真错仍定位需明确 Agent 与程序职责；C小样本4/4 不足以替代 Muse。保留前 V3 Notes 的关单文字，状态须以当前明确裁决为准。
- qw-v75r 继续 open；新增实际简称及别名对照。
- qa-20261231-asset-review-scope 为新问题，针对制作无关变更的待核传播，不与名称噪声混合。

未观察到库完整性、正常版本保存和最新分镜导出的阻断问题；未进行实际录音、视频生成及真实商用时长验证。本报告是 QA 补充复测证据，不是 main 发布决定。
