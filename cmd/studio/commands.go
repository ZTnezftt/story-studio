package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"story.studio/headless/internal/studio"
)

// The command table belongs to the local CLI. Publishing an HTTP capability
// or changing write authorization is a separate decision in Studio.
type command struct {
	Name          string      `json:"name"`
	Group         string      `json:"group"`
	Description   string      `json:"description"`
	Permission    string      `json:"permission"`
	Handler       string      `json:"handler"`
	Parameters    []string    `json:"parameters"`
	Example       string      `json:"example"`
	Note          string      `json:"note,omitempty"`
	Formats       []string    `json:"formats"`
	Compact       bool        `json:"compact,omitempty"`
	Raw           bool        `json:"raw,omitempty"`
	WithLock      bool        `json:"withLock,omitempty"`
	Script        *scriptSpec `json:"-"`
	validatesKeys bool
}

type commandGroup struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Commands    []string `json:"commands"`
}

type registry struct {
	groups   []commandGroup
	commands map[string]command
}

func (r *registry) add(c command) {
	if _, exists := r.commands[c.Name]; exists || c.Name == "" || c.Name == "help" || c.Description == "" {
		panic("invalid or duplicate Studio command: " + c.Name)
	}
	var group *commandGroup
	for i := range r.groups {
		if r.groups[i].Name == c.Name {
			panic("Studio command shadows a help group: " + c.Name)
		}
		if r.groups[i].Name == c.Group {
			group = &r.groups[i]
		}
	}
	if group == nil {
		panic("unknown Studio command group: " + c.Group)
	}
	if c.Parameters == nil {
		c.Parameters = []string{}
	}
	c.Formats = []string{"json", "agent"}
	if c.Handler == "demo" || c.Handler == "serve" {
		c.Formats = []string{"json"}
	}
	group.Commands = append(group.Commands, c.Name)
	r.commands[c.Name] = c
}

func (r registry) lookup(name string) (command, error) {
	if c, ok := r.commands[name]; ok {
		return c, nil
	}
	return command{}, fmt.Errorf("unknown command %q. Use studio help", name)
}

// Leave the detailed field errors of DocDB, save and the other strict readers
// intact. For older operations, reject misspellings before opening local files.
func (c command) checkKeys(req studio.M) error {
	if c.validatesKeys {
		return nil
	}
	for _, key := range slices.Sorted(maps.Keys(req)) {
		switch key {
		case "api", "op", "view", "actor", "session", "requestId":
			continue
		}
		if !slices.Contains(c.Parameters, key) {
			return fmt.Errorf("unknown argument %q. Use studio help %s", key, c.Name)
		}
	}
	return nil
}

var commands = newRegistry()

func newRegistry() registry {
	r := registry{commands: map[string]command{}, groups: []commandGroup{
		{Name: "data", Description: "通用查询和局部保存"},
		{Name: "business", Description: "业务命令"},
		{Name: "media", Description: "角色素体图、声音样本和制作前检查"},
		{Name: "content", Description: "读取作品和取材"},
		{Name: "edit", Description: "提交和候选"},
		{Name: "project", Description: "接手、变更和影响"},
		{Name: "version", Description: "修订、定稿和恢复"},
		{Name: "admin", Description: "项目、写锁和维护"},
		{Name: "delivery", Description: "导出和签发"},
	}}
	compact := strings.Fields("save import preview validate submit adopt reject receipt changes checkout read locate catalog brief status handoff episode-context")
	raw := strings.Fields("export released original lock read media-read")
	withLock := strings.Fields("save submit import media-upload media-select")
	for _, s := range builtins {
		params := studio.OperationParameters(s.name)
		validatesKeys := len(params) > 0
		params = append(params, strings.Fields(s.extra)...)
		handler := "native"
		if s.name == "demo" || s.name == "serve" {
			handler = s.name
		}
		example := "studio DIR " + s.name
		if s.example != "" {
			if strings.HasPrefix(s.example, "{") {
				example += " '" + s.example + "'"
			} else {
				example += " " + s.example
			}
		}
		r.add(command{Name: s.name, Group: s.group, Description: s.description,
			Permission: s.permission, Handler: handler, Parameters: params,
			Example: example, Note: s.note, Compact: slices.Contains(compact, s.name),
			Raw: slices.Contains(raw, s.name), WithLock: slices.Contains(withLock, s.name), validatesKeys: validatesKeys})
	}
	registerScripts(&r)
	return r
}

