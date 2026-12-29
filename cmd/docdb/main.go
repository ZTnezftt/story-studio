// Command docdb is the DocDB 0.5.0 JSON CLI built with StoryStudio's
// embedded package. Use cmd/studio for StoryStudio business operations.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strconv"
	"strings"

	"story.studio/headless/third_party/docdb"
)

const version = "0.5.0"
const help = `DocDB · 本地版本化文档库
用法  docdb [-C 项目目录] [--scope public,internal | --all] [--at v1] [--pretty] 命令 [参数] [--format json|agent] [--json-out 新文件]
JSON 参数可用 - 从标准输入读取。默认只读 public，--all 表示项目管理权限。

默认输出标准 JSON。--format agent 显示紧凑标签，--json-out 同时保存本次完整 JSON 到库外新文件。
exec、query 与 stream 也可在每份请求中指定 "format":"agent"。stream 留存为逐行 JSON。
分页默认不超过 24 KiB，maxBytes 可设 1024–1048576，limit 每类 1–500 条。
继续时把 next 放入原请求的 cursor。get、basis、raw 和 status full 显式展开。
创建
  demo                         在空目录创建有正式版本 v1 的示例
  init                         为当前目录初始化独立 Git 仓库，保留已有配置
JSON 请求
  exec JSON                    用 op 选动作。默认只读，query 和 stream 始终只读
  exec '{"op":"describe"}'    带 --all 时还会列出保存操作与参数
  --all exec JSON              另支持 save、revision、receipt、session。写入只改工作区
  --all exec '{"op":"save","ops":[{"op":"update","id":"p38","ifMatch":"读取时的 revision","set":{"text":"新正文"}}]}'
查询
  stats [JSON]                 可见集合与引用统计
  query JSON                   过滤、投影、排序、分页和全文查询
  query '{"op":"describe"}'    查看只读操作、可见集合和运算符。加 collection 查看字段
  search 关键词 [集合]         中文原文子串匹配
  get ID                       显式展开对象并返回文件 revision
  refs ID [JSON]               incoming/outgoing、depth、kinds、limit、cursor
  basis 来源ID 目标ID [类型]   取回当时引用的草稿
  context ID [半径 [字段,...]] 同级前后项，默认半径 2
  context ID JSON              radius、fields 和分页选项
  stream                       每行一份查询 JSON，复用索引，空行跳过
  diff [JSON]                  仅比较授权对象，--all 比较完整文件与对象
  diff-fields JSON             按 id 续查宽对象的全部变化字段
管理（需要 --all）
  status [JSON|full]                工作区、Git、占用状态与诊断，full 展开全部路径
  check                        完整校验，存在错误时返回非零退出码
  refresh [路径] | rebuild     读取或重建内存索引
  session acquire [JSON]       领取跨命令写会话，可设 ttlSeconds，默认 900 秒
  session status               查看 busy、active 和到期时间，不返回令牌
  session renew [JSON] | session release   使用 DOCDB_SESSION 或 --session 续期或释放
                               领用后将 sessionToken 传给同一任务的每次写入
  revision 路径                获取已有集合文件的 revision，适用于空数组
  save JSON                    修改已有文件的每项操作都需要 ifMatch，pin 还需目标版本
  receipt 回执令牌 [JSON]      只读续查最近一份超长回执
  recover                      继续中断的批次，保留无法识别的外部改动
  diff [JSON]                  完整差异默认 base 到 work
                               limit 每类 1–500 条，默认 40。下一页将 next 传给 cursor
                               可用 reviewToken 核对整批审查内容
  raw 路径 [起点 [终点]]       展开文件差异两端的文本
  history ID [JSON]            读取对象历史，{"subtree":true} 按整棵子树汇总
  versions [JSON]              分页读取正式版本
  review                       返回 token、added、modified、deleted 和 hasMore
                               按文件计数，hasMore 表示超过 40 个变化文件
  commit 令牌 消息             提交审查过的内容
  restore JSON [令牌]          用 preview.next 继续，末页 token 用于确认
  restore-fields ID JSON       分页读取恢复预览中对象的变化字段
  repair-config [版本 [令牌]]  从正式版本预览或修复缺失、损坏的配置

例子
  docdb -C ./sample demo
  docdb -C ./sample query '{"op":"find","collection":"shots","where":{"duration":{">":2}},"select":["action"],"format":"agent"}'
  docdb -C ./sample query '{"collection":"paragraphs","fields":["text"]}' --format agent --json-out page.json
  docdb -C ./sample query '{"collection":"shots","filter":{"episode":4},"$search":"柜门"}'
  docdb -C ./sample query '{"filter":{"name":{"$fuzzy":"寿桂"}}}'
  docdb -C ./sample refs p38 '{"depth":2}'
  docdb -C ./sample --all review
  docdb -C ./sample --all diff '{"limit":5,"reviewToken":"审查令牌"}'
  docdb -C ./sample --all diff '{"limit":5,"reviewToken":"审查令牌","cursor":"上一页的 next"}'
`

