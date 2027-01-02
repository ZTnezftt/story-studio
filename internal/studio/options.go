package studio

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"story.studio/headless/third_party/docdb"
)

// Only top-level operation options are checked here. In particular, data,
// creative fields and user-defined asset schemas have their own validators.
var commandOptions = map[string][]string{
	"media-list":     {"owner", "purpose", "at", "version", "offset", "limit"},
	"media-read":     {"candidate", "at"},
	"media-check":    {"target", "sceneKey", "shotKey", "at"},
	"media-upload":   {"owner", "ownerVersion", "purpose", "file", "note", "confirm", "previewId", "requestId", "reason"},
	"media-select":   {"owner", "ownerVersion", "purpose", "candidate", "expectedVersion", "confirm", "previewId", "requestId", "reason"},
	"export":         {"target", "format", "at", "formalVersion", "preview", "checklist", "novelId", "includeAssetNotes", "boardByEpisode", "episodeIndex", "editHead"},
	"release":        {"target", "format", "at", "formalVersion", "confirm", "reason"},
	"impact":         {"workspace", "collection", "version", "limit", "maxBytes", "cursor", "countOnly", "locate", "groupBy"},
	"graph":          {"target", "workspace", "version", "limit", "maxBytes", "cursor", "depth", "direction", "kinds"},
	"refs":           {"target", "workspace", "at", "formalVersion", "version", "offset", "limit"},
	"batch-refs":     {"targets", "workspace", "at", "direction", "limit"},
	"change-summary": {"requestIds", "workspace", "target", "after", "through", "offset", "limit"},
	"shot-context":   {"target", "boardIds", "includeScript", "shotKey", "at", "formalVersion", "after", "neighbors", "selection", "targetMs", "offset", "limit", "summaryOnly", "outline", "terms", "compareSpeech", "speechSummary"},
	"search":         {"workspace", "q", "at", "kind", "root", "offset", "limit", "duplicates", "pictureMatch", "groupBy", "countOnly", "summaryOnly"},
	"history":        {"workspace", "target", "at", "formalVersion", "scope", "after", "offset", "limit"},
	"changes":        {"workspace", "target", "after", "through", "scan", "offset", "limit"},
}

const saveParameters = "ops preview requestId reason"
const localSaveParameters = saveParameters + " requires"

// OperationParameters returns names already defined by the corresponding
// validators. The CLI describes both forms of refs, but they remain distinct
// requests and the public endpoint only accepts the id form.
func OperationParameters(op string) []string {
	if op == "save" {
		return strings.Fields(localSaveParameters)
	}
	if !languageOperation(M{"op": op}) {
		return slices.Clone(commandOptions[op])
	}
	args := append(docdb.ReadParameters(op), "at", "workspace")
	switch op {
	case "get", "context":
		args = append(args, "version", "formalVersion")
	case "find", "aggregate":
		args = append(args, "formalVersion")
	case "refs":
		for _, name := range commandOptions[op] {
			if !slices.Contains(args, name) {
				args = append(args, name)
			}
		}
	}
	return args
}

