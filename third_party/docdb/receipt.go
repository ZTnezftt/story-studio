package docdb

import (
	"encoding/json"
	"errors"
	"os"
)

// The last oversized receipt is a disposable local index, never committed.
// A caller can continue reading a batch after the CLI exits without
// repeating the write or confusing its paths with the net workspace diff.
const receiptFile = ".docdb/last-receipt.json"

type storedReceipt struct {
	Token string   `json:"token"`
	Paths []string `json:"paths"`
}

func (d *DB) storeReceipt(data storedReceipt) error {
	root, err := os.OpenRoot(d.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err = checkComponents(root, receiptFile); err != nil {
		return err
	}
	tmp := ".docdb/receipt-" + uniqueID() + ".tmp"
	if err = writeSync(root, tmp, encoded(data), 0600); err != nil {
		return err
	}
	defer root.Remove(tmp)
	if err = root.Rename(tmp, receiptFile); err != nil {
		return err
	}
	return syncDir(root, ".docdb")
}
func (d *DB) boundReceipt(r *Receipt) {
	paths := r.Paths
	r.PathCount = len(paths)
	r.Warning = short(r.Warning, 512)
	if len(paths) <= DefaultPageSize && len(encoded(r))+1 <= DefaultPageBytes {
		return
	}
	data := storedReceipt{Token: digest(encoded(paths)), Paths: paths}
	r.Truncated = true
	r.HasMore = true
	r.Paths = []string{}
	if err := d.storeReceipt(data); err != nil {
		r.Warning += " saved, but path receipt unavailable: " + short(err.Error(), 256)
		r.HasMore = false
		return
	}
	r.ReceiptToken = data.Token
	opts := PageOptions{}
	token := opts.token([]any{"receipt", data.Token})
	end, err := fitEnd(0, min(len(paths), DefaultPageSize), DefaultPageBytes, func(n int) any {
		preview := *r
		preview.Paths = paths[:n]
		preview.Next = token(n)
		return preview
	})
	if err != nil {
		return
	} // Explicit receipt call can request a larger byte budget.
	r.Paths = append([]string{}, paths[:end]...)
	r.Next = token(end)
}
func (d *DB) ReceiptPage(token string, opts PageOptions) (ListPage[string], error) {
	var zero ListPage[string]
	if len(token) != 64 {
		return zero, ErrNotFound
	}
	root, err := os.OpenRoot(d.dir)
	if err != nil {
		return zero, err
	}
	defer root.Close()
	b, err := plainRead(root, receiptFile)
	if errors.Is(err, os.ErrNotExist) {
		return zero, ErrNotFound
	}
	if err != nil {
		return zero, err
	}
	var data storedReceipt
	if err = json.Unmarshal(b, &data); err != nil || token != data.Token || digest(encoded(data.Paths)) != token {
		return zero, ErrConflict
	}
	return listPage(data.Paths, opts, []any{"receipt", token})
}
