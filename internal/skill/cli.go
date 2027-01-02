// Package skill provides local tools for the manager. Only explicit project
// operations open a Store. These commands aren't available over HTTP or NDJSON.
package skill

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"story.studio/headless/internal/studio"
)

type M = studio.M

type tool struct {
	usage string
	run   func([]string) (any, error)
}

var tools = map[string]tool{
	"resolve": {"resolve --source FILE [--root DIR]", resolve},
	"intake":  {"intake DIR PACKAGE KEY NEW_OUTPUT [--note-target ID PATH]...", intake},
	"episode": {"episode DIR context|save|read|assemble [OPTIONS]", episode},
	"rebind":  {"rebind DIR EPISODE BOARD SHOTS NEW_OUTPUT --request-id ID [--insert FILE] [--candidate] [--reason TEXT] [--target-ms N] [--short-drama] [--shot-trial-ms KEY N]...", rebind},
	"prepare": {"prepare [CHECKOUT] DRAFT NEW_OUTPUT | CHECKOUT --excerpt [--format screenplay/1|storyboard/2] [--chapters SET|--paragraphs SET] [--draft-request N --request-id ID] [--target-ms N] [--short-drama] [--shot-trial-ms KEY N]...", prepare},
	"demo":    {"demo screenplay|storyboard INPUT NEW_OUTPUT [--opening FILE]", demo},
	"choose":  {"choose screenplay|storyboard [--list | [--project DIR [--config PATH] [--save REQUEST_ID]] [--use NAME]] [--skills DIR]", choose},
	"adapt":   {"adapt SOURCE DEST --role screenplay|storyboard --description TEXT --keep START[-END]... [--include FILE]... [--explicit-only]", adapt},
}

func Run(args []string, out io.Writer) (err error) {
	if len(args) > 0 && args[0] == "prepare" {
		defer func() {
			if err != nil {
				err = prepareError(err)
			}
		}()
	}
	defer func() {
		if v := recover(); v != nil {
			if e, ok := v.(invalid); ok {
				err = e
			} else {
				panic(v)
			}
		}
	}()

	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		names := make([]string, 0, len(tools))
		for name := range tools {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			fmt.Fprintln(out, "studio --skill", tools[name].usage)
		}
		return nil
	}
	t, ok := tools[args[0]]
	if !ok {
		return fmt.Errorf("未知工具 %q，请查 studio --skill help", args[0])
	}
	if slices.Contains(args[1:], "--help") || slices.Contains(args[1:], "-h") {
		_, err := fmt.Fprintln(out, "studio --skill", t.usage)
		if args[0] == "intake" && err == nil {
			_, err = fmt.Fprintln(out, "  读取 PACKAGE/manifest.json，仅预演私有文本接收。KEY 用于复查同一批次。\n  --note-target 由管理方为包内某项指定 workspace/ 下的新 .md 路径，可重复指定不同项。\n  prepared 在作品和包外生成新请求，审核后再提交。reused 已核对原回执，不生成文件。")
		}
		if args[0] == "episode" {
			for _, sub := range []string{"context", "save", "read", "assemble"} {
				fmt.Fprintln(out, "studio --skill episode DIR", sub, episodeForms[sub])
				fmt.Fprintln(out, "  --"+strings.Join(strings.Fields(episodeOptionsByCommand[sub]), " --"))
				if sub == "save" {
					fmt.Fprintln(out, "  保存已核对仅确认写入和回读。加 --review-from M 复盘第 M 集至本集，区间固定在本次保存号。JSON 回执 paceWindow 包含逐集出场表和跨集直引。")
				}
				if sub == "read" {
					fmt.Fprintln(out, "  --number N --review-from M 只读对照第 M 至 N 集发声、字幕总量与密度、已存试读和跨集直引。加 --keys 列逐集出场表。--short-drama 默认从第 1 集起。")
				}
				if sub == "assemble" {
					fmt.Fprintln(out, "  --short-drama 对照所选集的字幕和跨集直引段落，回看再用时谁获得新信息、改变行动。")
				}
				if sub == "context" {
					fmt.Fprintln(out, "  --note-section workspace/人物.md 沈栀/基础设定  采用标题节（含子节），同一笔记可重复选不同节。重名时补上级标题。")
					fmt.Fprintln(out, "  --note-sections workspace/人物.md 沈栀/基础设定,陆媛  一次选多节，支持中英文逗号。标题含逗号改用 --note-section。")
					fmt.Fprintln(out, "  --seen 上集核验文件  同一对话刚复盘上集时可用。重复选同篇同一标题路径，选区和引用未变就省略该节正文。换人、恢复或压缩后不用。")
					fmt.Fprintln(out, "  同一路径的整篇 --note、行号 --note-lines、标题节和只读 --reference 互斥。修订时重新指定选区。")
				}
			}
		}
		return err
	}
	result, err := t.run(args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return fmt.Errorf("用法 studio --skill %s", t.usage)
	}
	if err != nil {
		return err
	}
	if result == nil {
		return nil
	}
	if text, ok := result.(agentText); ok {
		_, err = fmt.Fprintln(out, text)
		return err
	}
	return json.NewEncoder(out).Encode(result)
}

func options(name string) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	return f
}

func textFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(b) {
		return "", fmt.Errorf("%s 需要 UTF-8", path)
	}
	return string(b), nil
}

func readJSON(path string) (M, error) {
	s, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m, err := studio.Parse(bytes.TrimPrefix(s, []byte("\xef\xbb\xbf")))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

func writeNew(path string, src io.Reader) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, src)
	if err = errors.Join(copyErr, f.Close()); err != nil {
		os.Remove(path)
	}
	return err
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeNew(path, bytes.NewReader(append(b, '\n')))
}

func str(m M, key string) string {
	s, _ := m[key].(string)
	return s
}

func nonempty(s string) bool { return strings.TrimSpace(s) != "" }
