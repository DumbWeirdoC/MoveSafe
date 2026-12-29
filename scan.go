package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unicode/utf8"
)

const maxFile = 2 << 20
const maxHits = 5000

type Plan struct {
	From, To, Extra string
	After           bool
}

type Finding struct {
	ID                                 int
	File, Path, Proposed, Kind, Reason string
	Line                               int
	Fix                                bool
	start, end                         int
	replacement, digest                string
}
type Report struct {
	Plan
	ID             string
	Files, Skipped int
	Hits           []Finding
	Notes          []string
}

func nonce() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b[:])
}

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func same(a, b string) bool  { return a == b || (runtime.GOOS == "windows" && strings.EqualFold(a, b)) }
func inside(root, p string) bool {
	rel, e := filepath.Rel(root, p)
	return e == nil && (rel == "." || filepath.IsLocal(rel))
}
func clean(s string) (string, error) {
	s = strings.Trim(strings.TrimSpace(s), `"`)
	if !filepath.IsAbs(s) || strings.HasPrefix(s, `\\`) || strings.HasPrefix(s, "//") || strings.ContainsAny(s, "\r\n\x00") {
		return "", errors.New("Enter an absolute local path for each folder")
	}
	s = filepath.Clean(s)
	if filepath.Dir(s) == s {
		return "", errors.New("Choose a folder below the drive root")
	}
	return s, nil
}

// Reject links, including junctions, at the root and along the selected path.
func checkPath(p string) error {
	for ; ; p = filepath.Dir(p) {
		i, e := os.Lstat(p)
		if e != nil {
			return e
		}
		if linked(i) {
			return fmt.Errorf("Link or reparse point skipped: %s", p)
		}
		if filepath.Dir(p) == p {
			return nil
		}
	}
}
func (p Plan) root() string {
	if p.After {
		return p.To
	}
	return p.From
}
func (p *Plan) validate() error {
	var e error
	if p.From, e = clean(p.From); e != nil {
		return e
	}
	if p.To, e = clean(p.To); e != nil {
		return e
	}
	if inside(p.From, p.To) || inside(p.To, p.From) {
		return errors.New("Choose separate, non-nested locations")
	}
	if strings.TrimSpace(p.Extra) != "" {
		if p.Extra, e = clean(p.Extra); e != nil {
			return e
		}
		if inside(p.root(), p.Extra) || inside(p.Extra, p.root()) {
			return errors.New("The extra search folder must be outside the scanned project and cannot contain it")
		}
	} else {
		p.Extra = ""
	}
	for _, d := range []string{p.root(), p.Extra} {
		if d == "" {
			continue
		}
		if err := checkPath(d); err != nil {
			return err
		}
		if i, err := os.Stat(d); err != nil || !i.IsDir() {
			return fmt.Errorf("Expected an existing folder: %s", d)
		}
	}
	return nil
}

func readFile(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	i, e := f.Stat()
	if e != nil || !i.Mode().IsRegular() || i.Size() > maxFile {
		return nil, errors.New("Not a regular file under the size limit")
	}
	b, e := io.ReadAll(io.LimitReader(f, maxFile+1))
	if len(b) > maxFile {
		return nil, errors.New("File grew during scan")
	}
	return b, e
}
func (r *Report) skip(path, why string) {
	r.Skipped++
	if len(r.Notes) < 50 {
		r.Notes = append(r.Notes, why+" — "+path)
	}
}

var formats = strings.Fields(".bat .cmd .ps1 .py .pyw .js .ts .go .cs .java .sh .txt .cfg .conf .ini .json .jsonc .toml .yml .yaml .xml .html .css .md .properties .code-workspace .env .url .lnk")

