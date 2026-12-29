package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"story.studio/headless/internal/studio"
	"story.studio/headless/third_party/docdb"
)

type requestMap = studio.M

var assetPart = regexp.MustCompile("^[a-z][a-z0-9_-]{0,79}$")
var oid = regexp.MustCompile("^[0-9a-f]{24}$")

func token() string {
	var buf [24]byte
	if _, e := rand.Read(buf[:]); e != nil {
		panic(e)
	}
	return hex.EncodeToString(buf[:])
}

// The same public object ID works for built-in objects and typed assets.
// Keep individual parameter lists so an HTTP caller cannot opt into an
// internal workspace, run an arbitrary operation or override a read filter.
var publicQueries = map[string][]string{
	"formal-versions": {"target", "at", "offset", "limit"},
	"formal-diff":     {"target", "from", "to", "at", "offset", "limit"},
	"catalog":         {"includeFormal", "formalVersion", "target", "parent", "kind", "type", "at", "version", "offset", "limit"},
	"history":         {"formalVersion", "target", "scope", "after", "at", "offset", "limit"},
	"diff":            {"target", "from", "to", "at"},
	"refs":            {"formalVersion", "target", "version", "at", "offset", "limit"},
	"schema":          {"format"},
}

func publicQuery(op string, q url.Values) (requestMap, error) {
	r := requestMap{"op": op, "workspace": "creative"}
	for k, values := range q {
		if len(values) != 1 || values[0] == "" || !slices.Contains(publicQueries[op], k) {
			return nil, fmt.Errorf("invalid query parameter")
		}
		v := values[0]
		switch k {
		case "target", "parent":
			if !studio.PublicID(v) {
				return nil, fmt.Errorf("invalid public identifier")
			}
			r[k] = v
		case "includeFormal":
			if v != "true" && v != "false" {
				return nil, fmt.Errorf("invalid flag")
			}
			r[k] = v == "true"
		case "kind", "type", "scope", "format":
			r[k] = v
		default:
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n == 0 && (k == "formalVersion" || k == "version" || k == "from" || k == "to" || k == "limit") {
				return nil, fmt.Errorf("invalid %s", k)
			}
			r[k] = n
		}
	}
	if op == "diff" && (r["from"] == nil || r["to"] == nil || r["target"] == nil) {
		return nil, fmt.Errorf("target, from and to required")
	}
	return r, nil
}

// Resource URLs provide their own object ID and never accept a second selector.
func resourceQuery(op string, q url.Values) error {
	var allowed []string
	switch op {
	case "types":
		allowed = []string{"limit", "offset"}
	case "assets":
		allowed = []string{"type", "field", "value", "limit", "offset"}
		if q.Has("field") != q.Has("value") {
			return fmt.Errorf("field and value are required together")
		}
	case "overview":
		allowed = []string{"kind", "limit", "offset"}
	case "changes":
		allowed = []string{"after", "through", "limit", "offset"}
	case "refs":
		allowed = []string{"version", "formalVersion", "at", "limit", "offset"}
	case "read":
		allowed = []string{"version", "formalVersion", "at", "as"}
	}
	for k, values := range q {
		if !slices.Contains(allowed, k) || len(values) != 1 || values[0] == "" && k != "value" {
			return fmt.Errorf("invalid query parameter: %s", k)
		}
	}
	return nil
}

// Deliberately no generic RPC: no path arguments, internal notes, file
// operations, actor override, release or adoption from the public UI.
func routes(s *studio.Store, secret, origin string) http.Handler {
	return appRoutes(s, secret, origin, "")
}

func appRoutes(s *studio.Store, secret, origin, downloadKey string) http.Handler {
	return editorRoutes(s, secret, origin, downloadKey, false)
}

