package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"story.studio/headless/third_party/docdb"
)

type client struct {
	out            docdb.Output
	meta           docdb.Result
	request        docdb.Doc
	stdout, stderr io.Writer
}

func (c *client) emit(value any) error {
	r := c.meta
	r.Value = value
	return c.out.Write(c.stdout, r)
}

func (c *client) failure(err error) docdb.Doc {
	var detail *docdb.RequestError
	if !errors.As(err, &detail) {
		msg := failure(err)
		if c.request == nil {
			return msg
		}
		code := strings.ToUpper(msg["code"].(string))
		switch code {
		case "INVALID_CURSOR":
			code = "CURSOR_INVALID"
		case "PAGE_TOO_SMALL":
			code = "ROW_TOO_LARGE"
		}
		detail = &docdb.RequestError{Code: code, Message: msg["error"].(string)}
	}
	return docdb.Doc{"ok": false, "error": detail}
}

func (c *client) report(err error) {
	o := docdb.Output{}
	if c.out.Format == "agent" {
		o.Format = "agent"
	}
	_ = o.Write(c.stderr, docdb.Result{Op: "error", Value: c.failure(err)})
}

func addOutputFlags(f *flag.FlagSet, format, path *string) {
	param := func(name string, dst *string, description string) {
		f.Func(name, description, func(value string) error {
			if value == "" || *dst != "" {
				return fmt.Errorf("--%s requires exactly one nonempty value", name)
			}
			*dst = value
			return nil
		})
	}
	param("format", format, "json or agent")
	param("json-out", path, "save the same compact JSON outside the database")
}

// Accept display switches before the command or as a suffix. Owner, scope,
// session and version flags stay exclusively in the global flag set.
func displayArgs(args []string, format, path *string) ([]string, error) {
	f := flag.NewFlagSet("output", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	addOutputFlags(f, format, path)
	for j := 1; j < len(args); j++ {
		k, _, _ := strings.Cut(args[j], "=")
		if args[j] == "--" {
			return append(args[:j:j], args[j+1:]...), nil
		}
		if k != "--format" && k != "--json-out" {
			continue
		}
		if err := f.Parse(args[j:]); err != nil {
			return nil, err
		}
		if f.NArg() != 0 {
			return nil, errors.New("put --format and --json-out before the command or after all arguments")
		}
		return args[:j], nil
	}
	return args, nil
}

// A sidecar must not overwrite a file, become a database edit, or follow a
// symlink into the database. Check before starting even a mutating command.
func openJSONOut(dir, dest string) (*os.File, error) {
	// Use the same root normalization as docdb.directory.
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	project, err := os.Stat(abs)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	parent, base := filepath.Split(dest)
	if parent == "" {
		parent = "."
	}
	// Resolve links before collapsing ".." components.
	parent, err = filepath.EvalSymlinks(parent)
	if err != nil {
		return nil, err
	}
	parent, err = filepath.Abs(parent)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for p := parent; project != nil; p = filepath.Dir(p) {
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if os.SameFile(project, info) {
			return nil, errors.New("--json-out must be outside the database")
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	return root.OpenFile(base, os.O_WRONLY|os.O_EXCL|os.O_CREATE, 0600)
}

// Output writes a complete compact JSON response in one call, before stdout.
type jsonArchive struct {
	file     *os.File
	complete bool
}

func (a *jsonArchive) Write(p []byte) (int, error) {
	n, err := a.file.Write(p)
	a.complete = err == nil && n == len(p)
	return n, err
}

// Only remove the file we created. The caller might have renamed it.
func finishJSONOut(f *os.File, keep bool) error {
	info, err := f.Stat()
	if e := f.Close(); err == nil {
		err = e
	}
	if (!keep || err != nil) && info != nil {
		if at, e := os.Lstat(f.Name()); e == nil && os.SameFile(at, info) {
			_ = os.Remove(f.Name())
		}
	}
	return err
}

func (c *client) queryInput(raw []byte, q *docdb.Query) error {
	var fields docdb.Doc
	if err := docdb.Decode(raw, &fields); err != nil {
		if errors.Is(err, docdb.ErrDuplicateKey) {
			return &docdb.RequestError{Code: "DUPLICATE_KEY", Message: failure(err)["error"].(string)}
		}
		if c.meta.Op == "exec" {
			return &docdb.RequestError{Code: "INVALID_ARGUMENT", Message: failure(err)["error"].(string)}
		}
		return err
	}
	if fields == nil {
		return &docdb.RequestError{Code: "INVALID_ARGUMENT", Message: "expected a JSON request object"}
	}
	if _, ok := fields["op"]; ok {
		c.request = fields
	}
	if value, ok := fields["format"]; ok {
		format, _ := value.(string)
		if format != "agent" && format != "json" {
			return &docdb.RequestError{Code: "INVALID_ARGUMENT", Path: "/format", Message: "expected format json or agent"}
		}
		if c.out.Format != "" && c.out.Format != format {
			return &docdb.RequestError{Code: "INVALID_ARGUMENT", Path: "/format", Message: "format conflicts with --format"}
		}
		if c.out.Pretty && format == "agent" {
			return &docdb.RequestError{Code: "INVALID_ARGUMENT", Path: "/format", Message: "--pretty only applies to JSON"}
		}
		c.out.Format = format
		delete(fields, "format")
		if c.request == nil {
			raw, _ = json.Marshal(fields)
		}
	}
	if c.request == nil {
		if c.meta.Op == "exec" {
			return &docdb.RequestError{Code: "INVALID_ARGUMENT", Path: "/op", Message: "exec requires an operation"}
		}
		err := docdb.Decode(raw, q)
		c.meta.CountOnly = q.CountOnly
		return err
	}
	c.meta.Op, _ = fields["op"].(string)
	if c.meta.Op == "context" || c.meta.Op == "refs" {
		c.meta.ID, _ = fields["id"].(string)
	}
	if v, ok := fields["at"]; ok {
		at, _ := v.(string)
		if at == "" || c.meta.At != "" && c.meta.At != at {
			return &docdb.RequestError{Code: "INVALID_ARGUMENT", Path: "/at", Message: "expected work or vN matching --at"}
		}
		c.meta.At = at
	}
	if at := c.meta.At; at != "" && at != "work" {
		n, e := strconv.Atoi(strings.TrimPrefix(at, "v"))
		if e != nil || n < 1 || "v"+strconv.Itoa(n) != at {
			return &docdb.RequestError{Code: "INVALID_ARGUMENT", Path: "/at", Message: "expected work or vN"}
		}
	}
	return nil
}

func (c *client) execute(r *docdb.Reader, q docdb.Query) (any, error) {
	if c.request != nil {
		return r.Execute(c.request)
	}
	return r.Find(q)
}
