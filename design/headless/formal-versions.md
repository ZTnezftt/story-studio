# 对象正式版本

[项目入口](../../README.md) · [创作数据接口](content-api.md) · [存储和恢复](storage.md)

预览的 `data.plan.confirmFields` 列出确认时要原样传回的 `base`、`baseHash`、`expectedFormalVersion`。`data.plan.confirmInput` 已带上这些字段、目标、previewId 和 allowDraftDependencies。只含本次预览的输入，缺少确认、理由和请求号。获准确认前先核对阻断项、依赖选择与提示。

## 边界

每个稳定对象 ID 从 V1 独立编号。一次 `submit` 可以修改多个对象，共享一个业务保存号。每次 `finalize` 只确认一个目标当前已保存的内容，产生一个业务事件，不改正文、对象修订、其他对象的正式编号或 Git 快照。定稿后仍可编辑。

| 对象 | 定稿内容 |
| --- | --- |
| 通用资产，包括角色、道具、场景卡及逐镜选用记录 | 资产数据和当时的精确引用 |
| 小说、章节 | 该根、所有后代及顺序 |
| 剧本、单集、场次 | 该根、所有后代及顺序。单集还冻结导出时的剧名、简介和集号 |
| 分镜稿 | 整份镜头列表、顺序、镜头修订及原有剧本依据 |
| 段落、内容块、单镜头 | 自身字段及引用 |

只沿 children 展开，引用对象和反向使用者不跟随定稿。例如分镜定稿不批准上游剧本、逐镜选用记录或资产卡。被引用的笔记仍按该对象实际固定的历史修订读取。类型声明、附件、批注、内部笔记没有独立定稿入口。

## 预览和确认

新作品从初始化起使用 Headless 格式 5。首次定稿与以后每次定稿都只写业务事件和项目头。开发期不自动迁移旧项目。遇到 UNSUPPORTED_FORMAT 或 UNSUPPORTED_CONFIG 时，保留原目录并另建新作品。格式 5 内的修订、定稿及项目快照均可追溯。

下面的例子在新的临时作品中运行。仓库根目录执行，使用 Python 3 读取预览回执。

```sh
T=$(mktemp -d)
P="$T/demo"
bin/studio "$P" demo > "$T/seed.json"
python3 -B - "$T" <<'PY'
import json, pathlib, subprocess, sys
t = pathlib.Path(sys.argv[1])
board = json.loads((t/'seed.json').read_text())['data']['board']
def run(op, **fields):
    return json.loads(subprocess.check_output(
        ['bin/studio', t/'demo', op, json.dumps(fields), '--format', 'json']))['data']
preview = run('finalize', target=board)
print(json.dumps(preview, ensure_ascii=False, indent=2))
plan = preview['plan']
if not plan['blockers'] and not plan['unchanged']:
    req = dict(plan['confirmInput'])
    req.update(confirm=True,
               reason='已核对分镜和剧本依据', requestId='review-board-1')
    (t/'confirm.json').write_text(json.dumps(req))
PY
```

核对目标、成员数、引用数、warnings 和 blockers。确认后单独执行下一段。对同一请求重试时保持参数和 requestId 不变。

```sh
(
  set -e
  STUDIO_SESSION=$(bin/studio "$P" lock '{"actor":"human/director"}' --raw)
  export STUDIO_SESSION
  trap 'bin/studio "$P" unlock >/dev/null' EXIT
  bin/studio "$P" finalize @"$T/confirm.json"
)
```

- 只有当前持锁的 `human/姓名` 或 `agent/manager` 可以确认。身份是受信任本地会话的标签，不能替代操作系统身份认证。确认需要非空 reason。预览不需要持锁。
- base 和 baseHash 对应根修订。previewId 还校验完整子树、依赖证据、审查提示、特批选择和正式编号。仅保存其他无关对象不会让预览失效。目标修订、审批条件或子项变化后请重新预览。
- 目标或成员所在文件有外部修改时返回 FILE_CONFLICT。同一文件内多个对象共用这一保护。无关文件已有待同步修改可以保留。事务执行期间工作区又发生变化仍可能触发 DocDB 冲突，重新读取后再试。
- 未采用的编辑候选仅提示，不进入正式稿。引用的历史依据与当前不同时仍固定原依据。对 variant_of 和 component 指向的资产修订，若该修订尚未定稿，默认阻止。明确保留工作稿依赖时，在预览及确认中均传 `allowDraftDependencies:true`。draftDependencies 记录特批引用数量。不会自动升级引用或给依赖对象定稿。
- 相同内容再次确认返回 created=false 和已有正式编号，不写新事件或回执。对已写入请求使用相同凭据身份和相同请求参数可取回原回执。同一 requestId 改参数会收到 REQUEST_REUSED。
- 发生中断时按[恢复流程](storage.md)执行 recover，随后查 receipt 并运行 check。不要手动改动项目头或事件。

