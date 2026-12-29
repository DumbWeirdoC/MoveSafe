package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// A separate backup per file keeps partial batches recoverable across restarts.
type Backup struct{ ID, File, Before, After, Created string }
type Result struct {
	Changed int
	Errors  []string
}

func current(file, want string) ([]byte, error) {
	if e := checkPath(file); e != nil {
		return nil, e
	}
	b, e := readFile(file)
	if e != nil {
		return nil, e
	}
	if digest(b) != want {
		return nil, errors.New("Content changed. Inspect the file before retrying")
	}
	return b, nil
}
func writeNew(path string, b []byte) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	return closeErr
}
func replace(file, want string, data []byte) error {
	if err := checkPath(file); err != nil {
		return err
	}
	d, e := os.OpenRoot(filepath.Dir(file))
	if e != nil {
		return e
	}
	defer d.Close()
	name := filepath.Base(file)
	st, e := d.Lstat(name)
	if e != nil {
		return e
	}
	if linked(st) || !st.Mode().IsRegular() || st.Mode().Perm()&0200 == 0 {
		return errors.New("Read-only or unsupported file")
	}
	tmp := ".movesafe-" + nonce() + ".tmp"
	f, e := d.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer d.Remove(tmp)
	if _, e = f.Write(data); e == nil {
		e = f.Chmod(st.Mode().Perm())
	}
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if _, e = current(file, want); e != nil {
		return e
	}
	return d.Rename(tmp, name)
}
func patch(dir string, group []Finding) error {
	file, sum := group[0].File, group[0].digest
	if inside(dir, file) {
		return errors.New("Cannot edit backup storage")
	}
	b, e := current(file, sum)
	if e != nil {
		return e
	}
	var out strings.Builder
	pos := 0
	for _, h := range group {
		if !h.Fix || h.start < pos || h.end > len(b) || string(b[h.start:h.end]) != h.Path {
			return errors.New("Invalid repair range")
		}
		if e = checkPath(strings.ReplaceAll(h.Proposed, `\\`, `\`)); e != nil {
			return fmt.Errorf("Target changed: %w", e)
		}
		out.Write(b[pos:h.start])
		out.WriteString(h.replacement)
		pos = h.end
	}
	out.Write(b[pos:])
	if out.Len() > maxFile {
		return errors.New("Result exceeds 2 MiB")
	}
	updated := []byte(out.String())
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	if e = checkPath(dir); e != nil {
		return e
	}
	item := Backup{nonce(), file, sum, digest(updated), time.Now().UTC().Format(time.RFC3339Nano)}
	meta, _ := json.Marshal(item)
	if e = writeNew(filepath.Join(dir, item.ID+".bak"), b); e != nil {
		return e
	}
	if e = writeNew(filepath.Join(dir, item.ID+".json"), meta); e != nil {
		return e
	}
	return replace(file, sum, updated)
}
func apply(dir string, r *Report, ids []int) (Result, error) {
	var res Result
	if r == nil || !r.After || len(ids) == 0 {
		return res, errors.New("Scan the destination and select a repair first")
	}
	groups := map[string][]Finding{}
	sort.Ints(ids)
	for j, id := range ids {
		if id < 1 || id > len(r.Hits) || (j > 0 && ids[j-1] == id) {
			return res, errors.New("Invalid selection")
		}
		h := r.Hits[id-1]
		if !h.Fix {
			return res, errors.New("Selection includes a manual item")
		}
		groups[h.File] = append(groups[h.File], h)
	}
	for file, g := range groups {
		if e := patch(dir, g); e != nil {
			res.Errors = append(res.Errors, file+" — "+e.Error())
			continue
		}
		res.Changed++
	}
	return res, nil
}
func history(dir string) ([]Backup, error) {
	out := []Backup{}
	if err := checkPath(dir); os.IsNotExist(err) {
		return out, nil
	} else if err != nil {
		return nil, err
	}
	items, e := os.ReadDir(dir)
	if e != nil {
		return nil, e
	}
	for _, f := range items {
		if !strings.HasSuffix(f.Name(), ".json") || len(f.Name()) != 37 {
			continue
		}
		meta := filepath.Join(dir, f.Name())
		if checkPath(meta) != nil {
			continue
		}
		data, e := readFile(meta)
		if e != nil {
			continue
		}
		var v Backup
		if json.Unmarshal(data, &v) == nil && v.ID+".json" == f.Name() && filepath.IsAbs(v.File) {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	return out, nil
}
func undo(dir, id string) error {
	items, e := history(dir)
	if e != nil {
		return e
	}
	for _, b := range items {
		if b.ID != id {
			continue
		}
		data, e := current(filepath.Join(dir, b.ID+".bak"), b.Before)
		if e != nil {
			return fmt.Errorf("Cannot verify backup: %w", e)
		}
		if _, e = current(b.File, b.After); e != nil {
			if _, other := current(b.File, b.Before); other == nil {
				return errors.New("File already has its original content")
			}
			return e
		}
		if e = replace(b.File, b.After, data); e != nil {
			return e
		}
		return os.Rename(filepath.Join(dir, id+".json"), filepath.Join(dir, id+".restored"))
	}
	return errors.New("No such backup")
}
