package studio

import (
	"encoding/csv"
	"fmt"
	"maps"
	"strings"
)

func sec(ms int) string {
	t := fmt.Sprintf("%02d", ms/1000)
	if ms%1000 != 0 {
		t += strings.TrimRight(fmt.Sprintf(".%03d", ms%1000), "0")
	}
	return t
}
func length(ms int) string { return seconds(ms) + " 秒" }
func character(p M) string {
	who := str(p, "speaker")
	if d := str(p, "delivery"); d != "" {
		who += "（" + d + "）"
	}
	if d := str(p, "tone"); d != "" {
		who += "（" + d + "）"
	}
	return who
}
func (s *session) heading(o *Object, at int) (string, string, int) {
	ep := s.get(o.Parent, at)
	scr := s.get(ep.Parent, at)
	number := 0
	for i, k := range scr.Children {
		if k == ep.ID {
			number = i + 1
		}
	}
	for i, k := range ep.Children {
		if k == o.ID {
			parts := append([]string{fmt.Sprintf("%d-%d", number, i+1)}, nonempty(o.Fields, "location", "time", "setting")...)
			return strings.Join(parts, "　"), str(ep.Fields, "title"), number
		}
	}
	fail("INVALID_REFERENCE", o.ID)
	return "", "", 0
}
func (s *session) script(o *Object, at int) string {
	if o.Kind == "novel" {
		var b strings.Builder
		fmt.Fprintf(&b, "# %s\n", o.Fields["title"])
		for _, cid := range o.Children {
			c := s.get(cid, at)
			if v := str(c.Fields, "title"); v != "" {
				fmt.Fprintf(&b, "\n## %s\n", v)
			}
			for _, pid := range c.Children {
				fmt.Fprintf(&b, "\n%s\n", s.get(pid, at).Fields["text"])
			}
		}
		return b.String()
	}
	episodes := o.Children
	root := o
	if o.Kind == "episode" {
		episodes = []string{o.ID}
		root = s.get(o.Parent, at)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# 《%s》分集剧本\n", root.Fields["title"])
	if syn := str(root.Fields, "synopsis"); syn != "" {
		fmt.Fprintf(&b, "\n%s\n", syn)
	}
	for _, eid := range episodes {
		ep := s.get(eid, at)
		for i, sid := range ep.Children {
			scene := s.get(sid, at)
			head, title, no := s.heading(scene, at)
			if i == 0 {
				fmt.Fprintf(&b, "\n## %s\n", strings.TrimSpace(fmt.Sprintf("第 %d 集　%s", no, title)))
			}
			fmt.Fprintf(&b, "\n**%s**\n", head)
			if cast := as[[]string](scene.Fields["cast"]); len(cast) > 0 {
				fmt.Fprintf(&b, "\n**出场人物**　%s\n", strings.Join(cast, "、"))
			}
			for _, k := range scene.Children {
				p := s.get(k, at).Fields
				kind := str(p, "kind")
				label := map[string]string{"action": "△ ", "subtitle": "【字幕】", "sound": "【音效】", "transition": "【转场】", "narration": "【旁白】"}[kind]
				if kind == "dialogue" && str(p, "speaker") == "" {
					label = "【对白】"
				}
				if (kind == "dialogue" || kind == "narration") && character(p) != "" {
					label += "**" + character(p) + "**　"
				}
				fmt.Fprintf(&b, "\n%s%s\n", label, p["text"])
			}
		}
		b.WriteString("\n**本集完**\n")
	}
	return b.String()
}
func dialogue(m M) string {
	var parts []string
	for _, cue := range as[[]M](m["audio"]) {
		name := str(cue, "speaker")
		if note := str(cue, "note"); note != "" {
			name += "（" + note + "）"
		}
		if name != "" {
			name += "："
		}
		parts = append(parts, name+str(cue, "text"))
	}
	return strings.Join(parts, "\n")
}

func nonempty(m M, keys ...string) []string {
	parts := []string{}
	for _, key := range keys {
		if v := str(m, key); v != "" {
			parts = append(parts, v)
		}
	}
	return parts
}
func writeShot(b *strings.Builder, n int, m M) {
	title := append([]string{fmt.Sprintf("%02d", n)}, nonempty(m, "size", "angle", "move")...)
	if m["durationMs"] != nil {
		title = append(title, "约 "+length(integer(m, "durationMs")))
	}
	fmt.Fprintf(b, "\n%s\n", strings.Join(title, "　"))
	if len(nonempty(m, "start", "action", "end")) == 1 {
		fmt.Fprintf(b, "画面：%s\n", visualText(m))
	} else {
		for _, field := range [][2]string{{"start", "起幅"}, {"action", "动作"}, {"end", "落幅"}} {
			if v := str(m, field[0]); v != "" {
				fmt.Fprintf(b, "%s：%s\n", field[1], v)
			}
		}
	}
	if v := dialogue(m); v != "" {
		fmt.Fprintln(b, v)
	}
	if v := str(m, "sound"); v != "" {
		fmt.Fprintf(b, "声音：%s\n", v)
	}
	if v := str(m, "notes"); v != "" {
		fmt.Fprintf(b, "备注：%s\n", v)
	}
}

func line(parts []string) string {
	escaped := []string{}
	for _, p := range parts {
		escaped = append(escaped, strings.NewReplacer("|", "\\|", "\r", "", "\n", "<br>").Replace(p))
	}
	return "| " + strings.Join(escaped, " | ") + " |\n"
}
func (s *session) board(root *Object, review *cutReview, format string) string {
	ep := s.get(root.Basis.Target, root.Basis.At)
	script := s.get(ep.Parent, root.Basis.At)
	var b strings.Builder
	writer := csv.NewWriter(&b)
	columns := []string{"镜号", "预估起止（秒）", "预估时长", "景别 / 机位 / 运镜", "画面", "对白 / 旁白", "声音", "备注"}
	if format == "csv" {
		must(writer.Write(append([]string{"场次"}, columns...)))
	} else {
		if format == "md" {
			b.WriteString("# ")
		}
		fmt.Fprintf(&b, "《%s》第 %d 集　%s　文字分镜\n", script.Fields["title"], position(script, ep.ID), str(ep.Fields, "title"))
		fmt.Fprintf(&b, "\n已填镜长 %d/%d 镜　｜　已知 %s\n", review.timing["estimatedShots"], len(root.Children), length(integer(review.timing, "knownDurationMs")))
	}
	i := 0
	for _, sc := range as[[]M](root.Fields["scenes"]) {
		head := str(sc, "scene")
		switch format {
		case "text":
			fmt.Fprintf(&b, "\n%s\n", head)
		case "md":
			fmt.Fprintf(&b, "\n## %s\n\n%s|%s\n", head, line(columns), strings.Repeat(" --- |", len(columns)))
		}
		for range integer(sc, "count") {
			m := review.rows[i]
			i++
			if format == "text" {
				writeShot(&b, i, m)
				continue
			}
			stamp, duration := "", ""
			if m["startMs"] != nil {
				stamp = sec(integer(m, "startMs")) + "–" + sec(integer(m, "endMs"))
			}
			if m["durationMs"] != nil {
				duration = length(integer(m, "durationMs"))
			}
			parts := []string{fmt.Sprintf("%02d", i), stamp, duration, strings.Join(nonempty(m, "size", "angle", "move"), " / "), visualText(m), dialogue(m), str(m, "sound"), str(m, "notes")}
			if format == "csv" {
				row := append([]string{head}, parts...)
				for j, cell := range row {
					row[j] = safeCell(cell)
				}
				must(writer.Write(row))
			} else {
				b.WriteString(line(parts))
			}
		}
	}
	writer.Flush()
	must(writer.Error())
	return b.String()
}

func (s *session) export(r M, freeze bool) M {
	if r["formalVersion"] != nil {
		ensure(str(r, "format") != "zip", "choose a single supported object format")
		s.formalSelector(r, "export")
	}
	at := readAt(r, s.at)
	f := str(r, "format")
	if !freeze && (f == "zip" || f == "" && r["target"] == nil) {
		return s.delivery(r, at)
	}
	target := need(r, "target")
	o := s.find(target, at, 0)
	if o == nil {
		failAt("NOT_FOUND", "/target", target)
	}
	if f == "" {
		f = "md"
	}
	ensure(f == "md" || f == "json" || (f == "csv" || f == "text" || f == "shotlist") && o.Kind == "storyboard" || f == "fountain" && (o.Kind == "episode" || o.Kind == "screenplay"), "expected md/json, script fountain or storyboard csv/text/shotlist")
	ensure(o.Kind == "novel" || o.Kind == "screenplay" || o.Kind == "episode" || o.Kind == "storyboard" || o.Kind == "asset", "only creative products can be exported")
	var text string
	var cut *cutReview
	if o.Kind == "storyboard" {
		cut = s.boardReviewAt(o, at)
	}

	if o.Kind == "asset" {
		if f == "json" {
			text = enc(publicRecord(o))
		} else {
			_, typ := typedID(o.ID)
			text = fmt.Sprintf("# %s\n\n```json\n%s\n```\n", typ, pretty(o.Fields["data"]))
		}
	} else if f == "json" {
		text = enc(s.product(o, at))
	} else if f == "fountain" {
		text = s.fountain(o, at)
	} else if f == "shotlist" {
		table := newShotTable()
		s.addShots(table, o, cut, 0)
		text = table.finish()
	} else if o.Kind == "storyboard" {
		text = s.board(o, cut, f)
	} else {
		text = s.script(o, at)
	}
	notes := s.collectNoteRefs([]*Object{o}, at)
	current := r["formalVersion"] == nil && at == s.at && (!freeze || r["at"] == nil || r["at"] == "current")
	if !current {
		pinnedNotesOnly(notes)
	}
	if f == "md" {
		text = appendNoteRefs(text, notes)
	}
	data := M{"content": text, "at": at, "format": f}
	warnings := s.scriptWarnings(o, at, current)
	if o.Kind == "storyboard" && o.Basis != nil {
		ep := s.get(o.Basis.Target, at)
		warnings = append(warnings, s.scriptWarnings(ep, at, current)...)
		alerts, issues := s.boardReview(o, at, position(s.get(ep.Parent, at), ep.ID), current, cut)
		warnings = append(warnings, alerts...)
		if len(issues) > 0 {
			data["review"] = issues
		}
	}
	if len(notes) > 0 {
		data["referencedNotes"] = notes
		warnings = append(warnings, noteRefWarnings(notes)...)
	}
	if len(warnings) > 0 {
		data["warnings"] = warnings
	}
	if o.Kind == "storyboard" {
		maps.Copy(data, cut.timing)
	}
	if freeze {
		ensure(r["confirm"] == true, "release requires confirm")
		key := id()
		manifest := s.releaseManifest(o, r, at, f, warnings)
		s.event.Release = &released{ID: key, Content: text, Manifest: manifest}
		s.change(key, "creative", "release", 0, 0)
		return M{"id": key, "manifest": manifest}
	}
	return data
}
