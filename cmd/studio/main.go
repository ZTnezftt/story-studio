package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"story.studio/headless/internal/studio"
)

const usage = `StoryStudio · local headless fiction studio · DocDB 0.5.0
  studio DIR demo                  create a new project with embedded sample data
  studio DIR lock '{"actor":"agent/editor","ttl":900}'    --raw prints STUDIO_SESSION only
  studio DIR lock-status | renew | unlock
         lock and renew accept ttl of 1..3600 seconds (default 900)
  studio DIR brief                 review recent activity, pending files and open proposals
  studio DIR handoff               bounded overview of disk, saved events and formal baseline
  studio DIR episode-context '{"target":"EPISODE_ID","planLines":[2,3]}'
  studio DIR OP [JSON | @request.json] --compact [--full-out NEW_FILE]
  studio DIR changes '{"workspace":"both","after":0}' --compact    group rows within each page
  studio DIR locate '{"basisFile":"book.json","keys":["p1","p3"]}'
  studio DIR finalize '{"target":"ID"}'   preview current object or entire subtree
  studio DIR formal-versions '{"target":"ID"}'    limit=0 uses 40, continue with nextOffset as offset
  studio DIR formal-diff '{"target":"ID","from":1,"to":2}'    omit to for saved draft
  studio DIR read '{"target":"ID","formalVersion":1}'   pinned approval, not a Git snapshot
  studio DIR restore '{"target":"ID","version":1}'   preview; confirm with previewId and requestId
  studio DIR init '{"title":"格式测试"}'
  studio DIR overview '{"workspace":"both"}'
  studio DIR OP [JSON | @request.json]
  studio DIR checkout '{"target":"EPISODE_ID"}'   data.product + data.basis
  studio DIR read '{"target":"workspace/progress.md"}'    --raw for plain text
  studio DIR preview '{"mode":"candidate","basisFile":"episode.json","edits":[{"key":"b4","set":{"text":"..."}}]}' --compact
  studio DIR                          read NDJSON from stdin (optional "view":"compact")
  studio DIR import @product.json     import standard product with a content-based request ID
  studio DIR submit @request.json     productFile may bundle product, links, records, sourceBasis
  studio DIR preview @request.json    basisFile accepts the original checkout response
  studio DIR proposal '{"target":"CANDIDATE_ID"}'   check proposer, protections and conflicts
  studio DIR released '{"target":"RELEASE_ID"}'     read frozen content and manifest
  studio DIR search '{"q":"text","workspace":"both"}'   creative (default), internal or both
  studio DIR export                download the current work as a new ZIP in this directory
  studio DIR export '{"output":"story.zip"}'     choose an unused output filename
  studio DIR export '{"preview":true}'           list ZIP contents and warnings
  studio DIR export '{"format":"zip","target":"SCRIPT_ID","boardByEpisode":{"EPISODE_ID":"BOARD_ID"},"checklist":true,"preview":true}'
         preview and checklist apply to ZIP only. A target alone exports one object as Markdown.
  studio DIR export '{"target":"ID","format":"fountain"}' --raw
  studio DIR export '{"target":"ID","format":"shotlist"}' --raw
  studio DIR export '{"target":"ID","format":"md"}' --raw

  studio DIR status                external file edits, diagnostics, Git and lease
  studio DIR sync                  preview edits; confirm + previewId + requestId to save
  studio DIR impact '{"workspace":"both"}'        directly changed evidence, including pending edits
  studio DIR impact '{"groupBy":"episode"}'       deduplicate affected shots per episode
  studio DIR impact '{"collection":"shots","locate":true}'   include shot locations
  studio DIR graph '{"target":"ID","direction":"outgoing","depth":2}'   follow evidence upstream
         for impact and graph, pass next as cursor on subsequent pages
  studio DIR live '{"target":"ID"}'   inspect the disk object; version "v1" reads a milestone
  studio DIR evidence '{"target":"USER_ID","source":"SOURCE_ID"}'   inspect a pinned source
  studio DIR find '{"query":{"collection":"shots","filter":{"key":"e4m16"}}}'
  studio DIR project-diff          last formal version against work; from/to accept "v1" etc.
  studio DIR review                get a review token for project-diff and snapshot
  studio DIR snapshot '{"message":"milestone","reviewToken":"TOKEN","confirm":true}'
  studio DIR versions | tree-history '{"target":"BOARD_ID"}'
  studio DIR check | rebuild       verify the DocDB archive or rebuild the in-memory view
  studio DIR backup '{"destination":"NEW_DIR"}'   verified, independent copy
  studio DIR recover '{"preview":true}'           inspect pending files and conflicts without writing
  studio DIR recover '{"confirm":true}'           recheck and resume a disrupted DocDB batch
  studio DIR serve '{"port":7357,"watch":true}'   loopback HTTP, prints URL and temporary token
         exit preserves an active lease. Use the same session to unlock or wait for expiry.
  studio DIR catalog               public roots, or filter by kind, type, target or parent
  studio DIR catalog '{"parent":"BOARD_ID","limit":20}'    ordered shots, pinned with at
  studio DIR history '{"target":"ID","scope":"tree","after":0}'    newest first
  studio DIR schema '{"format":"catalog/1"}'      response data schema (also history/1)
  studio DIR types                 list registered public asset schemas
  studio DIR assets '{"type":"prop"}'   read approved asset data from DocDB
init overview list schema read checkout changes diff refs search original receipt
import validate preview submit proposal adopt reject export release released backup

Content writes require an active session and requestId. Existing edits use
target + base + baseHash (from read data.hash), or key + original checkout basisFile.
Importing a product file generates requestId.
Use --compact for import, preview, validate, submit, adopt, reject, receipt, read,
checkout, locate, catalog, changes, brief, status, handoff and episode-context.
Append --full-out NEW_FILE to keep the full response outside the project.
Only a full checkout can be used as a basisFile. See design/headless/cli-agent-findings.md.
Confirmation requires confirm=true and the exact previewId for sync, restore and finalize.
For finalize send base, baseHash, expectedFormalVersion from plan plus reason.
Approval requires human/* or agent/manager. See design/headless/formal-versions.md.
Use the logical workspace/ path for notes. Keep the DocDB metadata header intact.
See README.md for authoring, backups, and .agents/skills/story-project for handoff.
`

