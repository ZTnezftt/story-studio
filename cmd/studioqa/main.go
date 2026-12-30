package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const help = `StoryStudio QA v1 — independent QA worktree, never a creative project.
studio-qa --dir QA [--role qa|dev --actor NAME] [--json] COMMAND [options]

Read:
  list                       All current statuses (including legacy archives)
  ready                      --role dev: open/unblocked; --role qa: awaiting QA
  show ID                    Current contract; --json includes revision
  history ID                 Full history, including superseded contract
  template new|amend|handoff|review   JSON input skeleton, no writes
  verify [--base REF --staged]       Verify canonical records and append-only delta

Write (role + unique actor required):
  new ID --input FILE [--legacy]     QA creates; --legacy imports active old ID
  amend ID --expect REV --input FILE --note REASON  QA replaces current contract
  claim ID --expect REV --note REASON              Dev claims/takes over
  handoff ID --expect REV --input FILE              Assigned dev delivers
  review ID --expect REV --input FILE               QA passes/returns
  reopen ID --expect REV --note REASON              QA reopens closed
  note ID --expect REV --note TEXT                 Either role adds evidence

FILE can be '-' (stdin). Use show to obtain revision; every write appends an event.
Role names are workflow checks, not Git identity authentication.
Before committing QA changes: git add .tickets && studio-qa --dir QA --role ROLE --actor NAME verify --base HEAD --staged
`

type summary struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Priority int      `json:"priority,omitempty"`
	Owner    string   `json:"owner,omitempty"`
	Revision int      `json:"revision,omitempty"`
	Blocked  []string `json:"blocked,omitempty"`
	Legacy   bool     `json:"legacy,omitempty"`
}

