package studio

import (
	"encoding/csv"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Fountain and the public shot list are rendered from the same pinned objects
// as the editable products. Neither view is the interchange JSON.
var lineBreaks = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ")

func singleLine(v string) string { return lineBreaks.Replace(v) }

func fountainSetting(setting string) string {
	switch strings.ToUpper(strings.TrimSpace(setting)) {
	case "内", "内景", "INT", "INT.":
		return "INT."
	case "外", "外景", "EXT", "EXT.":
		return "EXT."
	case "内外", "内外景", "内/外", "内/外景", "INT./EXT.", "INT/EXT", "I/E":
		return "INT./EXT."
	}
	return ""
}

func (s *session) fountain(root *Object, at int) string {
	var b strings.Builder
	ids := root.Children
	if root.Kind == "episode" {
		ids = []string{root.ID}
		root = s.get(root.Parent, at)
	}
	fmt.Fprintf(&b, "Title: %s\n\n", singleLine(str(root.Fields, "title")))
	for i, id := range ids {
		ep := s.get(id, at)
		if i > 0 {
			b.WriteString("===\n\n")
		}
		number := i + 1
		if len(ids) == 1 {
			number = position(root, id)
		}
		fmt.Fprintf(&b, "> 第 %d 集　%s <\n\n", number, singleLine(str(ep.Fields, "title")))
		for j, sid := range ep.Children {
			scene := s.get(sid, at)
			f := scene.Fields
			prefix := fountainSetting(str(f, "setting"))
			num := fmt.Sprintf("%d-%d", number, j+1)
			if prefix == "" {
				prefix = "." + num + " " + singleLine(str(f, "setting"))
			}
			fmt.Fprintf(&b, "%s %s - %s #%s#\n\n", prefix, singleLine(str(f, "location")), singleLine(str(f, "time")), num)
			for _, bid := range scene.Children {
				p := s.get(bid, at).Fields
				t := str(p, "text")
				switch str(p, "kind") {
				case "dialogue", "narration":
					name := str(p, "speaker")
					if name == "" {
						name = "旁白"
					}
					fmt.Fprintf(&b, "@%s", singleLine(name))
					if str(p, "kind") == "narration" {
						b.WriteString(" (V.O.)")
					}
					if d := str(p, "delivery"); d != "" {
						fmt.Fprintf(&b, " (%s)", singleLine(d))
					}
					if tone := str(p, "tone"); tone != "" {
						fmt.Fprintf(&b, "\n(%s)", singleLine(tone))
					}
					b.WriteString("\n")
				case "sound":
					b.WriteString("【音效】")
				case "subtitle":
					b.WriteString("【字幕】")
				case "transition":
					b.WriteString("> ")
				case "action":
					if len(t) > 0 && (strings.Contains(".@#!>=~", t[:1]) || t[0] >= 'A' && t[0] <= 'Z') {
						b.WriteByte('!')
					}
				}
				b.WriteString(t)
				b.WriteString("\n\n")
			}
		}
	}
	return b.String()
}

func position(parent *Object, id string) int {
	for i, v := range parent.Children {
		if v == id {
			return i + 1
		}
	}
	fail("INVALID_REFERENCE", "missing item in parent order")
	return 0
}

var shotColumns = []string{"集号", "场号", "镜号", "地点", "时段", "内外景", "开始秒", "结束秒", "时长秒", "景别", "机位", "运镜", "起幅", "动作", "落幅", "声音", "画面字幕", "接戏入", "接戏出"}

func seconds(ms int) string { return strconv.FormatFloat(float64(ms)/1000, 'f', -1, 64) }

func cueText(cue, fields M) string {
	text := str(fields, "text")
	if span := as[[]int](cue["span"]); span != nil {
		cp := []rune(text)
		ensure(len(span) == 2 && span[0] >= 0 && span[0] < span[1] && span[1] <= len(cp), "invalid cue span")
		return string(cp[span[0]:span[1]])
	}
	return text
}

func publicCues(m M, field string, idx map[string]*Object) string {
	var lines []string
	for _, c := range as[[]M](m[field]) {
		t := str(c, "text")
		label := ""
		if t == "" {
			p := lookup(idx, str(c, "use"), "block").Fields
			t = cueText(c, p)
			if field == "audio" {
				label = map[string]string{"dialogue": "【对白】", "narration": "【旁白】", "sound": "【音效】"}[str(p, "kind")]
				if name := character(p); name != "" {
					label += name + "　"
				}
			}
		} else if field == "audio" {
			label = "【声音】"
		}
		lines = append(lines, label+t)
	}
	return strings.Join(lines, "\n")
}

func states(input any) string {
	m, _ := input.(M)
	var parts []string
	for k, v := range m {
		if t, ok := v.(string); ok {
			parts = append(parts, k+"＝"+t)
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}

// Quoting alone does not stop spreadsheets interpreting a cell as a formula.
func safeCell(t string) string {
	s := strings.TrimLeft(t, " \t\r\n\ufeff")
	if s != "" && strings.Contains("=+-@", s[:1]) {
		return "'" + t
	}
	return t
}

type shotTable struct {
	b        strings.Builder
	w        *csv.Writer
	shots    int
	ms       int
	fallback int
}

func newShotTable() *shotTable {
	t := &shotTable{}
	t.b.WriteString("\ufeff")
	t.w = csv.NewWriter(&t.b)
	t.w.UseCRLF = true
	must(t.w.Write(shotColumns))
	return t
}

func (t *shotTable) finish() string {
	t.w.Flush()
	must(t.w.Error())
	return t.b.String()
}

func (s *session) addShots(t *shotTable, board *Object, at, number int) {
	ep := s.get(board.Basis.Target, board.Basis.At)
	idx := s.basisIndex(board.Basis, false)
	if number == 0 {
		number = position(s.get(ep.Parent, board.Basis.At), ep.ID)
	}
	n := 0
	for j, id := range board.Children {
		f := s.get(id, at).Fields
		sc := lookup(idx, str(f, "scene"), "scene")
		ms := integer(f, "durationMs")
		x, _ := f["extra"].(M)
		c, _ := x["continuity"].(M)
		start, action, end := shotParts(f)
		if start == "" {
			t.fallback++
		}
		row := []string{strconv.Itoa(number), strconv.Itoa(position(ep, sc.ID)), strconv.Itoa(j + 1),
			str(sc.Fields, "location"), str(sc.Fields, "time"), str(sc.Fields, "setting"), seconds(n), seconds(n + ms), seconds(ms),
			str(f, "size"), str(f, "angle"), str(f, "move"), start, action, end, publicCues(f, "audio", idx), publicCues(f, "subtitles", idx), states(c["in"]), states(c["out"])}
		for k, cell := range row {
			row[k] = safeCell(cell)
		}
		must(t.w.Write(row))
		n += ms
		t.shots++
	}
	t.ms += n
}
