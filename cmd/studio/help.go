package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"story.studio/headless/internal/studio"
)

type summary struct {
	Name        string `json:"name"`
	Permission  string `json:"permission"`
	Description string `json:"description"`
}

type helpPage struct {
	*command
	Usage       string          `json:"usage"`
	Groups      []commandGroup  `json:"groups,omitempty"`
	Commands    []summary       `json:"commands,omitempty"`
	Arguments   []argument      `json:"arguments,omitempty"`
	FileExample json.RawMessage `json:"fileExample,omitempty"`
}

func (r registry) help(path []string) (helpPage, error) {
	var page helpPage
	if len(path) == 0 {
		page.Usage = "studio DIR COMMAND [JSON | @request.json]"
		page.Groups = r.groups
		return page, nil
	}
	if len(path) > 2 {
		return page, fmt.Errorf("usage: studio help [GROUP | COMMAND [ACTION]]")
	}
	if len(path) == 1 {
		for _, g := range r.groups {
			if g.Name != path[0] {
				continue
			}
			page.Usage = g.Description + " · studio help COMMAND"
			for _, name := range g.Commands {
				c := r.commands[name]
				page.Commands = append(page.Commands, summary{name, c.Permission, c.Description})
			}
			return page, nil
		}
	}
	c, err := r.lookup(path[0])
	if err != nil {
		return page, err
	}
	page.command = &c
	page.Usage = "studio DIR " + c.Name
	if c.Script == nil {
		if len(path) > 1 {
			return page, fmt.Errorf("%s has no subcommands", c.Name)
		}
		if len(c.Parameters) > 0 {
			page.Usage += " [JSON | @request.json]"
		}
		return page, nil
	}
	page.Arguments = append(page.Arguments, c.Script.Options...)
	if len(path) == 1 {
		page.Usage += " ACTION [ARGS]"
		for _, a := range c.Script.Actions {
			page.Commands = append(page.Commands, summary{a.Name, c.Permission, a.Description})
		}
	} else {
		a, err := c.Script.action(path[1])
		if err != nil {
			return page, fmt.Errorf("%w. Use studio help %s", err, c.Name)
		}
		c.Name += " " + a.Name
		c.Description, c.Note = a.Description, a.Note
		page.FileExample = a.FileExample
		page.Usage += " " + a.Name
		c.Example = strings.TrimSpace(page.Usage + " " + a.Example)
		page.Arguments = append(page.Arguments, a.Arguments...)
		var groups []string
		choices := map[string][]string{}
		for _, p := range a.Arguments {
			if p.Exclusive != "" {
				if choices[p.Exclusive] == nil {
					groups = append(groups, p.Exclusive)
				}
				name := p.Name
				if !strings.HasPrefix(name, "--") {
					name = strings.ToUpper(name)
				}
				choices[p.Exclusive] = append(choices[p.Exclusive], name)
				continue
			}
			if strings.HasPrefix(p.Name, "--") {
				continue
			}
			name := strings.ToUpper(p.Name)
			if p.Optional {
				name = "[" + name + "]"
			}
			page.Usage += " " + name
		}
		for _, group := range groups {
			page.Usage += " [" + strings.Join(choices[group], " | ") + "]"
		}
		page.Usage += " [OPTIONS]"
	}
	for _, p := range page.Arguments {
		c.Parameters = append(c.Parameters, p.Name)
	}
	return page, nil
}

