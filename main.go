package main

import (
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

//go:embed web/*
var assets embed.FS

type app struct {
	mu               sync.Mutex
	token, host, dir string
	last             *Report
	stop             func()
}
type request struct {
	Plan
	ID  string
	IDs []int
}

func (a *app) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if r.Host != a.host {
		http.Error(w, "Invalid host", 403)
		return
	}
	if r.Method == "GET" {
		web, _ := fs.Sub(assets, "web")
		http.FileServer(http.FS(web)).ServeHTTP(w, r)
		return
	}
	if r.Method != "POST" || r.Header.Get("Origin") != "http://"+a.host || r.Header.Get("X-MoveSafe") != a.token || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "Open the original MoveSafe link from your terminal.", 403)
		return
	}
	var q request
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if e := dec.Decode(&q); e != nil {
		http.Error(w, "Invalid request", 400)
		return
	}
	if !a.mu.TryLock() {
		http.Error(w, "Another operation is in progress.", 409)
		return
	}
	defer a.mu.Unlock()
	var result any
	var err error
	switch r.URL.Path {
	case "/scan":
		a.last, err = scan(r.Context(), q.Plan)
		result = a.last
	case "/repair":
		if a.last == nil || a.last.ID != q.ID {
			http.Error(w, "Stale scan. Run again.", 409)
			return
		}
		result, err = apply(a.dir, a.last, q.IDs)
		a.last = nil
	case "/history":
		var list []Backup
		list, err = history(a.dir)
		result = map[string]any{"items": list, "dir": a.dir}
	case "/undo":
		err = undo(a.dir, q.ID)
		a.last = nil
	case "/browse":
		result, err = pick()
		if err != nil {
			http.Error(w, "Folder picker unavailable. Type the full path instead.", 400)
			return
		}
	case "/quit":
		a.stop()
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
func main() {
	from := flag.String("from", "", "Original absolute folder path (JSON scan mode)")
	to := flag.String("to", "", "Full destination path, including the folder name")
	extra := flag.String("extra", "", "Additional folder to inspect for references")
	after := flag.Bool("after", false, "Scan the destination instead of the original")
	silent := flag.Bool("no-browser", false, "Print the local URL without opening a browser")
	flag.Parse()
	if *from != "" || *to != "" || *extra != "" || *after {
		report, e := scan(context.Background(), Plan{*from, *to, *extra, *after})
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(2)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if e = enc.Encode(report); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		return
	}
	base, err := os.UserConfigDir()
	if runtime.GOOS == "windows" && os.Getenv("LOCALAPPDATA") != "" {
		base = os.Getenv("LOCALAPPDATA")
		err = nil
	}
	if err != nil || !filepath.IsAbs(base) {
		fmt.Fprintln(os.Stderr, "Cannot find the per-user configuration directory.")
		os.Exit(1)
	}
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	ctx, done := context.WithCancel(context.Background())
	a := app{host: ln.Addr().String(), token: nonce(), dir: filepath.Join(base, "MoveSafe", "movesafe-backups"), stop: done}
	url := "http://" + a.host + "/#" + a.token
	srv := &http.Server{Handler: http.HandlerFunc(a.handle), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, ReadTimeout: 30 * time.Second}
	fmt.Println("MoveSafe | Keep this window open. Press Ctrl+C to quit.\n" + url)
	if !*silent {
		if e = launch(url); e != nil {
			fmt.Println("Open the address above in your browser.")
		}
	}
	go func() { <-ctx.Done(); _ = srv.Shutdown(context.Background()) }()
	if e = srv.Serve(ln); e != http.ErrServerClosed {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