type checkErr struct{ msg string }

func (e checkErr) Error() string { return e.msg }
func failure(e error) docdb.Doc {
	code := "error"
	switch {
	case errors.Is(e, docdb.ErrPageTooSmall):
		code = "page_too_small"
	case errors.Is(e, docdb.ErrConfig):
		code = "invalid_config"
	case errors.Is(e, docdb.ErrPending):
		code = "recovery_required"
	case errors.Is(e, docdb.ErrConflict):
		code = "conflict"
	case errors.Is(e, docdb.ErrSession):
		code = "invalid_session"
	case errors.Is(e, docdb.ErrSessionState):
		code = "session_state"
	case errors.Is(e, docdb.ErrBusy):
		code = "busy"
	case errors.Is(e, docdb.ErrNotFound):
		code = "not_found"
	case errors.Is(e, docdb.ErrInvalidCursor):
		code = "invalid_cursor"
	case errors.Is(e, docdb.ErrUnavailable):
		code = "index_unavailable"
	}
	msg := e.Error()
	if len(msg) > 2048 {
		msg = string([]rune(msg)[:min(512, len([]rune(msg)))]) + "…"
	}
	return docdb.Doc{"error": msg, "code": code}
}
func arg(s string) ([]byte, error) {
	if s != "-" {
		return []byte(s), nil
	}
	b, e := io.ReadAll(io.LimitReader(os.Stdin, 16<<20+1))
	if len(b) > 16<<20 {
		return nil, errors.New("JSON argument exceeds 16 MiB")
	}
	return b, e
}
func decode(s string, v any) error {
	b, e := arg(s)
	if e != nil {
		return e
	}
	return docdb.Decode(b, v)
}
func (c *client) stream(d interface{ Refresh() error }, reader func() *docdb.Reader, historical func(string) (*docdb.Reader, error)) error {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 4096), 16<<20)
	r := reader()
	for sc.Scan() {
		b := bytes.TrimSpace(sc.Bytes())
		if len(b) == 0 {
			continue
		}
		line := *c
		line.meta = docdb.Result{Op: "query"}
		var result any
		var e error
		if string(b) == ":refresh" {
			line.meta = docdb.Result{Op: "stats", At: "work"}
			e = d.Refresh()
			r = reader()
			if e == nil {
				result, e = r.Stats()
			}
		} else {
			var q docdb.Query
			if e = line.queryInput(b, &q); e == nil {
				selected := r
				switch line.meta.At {
				case "", "work":
					line.meta.At = "work"
				default:
					selected, e = historical(line.meta.At)
				}
				if e == nil {
					result, e = line.execute(selected, q)
				}
			}
		}
		if e != nil {
			line.meta = docdb.Result{Op: "error"}
			result = line.failure(e)
		}
		if e = line.emit(result); e != nil {
			return e
		}
	}
	return sc.Err()
}
func sessionCommand(dir, token string, args []string) (any, error) {
	if len(args) < 1 || len(args) > 2 {
		return nil, errors.New("expected session acquire [JSON], status, renew [JSON] or release")
	}
	var options docdb.SessionOptions
	if len(args) == 2 {
		if args[0] != "acquire" && args[0] != "renew" {
			return nil, errors.New("unexpected session arguments")
		}
		var fields map[string]int
		if err := decode(args[1], &fields); err != nil {
			return nil, err
		}
		// Omitted TTL means default/keep. Do not turn explicit zero or null
		// into a successful 15-minute acquisition by accident.
		if fields == nil {
			return nil, errors.New("expected session options object")
		}
		for name, n := range fields {
			if name != "ttlSeconds" || n < 1 || n > docdb.MaxSessionSeconds {
				return nil, fmt.Errorf("expected ttlSeconds between 1 and %d", docdb.MaxSessionSeconds)
			}
			options.TTLSeconds = n
		}
	}
	return sessionAction(dir, token, args[0], options)
}

