# 按参数反查 Studio 命令

[功能关联与维护清单](../maintenance.md) · [命令接入](commands.md) · [操作手册](manual/README.md)

改参数、调整默认值或删除字段时，查右列的每个调用入口，回到维护清单核对它的说明和用例。多项参数并列表示每一项都由右列这些命令声明。遇到只改其中一项的情况，拆成两行。增删配对后运行 `go test -count=1 ./cmd/studio -run '^TestMaintenance'`，测试会从本次构建的帮助目录逐对核对。

表中列的是单项帮助声明的顶层参数、脚本位置参数与选项，以及有选择地开放的 `--raw`、`--compact` 和 `--with-lock`。不含通用请求信封、嵌套业务字段和全局输出选项。脚本共用选项列到各子操作。具体条件以单项帮助和操作手册为准。例如 `refs` 的两种请求形式不能混填，`version` 在对象读取和项目快照查询中含义不同。

本地创作工具单查 `bin/studio --skill help`。纯文本接收的四个位置参数及可选的 `--note-target ID PATH` 见[交接样例](../../.agents/skills/story-project/references/intake.md)。

## 对象、范围与版本

| 参数 | 命令与子操作 |
|---|---|
| `id` | `get`、`context`、`refs`、`project-diff` |
| `target` | `refs`、`catalog`、`read`、`checkout`、`list`、`original`、`preview`、`validate`、`submit`、`proposal`、`changes`、`live`、`graph`、`evidence`、`episode-context`、`history`、`diff`、`formal-versions`、`formal-diff`、`finalize`、`restore`、`tree-history`、`project-diff`、`export`、`release`、`released`、`change-summary`、`shot-context`、`media-check` |
| `targets` | `batch-refs` |
| `root` | `list`、`search`、`overview` |
| `parent` | `find`、`aggregate`、`catalog` |
| `collection` | `describe`、`find`、`aggregate`、`impact`、`project-diff` |
| `kind` | `refs`、`basis`、`catalog`、`list`、`search`、`overview`、`evidence` |
| `type` | `catalog`、`assets` |
| `keys` | `locate` |
| `field` | `assets`、`restore` |
| `fields`、`includeFormal` | `catalog` |
| `value` | `assets` |
| `at` | `describe`、`get`、`find`、`context`、`refs`、`basis`、`aggregate`、`catalog`、`read`、`checkout`、`list`、`search`、`original`、`proposal`、`history`、`diff`、`formal-versions`、`formal-diff`、`restore`、`export`、`release`、`batch-refs`、`shot-context`、`media-list`、`media-read`、`media-check` |
| `version` | `get`、`context`、`refs`、`catalog`、`read`、`checkout`、`live`、`graph`、`impact`、`evidence`、`restore`、`media-list` |
| `formalVersion` | `get`、`find`、`context`、`refs`、`aggregate`、`catalog`、`read`、`checkout`、`history`、`restore`、`export`、`release`、`shot-context` |
| `workspace` | `describe`、`get`、`find`、`context`、`refs`、`basis`、`aggregate`、`catalog`、`list`、`search`、`proposal`、`handoff`、`brief`、`overview`、`status`、`changes`、`live`、`graph`、`impact`、`evidence`、`episode-context`、`history`、`project-diff`、`batch-refs`、`change-summary` |
| `scope` | `history`、`restore` |
| `subtree`、`path` | `project-diff` |
| `paths` | `sync` |

## 筛选、遍历与分页

| 参数 | 命令与子操作 |
|---|---|
| `q`、`duplicates`、`pictureMatch` | `search` |
| `summaryOnly` | `search`、`shot-context` |
| `requestIds` | `change-summary` |
| `select` | `get`、`find`、`context` |
| `where`、`search`、`link`、`sort` | `find`、`aggregate` |
| `metrics` | `aggregate` |
| `groupBy` | `aggregate`、`impact`、`search` |
| `countOnly` | `search`、`impact` |
| `locate` | `impact` |
| `before` | `context` |
| `boardIds`、`includeScript`、`neighbors`、`selection`、`speechSummary`、`outline`、`targetMs`、`terms`、`compareSpeech` | `shot-context` |
| `after` | `context`、`handoff`、`changes`、`episode-context`、`history`、`change-summary`、`shot-context` |
| `through` | `changes`、`change-summary` |
| `scan` | `changes` |
| `limit` | `find`、`context`、`refs`、`aggregate`、`catalog`、`list`、`search`、`types`、`assets`、`handoff`、`brief`、`overview`、`status`、`changes`、`graph`、`impact`、`episode-context`、`history`、`formal-versions`、`formal-diff`、`versions`、`tree-history`、`project-diff`、`batch-refs`、`change-summary`、`shot-context`、`media-list` |
| `offset` | `episode-context`、`refs`、`catalog`、`list`、`search`、`types`、`assets`、`overview`、`changes`、`history`、`formal-versions`、`formal-diff`、`change-summary`、`shot-context`、`media-list` |
| `cursor`、`maxBytes` | `find`、`context`、`refs`、`aggregate`、`graph`、`impact`、`versions`、`tree-history`、`project-diff` |
| `direction` | `refs`、`graph`、`batch-refs` |
| `depth` | `refs`、`graph` |
| `kinds` | `graph` |
| `from`、`to` | `basis`、`diff`、`formal-diff`、`project-diff` |
| `source` | `evidence` |