func jsonOut(w io.Writer, v any) error {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(v)
}
func output(w io.Writer, v summary, asJSON bool) error {
	if asJSON {
		return jsonOut(w, v)
	}
	_, e := fmt.Fprintf(w, "%s\t%s\tP%d\trev=%d\t%s\t%s\tblocked=%s\n", v.ID, v.Status, v.Priority, v.Revision, v.Owner, v.Title, strings.Join(v.Blocked, ","))
	return e
}
func main() {
	if e := run(os.Args[1:], os.Stdin, os.Stdout); e != nil {
		fmt.Fprintln(os.Stderr, "studio-qa:", e)
		os.Exit(1)
	}
}
func run(args []string, in io.Reader, out io.Writer) error {
	g := flag.NewFlagSet("studio-qa", flag.ContinueOnError)
	g.SetOutput(io.Discard)
	dir := g.String("dir", "", "QA worktree")
	role := g.String("role", "", "qa or dev")
	actor := g.String("actor", "", "actor identifier")
	asJSON := g.Bool("json", false, "JSON output")
	if len(args) == 0 || oneOf(args[0], "help", "--help", "-h") {
		fmt.Fprint(out, help)
		return nil
	}
	if e := g.Parse(args); e != nil {
		return fmt.Errorf("%w; see studio-qa help", e)
	}
	rest := g.Args()
	if len(rest) == 0 {
		return fmt.Errorf("missing command; see studio-qa help")
	}
	cmd := rest[0]
	rest = rest[1:]
	if cmd == "help" {
		fmt.Fprint(out, help)
		return nil
	}
	if cmd == "template" {
		if len(rest) != 1 {
			return fmt.Errorf("template needs new/amend/handoff/review")
		}
		switch rest[0] {
		case "new", "amend":
			return jsonOut(out, Issue{Kind: "bug", Area: "code", Severity: "friction", Priority: 2, RequiredReview: "", Dependencies: []string{}})
		case "handoff":
			return jsonOut(out, Handoff{Decision: "fix"})
		case "review":
			return jsonOut(out, Review{Verdict: "", Mode: "", Intervention: ""})
		default:
			return fmt.Errorf("unknown template")
		}
	}
	if *dir == "" {
		return fmt.Errorf("--dir QA is required")
	}
	root, e := filepath.Abs(*dir)
	if e != nil {
		return e
	}
	// Resolve the worktree itself, but refuse symlinked .tickets/native.
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return e
	}
	if e = safeDir(root); e != nil {
		return e
	}
	if cmd == "verify" {
		f := flag.NewFlagSet(cmd, flag.ContinueOnError)
		f.SetOutput(io.Discard)
		base := f.String("base", "", "Git base")
		staged := f.Bool("staged", false, "Git index")
		if e = f.Parse(rest); e != nil {
			return e
		}
		if f.NArg() != 0 || *staged && *base == "" {
			return fmt.Errorf("verify [--base REF --staged]")
		}
		var now FileSet
		if *staged {
			now, e = gitFiles(root, "", true)
		} else {
			now, e = diskFiles(root)
		}
		if e != nil {
			return e
		}
		b, e := load(now)
		if e != nil {
			return e
		}
		if *base != "" {
			if !oneOf(*role, "qa", "dev") || !actorRE.MatchString(*actor) {
				return fmt.Errorf("delta verify requires --role and --actor for this commit")
			}
			old, e := gitFiles(root, *base, false)
			if e != nil {
				return e
			}
			if e = verifyDelta(old, now, *role, *actor); e != nil {
				return e
			}
		}
		if *asJSON {
			return jsonOut(out, map[string]any{"verified": true, "native": len(b.Tickets), "legacy": len(b.Legacy), "deltaChecked": *base != ""})
		}
		fmt.Fprintf(out, "verified: native=%d legacy=%d deltaChecked=%t\n", len(b.Tickets), len(b.Legacy), *base != "")
		return nil
	}
	if oneOf(cmd, "list", "ready", "show", "history") {
		files, e := diskFiles(root)
		if e != nil {
			return e
		}
		b, e := load(files)
		if e != nil {
			return e
		}
		if oneOf(cmd, "show", "history") {
			if len(rest) != 1 {
				return fmt.Errorf("show/history ID")
			}
			id := rest[0]
			if t, ok := b.Tickets[id]; ok {
				if *asJSON {
					if cmd == "history" {
						return jsonOut(out, t)
					}
					return jsonOut(out, map[string]any{"id": t.ID, "current": b.States[id], "revision": len(t.Events), "blocked": b.blocked(id)})
				}
				raw := files[native+id+".md"]
				n := strings.Index(string(raw), markerEnd)
				current := raw[n+len(markerEnd):]
				if cmd == "show" { // Find the final history heading, not a heading in user evidence.
					// Derive current output from the renderer rather than interpreting arbitrary Markdown.
					current = renderCurrent(t, b.States[id])
				}
				_, e = out.Write(current)
				return e
			}
			if s, ok := b.Legacy[id]; ok {
				if *asJSON {
					return jsonOut(out, map[string]any{"id": id, "legacy": true, "status": s, "archive": string(files[legacy+id+".md"])})
				}
				_, e = out.Write(files[legacy+id+".md"])
				return e
			}
			return fmt.Errorf("unknown ticket %s", id)
		}
		if len(rest) != 0 || cmd == "ready" && !oneOf(*role, "qa", "dev") {
			return fmt.Errorf("list has no options; ready requires --role qa|dev")
		}
		rows := []summary{}
		for _, id := range ids(b) {
			if t, ok := b.Tickets[id]; ok {
				s := b.States[id]
				blocked := b.blocked(id)
				if cmd == "ready" && ((*role == "dev" && (s.Status != "open" || len(blocked) > 0)) || (*role == "qa" && s.Status != "awaiting_qa")) {
					continue
				}
				rows = append(rows, summary{ID: id, Title: s.Issue.Title, Status: s.Status, Priority: s.Issue.Priority, Owner: s.Owner, Revision: len(t.Events), Blocked: blocked})
			} else if cmd == "list" {
				s := b.Legacy[id]
				if s != "closed" {
					s = "legacy_needs_import"
				}
				rows = append(rows, summary{ID: id, Status: s, Title: "legacy archive (show to inspect)", Legacy: true})
			}
		}
		// Priority before ID; legacy archives after active native tickets.
		sortSummaries(rows)
		if *asJSON {
			return jsonOut(out, rows)
		}
		for _, r := range rows {
			if e = output(out, r, false); e != nil {
				return e
			}
		}
		return nil
	}
	if !oneOf(cmd, "new", "amend", "claim", "handoff", "review", "reopen", "note") {
		return fmt.Errorf("unknown command %s; see studio-qa help", cmd)
	}
	if !oneOf(*role, "qa", "dev") || !actorRE.MatchString(*actor) {
		return fmt.Errorf("writes require --role qa|dev and --actor NAME")
	}
	if len(rest) == 0 || !idRE.MatchString(rest[0]) {
		return fmt.Errorf("provide valid ticket ID")
	}
	id := rest[0]
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	input := f.String("input", "", "JSON file or -")
	expect := f.Int("expect", 0, "expected revision")
	note := f.String("note", "", "reason or evidence")
	adopt := f.Bool("legacy", false, "import active legacy")
	if e = f.Parse(rest[1:]); e != nil {
		return e
	}
	if f.NArg() != 0 {
		return fmt.Errorf("unexpected arguments")
	}
	needsInput := oneOf(cmd, "new", "amend", "handoff", "review")
	needsNote := oneOf(cmd, "amend", "claim", "reopen", "note")
	if needsInput != (*input != "") || needsNote != (strings.TrimSpace(*note) != "") || *adopt && cmd != "new" || (cmd == "new" && *expect != 0) || (cmd != "new" && *expect <= 0) {
		return fmt.Errorf("invalid options for %s; see help", cmd)
	}
	ev := Event{Action: cmd, Role: *role, Actor: *actor, Note: *note}
	if needsInput {
		var raw []byte
		if *input == "-" {
			raw, e = io.ReadAll(io.LimitReader(in, 2<<20))
		} else {
			raw, e = os.ReadFile(*input)
		}
		if e != nil {
			return e
		}
		if len(raw) >= 2<<20 {
			return fmt.Errorf("JSON input too large (2 MiB maximum)")
		}
		switch cmd {
		case "new", "amend":
			ev.Issue = &Issue{}
			e = decode(raw, ev.Issue)
		case "handoff":
			ev.Handoff = &Handoff{}
			e = decode(raw, ev.Handoff)
		case "review":
			ev.Review = &Review{}
			e = decode(raw, ev.Review)
		}
		if e != nil {
			return fmt.Errorf("input: %w", e)
		}
	}
	var result summary
	e = locked(root, func() error {
		files, e := diskFiles(root)
		if e != nil {
			return e
		}
		b, e := load(files)
		if e != nil {
			return e
		}
		t, ok := b.Tickets[id]
		if cmd == "new" {
			if ok {
				return fmt.Errorf("ticket exists; show %s to confirm receipt", id)
			}
			old, exists := files[legacy+id+".md"]
			if *adopt != exists || exists && b.Legacy[id] == "closed" {
				return fmt.Errorf("new collides with archived ticket; --legacy is only for active old IDs")
			}
			t = Ticket{Version: 1, ID: id}
			if exists {
				t.LegacyHash = digest(old)
			}
		} else {
			if !ok {
				return fmt.Errorf("native ticket not found; legacy tickets require QA import")
			}
			if len(t.Events) != *expect {
				return fmt.Errorf("revision conflict: actual=%d expected=%d; show before retry", len(t.Events), *expect)
			}
			if oneOf(cmd, "claim", "handoff") && len(b.blocked(id)) > 0 {
				return fmt.Errorf("dependencies not closed: %s", strings.Join(b.blocked(id), ", "))
			}
		}
		ev.At = time.Now().UTC().Format(time.RFC3339Nano)
		t.Events = append(t.Events, ev)
		body, e := encodeTicket(t)
		if e != nil {
			return e
		}
		files[native+id+".md"] = body
		next, e := load(files)
		if e != nil {
			return e
		}
		if cmd == "review" && ev.Review.Verdict == "pass" && len(next.blocked(id)) > 0 {
			return fmt.Errorf("dependencies not closed")
		}
		if e = persist(root, t, body, !ok); e != nil {
			return e
		}
		s := next.States[id]
		result = summary{ID: id, Title: s.Issue.Title, Status: s.Status, Priority: s.Issue.Priority, Owner: s.Owner, Revision: len(t.Events), Blocked: next.blocked(id)}
		return nil
	})
	if e != nil {
		return e
	}
	return output(out, result, *asJSON)
}
func sortSummaries(rows []summary) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Legacy != b.Legacy {
			return !a.Legacy
		}
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		return a.ID < b.ID
	})
}
