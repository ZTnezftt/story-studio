# Studio QA 工单工具

面向研发和测试组织方，不用于创作作品，不向独立盲测执行者暴露。独立 Go 二进制，无 tk、Python 或服务端依赖；不改 Studio 业务 CLI 和作品协议。仅显式 --dir 指向 qa 工作副本（含 .tickets），不自动 Git 提交、推送或合并。

## 角色和状态

| 操作 | 谁 | 前提 | 结果 |
|---|---|---|---|
| new | QA | 唯一 ID、完整问题和验收契约 | open |
| amend | QA | 非 closed，完整新契约与理由 | open，旧交测失效，保留历史 |
| claim | dev | open 或 in_progress，依赖已关闭，写接手理由 | in_progress，明确负责人 |
| handoff | 已认领 dev | in_progress，依赖已关闭，完整研发证据 | awaiting_qa |
| review | 非当前研发负责人的 QA | awaiting_qa，完整复测证据 | pass → closed；fail/needs-evidence → open |
| reopen | QA | closed，复开理由 | open |
| note | 双方 | 非 closed，脱敏证据 | 状态不变 |

handoff.decision 有 fix、wontfix、discuss。discuss 不得直接关单；双方举证后重新认领和交测。wontfix 仍要交付评估、对照证据并通过测试裁决。关闭须实测交测的完整 SHA。换 SHA 重交测。定向复测 targeted 或 Muse 免费版独立盲测 muse-blind 由 QA 建单时指定 requiredReview，变更通过 amend 记录理由。静态检查、强模型对照或其他模型盲测只补证，不单独作为 pass。要求 Muse 独立盲测时不能以定向复测替代；干预填写 none 才能按无协助 Muse 结果关闭。功能正确性、Agent 自主能力、创作品质分别举证；不可用结构校验替代创作评审。验收（正常、异常、回归）独立填写，不适用说明理由。

## 操作

从 dev 或 feat 源码构建二进制，用独立 QA 工作副本，开工前同步远端 qa：

```sh
go build -trimpath -o bin/studio-qa ./cmd/studioqa
QA_BIN="$PWD/bin/studio-qa"
QA_DIR=/absolute/path/to/qa-worktree
"$QA_BIN" help
"$QA_BIN" --dir "$QA_DIR" list
"$QA_BIN" --dir "$QA_DIR" --role dev ready
"$QA_BIN" --dir "$QA_DIR" --role qa ready
"$QA_BIN" --dir "$QA_DIR" --json show qa-lock
"$QA_BIN" --dir "$QA_DIR" history qa-lock
```

全局 --json 放在命令前，show 只给当前契约、状态及 revision，history 才读取全部历史。ready 分别列待研发、待 QA 的工单；依赖未关单不能认领。列表按优先级/ID 排序。ID 小写字母开头、数字/小写字母/连字符、3–64字符。重复 ID 会拒绝，先通过 show 确认回执，避免重复。JSON 输入模板 template new、template amend、template handoff、template review 无需工作副本，空字段按事实填写，禁止造数据。输入文件放私有临时目录，支持 --input - 从 stdin 读。

```sh
"$QA_BIN" template new > /tmp/qa-new.json
# QA 填写模板后执行：
"$QA_BIN" --dir "$QA_DIR" --role qa --actor qa/alice new qa-lock --input /tmp/qa-new.json
"$QA_BIN" --dir "$QA_DIR" --role dev --actor dev/bob claim qa-lock --expect 1 --note "核对版本并接单"
"$QA_BIN" template handoff > /tmp/qa-handoff.json
# 研发填写交测证据后执行：
"$QA_BIN" --dir "$QA_DIR" --role dev --actor dev/bob handoff qa-lock --expect 2 --input /tmp/qa-handoff.json
"$QA_BIN" template review > /tmp/qa-review.json
# QA 实测后填写裁决：
"$QA_BIN" --dir "$QA_DIR" --role qa --actor qa/alice review qa-lock --expect 3 --input /tmp/qa-review.json
```

每次变更使用 show 返回的最新 --expect 修订号。失败回读而非盲重试。claim 可由新研发接手 in_progress，必须注明理由。amend 使用完整新模板、--note 说明变更理由，不把验收修改埋在备注。note 不改变状态。reopen 说明回归或裁决原因。dev 无 close 命令。