func checkOptions(op string, r M) {
	allowed, ok := commandOptions[op]
	if !ok {
		return
	}
	for _, k := range slices.Sorted(maps.Keys(r)) {
		switch k {
		case "api", "op":
			continue
		case "requestId", "actor":
			_, ok := r[k].(string)
			ensure(ok, k+" must be a string")
			continue
		}
		if !slices.Contains(allowed, k) {
			if k == "offset" && slices.Contains(allowed, "cursor") {
				fail("INVALID_REQUEST", op+" does not accept offset. Pass next as cursor")
			}
			fail("INVALID_REQUEST", op+" does not accept "+k+" (options: "+strings.Join(allowed, ", ")+")")
		}
		v := r[k]
		switch k {
		case "preview", "confirm", "scan", "countOnly", "checklist", "includeAssetNotes", "locate", "summaryOnly", "episodeIndex", "duplicates", "outline", "includeScript", "compareSpeech", "speechSummary":
			_, ok := v.(bool)
			ensure(ok, k+" must be a boolean")
		case "targets":
			// The batch reader validates nested reference selectors.
		case "boardByEpisode":
			var ids map[string]string
			ensure(v != nil && json.Unmarshal([]byte(enc(v)), &ids) == nil && ids != nil, "boardByEpisode must map episode IDs to board IDs")
			for ep, id := range ids {
				ensure(ep != "" && id != "", "boardByEpisode requires nonempty IDs")
			}
		case "kinds", "requestIds", "terms", "boardIds":
			var kinds []*string
			ensure(v != nil && json.Unmarshal([]byte(enc(v)), &kinds) == nil && !slices.Contains(kinds, nil), k+" must be an array of strings")
		case "candidate":
			_, ok := v.(string)
			ensure(ok || op == "media-select" && v == nil, "candidate requires an ID or explicit null to clear a selection")
		case "version":
			if op == "refs" || op == "media-list" {
				ensure(v != nil && integer(r, k) >= 0, "version must be a nonnegative integer")
			} else {
				_, ok := v.(string)
				ensure(ok, "version must be a project version string, work or empty")
			}
		case "at", "formalVersion", "after", "through", "limit", "maxBytes", "depth", "offset", "neighbors", "targetMs", "ownerVersion", "expectedVersion":
			if k == "at" && v == "current" {
				continue
			}
			ensure(v != nil, k+" must be an integer")
			integer(r, k)
		default:
			_, ok := v.(string)
			ensure(ok, k+" must be a string")
		}
	}
	if op == "search" && r["groupBy"] != nil {
		ensure(r["groupBy"] == "board" && r["kind"] == "shot" && r["duplicates"] != true && r["countOnly"] != true,
			"groupBy=board requires ordinary shot search")
	}
	if op == "search" && r["pictureMatch"] != nil {
		ensure(r["kind"] == "shot" && r["duplicates"] == true && (r["pictureMatch"] == "fields" || r["pictureMatch"] == "text"),
			"pictureMatch requires kind=shot, duplicates=true and fields or text")
	}
	if op == "impact" {
		if col := str(r, "collection"); col != "" {
			collections := config().Collections
			if _, ok := collections[col]; !ok {
				fail("INVALID_REQUEST", "unknown collection: "+col, M{"collections": slices.Sorted(maps.Keys(collections))})
			}
		}
		if v, ok := r["groupBy"]; ok {
			ensure(v == "episode", "groupBy must be episode")
			ensure(slices.Contains([]string{"", "boards", "shots", "assets"}, str(r, "collection")), "episode groups require collection shots, boards or assets, or no collection")
		}
		ensure(r["locate"] != true || r["countOnly"] != true && r["groupBy"] == nil, "locate requires individual impact rows, omit countOnly and groupBy")
	}
	if op == "export" {
		if _, ok := r["target"]; ok {
			need(r, "target")
		}
		if _, ok := r["format"]; ok {
			need(r, "format")
		}
		if head, ok := r["editHead"]; ok {
			ensure(head != nil && validDigest(need(r, "editHead")) && r["at"] != nil && r["at"] != "current" && r["format"] == "zip", "editHead requires the ZIP preview's exact at and editHead")
		}
		if r["episodeIndex"] != nil {
			ensure(r["preview"] == true, "episodeIndex 仅用于 ZIP 预览（preview=true），正式导出请去掉 episodeIndex")
		}
		if r["preview"] == true || r["checklist"] != nil || r["boardByEpisode"] != nil || r["includeAssetNotes"] != nil || r["novelId"] != nil {
			ensure(r["format"] == "zip" || r["format"] == nil && r["target"] == nil,
				"preview, checklist, boardByEpisode, novelId and includeAssetNotes require ZIP export. Specify format=zip to select a screenplay")
		}
	}
}
