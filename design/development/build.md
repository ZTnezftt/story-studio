# 从源码构建

开发或接手改动先看[功能关联与维护清单](../maintenance.md)。新增功能时一起维护入口、说明和验证。快速核对清单可运行 `go test -count=1 ./cmd/studio -run '^TestMaintenance'`，无需预先构建 CLI。

开发使用 Go 1.26+、Git 和 Python 3.9+。依赖随 vendor 提供，两个程序都通过[公开接口](../../third_party/docdb/worktree.go)调用内嵌的 DocDB 0.5.0。[存储约定](storage.md)说明会话、保存和升级边界。下列命令在仓库根目录执行。

角色媒体检查复用 Go 标准库、`golang.org/x/image/webp` 和 `github.com/hajimehoshi/go-mp3`。依赖已随仓库提供，运行时无需网络、模型或外部解码器。用 `GOPROXY=off python3 -B tests/regress.py media_assets` 验证离线上传、回读和恢复。

## 分阶段运行

按[研发流程](workflow.md#分阶段验证)选择范围。改动共享入口时覆盖相应调用方。仅构建可运行以下两条命令。

```sh
go build -trimpath -o bin/studio ./cmd/studio
go build -trimpath -ldflags="-s -w" -o bin/docdb ./cmd/docdb
```

[回归入口](../../tests/regress.py)先构建两个程序再执行 Python 专项，文件名不带扩展名。默认执行全部 Python 回归。`--list` 只打印命令，不构建或运行。

```sh
python3 -B tests/regress.py consistency agent_receipts
python3 -B tests/regress.py --list
python3 -B tests/regress.py
```

合入 `dev` 前核对 `go test -count=1 ./...`、`go vet ./...` 及相关专项，按同一文件树复用有效结果。发布候选或整体验证时，`--full` 依次核对内嵌库摘要、运行上述 Go 检查、构建两端并执行全部 Python 回归。执行前可先看清单。

```sh
python3 -B tests/regress.py --full --list
python3 -B tests/regress.py --full
```

## 怎样增加或核对测试

- 在 `tests/` 下增加有独立执行入口的 Python 脚本，并在[维护清单](../maintenance.md)的受影响条目登记。测试只用新临时项目。入口按文件发现套件，即使其他测试已经导入它也会独立运行。`tests/agent_batch.py` 单独核对 60 集、61 稿、915 镜登记和选出的 900 镜。`tests/agent_scale.py` 同时执行逐集和 `--batch` 两种模式。
- `tests/consistency.py` 用同一份输入比较入口和结果，覆盖候选、引用、时点、分镜、恢复、检索和交付。新功能同时补成功、失败无副作用及对照场景。
- 共用的 `Project.save` 校对预览与提交摘要并原样回读回执。仅当两次结果能分别证实短名来自本次新建的镜头或未命名空场时，按位置比较对应提示。已存短名、手填短名、镜号、具体问题和时长都必须一致。
- `tests/multiround.py` 用固定随机种子连续改稿 24 轮，从请求独立推算位置和时长。每轮对照保存、变更摘要、分镜回读和导出预览，并随机回查旧稿。
- 共用助手 `docdb_common.py`、回归入口自身和需要另备样本的 `review_trial.py` 不作独立回归。可选 Node 消耗测量另见[测量说明](../headless/cli-agent-findings.md)。辅助文件和额外运行模式只在回归入口声明，`tests/regression_plan.py` 核对漏跑、重复、断言与失败传播。
- 回归停止时保留失败命令和退出码。修正后先跑相关专项，再按受影响范围补齐验证。只提交脱敏统计。临时数据、原始调用、会话值和输出留在仓库外。

`tests/query_cost.py` 在同一临时项目用八个问题核对检索、登记、对白量、定稿和换版。常规回归只断言正确性。另做对照时，先构建基线到仓库外，再执行 `python3 -B tests/query_cost.py --baseline /旧版路径/studio --rounds 7`。可在有 Node 和 `tiktoken` 的环境加 `--tokens` 统计标准输出。跨机器耗时和输出 token 都不作为正确性门槛。

作品放在独立目录。提交源码时请排除作品库、导出稿和本机二进制文件。

## 运行依赖与回归

运行资产和创作命令需要 `bin/studio` 和 Git。可在只含 Git 的 PATH 中运行临时项目回归，见 [资产入口](../../tests/asset_extraction.py) 和 [本地工具](../../internal/skill/cli_test.go)。发布时不携带测试目录。`tests/reference` 仅为生成预期结果保留创作算法的对照实现。

资产查询通过同一进程的只读接口取页，生成的编辑计划仍须预览、确认和提交。回归时核对临时项目的版本引用、选稿历史、错误路径与失败后无写入。

## 单 Skill 安装包

在含 Git 索引的源码工作区执行。构建依赖和源码开发相同。默认目标是本机，可选 `darwin-arm64`、`darwin-amd64`、`linux-arm64` 和 `linux-amd64`。内嵌 DocDB 依赖 Unix 文件操作，暂不支持 Windows。当前在 macOS ARM64 验证运行，其他三种目标仅验证交叉构建。

```sh
python3 -B distribution/build.py --version 0.1.0-dev --target darwin-arm64
(cd dist && shasum -a 256 -c story-studio-0.1.0-dev-darwin-arm64.zip.sha256)
python3 -B tests/regress.py distribution_package work_location
```

构建器从索引筛选内置模块路径，使用当前工作树内容。正式构建前核对版本与干净工作树。主入口模板位于 distribution/story-studio，按成品相对路径引用手册。内置入口改名为 GUIDE.md，保留工作流原始字节，链接时指定包内角色布局。只带运行所需的 studio、手册、示例及许可。产物和校验文件默认在 dist，可用 `--out DIR` 指定独立位置。使用能保留可执行权限的解压工具，安装到新的 Skill 目录。已安装时先核对版本，避免叠加旧文件。

安装包内的示例从安装包和作品库外的工作目录运行。默认 ZIP 交付目录随当前工作目录确定，安装版拒绝把 ZIP 保存到安装包内。安装版适配工具生成的角色副本按绝对路径引用包内管理手册。安装包迁移后核对并更新这些链接。

用临时 HOME 解压到 .agents/skills，另建只含小说的工作目录启动新会话。不给仓库指引或流程提示。检查自动发现、工作流选择、同名定位、配置与导入回读、编剧入口。到开始创作即可停止。记录客户端、实际完成步骤和未验证项。自动安装检查只覆盖包结构和工具行为。