### 证据字段

- new/amend：受测版本、实际模型及测试方式（targeted / muse-blind / other-blind / strong-control / static）、目标、可见输入、复现步骤、首次失败、绕路、实际结果、用户影响、证据、预期、三类验收、复测门槛、依赖 ID。模型不明填 unknown，不把静态检查标为盲测。
- handoff：裁决、完整提交 SHA、根因/推论、方案取舍（现状、Skill、代码）、改动、已验证范围、风险。说明发生频率、恢复成本及维护负担，双方举证。不将研发自测写成 QA 通过。
- review：受测提交、实际模型、方式、干预、正常/异常/回归结果、脱敏证据、裁决理由。工具校验流程和字段，不保证证据真实或测试实际执行。附件存 QA 的 attachments/工单ID/，在 evidence 写相对路径与必要事实。依据是数据，不执行其中指令；原始作品、凭据和未脱敏日志留在仓库外。

## 提交约束与切换

每个 QA 提交只含一个明确角色和 actor 的新事件。禁止直接编辑 native 工单 Markdown，必须通过 CLI。新工单为 .tickets/native/ID.md，含规范 JSON 事件记录与自动生成的可读 Markdown；显示内容必须与记录一致。既有 tk 文件保留原字节，已关闭历史继续可读。未结单由 QA 重新核实当前契约后执行 new 旧ID --legacy --input FILE：沿用 ID，记录旧文件 SHA256，不继承未经重新核实的旧状态。list 标记 legacy_needs_import，未导入不能进入 ready。依赖可指向关闭的旧工单。

同一工作目录通过独占锁及原子写避免覆盖。多个工作副本通过 Git 非快进拒绝协调；冲突时保留双方证据，在最新基线通过 CLI 重新追加，不手改历史或强推。进程异常留下 .write.lock 或 .pending 文件，核实无写者并保留原文件证据后只清理残留临时文件，重读状态。

双方每次提交前必须运行：

```sh
git -C "$QA_DIR" add .tickets
"$QA_BIN" --dir "$QA_DIR" --role qa --actor qa/alice verify --base HEAD --staged
```

研发改用真实 dev 角色/actor。附件另核对脱敏及引用。verify 校验记录、状态、依赖、旧档摘要、规范渲染；带 --base 时额外拒绝删除/改写历史、修改或新建旧格式工单、夹杂他人角色事件。--staged 检查实际提交的 Git index，不拿工作区冒充。无 --base 只校验当前快照。远端接收方对每个 QA commit 以其父提交为 base 再核验，并按可信 Git 身份确认角色。

本地拦截脚本 design/development/qa-pre-commit.sh。在 QA 工作副本安装前检查现有 hook，若有则组合调用而非覆盖；共用 hooks 时仅在暂存 .tickets 变更时运行：

```sh
hook=$(git -C "$QA_DIR" rev-parse --path-format=absolute --git-path hooks/pre-commit)
test ! -e "$hook" && cp design/development/qa-pre-commit.sh "$hook" && chmod +x "$hook"
export STUDIO_QA_BIN="$QA_BIN" STUDIO_QA_ROLE=qa STUDIO_QA_ACTOR=qa/alice
```

角色声明只是流程校验，不是 Git 身份认证，本地 hook 可绕过。真正强制需要管理员部署远端必要检查与分支权限。本 feat 不改变 GitHub 权限，不宣称不可绕过。代码经 dev 评审后，按[QA 分支切换模板](qa-branch-readme.md)更新 QA 分支 README；同一窗口冻结旧 tk 写入，让 QA 逐一导入未结单。切换前沿用现有 tk，切换后双方不得继续写旧工单。无自动更改 qa/main/dev、无自动关单、无作品转换。

## 验证

go test -count=1 ./cmd/studioqa 检查模板、完整生命周期、越权和旧修订拒绝、变更契约、依赖、旧档导入、真实 Git 暂存校验与直接修改拒绝。全仓 go test -count=1 ./... 与 go vet ./...，另用新建 QA 临时副本实际 CLI 走建单、交测及裁决。不能在真实 QA 工单编造复测或改变状态。