const (
	productFields = "links records noteRefs sourceBasis sourceKeys"
	productArgs   = "product productFile novelFile novelText originalText title shortKeys basis basisFile " + productFields + " inputPolicy"
	editArgs      = "mode target baseAt boardBasis order insert edits requires asCandidate confirm " + productArgs
	commitArgs    = " requestId reason"
	confirmation  = " confirm previewId" + commitArgs
	paging        = "limit cursor maxBytes"
	checkout      = "target as at version formalVersion"
)

// extra lists only parameters not already supplied by the underlying validators.
// Examples use the same CLI syntax as real requests, with placeholders for IDs.
var builtins = []struct{ group, name, permission, description, extra, example, note string }{
	{"media", "media-list", "read", "查看基础角色的候选与选用", "", `{"owner":"shen-zhi","purpose":"body"}`, "owner 用基础角色短名。purpose 取 body 或 voice。version 回看选用版本，at 回看业务保存号，二选一。续页传相同 at 和 nextOffset 作为 offset。"},
	{"media", "media-read", "read", "按候选 ID 取回图片或录音原件", "output", `{"candidate":"CANDIDATE_ID","output":"preview.png"}`, "output 只能指定作品外的新文件。省略时 JSON 的 content 为 Base64，加 --raw 直接输出原始字节。"},
	{"media", "media-upload", "write", "预览或上传角色素体图与声音样本", "", `{"owner":"shen-zhi","ownerVersion":3,"purpose":"body","file":"body.png"}`, "单文件最多 64 MiB。body 接收静态 PNG、JPEG、WebP，最多 33,554,432 像素。voice 接收 PCM WAV 和 MPEG-1/2 MP3。上传不自动选用。先预览，核对原件摘要、复用或修复提示。原请求加 confirm=true、previewId 和新 requestId，持锁或用 --with-lock ACTOR 确认。"},
	{"media", "media-select", "write", "预览或确认选用，显式传 null 清空", "", `{"owner":"shen-zhi","ownerVersion":3,"purpose":"body","expectedVersion":0,"candidate":"CANDIDATE_ID"}`, "用 media-list 核对 ownerVersion 和 selection.version，首次 expectedVersion 为 0。先预览，再持锁或用 --with-lock ACTOR 加 confirm=true、previewId 和新 requestId。仅 candidate=null 清空，保留候选。"},
	{"media", "media-check", "read", "按集、场或镜核对出镜角色的素体", "", `{"target":"BOARD_ID","sceneKey":"sc1"}`, "target 为集、分镜稿或镜头 ID。多稿须指定分镜稿。分镜稿可加 sceneKey 或 shotKey。只看 visible 和 screen 的角色。核对 ready、missing 和未登记的 unregisteredShots，其他媒体可缺省。"},
	{"data", "describe", "read", "查看可用集合、字段和操作", "", `{"collection":"shots"}`, "省略 collection 查看当前权限下的集合。data.fields 是以字段名为键的对象，按作品和读取时点返回。"},
	{"data", "get", "read", "按 ID 读取一个对象", "", `{"id":"SHOT_ID"}`, "最新已保存且无手改时返回 ifMatch，可供 save 使用。"},
	{"data", "find", "read", "筛选、排序和投影", "", `{"collection":"shots","where":{"durationMs":{">":3000}},"select":["key","action"],"limit":5}`, "collection 必填。用 describe 查字段。续页传回相同 at 和 next 作为 cursor。"},
	{"data", "context", "read", "读取目标与前后同级对象", "", `{"id":"SHOT_ID","before":1,"after":1,"select":["key","action"]}`, "before 和 after 各为 0 到 50，offset 为 0 的行是目标。"},
	{"data", "refs", "read", "追溯引用和反向使用", "", `{"id":"SHOT_ID","direction":"out"}`, `传 id 必填 direction，out 查来源，in 查使用者。修订报告另用 {"target":"ID","version":1}，两种形式互斥。`},
	{"data", "basis", "read", "查看引用锁定的原始依据", "", `{"from":"USE_ID","to":"ASSET_ID","kind":"visible"}`, "需要 from、to 和 kind，查看使用方采用的版本和当前状态。"},
	{"data", "aggregate", "read", "分组计数和整数求和", "", `{"collection":"shots","groupBy":["parent"],"metrics":{"shots":{"count":true},"ms":{"sum":"durationMs"}}}`, "collection 和 metrics 必填。筛选条件与 find 相同。shots、blocks 支持对 spokenChars 求和，按发声原文字母和数字计数。"},
	{"data", "save", "write", "预览或提交局部修改", "", `{"preview":true,"ops":[{"op":"update","id":"SHOT_ID","ifMatch":"FROM_GET","set":{"durationMs":3500}}]}`, "从 get 取 ifMatch。data.summary 汇总实际变动。镜长可传 duration 秒数或 durationMs 毫秒数，null 清空。根的 set.insert 用 scene、可选 before 和 shots 插镜，copy 需源镜 key 和 ifMatch。预览看 data.plan.written[] 的 before.durationMs → after.durationMs。提交时去掉 preview，带唯一 requestId。可持锁或用 --with-lock ACTOR 领短锁并在本次命令结束时释放。换序用分镜根的 id 和 ifMatch，将 set 换成本地 swap 数组（两个镜头短名，如 m2、m3）或 order 数组（全部子对象 ID）。"},
	{"content", "batch-refs", "read", "批量核对来源和使用方的准确版本", "", `{"targets":["SHOT_ID",{"target":"BLOCK_ID","version":1}],"direction":"both"}`, "同一 at 下按输入顺序返回 1 至 500 项，direction 可用 in、out、both。缺项标 NOT_FOUND，续查对应目标的 offset。"},
	{"content", "catalog", "read", "按业务顺序列出对象", "parent target kind type fields at version formalVersion includeFormal offset limit workspace", `{"parent":"BOARD_ID","fields":["id","position","key"]}`, "parent、target、类型筛选分开用。fields 可选 children 按顺序列子项 ID，refPins 省略 refs 中的 hash。单稿集数用 parent=剧本 ID；kind=episode 跨稿列出，用 root 区分。列剧本下的集或按 kind 查 episode、storyboard 默认每页 100 条，其余 40 条。续页沿用 at，将 nextOffset 传给 offset。"},
	{"content", "read", "read", "读取对象、正文、版本和摘要", checkout, `{"target":"workspace/progress.md"}`, "传 as 指定作品格式。--raw 只适用于 text。"},
	{"content", "checkout", "read", "检出可交回的正文与取材依据", checkout, `{"target":"EPISODE_ID"}`, "交回时 basisFile 需要完整检出。可用 --compact --full-out NEW_FILE。"},
	{"content", "locate", "read", "在检出范围内定位短名", "basis basisFile keys sourceKeys", `{"basisFile":"checkout.json","keys":["m1"]}`, "使用同一份完整检出，保留原始 basis。keys 复核整树。原著只读选段改用 sourceKeys，核对选段、章节与顺序，另列范围外变化。"},
	{"content", "list", "read", "浏览根或指定对象的子项", "target workspace kind root at offset limit", `{"target":"SCRIPT_ID"}`, ""},
	{"content", "search", "read", "在可见正文中搜索文字", "", `{"q":"归来","kind":"block"}`, "普通检索查原文与对象 ID，默认每页 8 项，按 at 和 nextOffset 翻页。root 可限稿。countOnly=true 数命中对象，summaryOnly=true 仅列定位。kind=shot 可用 groupBy=board 分稿列本页镜号，仍按命中镜头分页。duplicates=true 查相同对白块或镜头画面。kind=shot 默认 pictureMatch=fields 逐项比较起幅、动作、落幅，text 比较合并文字。词面命中不能证明出镜。"},
	{"content", "original", "read", "取回导入的小说原文", "target at", `{"target":"NOVEL_ID"}`, ""},
	{"content", "schema", "read", "查看标准产物或响应结构", "format", `{"format":"catalog/1"}`, "format 必填，限 novel/1、screenplay/1、storyboard/2、catalog/1、history/1。资产批次查 studio help asset plan。"},
	{"content", "types", "read", "列出已登记的通用资产类型", "limit offset", "", ""},
	{"content", "assets", "read", "按类型查通用资产", "type field value limit offset", `{"type":"prop"}`, "field 和 value 一起填写。field 按 data 顶层键原样匹配，支持中文和标点。制作资产及跨镜关系用 studio help asset。"},
	{"edit", "import", "write", "导入标准产物或小说", productArgs + commitArgs, "@product.json", "直接传带 format 的标准产物时自动生成 requestId。productFile 可含 product 和配套 links、records、noteRefs、sourceBasis、sourceKeys。外层字段不能重复或拼错。单次导入可用 --with-lock ACTOR，完成即释放。"},
	{"edit", "preview", "read", "预览整稿或批量编辑", editArgs + commitArgs, "@request.json", "沿用 submit 的业务校验。按 ID 改旧稿须带 base 和 baseHash。核对 data.summary 与 data.plan，预览不保存。换序在分镜根传完整 order，两镜互换用本地 save 的 swap。换版可带 boardBasis、原成员的 order 和锚定的 insert，先换序后插镜。"},
	{"edit", "validate", "read", "预检提交请求", editArgs + commitArgs, "@request.json", "按 submit 规则试算整笔请求，旧稿按 ID 编辑要带 base 和 baseHash，候选也一样。核对 data.summary，不写入项目。"},
	{"edit", "submit", "write", "提交作品或一批编辑", editArgs + commitArgs, "@request.json", "先 preview。省略 refs 保留引用，空数组清除可改引用，null 会报错。换版保留原笔记版本，核对 warnings。单次提交可用 --with-lock ACTOR，完成即释放。小说选段 sourceKeys 仅用于内部笔记或剧本取材。编辑旧稿带 base 和 baseHash，或凭原检出 basis 用短名。storyboard/2 新稿以单集检出为依据，按 scenes 和 shots 交回，填实际 audio 和预估秒数 duration。回执 data.summary 核对本次写入。换序在分镜根传完整 order，两镜互换用本地 save 的 swap。换版可带 boardBasis、原成员的 order 和锚定的 insert，先换序后插镜。"},
	{"edit", "receipt", "read", "按 requestId 核对已保存回执", "requestId", `{"requestId":"edit-1"}`, ""},
	{"edit", "proposal", "read", "核对候选内容、保护和冲突", "target workspace at", `{"target":"CANDIDATE_ID"}`, "默认隐藏未公开的笔记引用。管理方可传 workspace=both 查看完整请求、referenceInputs 和冲突详情。"},
	{"edit", "adopt", "write", "明确采用候选", "candidate confirm" + commitArgs, `{"candidate":"CANDIDATE_ID","confirm":true,"requestId":"adopt-1"}`, "先核对 proposal。省略引用版本时以提候选时读到的版本为准。变更后重新审稿，明确指定的历史引用不会自动升级。"},
	{"edit", "reject", "write", "拒绝候选并保留记录", "candidate" + commitArgs, `{"candidate":"CANDIDATE_ID","requestId":"reject-1","reason":"保留原稿"}`, ""},
	{"project", "handoff", "read", "接手时检查双区变化和待办", "after limit workspace config plan", `{"after":0,"limit":3}`, "用 config、plan 指定内部路径。无规划也能识别配置。多套时看 planningChoices，同一配置有多份规划时仍返回 config。查看 planProgress 缺口、draftProgress 待核草稿、pendingCount、openCount、changedReferences 和截断标记。用 change-summary 核实 recentBoardHint 的建议范围。"},
	{"project", "brief", "read", "查看近期保存和未同步文件", "limit workspace", `{"limit":3}`, "概览覆盖双区，可传 workspace=both。"},
	{"project", "overview", "read", "浏览作品根对象", "workspace kind root limit offset", `{"workspace":"both"}`, ""},
	{"project", "status", "read", "查看磁盘、诊断、Git 和写锁", "limit workspace", "", "状态覆盖双区，可传 workspace=both。"},
	{"project", "change-summary", "read", "按保存倒序查看动作、集号、分镜和镜头改动类型", "", `{"workspace":"both","limit":20}`, "按整次保存分页。target 可限定对象树。传 requestIds 数组核对实际保存及现状，workspace=both 包含笔记。notFound 不能判定成败。用 shot-context 对照，摘要不推进 changes 位置。"},
	{"project", "changes", "read", "从指定位置读取变化", "", `{"workspace":"both","after":0,"limit":40}`, "完整读完 next 指向的所有页后再记录 through。"},
	{"project", "live", "read", "读取磁盘工作稿或 Git 版本", "workspace target version", `{"target":"ID","version":"work"}`, ""},
	{"project", "graph", "read", "遍历工作稿的取材关系", "", `{"target":"ID","direction":"outgoing","depth":2}`, "incoming 查使用方，outgoing 查上游。用 next 作为 cursor。"},
	{"project", "impact", "read", "统计直接取材变化和待确认影响", "", `{"collection":"shots","locate":true}`, "locate 定位镜头，groupBy=episode 按集去重，二者不能混用。hasMore 为真时保留条件，用 next 续传 cursor。"},
	{"project", "evidence", "read", "核对工作稿的原始取材", "target source kind workspace version", `{"target":"USER_ID","source":"SOURCE_ID"}`, ""},
	{"project", "shot-context", "read", "按分镜依据展开剧本、声音、邻镜和修改前后，复核原话与制作疑点", "", `{"after":3,"at":7,"selection":"affected","neighbors":1,"targetMs":60000}`, "target 指镜头、分镜、单集或剧本。分镜可加 shotKey 定位短名。也可单用 boardIds 按传入顺序查 1 到 100 稿。整稿 outline 可加 includeScript 取各稿的依据原文。只传 after 按区间找受影响的分镜。selection 为 all、changed 或 affected，outline=true 看精简画面、声音、场次与关联，summaryOnly 省去逐镜正文。speechSummary=true 按整稿和发声者汇总声音条数、字数和镜长，不合并多稿。targetMs 是单集目标毫秒数。缺镜长时不报总长，已知部分超出目标时另列 knownOverTargetMs。review 列出整稿缺项。整稿可传 compareSpeech=true 对照原话和发声者的逐字差异（含标点）。terms 为字面检索词数组。手工关联与自动定位分列，逐镜核对台词、动作和镜长。每页按分镜计。"},
	{"project", "episode-context", "read", "提取单集规划和来源", "target number config plan planLines draftKeys previousEpisode noPlan noPrevious textLimit after limit workspace memory offset", `{"target":"EPISODE_ID","planLines":[2,3]}`, "已有集传 target。草稿传 number，按第01集、第一集等独立标题定位，带上 @约束。总纲行号见 preambleLines，超长约束按 constraintLines 从同版规划回读。传 previousEpisode 明确指定已采用的上集 ID。优先用指定路径，其次用本集依据。草稿传 noPlan 或 noPrevious 为 true 可分别略过规划或上集，保留配置。传 draftKeys 核对其他集短名冲突。current.creativeBasis 给出私有创作依据。单传 memory 笔记路径反查草稿、采用集和关联分镜，用 offset 翻页。"},
	{"project", "sync", "write", "预览或确认外部手改", "paths" + confirmation, "", "先预览，再持锁发送相同 paths、previewId、confirm=true 和 requestId。受保护文件请按 otherPaths 另选文件重新预览，同一文件不能拆分。"},
	{"version", "history", "read", "查看单项或子树修改历史", "", `{"target":"ID","scope":"tree"}`, "按提交倒序返回。"},
	{"version", "diff", "read", "比较同一对象的两次修订", "target from to at", `{"target":"ID","from":1,"to":2}`, ""},
	{"version", "formal-versions", "read", "列出业务定稿", "target at offset limit", `{"target":"ID"}`, ""},
	{"version", "formal-diff", "read", "比较定稿和现稿或另一份定稿", "target from to at offset limit", `{"target":"ID","from":1}`, "省略 to 时对比已保存现稿。"},
	{"version", "finalize", "write", "预览或确认对象定稿", "target base baseHash expectedFormalVersion allowDraftDependencies" + confirmation, `{"target":"ID"}`, "先核对 warnings 和 blockers。plan.confirmInput 已含目标、previewId、base、baseHash、expectedFormalVersion 和依赖选择。管理方获准后再补 confirm、reason 与新 requestId。"},
	{"version", "restore", "write", "预览或按历史修订恢复", "target at version formalVersion field scope base" + confirmation, `{"target":"SHOT_ID","version":1,"base":2,"field":"durationMs"}`, `version 选历史修订，base 填当前修订。通用资产 field 取 data 的顶层原键，支持中文。预览核对 data.summary 和 data.plan.written[] 的 before.fields.durationMs → source.fields.durationMs。
持锁确认时原请求加 {"confirm":true,"previewId":"取自 data.previewId","requestId":"NEW_ID"}，新增修订。`},
	{"version", "versions", "read", "列出 Git 正式版本", paging, "", ""},
	{"version", "tree-history", "read", "查看子树的 Git 变更", "target " + paging, `{"target":"ID"}`, "目标须在 Git 正式版本中出现过。逐次保存的修订用 history 查。"},
	{"version", "project-diff", "read", "比较工作稿和 Git 版本", "from to id target subtree collection path workspace reviewToken " + paging, `{"limit":30}`, "审查时每页传相同 reviewToken。hasMore 为真时保留条件，用 next 续传 cursor，分别核对 fileCount 和 objectCount。"},
	{"version", "review", "read", "核验项目并生成快照审查凭据", "", "", "先检查未同步文件和诊断。after 到 through 是保存区间。仅返回汇总，仍需用 token 逐页查 project-diff 和另查双区 impact。"},
	{"version", "snapshot", "manage", "确认创建 Git 正式版本", "reviewToken message confirm", `{"reviewToken":"FROM_REVIEW","message":"归档","confirm":true}`, "管理方持锁并审查全部 project-diff 后才可执行。"},
	{"admin", "init", "manage", "初始化新作品", "title", `{"title":"新作品"}`, "保留已有作品和旧库。"},
	{"admin", "demo", "manage", "在新目录创建示例作品", "", "", ""},
	{"admin", "lock-status", "read", "检查当前写锁", "", "", ""},
	{"admin", "lock", "manage", "取得独占写会话", "actor ttl", `{"actor":"agent/editor","ttl":900}`, "ttl 为 1 到 3600 秒，默认 900。--raw 仅输出 STUDIO_SESSION，失败看标准错误。申请冲突看 error.details.owner 和 expiresAt，状态变化时用 lock-status 复查。到期前 renew，退出时 unlock，凭据不要写进日志。已审查的单笔 save、submit、import 或 media-upload、media-select 确认请求可改用 --with-lock ACTOR，独占 120 秒以内，结束即释放。"},
	{"admin", "renew", "manage", "续期当前会话", "ttl", `{"ttl":900}`, "使用现有 STUDIO_SESSION，默认 900 秒，上限 3600 秒。返回 expiresAt。无需 --raw。过期后重新领锁并核对版本和回执。"},
	{"admin", "unlock", "manage", "释放当前写锁", "", "", "沿用当前 STUDIO_SESSION，执行 unlock 不加 --raw，核对 locked=false。"},
	{"admin", "check", "read", "检查存储和历史完整性", "", "", ""},
	{"admin", "backup", "manage", "创建并核验独立备份", "destination", `{"destination":"NEW_DIR"}`, "目标目录必须未占用。"},
	{"admin", "rebuild", "manage", "重建内存视图并核对数据", "destination", "", ""},
	{"admin", "track", "manage", "检查受管文件状态", "", "", ""},
	{"admin", "recover", "manage", "诊断或重放中断的事务", "preview confirm", `{"preview":true}`, "preview 与 confirm 二选一。重放前保留原件与现场。"},
	{"admin", "serve", "manage", "启动本机 HTTP 服务", "port watch allowFinalize", `{"port":7357,"watch":true}`, "默认监听 127.0.0.1。退出后写锁保持到主动解锁或过期。"},
	{"delivery", "export", "read", "单项导出或打包", "output selectionFile", `{"target":"BOARD_ID","format":"md"}`, `单项 target 支持 md（默认）、json。分镜另有 text（逐镜文字稿）、csv（简表）、shotlist（制作表），剧本或单集另有 fountain。--raw 取正文。
整季用 {"format":"zip","preview":true,"episodeIndex":true} --json-out 预览.json。episodeIndex 仅用于剧本 ZIP 预览，正式打包时省略。多稿用 boardByEpisode（集对象 ID 到分镜对象 ID），可选 checklist。剧本包默认不附小说，按授权用 novelId 附指定原文，includeAssetNotes=true 附全局资产引用笔记。仅归档小说用 format=zip 和小说 target。按需用 asset audit --selection-file 预览.json 核对逐镜登记。核对后用 {"selectionFile":"预览.json"} 按相同保存号与稿件打包。默认保存到 deliveries/，可传 output 指定作品目录外的新路径。`},
	{"delivery", "release", "write", "签发审核过的内容", "requestId", `{"target":"ID","format":"md","confirm":true,"requestId":"release-1"}`, "需要明确确认。单稿格式与 export 相同，分镜可用 text 签发逐镜文字稿。released 按 ID 取签发原件。"},
	{"delivery", "released", "read", "读取冻结的签发内容", "target", `{"target":"RELEASE_ID"}`, ""},
}
