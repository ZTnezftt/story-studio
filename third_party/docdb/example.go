package docdb

import (
	"embed"
	"errors"
	"io/fs"
	"os"
)

//go:embed examples/cabinet
var example embed.FS

// Demo seeds a new, empty directory with the cabinet scenario and a formal v1.
func Demo(dir string) (CommitResult, error) {
	var result CommitResult
	if e := os.MkdirAll(dir, 0755); e != nil {
		return result, e
	}
	entries, e := os.ReadDir(dir)
	if e != nil {
		return result, e
	}
	if len(entries) != 0 {
		return result, errors.New("demo requires a new or empty directory")
	}
	src, e := fs.Sub(example, "examples/cabinet")
	if e != nil {
		return result, e
	}
	if e = os.CopyFS(dir, src); e != nil {
		return result, e
	}
	if e = Init(dir); e != nil {
		return result, e
	}
	d, e := Open(dir)
	if e != nil {
		return result, e
	}
	r := d.Admin()
	var pins []Op
	for _, id := range []string{"e4b16", "e4m15", "e4m16"} {
		op, err := r.PinOp(id, "", "")
		if err != nil {
			return result, err
		}
		pins = append(pins, op)
	}
	receipt, e := d.Save(pins...)
	if e != nil {
		return result, e
	}
	if !receipt.IndexReady {
		return result, errors.New(receipt.Warning)
	}
	review, e := d.Review()
	if e != nil {
		return result, e
	}
	return d.Commit(review.Token, "示例 V1 · 值班室铁柜")
}
