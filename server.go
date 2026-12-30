package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

//go:embed page.html
var pageHTML []byte

const firstPort = 28457

var imageName = regexp.MustCompile(`^rock-\d+\.png$`)

// serve opens the page's server for this computer only.
func (e *engine) serve() (string, error) {
	var l net.Listener
	var err error
	for port := firstPort; port < firstPort+10; port++ {
		if l, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
			break
		}
	}
	if err != nil {
		return "", err
	}
	host := l.Addr().String()
	if err = writeFileSafely(filepath.Join(e.dir, "address"), []byte(host)); err != nil {
		l.Close()
		return "", err
	}
	go http.Serve(l, e.handler(host))
	return "http://" + host + "/", nil
}

func (e *engine) handler(host string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		words, _ := json.Marshal(pageWords())
		start := fmt.Sprintf("const LANG=%q,WORDS=%s", currentLanguage(), words)
		w.Write(bytes.Replace(pageHTML, []byte("/*WORDS*/"), []byte(start), 1))
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		raw, err := e.snapshot()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(raw)
	})
	mux.HandleFunc("GET /images/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if !imageName.MatchString(name) {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(e.dir, "images", name))
	})
	mux.HandleFunc("GET /api/search", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(e.search(r.URL.Query().Get("q")))
	})
	mux.HandleFunc("GET /api/export", func(w http.ResponseWriter, r *http.Request) {
		raw, err := e.exportMaps(r.URL.Query()["id"])
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="rock-maps.json"`)
		w.Write(raw)
	})
	mux.HandleFunc("POST /api/do", func(w http.ResponseWriter, r *http.Request) {
		var c command
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20)).Decode(&c); err != nil {
			http.Error(w, tr("неверный запрос"), 400)
			return
		}
		if err := e.run(c); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		w.Write([]byte("{}"))
	})
	mux.HandleFunc("POST /api/clipboard", func(w http.ResponseWriter, r *http.Request) {
		text := clipboardText()
		if _, ok := parseShowLocation(text); ok {
			w.Write([]byte(text))
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host && r.Host != strings.Replace(host, "127.0.0.1", "localhost", 1) {
			http.Error(w, "forbidden", 403)
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("X-Rock") != "1" {
			http.Error(w, "forbidden", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

// runningAddress is where the already running program listens.
func runningAddress(dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, "address"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}
