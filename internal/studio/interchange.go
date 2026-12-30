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
		fmt.Fprintf(&b, "> %s <\n\n", strings.TrimSpace(fmt.Sprintf("第 %d 集　%s", number, singleLine(str(ep.Fields, "title")))))
		for j, sid := range ep.Children {
			scene := s.get(sid, at)
			f := scene.Fields
			prefix := fountainSetting(str(f, "setting"))
			num := fmt.Sprintf("%d-%d", number, j+1)
			if prefix == "" {
				prefix = strings.TrimSpace("." + num + " " + singleLine(str(f, "setting")))
			}
			detail := singleLine(strings.Join(nonempty(f, "location", "time"), " - "))
			if detail != "" {
				prefix += " " + detail
			}
			fmt.Fprintf(&b, "%s #%s#\n\n", prefix, num)
			for _, bid := range scene.Children {
				p := s.get(bid, at).Fields
				t := str(p, "text")
				switch str(p, "kind") {
				case "dialogue", "narration":
					name := str(p, "speaker")
					if name == "" {
						name = "未署名"
						if str(p, "kind") == "narration" {
							name = "旁白"
						}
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

var shotColumns = []string{"集号", "场号", "镜号", "场次", "预估开始秒", "预估结束秒", "预估时长秒", "景别", "机位", "运镜", "起幅", "动作", "落幅", "对白 / 旁白", "声音", "备注", "接戏入", "接戏出"}

func seconds(ms int) string {
	if ms%1000 == 0 {
		return strconv.Itoa(ms / 1000)
	}
	return strings.TrimRight(fmt.Sprintf("%d.%03d", ms/1000, ms%1000), "0")
}
func timeCell(row M, key string) string {
	if row[key] == nil {
		return ""
	}
	return seconds(integer(row, key))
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
	b      strings.Builder
	w      *csv.Writer
	shots  int
	ms     int
	timed  int
	voiced int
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

func (s *session) addShots(t *shotTable, board *Object, cut *cutReview, number int) {
	ep := s.get(board.Basis.Target, board.Basis.At)
	if number == 0 {
		number = position(s.get(ep.Parent, board.Basis.At), ep.ID)
	}
	for j, f := range cut.rows {
		x, _ := f["extra"].(M)
		c, _ := x["continuity"].(M)
		start, action, end := shotParts(f)
		row := []string{strconv.Itoa(number), strconv.Itoa(integer(f, "sceneNumber")), strconv.Itoa(j + 1), str(f, "scene"), timeCell(f, "startMs"), timeCell(f, "endMs"), timeCell(f, "durationMs"),
			str(f, "size"), str(f, "angle"), str(f, "move"), start, action, end, dialogue(f), str(f, "sound"), str(f, "notes"), states(c["in"]), states(c["out"])}
		for k, cell := range row {
			row[k] = safeCell(cell)
		}
		must(t.w.Write(row))
		t.shots++
	}
	ms := integer(cut.timing, "knownDurationMs")
	ensure(ms <= maxDurationMs-t.ms, "total duration exceeds exact millisecond range")
	t.ms += ms
	t.timed += integer(cut.timing, "estimatedShots")
	t.voiced += integer(cut.timing, "voicedShots")
}