func sessionAction(dir, token, action string, options docdb.SessionOptions) (any, error) {
	switch action {
	case "acquire":
		if token != "" {
			return nil, errors.New("acquire takes no existing token; use renew or clear DOCDB_SESSION")
		}
		return docdb.AcquireSession(dir, options)
	case "renew":
		return docdb.RenewSession(dir, token, options)
	case "status":
		return docdb.SessionStatus(dir)
	case "release":
		if err := docdb.ReleaseSession(dir, token); err != nil {
			return nil, err
		}
		return docdb.Doc{"released": true}, nil
	}
	return nil, errors.New("unknown session operation")
}

func run(dir, scope, at, session string, all bool, args []string) (any, error) {
	c := client{stdout: os.Stdout, stderr: os.Stderr}
	return c.run(dir, scope, at, session, all, args)
}

func (c *client) run(dir, scope, at, session string, all bool, args []string) (any, error) {
	cmd := args[0]
	a := args[1:]
	c.meta.Op = cmd
	switch cmd {
	case "refs", "context", "history":
		if len(a) > 0 {
			c.meta.ID = a[0]
		}
	}
	var query docdb.Query
	fail := func() (any, error) { return nil, fmt.Errorf("invalid arguments for %q; see docdb help", cmd) }
	switch cmd {
	case "help":
		fmt.Fprint(c.stdout, help)
		return nil, nil
	case "version":
		return docdb.Doc{"version": version}, nil
	case "demo", "init":
		if len(a) != 0 || at != "" {
			return fail()
		}
		if cmd == "demo" {
			if session != "" {
				return nil, docdb.ErrSession
			}
			return docdb.Demo(dir)
		}
		if e := docdb.InitInSession(dir, session); e != nil {
			return nil, e
		}
		return docdb.Doc{"initialized": true}, nil
	case "diff", "diff-fields":
		if at != "" {
			return fail()
		}
	case "get", "search", "query", "exec", "stats", "context", "refs", "basis", "stream":
		c.meta.At = at
		if cmd == "query" || cmd == "exec" {
			if len(a) != 1 {
				return fail()
			}
			raw, err := arg(a[0])
			if err != nil {
				return nil, err
			}
			if err = c.queryInput(raw, &query); err != nil {
				return nil, err
			}
			at = c.meta.At
			if cmd == "exec" {
				if _, exists := ownerParams[c.meta.Op]; exists {
					return c.ownerRequest(dir, session, all)
				}
				// Authorize the same immutable Reader as a normal query.
				cmd = "query"
			}
		}
		if c.meta.At == "" {
			c.meta.At = "work"
		}
	default:
		if at != "" {
			return nil, errors.New("--at only applies to read commands")
		}
		if !all {
			return nil, fmt.Errorf("%s is a project-owner operation; use --all before the command", cmd)
		}
	}
	if cmd == "session" {
		return sessionCommand(dir, session, a)
	}
	if cmd == "recover" {
		if len(a) != 0 {
			return fail()
		}
		if e := docdb.RecoverInSession(dir, session); e != nil {
			return nil, e
		}
		return docdb.Doc{"pending": false}, nil
	}
	atArg := func(n int) string {
		if n < len(a) {
			return a[n]
		}
		return ""
	}
	pageOpts := func(pos int) (docdb.PageOptions, error) {
		var q docdb.PageOptions
		if len(a) < pos || len(a) > pos+1 {
			return q, fmt.Errorf("invalid arguments for %q", cmd)
		}
		if len(a) > pos {
			err := decode(a[pos], &q)
			return q, err
		}
		return q, nil
	}
	scopes := strings.Split(scope, ",")
	arch, e := docdb.OpenHistory(dir)
	if e != nil {
		return nil, e
	}
	switch cmd {
	case "review":
		if len(a) != 0 {
			return fail()
		}
		return arch.Review()
	case "repair-config":
		if len(a) > 2 {
			return fail()
		}
		if len(a) == 2 {
			return arch.RepairConfigInSession(session, a[0], a[1])
		}
		return arch.PlanConfigRepair(atArg(0))
	case "history":
		if len(a) < 1 || len(a) > 2 {
			return fail()
		}
		var request struct {
			docdb.PageOptions
			Subtree bool `json:"subtree,omitempty"`
		}
		if len(a) == 2 {
			if err := decode(a[1], &request); err != nil {
				return nil, err
			}
		}
		if request.Subtree {
			return arch.SubtreeHistoryPage(a[0], request.PageOptions)
		}
		return arch.HistoryPage(a[0], request.PageOptions)
	case "versions", "receipt":
		pos := 1
		if cmd == "versions" {
			pos = 0
		}
		q, err := pageOpts(pos)
		if err != nil {
			return nil, err
		}
		switch cmd {
		case "receipt":
			return arch.ReceiptPage(a[0], q)
		default:
			return arch.VersionsPage(q)
		}
	case "raw":
		if len(a) < 1 || len(a) > 3 {
			return fail()
		}
		if a[0] == "docdb.json" {
			return arch.RawConfig(atArg(1), atArg(2))
		}
		if atArg(1) != "work" && atArg(2) != "" && atArg(2) != "work" {
			return arch.RawDiff(a[0], atArg(1), atArg(2))
		}
	case "diff", "diff-fields":
		if len(a) > 1 {
			return fail()
		}
		var o docdb.DiffOptions
		if len(a) > 0 {
			if err := decode(a[0], &o); err != nil {
				return nil, err
			}
		}
		d := arch
		if o.From == "work" || o.To == "" || o.To == "work" {
			d, e = docdb.Open(dir)
			if e != nil {
				if all && cmd == "diff" && errors.Is(e, docdb.ErrConfig) {
					return arch.ConfigDiff(o)
				}
				return nil, e
			}
		}
		if cmd == "diff-fields" {
			if all {
				return d.DiffFields(o)
			}
			return d.ScopedDiffFields(o, scopes...)
		}
		if all {
			return d.Diff(o)
		}
		return d.ScopedDiff(o, scopes...)
	}
	type readAPI interface {
		Refresh() error
		Admin() *docdb.Reader
		Reader(...string) *docdb.Reader
	}
	var store readAPI = arch
	d := arch
	readCommand := false
	switch cmd {
	case "get", "search", "query", "stats", "context", "refs", "basis", "stream":
		readCommand = true
	}
	if readCommand && (at == "" || at == "work") {
		store, e = docdb.OpenReadOnly(dir)
		if e != nil {
			return nil, e
		}
	} else if (at == "" || at == "work") && cmd != "restore" && cmd != "restore-fields" {
		d, e = docdb.Open(dir)
		store = d
		if e != nil {
			if all && errors.Is(e, docdb.ErrConfig) && (cmd == "status" || cmd == "check") {
				if len(a) > 1 || len(a) == 1 && (cmd != "status" || a[0] != "full") {
					return fail()
				}
				s, err := arch.ConfigStatus()
				if err != nil {
					return nil, err
				}
				if cmd == "check" {
					return s, checkErr{"invalid project configuration"}
				}
				return s, nil
			}
			return nil, e
		}
	}
	current := func() *docdb.Reader {
		if all {
			return store.Admin()
		}
		return store.Reader(scopes...)
	}
	historical := func(name string) (*docdb.Reader, error) {
		if all {
			return d.AdminAt(name)
		}
		return d.At(name, scopes...)
	}
	var r *docdb.Reader
	if at != "" && at != "work" {
		r, e = historical(at)
		if e != nil {
			return nil, e
		}
	} else {
		r = current()
	}
	switch cmd {
	case "stats":
		q, err := pageOpts(0)
		if err != nil {
			return nil, err
		}
		return r.StatsPage(q)
	case "get":
		if len(a) == 1 {
			return r.Get(a[0])
		}
	case "query":
		value, err := c.execute(r, query)
		if err == nil && args[0] == "exec" && all && at == "" && c.meta.Op == "describe" && c.request["collection"] == nil {
			describeOwner(value)
		}
		return value, err
	case "search":
		if len(a) < 1 || len(a) > 2 || a[0] == "" {
			return fail()
		}
		return r.Find(docdb.Query{Search: a[0], Collection: atArg(1)})
	case "refs":
		if len(a) < 1 || len(a) > 2 {
			return fail()
		}
		var q docdb.RefQuery
		if len(a) == 2 {
			if e = decode(a[1], &q); e != nil {
				return nil, e
			}
		}
		return r.Refs(a[0], q)
	case "basis":
		if len(a) == 2 || len(a) == 3 {
			return r.Basis(a[0], a[1], atArg(2))
		}
	case "context":
		if len(a) < 1 || len(a) > 3 {
			return fail()
		}
		if len(a) == 2 && (a[1] == "-" || strings.HasPrefix(strings.TrimSpace(a[1]), "{")) {
			o := docdb.ContextOptions{Radius: 2}
			if e = decode(a[1], &o); e != nil {
				return nil, e
			}
			return r.ContextPage(a[0], o)
		}
		rad := 2
		var fields []string
		if len(a) >= 2 {
			rad, e = strconv.Atoi(a[1])
			if e != nil {
				return nil, e
			}
		}
		if len(a) == 3 {
			fields = strings.Split(a[2], ",")
		}
		return r.Context(a[0], rad, fields...)
	case "stream":
		if len(a) != 0 || at != "" {
			return fail()
		}
		return nil, c.stream(store, current, historical)
	case "status", "refresh", "rebuild", "check":
		if cmd == "status" {
			if len(a) == 1 && a[0] == "full" {
				return d.FullStatus()
			}
			q, err := pageOpts(0)
			if err != nil {
				return nil, err
			}
			return d.StatusPage(q)
		}
		if len(a) > 0 && (cmd != "refresh" || len(a) > 1) {
			return fail()
		}
		// This process just performed a complete open. Avoid a second
		// rebuild in a short-lived CLI while still validating the path.
		if cmd == "refresh" && len(a) == 1 {
			if e = d.RefreshPath(a[0]); e != nil {
				return nil, e
			}
		}
		s, e := d.Status()
		if e != nil {
			return nil, e
		}
		if cmd == "check" && s.Incomplete {
			return s, checkErr{"project has diagnostics"}
		}
		return s, nil
	case "revision":
		if len(a) != 1 {
			return fail()
		}
		rev, err := d.FileRevision(a[0])
		if err != nil {
			return nil, err
		}
		return docdb.Doc{"path": a[0], "revision": rev}, nil
	case "save":
		if len(a) != 1 {
			return fail()
		}
		raw, e := arg(a[0])
		if e != nil {
			return nil, e
		}
		var batch []docdb.Op
		if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
			e = docdb.Decode(raw, &batch)
		} else {
			batch = make([]docdb.Op, 1)
			e = docdb.Decode(raw, &batch[0])
		}
		if e != nil {
			return nil, e
		}
		return d.SaveInSession(session, batch...)
	case "raw":
		return d.RawDiff(a[0], atArg(1), atArg(2))
	case "restore-fields":
		if len(a) != 2 {
			return fail()
		}
		var req docdb.RestoreRequest
		if e = decode(a[1], &req); e != nil {
			return nil, e
		}
		return d.RestoreFields(req, a[0])
	case "commit":
		if len(a) == 2 {
			return d.CommitInSession(session, a[0], a[1])
		}
	case "restore":
		if len(a) < 1 || len(a) > 2 {
			return fail()
		}
		var req docdb.RestoreRequest
		if e = decode(a[0], &req); e != nil {
			return nil, e
		}
		if len(a) == 1 {
			return d.PlanRestore(req)
		}
		return d.RestoreInSession(session, req, a[1])
	}
	return fail()
}
func main() {
	// CLI-only, keep an explicit user setting. The embedded library never
	// adjusts a host process's garbage collector.
	if _, ok := os.LookupEnv("GOGC"); !ok {
		debug.SetGCPercent(35)
	}
	os.Exit(cli(os.Args[1:]))
}