func load(path string) (studio.M, error) {
	data, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	return studio.Parse(data)
}
func prepare(op, arg string) (studio.M, error) {
	var r studio.M
	var e error
	if strings.HasPrefix(arg, "@") {
		r, e = load(arg[1:])
	} else {
		r, e = studio.Parse([]byte(arg))
	}
	if e != nil {
		return nil, e
	}
	if op != "" {
		if r["op"] != nil && r["op"] != op {
			return nil, fmt.Errorf("operation mismatch")
		}
		if op == "import" && r["format"] != nil {
			contents, _ := json.Marshal(r)
			r = studio.M{"product": r, "requestId": fmt.Sprintf("import-%x", sha256.Sum256(contents))}
		}
		r["op"] = op
	}
	for _, k := range []string{"product", "basis"} {
		if file, ok := r[k+"File"].(string); ok {
			if r[k] != nil {
				return nil, fmt.Errorf("ambiguous %s", k)
			}
			val, e := load(file)
			if e != nil {
				return nil, e
			}
			if k == "product" && val["product"] != nil {
				for _, name := range []string{"links", "records", "sourceBasis"} {
					if v, ok := val[name]; ok {
						if _, exists := r[name]; exists {
							return nil, fmt.Errorf("ambiguous %s", name)
						}
						r[name] = v
					}
				}
				val, _ = val["product"].(studio.M)
				if val == nil {
					return nil, fmt.Errorf("missing product")
				}
			}
			if k == "basis" {
				if data, ok := val["data"].(studio.M); ok {
					val, _ = data["basis"].(studio.M)
					if val == nil {
						return nil, fmt.Errorf("missing basis")
					}
				}
			}
			r[k] = val
			delete(r, k+"File")
		}
	}
	if v, provided := r["output"]; provided {
		path, ok := v.(string)
		isZip := r["format"] == "zip" || r["format"] == nil && r["target"] == nil
		if !ok || path == "" || op != "export" || !isZip || r["preview"] == true {
			return nil, fmt.Errorf("output requires a ZIP export and an unused filename")
		}
	}
	if path, ok := r["novelFile"].(string); ok {
		b, e := os.ReadFile(path)
		if e != nil {
			return nil, e
		}
		if !utf8.Valid(b) {
			return nil, fmt.Errorf("小说原件需为 UTF-8，未导入")
		}
		if r["novelText"] != nil || r["originalText"] != nil {
			return nil, fmt.Errorf("ambiguous novel source")
		}
		if r["product"] != nil {
			if r["op"] != "import" {
				return nil, fmt.Errorf("novelFile with a product requires import")
			}
			r["originalText"] = string(b)
		} else {
			r["novelText"] = string(b)
		}
		delete(r, "novelFile")
	}
	return r, nil
}