## 目录、分组与比较

以下均为 CLI 的请求体。将 ID 换成实际对象标识。分页使用 limit、offset 和返回的 nextOffset。

| 操作 | 请求示例 | 结果 |
| --- | --- | --- |
| catalog | `{"kind":"episode","includeFormal":true}` | 每行 formal 包含最新正式编号、根修订、工作稿状态。当前视图还有 pendingExternal |
| formal-versions | `{"target":"ID","limit":20}` | 最新在前，items 只有正式版本，draft 单独给出尚未归组的修订区间 |
| history | `{"target":"ID","formalVersion":2}` | 展开 V2 从上一次定稿之后到本次定稿为止的修订，自动选择 object 或 tree |
| diff | `{"target":"子项ID","from":2,"to":3}` | 比较该子项 r2 和 r3，r1 作为创建记录显示 |
| formal-diff | `{"target":"ID","from":1,"to":2}` | 比较 V1 和 V2，按成员返回 before 和 after。新增或移除的一侧为 null。省略 to 时与已保存工作稿比较 |
| read | `{"target":"ID","formalVersion":2}` | 根对象和摘要，容器另有 tree |
| catalog | `{"parent":"ID","formalVersion":2}` | 按该父对象 V2 的顺序读取直接子项。深入下级时沿用返回的 at |
| restore | `{"target":"ID","formalVersion":1}` | 预览恢复为新修订。确认沿用 restore 的会话、previewId、confirm 和 requestId |
| refs | `{"target":"ID","formalVersion":1}` | 定稿内容时点的引用与使用者 |
| changes | `{"target":"ID","after":0}` | 包含 action=finalize、formalVersion、revision。普通 history 不插入定稿事件 |

例如在 r3、r5、r7 分别定稿后保存 r8，V1 包含 r1–r3，V2 包含 r4–r5，V3 包含 r6–r7，工作稿为 r8。仅含保存元数据差别的修订仍可查，hasDraft 和 draft.contentChanged 为 false。树的根修订可能一直是 r1。分组统一使用业务序号范围 (after, at]，commit 是定稿事件号，revisionCommit 是根修订的写入号。父剧本标题等上下文单独变化时，单集 history 可能为空，formal-diff 的 contextChange 给出上下文差异。

formal-versions 与 formal-diff 翻页保留首次返回的 data.at。history 选择正式版后翻页只传相同 target、formalVersion 和新 offset。工作稿展开用 draft 内的 scope、after 和 at。formalVersion、version 和 at 三者只能选一个。checkout、export 和 release 在原有支持的对象和格式范围内也接受 formalVersion。项目 ZIP 仍是整项目导出。

恢复只改选中范围内有差异的内容，保留手改保护。子树成员增删时返回 MEMBERSHIP_CHANGED，不能隐式删除新增对象。恢复单集不会替换上级标题、简介或集号，有差异时返回 preservedParentContext。恢复后仍需单独定稿，旧编号永久保留。

## HTTP

默认允许带编辑口令的 GET 请求查询 `/v1/formal-versions`、`/v1/formal-diff`、`/v1/catalog`、`/v1/history`、`/v1/refs` 和单对象入口。正式版列表在 HTTP 中省略内部审批说明。定稿 POST 默认关闭，只有明确开启 `bin/studio "$P" serve '{"allowFinalize":true}'` 后，编辑口令持有者才能通过 `POST /v1/finalize` 预览并按上述参数确认。确认前通过 POST /v1/lock 取得 human/ui 会话并将 X-Studio-Session 设为会话令牌。下载口令不能定稿。恢复仍使用管理 CLI。

## 存储与验证

定稿事件记录业务时点、根修订及证据地址、成员数量、引用数量、按顺序计算的完整证据摘要和业务内容摘要。清单由事件链与不可变修订重建，不另存可漂移的正文副本。check、rebuild、backup 对正式版重建并校验。snapshot 只保留当前工作区，不增加对象正式编号。impact 继续反映工作文件的直接引用变化，本阶段不提供自动引用升级或正式版通知。

项目快照须由管理方审查。`snapshot` 校验写会话、确认和项目审查令牌，令牌绑定项目差异，操作身份本身不证明已经取得管理方授权。单对象 `finalize` 继续校验批准角色。`formal-versions` 省略 `limit` 或传 0 时每页 40 条，按 `nextOffset` 续读。`formal-diff` 可交换起止编号，按给定方向列出变化。

```sh
go test -count=1 ./...
go test -race -run '^TestFormal' ./cmd/studio ./internal/studio
python3 -B tests/formal_recovery.py
```
