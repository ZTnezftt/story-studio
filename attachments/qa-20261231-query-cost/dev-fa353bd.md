# 研发定向对照 · qa-20261231-query-cost r1

基线 `ea7c723c53b273f23ba4cc1d974ba6696cce7a14`。候选 `fa353bd7e6f5d8503bec1b2a7e600510e1e89549`，文件树 `923213632ea6ea058dd68eb82ed91e68388b36b0`。macOS arm64，Go 1.27.5，按两版源码分别执行 `go build -trimpath -o bin/studio ./cmd/studio`。这是研发对照，未作独立 QA 或 Muse 盲测。

## 方法与结果

对同一临时 V4 作品的同一保存点 @12，外层 Python 各一次，顺序调用本地 asset 子命令，其他读操作集中用一条 NDJSON 进程。每轮两版随机交错（Python random 种子 22），预热一轮后取七轮中位数。计时包含启动、读取、解析和答案整理。输出是各进程 stdout 的原始 UTF-8 字节依次拼接，在计时外用 Node tiktoken 1.0.22 的 o200k_base 编码。仅比较实际响应，不含命令输入、模型推理、脚本编写、首次摸索或计费。开发机同时有回归任务，非空闲绝对性能。两版均使用既有摘要能力。

| 版本 | 中位耗时 | 字节 | 输出 token | 外层工具往返 | 直接启动 Studio 次数 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 基线 | 605.03 ms | 54,272 | 22,247 | 1 | 8 |
| 候选 | 274.47 ms | 28,617 | 11,223 | 1 | 4 |

耗时下降 54.6%，输出 token 下降 49.6%。上述进程数不含资产命令内部启动的 Python 与 Studio。保存号及 check 在查询后仍为 12 和 verified。单次完整工作流包含以下八类问题，每轮对比归一后的答案，八项相同。没有将早期 V3 原作品、另一轮 78 镜的时间或字节除三的估值混入对照。

## 可复现条件

按 `tests/agent_batch.py` 的 populate 流程新建临时项目。8 集，每集一稿，第 1 集 16 镜，其他各 15 镜。每镜 2 秒，每集 1 场。第 2 镜由甲说带集号的原话，分镜原依据相同。乙、钥匙每镜登记可见，镜号不是 3 的倍数时画面中写乙和两道具，同时登记伞与甲可见。其余为空门厅。每镜登记门厅为 setting，只有第 2 镜登记甲的 voice。一次提交五张卡和全部用途。定稿剧本根，在第 1 集修改原对白，暂不换版。只用 bin/studio 写临时作品。

1. 乙的直接 visible、voice 和分镜文字出现。基线调用两次 asset uses --exact --role，候选合入 --batch。双方 search kind=shot、limit=500，候选附 summaryOnly=true。逐镜比对结果，分别 121、0、81 镜。这里检索词只出现在画面。另核对单卡 asset compare person --text --summary 的 mention=81。不能将 ID、发声者栏命中当成正文提及。
2. 两版 search 精确定位第 2 集独有原话及对应镜头，核对完整结果。
3. 钥匙和伞分别 121、81 镜，核对全部逐稿镜号。另两次 uses 合入同一批。
4. 目录中 location 卡数为 1，基线 overview 取数组长度，候选 overview --summary。第五项 uses 查 setting，共 121 镜。双方 catalog kind=storyboard 选 id、data，去重场标题均为 1。
5. formal-versions 读取剧本根，均为正式 V1 之后有改稿。核对完整结果。
6. 双方 asset compare --all --text --summary 核对 121 镜、发声差异和词面分项。发声差异 0，文字对照 121 条动作名单差异及 161 条可见但未写名称的线索，不能当作错误总数。
7. 基线 find collection=shots 选 parent、audio、durationMs，limit=500，本地按分镜稿和发声者统计 Unicode 字母与数字。候选 shot-context speechSummary=true。核对逐稿每个发声者的条数、字数和逐稿镜数、总毫秒数。
8. shot-context 指定第 1 集板及 selection=affected，对比采用依据与已改原句，均有 1 个 pendingSuggestions。计时结束后通过 CLI 恢复原词 @13，核实 hasDraft=false、draft.contentChanged=false，仍有 1 个版本待核建议，check 通过。

## 取舍

保留现有授权、分镜排序、未登记和版本处理，不读取工作目录推定正式状态。批量查询最多 100 项，超大详情仍需按集分批。场景和稿件更复杂时须按分页及选稿范围复查。原 V3 数据和 QA 另一轮私有样本未取用，本轮只能证明新 V4 同负载两版对照，不能替代原素材复测。