func cli(args []string) int {
	return cliIO(args, os.Stdout, os.Stderr)
}

func cliIO(args []string, stdout, stderr io.Writer) int {
	c := client{stdout: stdout, stderr: stderr}
	flags := flag.NewFlagSet("docdb", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var jsonOut string
	addOutputFlags(flags, &c.out.Format, &jsonOut)
	dir := flags.String("C", ".", "project directory")
	pretty := flags.Bool("pretty", false, "pretty-print JSON")
	scope := flags.String("scope", "public", "comma separated read scopes")
	all := flags.Bool("all", false, "trusted owner mode")
	sessionFlag := flags.String("session", "", "write session token (prefer DOCDB_SESSION)")
	at := flags.String("at", "", "read a historical version")
	flags.Usage = func() { fmt.Fprint(stdout, help) }
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() == 0 {
		fmt.Fprint(stdout, help)
		return 0
	}
	session, supplied := os.LookupEnv("DOCDB_SESSION")
	c.out.Pretty = *pretty
	explicitScope := false
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "scope":
			explicitScope = true
		case "session":
			session, supplied = *sessionFlag, true
		}
	})
	// An explicit --scope public must not silently turn into an admin read.
	if *all && explicitScope {
		fmt.Fprintln(stderr, "--scope and --all cannot be combined")
		return 2
	}
	command, e := displayArgs(flags.Args(), &c.out.Format, &jsonOut)
	if e == nil {
		e = c.out.Validate()
	}
	if e == nil && command[0] == "stream" && *pretty {
		e = errors.New("--pretty cannot be used with stream")
	}
	if e != nil {
		c.report(e)
		return 2
	}
	if supplied && strings.TrimSpace(session) == "" {
		c.report(docdb.ErrSession)
		return 1
	}
	var archive jsonArchive
	if jsonOut != "" {
		if command[0] == "help" {
			c.report(errors.New("--json-out is not available for help"))
			return 2
		}
		archive.file, e = openJSONOut(*dir, jsonOut)
		if e != nil {
			c.report(e)
			return 1
		}
		c.out.JSONOut = &archive
	}
	out, e := c.run(*dir, *scope, *at, session, *all, command)
	saved := e == nil && out != nil && c.meta.Op == "save"
	var check checkErr
	if out != nil && (e == nil || errors.As(e, &check)) {
		if err := c.emit(out); err != nil {
			e = err
		}
	}
	if archive.file != nil {
		// A terminal failure cannot invalidate a complete single response.
		keep := e == nil || errors.As(e, &check) || command[0] != "stream" && archive.complete
		if err := finishJSONOut(archive.file, keep); err != nil {
			e = err
		}
	}
	if e != nil {
		if saved {
			e = &docdb.RequestError{Code: "SAVED_OUTPUT_FAILED", Message: "saved, but output failed; check the worktree and do not replay: " + e.Error()}
		}
		c.report(e)
		return 1
	}
	return 0
}