// Save only complete packages, without replacing an earlier delivery.
func savePackage(path string, content []byte) (string, error) {
	for i := 1; ; i++ {
		name := path
		if name == "" {
			name = "StoryStudio.zip"
			if i > 1 {
				name = fmt.Sprintf("StoryStudio-%d.zip", i)
			}
		}
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if path == "" && os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, e := f.Write(content)
		if ce := f.Close(); e == nil {
			e = ce
		}
		if e != nil {
			_ = os.Remove(name)
			return "", e
		}
		return name, nil
	}
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" || len(args) == 2 && (args[1] == "--help" || args[1] == "-h" || args[1] == "help") {
		fmt.Print(usage)
		return
	}
	var fullPath string
	if len(args) >= 4 && args[len(args)-2] == "--full-out" {
		fullPath = args[len(args)-1]
		args = args[:len(args)-2]
		if fullPath == "" || args[len(args)-1] != "--compact" || len(args) < 3 {
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
	}
	raw := args[len(args)-1] == "--raw"
	compact := args[len(args)-1] == "--compact"
	if raw || compact {
		args = args[:len(args)-1]
	}
	if len(args) < 1 || len(args) > 3 || (raw && (len(args) < 2 || (args[1] != "export" && args[1] != "released" && args[1] != "original" && args[1] != "lock" && args[1] != "read"))) ||
		compact && (len(args) < 2 || args[1] == "demo" || args[1] == "serve") {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	s := studio.Open(args[0])
	if len(args) >= 2 && args[1] == "serve" {
		opts := studio.M{}
		var e error
		if len(args) == 3 {
			opts, e = studio.Parse([]byte(args[2]))
		}
		if e == nil {
			e = serve(s, opts)
		}
		s.Close()
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		return
	}
	if len(args) == 2 && args[1] == "demo" {
		out := demo(s)
		s.Close()
		_ = json.NewEncoder(os.Stdout).Encode(out)
		if out["ok"] != true {
			os.Exit(1)
		}
		return
	}
	bad := false
	handle := func(op, line string) {
		r, e := prepare(op, line)
		dest, _ := r["output"].(string)
		delete(r, "output")
		var short bool
		if e == nil {
			short, e = presentation(r, compact, raw)
		}
		if e == nil && fullPath != "" {
			e = checkOutputPath(args[0], fullPath)
		}
		if e == nil && raw && dest != "" {
			e = fmt.Errorf("choose output or --raw")
		}
		var out studio.M
		if e != nil {
			out = studio.M{"api": 1, "ok": false, "error": studio.M{"code": "INVALID_REQUEST", "message": e.Error()}}
		} else {
			if key := os.Getenv("STUDIO_SESSION"); key != "" && r["session"] == nil && r["op"] != "lock" {
				r["session"] = key
			}
			out = s.Run(r)
		}
		if raw && op == "read" && out["ok"] == true {
			obj := out["data"].(studio.M)["object"].(*studio.Object)
			if text, ok := obj.Fields["text"].(string); ok {
				if _, err := fmt.Print(text); err != nil {
					bad = true
					fmt.Fprintln(os.Stderr, err)
				}
				return
			}
			out = studio.M{"api": 1, "ok": false, "error": studio.M{"code": "INVALID_REQUEST", "message": "read --raw requires a text field"}}
		}
		if out["ok"] != true {
			bad = true
			if raw {
				_ = json.NewEncoder(os.Stderr).Encode(out)
				return
			}
		}
		if op == "export" && out["ok"] == true {
			data := out["data"].(studio.M)
			if raw {
				warnings, _ := data["warnings"].([]string)
				for _, warning := range warnings {
					fmt.Fprintln(os.Stderr, warning)
				}
			}
			if buf, ok := data["content"].([]byte); ok {
				if raw {
					if _, err := os.Stdout.Write(buf); err != nil {
						bad = true
						fmt.Fprintln(os.Stderr, err)
					}
					return
				}
				name, err := savePackage(dest, buf)
				if err != nil {
					bad = true
					_ = json.NewEncoder(os.Stdout).Encode(studio.M{"api": 1, "ok": false,
						"error": studio.Failure{Code: "OUTPUT_ERROR", Message: err.Error()}})
					return
				}
				delete(data, "content")
				data["output"] = name
				data["bytes"] = len(buf)
			}
		}
		if out["ok"] == true && fullPath != "" {
			b, err := json.Marshal(out)
			if err == nil {
				_, err = savePackage(fullPath, append(b, '\n'))
			}
			if err != nil {
				// The operation may already be committed. Preserve its complete
				// receipt and make the local output failure independently visible.
				bad, short = true, false
				fmt.Fprintln(os.Stderr, "full output not saved:", err)
			}
		}
		if short {
			out = studio.CompactReply(r, out)
		}
		if raw {
			if op == "lock" {
				fmt.Print(out["data"].(studio.M)["session"])
			} else if out["data"].(studio.M)["content"] == nil {
				bad = true
				fmt.Fprintln(os.Stderr, "preview cannot be combined with --raw")
			} else {
				fmt.Print(out["data"].(studio.M)["content"])
			}
			return
		}
		if e := json.NewEncoder(os.Stdout).Encode(out); e != nil {
			bad = true
			fmt.Fprintln(os.Stderr, e)
		}
	}
	if len(args) == 1 {
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 65536), 128<<20)
		for scanner.Scan() {
			if strings.TrimSpace(scanner.Text()) != "" {
				handle("", scanner.Text())
			}
		}
		if e := scanner.Err(); e != nil {
			fmt.Fprintln(os.Stderr, e)
			bad = true
		}
	} else {
		arg := "{}"
		if len(args) == 3 {
			arg = args[2]
		}
		handle(args[1], arg)
	}
	s.Close()
	if bad {
		os.Exit(1)
	}
}
