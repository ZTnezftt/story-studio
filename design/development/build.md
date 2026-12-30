# 从源码构建

开发或接手改动先看[功能关联与维护清单](../maintenance.md)。新增功能时一起维护入口、说明和验证。快速核对清单可运行 `go test -count=1 ./cmd/studio -run '^TestMaintenance'`，无需预先构建 CLI。

下列命令列出构建和完整回归范围。按[分阶段验证](workflow.md#分阶段验证)选择本次要跑的部分。开发时按影响范围选专项，合入 `dev` 前核对全量 Go 测试、静态检查和相关专项的有效结果。正式发布时完整回归。

Go 1.26+、Git，`asset` 命令、测试和 Skill 脚本使用 Python 3.9+。依赖随 vendor 提供，Go 代码通过[公开接口](../../third_party/docdb/worktree.go)调用内嵌的 DocDB 0.5.0。[存储约定](storage.md)说明了会话、保存及升级检查。测试使用 macOS arm64。

```sh
(cd third_party/docdb && shasum -a 256 -c EMBEDDED.sha256)
go test -count=1 ./...
go vet ./...
go build -trimpath -o bin/studio ./cmd/studio
go build -trimpath -ldflags="-s -w" -o bin/docdb ./cmd/docdb
python3 -B tests/command_registry.py
python3 -B tests/shot_context.py
python3 -B tests/storyboard_v2.py
python3 -B tests/rebind_layout.py
python3 -B tests/studio_language.py
python3 -B tests/agent_io.py
python3 -B tests/agent_receipts.py
python3 -B tests/agent_accuracy.py
python3 -B tests/agent_pacing.py
python3 -B tests/agent_session.py
python3 -B tests/delivery.py
python3 -B tests/agent_scale.py --batch
python3 -B tests/agent_scale.py
python3 -B tests/agent_workflow_edges.py
python3 -B tests/original_episodes.py
python3 -B tests/planning.py
python3 -B tests/asset_boundaries.py
python3 -B tests/agent_workflow.py
python3 -B tests/skill_adapter.py
python3 tests/creative.py
python3 tests/asset_extraction.py
python3 tests/management.py
python3 tests/docdb_integrity.py
python3 -B tests/formal_recovery.py
```

作品放在独立目录。提交源码时请排除作品库、导出稿和本机二进制文件。

## 制作资产迁移评估

目前 Go 负责参数、进程隔离、读取授权和正式保存。Python 3.9+ 负责卡片查询、依赖图、逐镜审计与生成待预览请求。缺少解释器时帮助仍可用，资产执行失败。可用 tests/asset_extraction.py 的隔离 PATH 用例核对。

建议分三次独立交付。先移只读查询与名称解析，再移版本图、选稿和审计，最后移计划生成和错误定位。每步用相同临时作品对比 JSON、权限、分页、历史稿和失败无副作用，核对 tests/agent_accuracy.py、tests/agent_receipts.py 和 tests/asset_extraction.py。最后一步通过再移除资产运行时的 Python 依赖。创作脚本仍需 Python。计划生成涉及版本绑定、私有依据和整批预览，风险最高。当前版本保留双语言，避免同时更换实现和登记规则。