func editorRoutes(s *studio.Store, secret, origin, downloadKey string, allowFinalize bool) http.Handler {
	type M = studio.M
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		send := func(status int, v M) { w.WriteHeader(status); _ = json.NewEncoder(w).Encode(v) }
		bad := func(status int, msg string) {
			code := map[int]string{400: "INVALID_REQUEST", 401: "UNAUTHORIZED", 404: "NOT_FOUND", 405: "METHOD_NOT_ALLOWED", 413: "TOO_LARGE"}[status]
			send(status, M{"api": 1, "ok": false, "error": studio.Failure{Code: code, Message: msg}})
		}
		if origin != "" && r.Header.Get("Origin") == origin {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization,Content-Type,X-Studio-Session")
			if r.Method == "OPTIONS" {
				w.WriteHeader(204)
				return
			}
		}
		if r.Method == "GET" && r.URL.Path == "/export" {
			showDownload(w)
			return
		}
		exportOnly := r.Method == "GET" && r.URL.Path == "/v1/export" && downloadKey != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+downloadKey)) == 1
		if !exportOnly && (secret == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+secret)) != 1) {
			bad(401, "bearer token required")
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if len(parts) < 2 || parts[0] != "v1" {
			bad(404, "unknown resource")
			return
		}
		kind := parts[1]
		refs := len(parts) >= 4 && parts[len(parts)-1] == "refs" && r.Method == "GET" &&
			(kind == "objects" && len(parts) == 4 || kind == "assets" && len(parts) == 5)
		if refs {
			parts = parts[:len(parts)-1]
		}
		var id string
		if kind == "assets" && len(parts) == 4 && assetPart.MatchString(parts[2]) && assetPart.MatchString(parts[3]) {
			id = "assets/" + parts[2] + "/" + parts[3] + ".json"
		} else if kind == "objects" && len(parts) == 3 && oid.MatchString(parts[2]) {
			id = parts[2]
		} else if len(parts) != 2 {
			bad(404, "unknown resource")
			return
		}
		q, err := url.ParseQuery(r.URL.RawQuery)
		leaseTTL := r.Method == "POST" && (kind == "lock" || kind == "renew") && len(q) == 1 && len(q["ttl"]) == 1
		if err != nil || len(q) > 0 && (kind == "lock" || r.Method != "GET") && !leaseTTL {
			bad(400, "invalid query")
			return
		}
		req := M{"workspace": "creative"}
		if (kind == "query" || kind == "save") && r.Method == "POST" {
			raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
			if err != nil {
				bad(413, "body too large")
				return
			}
			req, err = studio.Parse(raw)
			if err != nil {
				bad(400, "invalid JSON")
				return
			}
		} else if kind == "export" && r.Method == "GET" {
			var err error
			req, err = downloadQuery(r.URL.RawQuery)
			if err != nil {
				bad(400, "invalid export options")
				return
			}
		} else if kind == "finalize" && r.Method == "POST" && allowFinalize {
			raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
			if err != nil {
				bad(413, "body too large")
				return
			}
			body, err := studio.Parse(raw)
			if err != nil {
				bad(400, "invalid JSON")
				return
			}
			for k := range body {
				switch k {
				case "target", "base", "baseHash", "expectedFormalVersion", "previewId", "confirm", "reason", "requestId", "allowDraftDependencies":
				default:
					bad(400, "unexpected field")
					return
				}
			}
			target, _ := body["target"].(string)
			if !studio.PublicID(target) {
				bad(400, "invalid public identifier")
				return
			}
			req = body
			req["op"], req["actor"], req["session"] = "finalize", "human/ui", r.Header.Get("X-Studio-Session")
		} else if kind == "lock" && r.Method == "GET" {
			req = M{"op": "lock-status"}
		} else if (kind == "lock" || kind == "renew" || kind == "unlock") && r.Method == "POST" {
			req = M{"op": kind, "actor": "human/ui", "session": r.Header.Get("X-Studio-Session")}
			if q.Has("ttl") {
				v, err := strconv.Atoi(q.Get("ttl"))
				if err != nil {
					bad(400, "invalid ttl")
					return
				}
				req["ttl"] = v
			}
		} else if _, ok := publicQueries[kind]; ok && r.Method == "GET" {
			req, err = publicQuery(kind, q)
			if err != nil {
				bad(400, err.Error())
				return
			}
		} else if r.Method == "GET" {
			switch kind {
			case "assets", "types", "changes":
				req["op"] = kind
			case "objects":
				req["op"] = "overview"
			default:
				bad(404, "unknown resource")
				return
			}
			if id != "" {
				req["op"] = "read"
				req["target"] = id
				if refs {
					req["op"] = "refs"
				} else if kind == "objects" && q.Has("as") {
					req["as"] = q.Get("as")
				}
			}
			if err := resourceQuery(req["op"].(string), q); err != nil || kind == "assets" && q.Has("as") {
				bad(400, "invalid resource query")
				return
			}
			for _, selector := range []string{"version", "formalVersion"} {
				if !q.Has(selector) {
					continue
				}
				v, err := strconv.Atoi(q.Get(selector))
				if err != nil || v < 1 || id == "" {
					bad(400, "version requires a single object and a positive integer")
					return
				}
				req[selector] = v
			}
			for _, k := range []string{"limit", "offset", "after", "through", "at"} {
				if q.Has(k) {
					v, e := strconv.Atoi(q.Get(k))
					if e != nil || v < 0 {
						bad(400, "invalid "+k)
						return
					}
					req[k] = v
				}
			}
			for _, k := range []string{"type", "field", "kind"} {
				if q.Has(k) {
					req[k] = q.Get(k)
				}
			}
			if q.Has("value") {
				var v any
				if docdb.Decode([]byte(q.Get("value")), &v) != nil {
					v = q.Get("value")
				}
				req["value"] = v
			}
		} else if id != "" && ((kind == "assets" && r.Method == "PUT") || (kind == "objects" && r.Method == "PATCH")) {
			raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
			if err != nil {
				bad(413, "payload too large")
				return
			}
			doc, err := studio.Parse(raw)
			if err != nil {
				bad(400, "invalid JSON")
				return
			}
			for k := range doc {
				if k != "base" && k != "baseHash" && k != "requestId" && k != "refs" && !(kind == "assets" && k == "data") && !(kind == "objects" && k == "set") {
					bad(400, "unexpected field")
					return
				}
			}
			set := doc["set"]
			if kind == "assets" {
				set = M{"data": doc["data"]}
			}
			if doc["base"] == nil || set == nil {
				bad(400, "base and content required")
				return
			}
			edit := M{"target": id, "base": doc["base"], "set": set}
			if doc["baseHash"] != nil {
				edit["baseHash"] = doc["baseHash"]
			}
			if refs, ok := doc["refs"]; ok {
				edit["refs"] = refs
			}
			req = M{"op": "submit", "session": r.Header.Get("X-Studio-Session"), "actor": "human/ui", "requestId": doc["requestId"], "edits": []M{edit}, "mode": "edit"}
		} else {
			bad(405, "unsupported method")
			return
		}
		var reply M
		if kind == "query" {
			reply = s.QueryPublic(req)
		} else if kind == "save" {
			reply = s.SavePublic(req, r.Header.Get("X-Studio-Session"))
		} else {
			reply = s.Run(req)
		}
		if reply["ok"] != true {
			code := 422
			if f, ok := reply["error"].(studio.Failure); ok {
				switch f.Code {
				case "INVALID_REQUEST":
					if kind == "query" || kind == "save" {
						code = 400
					}
				case "PROJECT_LOCKED":
					code = 423
				case "APPROVAL_REQUIRED", "SESSION_REQUIRED", "SESSION_INVALID", "OWNER_MISMATCH":
					code = 403
				case "BASE_REQUIRED":
					code = 428
				case "NOT_FOUND":
					code = 404
				case "PREVIEW_CHANGED", "DRAFT_DEPENDENCY", "PROTECTED", "VERSION_CONFLICT", "REQUEST_REUSED", "INPUT_CHANGED", "FILE_CONFLICT", "STALE_INDEX":
					code = 409
				}
			}
			send(code, reply)
			return
		}
		if kind == "export" && req["preview"] != true {
			sendDownload(w, reply["data"].(M))
			return
		}
		if r.Method == "GET" && id != "" && !refs {
			o := reply["data"].(M)["object"].(*studio.Object)
			if o.Kind == "note" || o.Kind == "file" {
				bad(404, "unknown resource")
				return
			}
			if kind == "assets" {
				reply["data"] = M{"hash": o.Hash(), "id": id, "type": parts[2], "version": o.Version, "commit": o.Commit, "data": o.Fields["data"], "refs": o.Refs}
			}
		}
		if kind == "changes" || kind == "formal-versions" {
			for _, entry := range reply["data"].(M)["items"].([]M) {
				delete(entry, "reason")
				delete(entry, "requestId")
			}
		}
		send(200, reply)
	})
}

