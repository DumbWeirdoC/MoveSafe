package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func put(t *testing.T, name, s string) {
	t.Helper()
	if e := os.WriteFile(name, []byte(s), 0600); e != nil {
		t.Fatal(e)
	}
}
func read(t *testing.T, name string) string {
	t.Helper()
	b, e := os.ReadFile(name)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func quote(s string) string { return `"` + filepath.ToSlash(s) + `"` }
func project(t *testing.T, after bool) (Plan, string, string) {
	t.Helper()
	dir, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	p := Plan{filepath.Join(dir, "old project"), filepath.Join(dir, "مقصد"), filepath.Join(dir, "launchers"), after}
	for _, d := range []string{p.root(), p.Extra} {
		if e := os.Mkdir(d, 0700); e != nil {
			t.Fatal(e)
		}
	}
	put(t, filepath.Join(p.root(), "image.png"), "placeholder")
	return p, filepath.Join(p.root(), "config.json"), filepath.Join(dir, "backups")
}
func runScan(t *testing.T, p Plan) *Report {
	t.Helper()
	r, e := scan(context.Background(), p)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestPreview(t *testing.T) {
	p, file, dir := project(t, false)
	s := quote(p.From) + "\r\n" + quote(p.From+"Old") + "\n" + quote(filepath.Join(p.From, "gone.png")) + "\n" + quote("../outside")
	put(t, file, s)
	put(t, filepath.Join(p.Extra, "start.cmd"), "cd "+quote(p.From)+"\n"+quote(p.Extra))
	r := runScan(t, p)
	if len(r.Hits) != 5 {
		t.Fatalf("%+v", r.Hits)
	}
	for j, k := range []string{"rewrite", "external", "missing", "external", "rewrite"} {
		h := r.Hits[j]
		if h.Fix || h.Kind != k {
			t.Errorf("%+v", h)
		}
	}
	if _, e := apply(dir, r, []int{1}); e == nil {
		t.Fatal("preview was editable")
	}
	if _, e := os.Stat(p.To); !os.IsNotExist(e) || read(t, file) != s {
		t.Fatal("preview changed disk")
	}
}
func TestRepairAndUndo(t *testing.T) {
	p, f, dir := project(t, true)
	before := "\ufeff[" + quote(p.From) + ",\r\n  " + quote(filepath.Join(p.From, "image.png")) + "]\r\n"
	put(t, f, before)
	r := runScan(t, p)
	if len(r.Hits) != 2 || r.Hits[1].Line != 2 {
		t.Fatalf("%+v", r.Hits)
	}
	if _, e := apply(dir, r, []int{1, 1}); e == nil {
		t.Fatal("duplicate id accepted")
	}
	result, e := apply(dir, r, []int{2, 1})
	if e != nil || result.Changed != 1 {
		t.Fatal(e, result)
	}
	expected := strings.ReplaceAll(before, filepath.ToSlash(p.From), filepath.ToSlash(p.To))
	if read(t, f) != expected {
		t.Fatal("wrong replacement")
	}
	if len(runScan(t, p).Hits) != 0 {
		t.Fatal("corrected path flagged")
	}
	items, e := history(dir)
	if e != nil || len(items) != 1 {
		t.Fatal(items, e)
	}
	if e = undo(dir, items[0].ID); e != nil || read(t, f) != before {
		t.Fatal(e)
	}
	if e = undo(dir, items[0].ID); e == nil {
		t.Fatal("replayed undo")
	}
}
func TestGuardAgainstStaleFiles(t *testing.T) {
	p, f, dir := project(t, true)
	put(t, f, quote(p.From))
	r := runScan(t, p)
	put(t, f, "user edits")
	res, e := apply(dir, r, []int{1})
	if e != nil || res.Changed != 0 || len(res.Errors) != 1 || read(t, f) != "user edits" {
		t.Fatal(res, e)
	}
	put(t, f, quote(p.From))
	res, e = apply(dir, r, []int{1})
	if e != nil || res.Changed != 1 {
		t.Fatal(res, e)
	}
	items, _ := history(dir)
	put(t, f, "later edit")
	if undo(dir, items[0].ID) == nil || read(t, f) != "later edit" {
		t.Fatal("lost edits")
	}
	put(t, f, quote(p.To))
	put(t, filepath.Join(dir, items[0].ID+".bak"), "tampered")
	if undo(dir, items[0].ID) == nil || read(t, f) != quote(p.To) {
		t.Fatal("bad backup restored")
	}
}
func TestSelectedOnlyAndMissingTarget(t *testing.T) {
	p, f, dir := project(t, true)
	path := quote(filepath.Join(p.From, "image.png"))
	put(t, f, quote(p.From)+" "+path)
	result, e := apply(dir, runScan(t, p), []int{1})
	if e != nil || result.Changed != 1 || read(t, f) != quote(p.To)+" "+path {
		t.Fatal(e, result)
	}
	r := runScan(t, p)
	if e := os.Remove(filepath.Join(p.To, "image.png")); e != nil {
		t.Fatal(e)
	}
	result, e = apply(dir, r, []int{1})
	if e != nil || len(result.Errors) != 1 {
		t.Fatal(e, result)
	}
}
func TestExclusions(t *testing.T) {
	p, f, _ := project(t, true)
	put(t, f, "\x00"+quote(p.From))
	put(t, filepath.Join(p.To, "big.ini"), strings.Repeat("x", maxFile+1))
	put(t, filepath.Join(p.To, "script.bat"), "echo "+filepath.ToSlash(filepath.Join(p.From, "missing")))
	if e := os.Mkdir(filepath.Join(p.To, "node_modules"), 0700); e != nil {
		t.Fatal(e)
	}
	r := runScan(t, p)
	if r.Skipped != 3 || r.Files != 1 {
		t.Fatal(r)
	}
	for _, h := range r.Hits {
		if h.Fix {
			t.Fatal(h)
		}
	}
}
func TestLinkIsNotEdited(t *testing.T) {
	p, f, dir := project(t, true)
	s := quote(p.From)
	put(t, f, s)
	r := runScan(t, p)
	orig := f + ".orig"
	if e := os.Rename(f, orig); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(orig, f); e != nil {
		t.Skip(e)
	}
	result, e := apply(dir, r, []int{1})
	if e != nil || len(result.Errors) != 1 || read(t, orig) != s {
		t.Fatal(e, result)
	}
	if runScan(t, p).Skipped == 0 {
		t.Fatal("link followed")
	}
}
func TestInvalidPlans(t *testing.T) {
	p, _, _ := project(t, false)
	for _, dest := range []string{"", "relative", p.From, filepath.Dir(p.From), filepath.Join(p.From, "new")} {
		p.To = dest
		if _, e := scan(context.Background(), p); e == nil {
			t.Fatal(dest)
		}
	}
}
func TestShortcut(t *testing.T) {
	b := make([]byte, 76+64)
	b[0] = 76
	copy(b[4:], []byte{1, 20, 2, 0, 0, 0, 0, 0, 192, 0, 0, 0, 0, 0, 0, 70})
	b[20] = 2
	data := b[76:]
	data[0] = 64
	data[4] = 28
	data[8] = 1
	data[16] = 32
	data[24] = 56
	copy(data[32:], `D:\Game\Play.exe`)
	if target, ok := shortcut(b); !ok || target != `D:\Game\Play.exe` {
		t.Fatal(target, ok)
	}
	for i := range b {
		if _, ok := shortcut(b[:i]); ok {
			t.Fatal(i)
		}
	}
	binary.LittleEndian.PutUint32(data[16:], 0xffffffff)
	if _, ok := shortcut(b); ok {
		t.Fatal("invalid offset accepted")
	}
}
func TestSessionBoundary(t *testing.T) {
	a := &app{token: nonce(), host: "127.0.0.1:8080", dir: filepath.Join(t.TempDir(), "backups")}
	for _, test := range []struct {
		origin, token string
		code          int
	}{
		{"https://example.org", a.token, 403}, {"http://" + a.host, "", 403}, {"http://" + a.host, a.token, 200}} {
		r := httptest.NewRequest("POST", "http://"+a.host+"/history", strings.NewReader("{}"))
		r.Header.Set("Origin", test.origin)
		r.Header.Set("X-MoveSafe", test.token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.handle(w, r)
		if w.Code != test.code {
			t.Fatal(w.Code)
		}
	}
}
func TestEscapedJSON(t *testing.T) {
	p, f, dir := project(t, true)
	raw, _ := json.Marshal(filepath.Join(p.From, "image.png"))
	put(t, f, string(raw))
	res, e := apply(dir, runScan(t, p), []int{1})
	if e != nil || res.Changed != 1 {
		t.Fatal(e, res)
	}
	var v string
	if json.Unmarshal([]byte(read(t, f)), &v) != nil || v != filepath.Join(p.To, "image.png") {
		t.Fatal(v)
	}
}
func TestWindowsRawPath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("uses Windows path rules")
	}
	p, f, dir := project(t, true)
	put(t, f, "root = r\""+p.From+"\"\r\n")
	res, e := apply(dir, runScan(t, p), []int{1})
	if e != nil || res.Changed != 1 || read(t, f) != "root = r\""+p.To+"\"\r\n" {
		t.Fatal(e, res)
	}
}
