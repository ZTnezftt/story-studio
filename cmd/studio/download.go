package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"story.studio/headless/internal/studio"
	"strconv"
)

//go:embed export.html
var downloadPage []byte

func showDownload(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	w.Write(downloadPage)
}

func downloadQuery(raw string) (studio.M, error) {
	q, e := url.ParseQuery(raw)
	if e != nil {
		return nil, e
	}
	req := studio.M{"op": "export", "format": "zip"}
	for k, v := range q {
		if len(v) != 1 {
			return nil, fmt.Errorf("invalid query parameter")
		}
		switch k {
		case "preview", "checklist", "includeAssetNotes":
			if v[0] != "1" {
				return nil, fmt.Errorf("expected %s=1", k)
			}
			req[k] = true
		case "boardByEpisode":
			var picks map[string]string
			if json.Unmarshal([]byte(v[0]), &picks) != nil || picks == nil {
				return nil, fmt.Errorf("expected episode to board mapping")
			}
			for ep, b := range picks {
				if !oid.MatchString(ep) || !oid.MatchString(b) {
					return nil, fmt.Errorf("expected episode and board IDs")
				}
			}
			req[k] = picks
		case "at":
			n, e := strconv.Atoi(v[0])
			if e != nil || n < 0 {
				return nil, fmt.Errorf("invalid at")
			}
			req["at"] = n
		case "target", "novelId":
			if !oid.MatchString(v[0]) {
				return nil, fmt.Errorf("expected a screenplay or novel ID")
			}
			req[k] = v[0]
		default:
			return nil, fmt.Errorf("unexpected parameter")
		}
	}
	return req, nil
}

func sendDownload(w http.ResponseWriter, data studio.M) {
	raw := data["content"].([]byte)
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"StoryStudio-%v.zip\"", data["at"]))
	h.Set("Content-Length", strconv.Itoa(len(raw)))
	w.Write(raw)
}