func has(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func scan(ctx context.Context, p Plan) (*Report, error) {
	if e := p.validate(); e != nil {
		return nil, e
	}
	r := &Report{Plan: p, ID: nonce(), Hits: []Finding{}, Notes: []string{}}
	if !p.After {
		if _, e := os.Lstat(p.To); e == nil {
			r.Notes = append(r.Notes, "Destination already exists. Check for collisions before moving.")
		} else if !os.IsNotExist(e) {
			r.Notes = append(r.Notes, "Cannot verify destination access.")
		}
	}
	if p.After {
		if _, e := os.Lstat(p.From); e == nil {
			r.Notes = append(r.Notes, "Original folder still exists. Confirm you intend to switch these references.")
		}
	}
	for _, root := range []string{p.root(), p.Extra} {
		if root == "" {
			continue
		}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if len(r.Hits) >= maxHits || r.Files >= 50000 {
				return fs.SkipAll
			}
			if err != nil {
				r.skip(path, "Cannot access")
				return nil
			}
			name := strings.ToLower(d.Name())
			if path != root && d.IsDir() && has([]string{".git", ".hg", "node_modules", "__pycache__", ".venv", "movesafe-backups"}, name) {
				r.skip(path, "Excluded folder")
				return fs.SkipDir
			}
			i, e := d.Info()
			if e != nil || linked(i) {
				r.skip(path, "Link or unreadable entry")
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() || !i.Mode().IsRegular() {
				return nil
			}
			ext := filepath.Ext(name)
			if !has(formats, ext) {
				return nil
			}
			b, e := readFile(path)
			if e != nil {
				r.skip(path, "Unreadable or over 2 MiB")
				return nil
			}
			if ext == ".lnk" {
				target, ok := shortcut(b)
				if !ok {
					r.skip(path, "Unsupported shortcut")
					return nil
				}
				r.Files++
				r.inspect(path, target, 0, 0, false, true, "")
				return nil
			}
			if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
				r.skip(path, "Binary or non-UTF-8")
				return nil
			}
			r.Files++
			sum := digest(b)
			for offset, line := 0, 1; offset < len(b) && len(r.Hits) < maxHits; line++ {
				n := bytes.IndexByte(b[offset:], '\n')
				if n < 0 {
					n = len(b) - offset
				}
				if n > 65536 {
					r.skip(path, "Line over 64 KiB")
					offset += n + 1
					continue
				}
				r.parseLine(path, string(b[offset:offset+n]), line, offset, sum)
				offset += n + 1
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if r.Files >= 50000 || len(r.Hits) >= maxHits {
		r.Notes = append(r.Notes, "Scan limit reached. Results are partial. Narrow the search.")
	}
	return r, nil
}

// At most one path per literal. No evaluation, variable expansion or script execution.
var literals = regexp.MustCompile(`"[^"\r\n]*"|'[^'\r\n]*'|(?:[A-Za-z]:[\\/]|(?:\.\.[\\/])+|/)[^ \t"'<>|,;(){}[\]\r\n]+`)

func (r *Report) parseLine(file, line string, n, base int, sum string) {
	for _, span := range literals.FindAllStringIndex(line, -1) {
		if len(r.Hits) >= maxHits {
			return
		}
		a, b := span[0], span[1]
		quoted := line[a] == '"' || line[a] == '\''
		if quoted {
			a++
			b--
		} else if a > 0 && !strings.ContainsRune(" \t=:(,;[", rune(line[a-1])) {
			continue
		}
		raw := line[a:b]
		if len(raw) < 2 || len(raw) > 4096 {
			continue
		}
		r.inspect(file, raw, n, base+a, quoted, false, sum)
	}
}

func (r *Report) inspect(file, raw string, line, offset int, quoted, link bool, sum string) {
	if len(r.Hits) >= maxHits {
		return
	}
	value := raw
	escaped := strings.Contains(raw, `\\`)
	if escaped {
		value = strings.ReplaceAll(raw, `\\`, `\`)
	}
	if strings.HasPrefix(value, `\`) || strings.HasPrefix(value, "//") || strings.ContainsAny(value, "\x00\r\n*?<>|") {
		return
	}
	relative := strings.HasPrefix(value, "../") || strings.HasPrefix(value, `..\`)
	if !filepath.IsAbs(value) && !relative {
		return
	}
	if runtime.GOOS == "windows" && strings.Contains(value[2:], ":") {
		return
	}
	internalFile := inside(r.root(), file)
	current := filepath.Clean(value)
	if relative {
		dir := filepath.Dir(file)
		if r.After && internalFile {
			rel, _ := filepath.Rel(r.To, dir)
			dir = filepath.Join(r.From, rel)
		}
		current = filepath.Join(dir, value)
	}
	hit := Finding{ID: len(r.Hits) + 1, File: file, Path: raw, Line: line, digest: sum, start: offset, end: offset + len(raw)}
	if !inside(r.From, current) {
		if !internalFile || (r.After && inside(r.To, current)) {
			return
		}
		hit.Kind = "external"
		hit.Reason = "Outside the moved folder. Check that it stays accessible."
		if relative {
			hit.Reason = "Relative path leaves the folder. Its target may change after the move."
		}
	} else {
		if relative && internalFile {
			return
		}
		rel, _ := filepath.Rel(r.From, current)
		target := filepath.Join(r.To, rel)
		hit.Proposed = target
		hit.Kind = "rewrite"
		hit.Reason = "Absolute path uses the original folder."
		actual := filepath.Join(r.root(), rel)
		if err := checkPath(actual); err != nil {
			hit.Kind = "missing"
			hit.Reason = "Target is missing, inaccessible or behind a link."
		} else if relative || !quoted || !same(filepath.FromSlash(value), current) || strings.ContainsAny(target, "'\"$%!&`") {
			hit.Kind = "review"
			hit.Reason = "Check the path and quoting manually."
		} else {
			out := target
			if runtime.GOOS == "windows" && strings.Contains(raw, "/") {
				out = filepath.ToSlash(out)
			} else if escaped {
				out = strings.ReplaceAll(out, `\`, `\\`)
			}
			hit.replacement = out
			hit.Proposed = out
			hit.Fix = r.After && !link
		}
	}
	if link {
		hit.Kind = "shortcut"
		hit.Reason = "Check the stored target in Shortcut Properties. Shortcuts are read-only."
	}
	r.Hits = append(r.Hits, hit)
}
