package main

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"story.studio/headless/third_party/docdb"
)

var ownerParams = map[string][]string{
	"save":     {"ops"},
	"revision": {"path"},
	"receipt":  {"receiptToken", "cursor", "limit", "maxBytes"},
	"session":  {"action", "ttlSeconds"},
}

// Only an explicitly authorized exec advertises or dispatches writes.
// In particular, --all on a query or stream grants a wider read scope only.
func describeOwner(value any) {
	data := value.(docdb.Doc)["data"].(docdb.Doc)
	operations := data["operations"].(docdb.Doc)
	for name, params := range ownerParams {
		operations[name] = params
	}
	data["saveActions"] = docdb.SaveOperations()
	data["sessionActions"] = []string{"acquire", "status", "renew", "release"}
}

func (c *client) ownerRequest(dir, session string, all bool) (any, error) {
	if !all {
		return nil, &docdb.RequestError{Code: "PERMISSION_DENIED", Path: "/op", Message: "this operation requires an owner connection (--all)"}
	}
	if c.meta.At != "" {
		return nil, ownerArgument("at", "owner requests do not accept at or --at")
	}
	request := c.request
	params := ownerParams[c.meta.Op]
	for _, key := range slices.Sorted(maps.Keys(request)) {
		if key != "op" && !slices.Contains(params, key) {
			return nil, &docdb.RequestError{Code: "UNKNOWN_ARGUMENT", Path: "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(key), Message: "unknown argument", Suggestions: params}
		}
	}
	wrap := func(data any, err error) (any, error) {
		if err != nil {
			return nil, err
		}
		return docdb.Doc{"ok": true, "at": "work", "data": data}, nil
	}
	switch c.meta.Op {
	case "session":
		action, _ := request["action"].(string)
		switch action {
		case "acquire", "status", "renew", "release":
		default:
			return nil, ownerArgument("action", "expected acquire, status, renew or release")
		}
		var options docdb.SessionOptions
		if v, exists := request["ttlSeconds"]; exists {
			n, ok := v.(json.Number)
			ttl, err := strconv.Atoi(n.String())
			if action != "acquire" && action != "renew" || !ok || err != nil || ttl < 1 || ttl > docdb.MaxSessionSeconds {
				return nil, ownerArgument("ttlSeconds", "expected a valid integer TTL on acquire or renew")
			}
			options.TTLSeconds = ttl
		}
		return wrap(sessionAction(dir, session, action, options))
	case "receipt":
		token, _ := request["receiptToken"].(string)
		if token == "" {
			return nil, ownerArgument("receiptToken", "expected a receipt token")
		}
		opts := docdb.PageOptions{}
		if val, ok := request["cursor"]; ok {
			opts.Cursor, _ = val.(string)
			if opts.Cursor == "" {
				return nil, ownerArgument("cursor", "expected a nonempty cursor")
			}
		}
		for _, key := range []string{"limit", "maxBytes"} {
			v, exists := request[key]
			if !exists {
				continue
			}
			num, ok := v.(json.Number)
			n, err := strconv.Atoi(num.String())
			if !ok || err != nil || n < 1 {
				return nil, ownerArgument(key, "expected a positive integer")
			}
			if key == "limit" {
				if n > 500 {
					return nil, ownerArgument(key, "expected 1–500")
				}
				opts.Limit = n
			} else {
				if n < 1024 || n > docdb.MaxPageBytes {
					return nil, ownerArgument(key, "expected 1024–1048576")
				}
				opts.MaxBytes = n
			}
		}
		db, err := docdb.OpenHistory(dir)
		if err != nil {
			return nil, err
		}
		return wrap(db.ReceiptPage(token, opts))
	}
	db, err := docdb.Open(dir)
	if err != nil {
		return nil, err
	}
	switch c.meta.Op {
	case "revision":
		path, _ := request["path"].(string)
		if path == "" {
			return nil, ownerArgument("path", "expected a collection file path")
		}
		rev, err := db.FileRevision(path)
		return wrap(docdb.Doc{"path": path, "revision": rev}, err)
	case "save":
		return db.SaveRequest(session, request)
	}
	return nil, ownerArgument("op", "unknown owner operation")
}

func ownerArgument(key, message string) error {
	return &docdb.RequestError{Code: "INVALID_ARGUMENT", Path: "/" + key, Message: message}
}
