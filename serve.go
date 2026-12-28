package main

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// serve builds the site, serves it, and rebuilds whenever site.yaml, the
// theme, an icon or a static file changes. Open pages reload themselves.
func serve(b *Builder, addr string) error {
	b.Dev = true
	hub := &hub{subs: map[chan string]bool{}}

	rebuild := func() {
		res, err := b.Build()
		if err != nil {
			fmt.Fprintln(os.Stderr, "build failed:", err)
			hub.send("error:" + strings.ReplaceAll(err.Error(), "\n", " "))
			return
		}
		res.Print(os.Stdout)
		hub.send("reload")
	}
	if _, err := b.Build(); err != nil {
		fmt.Fprintln(os.Stderr, "build failed:", err)
	}

	go func() {
		last := b.snapshot()
		for range time.Tick(350 * time.Millisecond) {
			if now := b.snapshot(); now != last {
				last = now
				rebuild()
			}
		}
	}()

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir(b.OutDir)))
	mux.HandleFunc("/__reload", hub.stream)
	fmt.Printf("serving http://%s (watching %s, %s/, %s/, %s/)\n", addr, b.ConfigPath, b.ThemeDir, b.IconDir, b.StaticDir)
	return http.ListenAndServe(addr, mux)
}

// snapshot is a fingerprint of every input file: path, size and change time.
func (b *Builder) snapshot() string {
	var sb strings.Builder
	note := func(p string, info fs.FileInfo) {
		fmt.Fprintf(&sb, "%s:%d:%d;", p, info.Size(), info.ModTime().UnixNano())
	}
	if info, err := os.Stat(b.ConfigPath); err == nil {
		note(b.ConfigPath, info)
	}
	for _, dir := range []string{b.ThemeDir, b.IconDir, b.StaticDir} {
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if info, err := d.Info(); err == nil {
				note(p, info)
			}
			return nil
		})
	}
	return sb.String()
}

// hub fans build events out to the open pages over server-sent events.
type hub struct {
	mu   sync.Mutex
	subs map[chan string]bool
}

func (h *hub) send(msg string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- msg:
		default:
		}
	}
}

func (h *hub) stream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	ch := make(chan string, 4)
	h.mu.Lock()
	h.subs[ch] = true
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}()
	fmt.Fprint(w, ": connected\n\n")
	fl.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", msg)
			fl.Flush()
		}
	}
}

// fetchIcons downloads the icons site.yaml names but ./icons lacks: brand
// logos from Simple Icons first, then interface icons from Lucide.
func fetchIcons(b *Builder) error {
	res, err := b.Build()
	if err != nil {
		return err
	}
	if len(res.Missing) == 0 {
		fmt.Println("every icon named in the config has a file")
		return nil
	}
	sources := []struct{ dir, url string }{
		{"brand", "https://cdn.jsdelivr.net/npm/simple-icons@latest/icons/%s.svg"},
		{"ui", "https://cdn.jsdelivr.net/npm/lucide-static@latest/icons/%s.svg"},
	}
	client := &http.Client{Timeout: 20 * time.Second}
	for _, name := range res.Missing {
		found := false
		for _, src := range sources {
			resp, err := client.Get(fmt.Sprintf(src.url, name))
			if err != nil {
				return err
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "<svg") {
				continue
			}
			path := filepath.Join(b.IconDir, src.dir, name+".svg")
			if err := os.WriteFile(path, body, 0o644); err != nil {
				return err
			}
			fmt.Println("downloaded", path)
			found = true
			break
		}
		if !found {
			fmt.Printf("not found: %s (add icons/custom/%s.svg yourself, or pick another name)\n", name, name)
		}
	}
	return nil
}