func (p helpPage) text() string {
	var b strings.Builder
	if len(p.Groups) > 0 {
		fmt.Fprintln(&b, "StoryStudio ·", p.Usage)
		fmt.Fprintln(&b, "  studio help GROUP | COMMAND [ACTION]    --format json|agent")
		fmt.Fprintln(&b, "  studio --skill help    本地创作工具")
		fmt.Fprintln(&b, "  studio DIR    NDJSON (one request per line)")
		fmt.Fprintln(&b, "  通用选项 --format json|agent  --json-out NEW_FILE（demo、serve 除外）\n  --json-out 和 --full-out 也可传已有的作品外目录 DIR/，自动取新文件名并在标准错误显示路径。")
		fmt.Fprintln(&b, "  Agent 会话设置 STUDIO_FORMAT=agent，单次命令与帮助默认用标签。脚本取 JSON 用 --format json，NDJSON 逐行指定 view。")
		for _, g := range p.Groups {
			fmt.Fprintf(&b, "\n%s · %s\n  %s\n", g.Name, g.Description, strings.Join(g.Commands, "  "))
		}
		fmt.Fprintln(&b, "\nstudio help find    studio help asset uses")
		fmt.Fprintln(&b, "写入前获取 STUDIO_SESSION。单次 save、submit、import 或 media-upload、media-select 确认请求也可用 --with-lock ACTOR。查询字段用 studio DIR describe。")
		return b.String()
	}
	// Native commands share the JSON syntax on the index. Keep the positional
	// argument synopsis for scripts and the full usage in structured help.
	if p.command != nil && p.Script == nil {
		fmt.Fprintln(&b, p.Example)
	} else {
		fmt.Fprintln(&b, p.Usage)
	}
	if p.command != nil {
		fmt.Fprintf(&b, "%s · %s\n", p.Description, p.Permission)
		if len(p.Parameters) > 0 && p.Script == nil {
			fmt.Fprintln(&b, "参数 ", strings.Join(p.Parameters, " "))
		}
	}
	for _, c := range p.Commands {
		fmt.Fprintf(&b, "  %-18s %-7s %s\n", c.Name, c.Permission, c.Description)
	}
	for _, a := range p.Arguments {
		label := a.Name
		if len(a.Choices) > 0 {
			label += " " + strings.Join(a.Choices, "|")
		} else if a.Type == "positive" {
			label += " N"
		}
		fmt.Fprintf(&b, "  %-19s %s\n", label, a.Description)
	}
	if p.command != nil {
		if p.Note != "" {
			fmt.Fprintln(&b, p.Note)
		}
		if p.Script != nil {
			fmt.Fprintln(&b, p.Example)
		}
		if len(p.FileExample) > 0 {
			fmt.Fprintf(&b, "输入文件示例\n%s\n", p.FileExample)
		}
		if p.Compact {
			fmt.Fprintln(&b, "--compact [--full-out NEW_FILE|DIR/]")
		}
		if p.Raw {
			fmt.Fprintln(&b, "--raw")
		}
	}
	return b.String()
}

func (p helpPage) write(w io.Writer, format string) error {
	switch format {
	case "":
		_, err := io.WriteString(w, p.text())
		return err
	case "json":
		return json.NewEncoder(w).Encode(p)
	case "agent":
		raw, err := json.Marshal(p)
		if err != nil {
			return err
		}
		data, err := studio.Parse(raw)
		if err != nil {
			return err
		}
		for _, k := range []string{"groups", "commands", "arguments"} {
			if rows, ok := data[k]; ok {
				data["items"] = rows
				delete(data, k)
				if k == "arguments" {
					delete(data, "parameters")
				}
				break
			}
		}
		return writeAgent(w, studio.M{"op": "help"}, studio.M{"api": 1, "ok": true, "data": data})
	}
	return fmt.Errorf("unknown help format %q", format)
}

func isHelp(name string) bool {
	return name == "help" || name == "-h" || name == "--help"
}

// All forms of help terminate before opening a store or starting a script.
func handleHelp(args []string) (bool, error) {
	var path []string
	var flags outputFlags
	var err error
	switch {
	case len(args) == 0:
	case isHelp(args[0]):
		path, flags, err = splitOutput(args)
		if err == nil {
			path = path[1:]
		}
	case len(args) > 1 && isHelp(args[1]):
		path, flags, err = splitOutput(args[1:])
		if err == nil {
			path = path[1:]
		}
	default:
		stripped, display, e := splitOutput(args)
		if e != nil || len(stripped) < 2 {
			return false, nil
		}
		final := stripped[len(stripped)-1]
		cmd := commands.commands[stripped[1]]
		if cmd.Script != nil && slices.Contains(stripped[2:], "--") {
			return false, nil
		}
		switch {
		case len(stripped) == 2 && cmd.Script != nil:
			path = stripped[1:]
		case len(stripped) > 2 && (final == "--help" || final == "-h"):
			path = []string{stripped[1]}
			if cmd.Script != nil {
				op, _, e := cmd.Script.parseArgs(stripped[2:len(stripped)-1], true)
				if e != nil {
					return true, e
				}
				if op != "" {
					path = append(path, op)
				}
			}
		default:
			return false, nil
		}
		flags = display
	}
	if err != nil {
		return true, err
	}
	if flags.raw || flags.compact || flags.fullPath != "" || flags.lockActor != "" {
		return true, fmt.Errorf("help accepts --format json or --format agent")
	}
	flags, err = flags.withDefault()
	if err != nil {
		return true, err
	}
	page, err := commands.help(path)
	if err != nil {
		return true, err
	}
	return true, page.write(os.Stdout, flags.format)
}