## 检出、提交与审批

| 参数 | 命令与子操作 |
|---|---|
| `as` | `read`、`checkout` |
| `basis`、`basisFile`、`sourceKeys` | `locate`、`import`、`preview`、`validate`、`submit` |
| `product`、`productFile`、`novelFile`、`novelText`、`originalText`、`shortKeys`、`links`、`records`、`noteRefs`、`sourceBasis`、`inputPolicy` | `import`、`preview`、`validate`、`submit` |
| `title` | `import`、`preview`、`validate`、`submit`、`init` |
| `ops` | `save` |
| `mode`、`baseAt`、`boardBasis`、`order`、`insert`、`edits`、`asCandidate` | `preview`、`validate`、`submit` |
| `requires` | `save`、`preview`、`validate`、`submit` |
| `preview` | `save`、`recover`、`export` |
| `confirm` | `preview`、`validate`、`submit`、`adopt`、`sync`、`finalize`、`restore`、`snapshot`、`recover`、`release`、`media-upload`、`media-select` |
| `previewId` | `sync`、`finalize`、`restore`、`media-upload`、`media-select` |
| `base` | `finalize`、`restore` |
| `baseHash`、`expectedFormalVersion`、`allowDraftDependencies` | `finalize` |
| `candidate` | `adopt`、`reject`、`media-read`、`media-select` |
| `requestId` | `save`、`import`、`preview`、`validate`、`submit`、`receipt`、`adopt`、`reject`、`sync`、`finalize`、`restore`、`release`、`media-upload`、`media-select` |
| `reason` | `save`、`import`、`preview`、`validate`、`submit`、`adopt`、`reject`、`sync`、`finalize`、`restore`、`release`、`media-upload`、`media-select` |

## 角色媒体

| 参数 | 命令与子操作 |
|---|---|
| `owner`、`purpose` | `media-list`、`media-upload`、`media-select` |
| `ownerVersion` | `media-upload`、`media-select` |
| `file` | `asset plan`、`media-upload` |
| `note` | `media-upload` |
| `expectedVersion` | `media-select` |
| `sceneKey` | `media-check` |
| `shotKey` | `shot-context`、`media-check` |

## 管理、交接与输出

| 参数 | 命令与子操作 |
|---|---|
| `number` | `asset shot`、`episode-context` |
| `memory`、`planLines`、`textLimit`、`draftKeys`、`previousEpisode`、`noPlan`、`noPrevious` | `episode-context` |
| `config`、`plan` | `handoff`、`episode-context` |
| `reviewToken` | `project-diff`、`snapshot` |
| `message` | `snapshot` |
| `destination` | `backup`、`rebuild` |
| `actor` | `lock` |
| `ttl` | `lock`、`renew` |
| `port`、`watch`、`allowFinalize` | `serve` |
| `format` | `schema`、`export`、`release` |
| `checklist`、`boardByEpisode`、`novelId`、`includeAssetNotes`、`episodeIndex`、`selectionFile`、`editHead` | `export` |
| `output` | `export`、`media-read` |
| `--with-lock` | `save`、`submit`、`import`、`media-upload`、`media-select` |
| `--compact` | `save`、`catalog`、`read`、`checkout`、`locate`、`import`、`preview`、`validate`、`submit`、`receipt`、`adopt`、`reject`、`handoff`、`brief`、`status`、`changes`、`episode-context` |
| `--raw` | `read`、`original`、`lock`、`export`、`released`、`media-read` |

## 脚本位置参数与选项

| 参数 | 命令与子操作 |
|---|---|
| `episode`、`--expand` | `asset shot` |
| `--for-plan` | `asset read`、`asset shot` |
| `--board` | `asset shot`、`asset compare` |
| `--episode` | `asset uses`、`asset compare` |
| `--literal`、`--all`、`--text` | `asset compare` |
| `name` | `asset read`、`asset show`、`asset why`、`asset resolve`、`asset uses`、`asset compare` |
| `text`、`--kind` | `asset find` |
| `--edition` | `asset overview`、`asset boards`、`asset find`、`asset read`、`asset show`、`asset why`、`asset resolve`、`asset shot`、`asset uses`、`asset compare`、`asset audit`、`asset plan` |
| `--version` | `asset read`、`asset resolve` |
| `--batch`、`--exact`、`--related`、`--role`、`--episodes`、`--detail`、`--count` | `asset uses` |
| `--selection-file` | `asset uses`、`asset compare`、`asset audit` |
| `--summary` | `asset overview`、`asset uses`、`asset compare`、`asset audit` |