func servePort(opts studio.M) (int, error) {
	port := 7357
	for k, v := range opts {
		switch k {
		case "port":
			buf, err := json.Marshal(v)
			if err != nil || v == nil || json.Unmarshal(buf, &port) != nil || port < 0 || port > 65535 {
				return 0, fmt.Errorf("port must be an integer from 0 to 65535")
			}
		case "watch", "allowFinalize":
			if _, ok := v.(bool); !ok {
				return 0, fmt.Errorf("%s must be a boolean", k)
			}
		default:
			return 0, fmt.Errorf("unknown serve option: %s", k)
		}
	}
	return port, nil
}

func serve(s *studio.Store, opts studio.M) error {
	type M = studio.M
	n, err := servePort(opts)
	if err != nil {
		return err
	}
	ready := s.Run(M{"op": "overview", "limit": 1})
	if ready["ok"] != true {
		return fmt.Errorf("project is unavailable: %v", ready["error"])
	}
	ln, e := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", n))
	if e != nil {
		return e
	}
	defer ln.Close()
	secret := os.Getenv("STUDIO_TOKEN")
	info := M{"address": "http://" + ln.Addr().String() + "/v1", "watch": opts["watch"] == true}
	if secret == "" {
		secret = token()
		info["token"] = secret
	}
	downloadKey := token()
	info["exportURL"] = "http://" + ln.Addr().String() + "/export#" + downloadKey
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if e = json.NewEncoder(os.Stdout).Encode(info); e != nil {
		return e
	}
	if opts["watch"] == true {
		go func() {
			tick := time.NewTicker(2 * time.Second)
			defer tick.Stop()
			last := ""
			for {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
					result := s.Run(M{"op": "status"})
					msg := ""
					if result["ok"] != true {
						msg = fmt.Sprint(result["error"])
					} else if b, _ := json.Marshal(result["data"].(M)["files"]); string(b) != "[]" {
						msg = "pending external changes; preview with sync"
					}
					if msg == "" && last != "" {
						fmt.Fprintln(os.Stderr, "watch: no pending external changes")
					} else if msg != "" && msg != last {
						fmt.Fprintln(os.Stderr, msg)
					}
					last = msg
				}
			}
		}()
	}
	srv := &http.Server{Handler: editorRoutes(s, secret, os.Getenv("STUDIO_ORIGIN"), downloadKey, opts["allowFinalize"] == true), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		// The server is a transport. A client can keep using the same
		// session through the CLI, including to finish a pending save.
		stop()
		fmt.Fprintln(os.Stderr, "serve: stopping. Any active lease remains until expiry. Use studio DIR unlock with the original STUDIO_SESSION to release it.")
		return srv.Shutdown(context.Background())
	}
}
