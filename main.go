package main

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed index.html
var html []byte

//go:embed favicon.svg
var faviconSVG []byte

//go:embed favicon.ico
var faviconICO []byte

var reader sync.Mutex
var scanFailed atomic.Bool
var reclaim = time.AfterFunc(15*time.Second, debug.FreeOSMemory)

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

type Progress struct {
	Page     int   `json:"page"`
	Updated  int64 `json:"updated"`
	Activity int64 `json:"activity"`
	Revision int   `json:"revision"`
}
type Book struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Series string `json:"series"`
	Pages  int    `json:"pages"`
	Added  int64  `json:"added"`
	Custom bool   `json:"custom,omitempty"`
	Progress
}

func (p *Progress) readActivity() {
	p.Activity = p.Updated
	if p.Updated < 100_000_000_000 {
		p.Activity *= 1000
	} else {
		p.Updated /= 1000
	}
}

func books(w http.ResponseWriter, r *http.Request) {
	rows, e := db.Query(`SELECT b.id,b.title,b.series,b.pages,b.page,b.updated,b.revision,b.path,
 coalesce(c.embedded,''),coalesce(c.added,b.stamp/1000000,0),coalesce(s.name,'')
 FROM books b LEFT JOIN classification c ON b.id=c.id LEFT JOIN series_edits s ON b.id=s.id
 WHERE b.present=1 ORDER BY b.series COLLATE NOCASE,b.title COLLATE NOCASE`)
	if e != nil {
		w.WriteHeader(500)
		return
	}
	defer rows.Close()
	all := []Book{}
	for rows.Next() {
		var b Book
		var path, embedded, custom string
		if rows.Scan(&b.ID, &b.Title, &b.Series, &b.Pages, &b.Page, &b.Updated, &b.Revision, &path, &embedded, &b.Added, &custom) != nil {
			w.WriteHeader(500)
			return
		}
		b.readActivity()
		b.Series = seriesName(b.ID, folderFor(path, b.Series), b.Title, embedded)
		if custom != "" {
			b.Series = custom
			b.Custom = true
		}
		all = append(all, b)
	}
	if rows.Err() != nil {
		w.WriteHeader(500)
		return
	}
	respond(w, 200, all)
}
func save(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID       string
		Page     *int
		Revision *int
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil || in.Revision == nil || in.Page == nil || *in.Page < 0 {
		w.WriteHeader(400)
		return
	}
	var p Progress
	// Use a monotonic timestamp across books, even when writes share a millisecond.
	// Existing timestamps stored in seconds still sort before new saves.
	e := db.QueryRow(`UPDATE books SET page=?,
 updated=max(CAST(unixepoch('subsec')*1000 AS INTEGER),(SELECT coalesce(max(updated),0)+1 FROM books)),
 revision=revision+1 WHERE id=? AND present=1 AND revision=? AND pages>=?
 RETURNING page,updated,revision`, *in.Page, in.ID, *in.Revision, *in.Page).Scan(&p.Page, &p.Updated, &p.Revision)
	if e == nil {
		p.readActivity()
		respond(w, 200, p)
		return
	}
	if e != sql.ErrNoRows {
		w.WriteHeader(500)
		return
	}
	var n int
	if db.QueryRow("SELECT page,updated,revision,pages FROM books WHERE id=? AND present=1", in.ID).Scan(&p.Page, &p.Updated, &p.Revision, &n) != nil {
		w.WriteHeader(404)
		return
	}
	if *in.Page > n {
		w.WriteHeader(400)
		return
	}
	p.readActivity()
	respond(w, 409, p)
}
func page(w http.ResponseWriter, r *http.Request) {
	n, e := strconv.Atoi(r.PathValue("n"))
	if e != nil || n < 1 {
		w.WriteHeader(404)
		return
	}
	var path, raw string
	var names []string
	if db.QueryRow("SELECT path,names FROM books WHERE id=? AND present=1", r.PathValue("id")).Scan(&path, &raw) != nil || json.Unmarshal([]byte(raw), &names) != nil || n > len(names) || !filepath.IsLocal(path) {
		w.WriteHeader(404)
		return
	}
	reader.Lock()
	defer reader.Unlock()
	if r.Context().Err() != nil {
		return
	}
	data, e := readPage(filepath.Join(root, path), names[n-1])
	if e != nil {
		log.Print(e)
		w.WriteHeader(500)
		return
	}
	mime := http.DetectContentType(data)
	if !strings.HasPrefix(mime, "image/") {
		w.WriteHeader(415)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Write(data)
}

const listenAddress = "127.0.0.1:18459"

func routes() http.Handler {
	proxyHost := os.Getenv("GIBI_HOST")
	locales, err := loadLocales()
	if err != nil {
		panic(err)
	}
	index, err := injectLocales(html, locales)
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(index)
	})
	mux.HandleFunc("GET /favicon.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write(faviconSVG)
	})
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		w.Write(faviconICO)
	})
	mux.HandleFunc("GET /api/books", books)
	mux.HandleFunc("GET /api/books/{id}/info", fileInfo)
	mux.HandleFunc("POST /api/progress", save)
	mux.HandleFunc("POST /api/series", setSeries)
	mux.HandleFunc("GET /page/{id}/{n}", page)
	mux.HandleFunc("GET /cover/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if len(id) != 24 || strings.Trim(id, "0123456789abcdef") != "" {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=86400")
		http.ServeFile(w, r, "capas/"+id+".jpg")
	})
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		var path string
		if scanFailed.Load() || db.QueryRow("SELECT path FROM books WHERE present=1 LIMIT 1").Scan(&path) != nil {
			w.WriteHeader(503)
			return
		}
		if _, e := os.Stat(filepath.Join(root, path)); e != nil {
			w.WriteHeader(503)
			return
		}
		respond(w, 200, map[string]any{"service": "gibi", "ready": true})
	})
	safe := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != listenAddress && (proxyHost == "" || !strings.EqualFold(r.Host, proxyHost)) {
			w.WriteHeader(403)
			return
		}
		if r.URL.Path != "/health" {
			defer reclaim.Reset(12 * time.Second)
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Cache-Control", "no-store")
		safe.ServeHTTP(w, r)
	})
}

// A container needs a reachable listener on its bridge network. The Host
// allowlist remains independent of the bind address.
func serverAddress() string {
	if addr := os.Getenv("GIBI_LISTEN"); addr != "" {
		return addr
	}
	return listenAddress
}

func main() {
	if dir := os.Getenv("GIBI_LIBRARY"); dir != "" {
		root = filepath.Clean(dir)
	}
	openDB()
	defer db.Close()
	if len(os.Args) > 1 && os.Args[1] == "indexar" {
		if err := scan(); err != nil {
			log.Fatal(err)
		}
		return
	}
	go func() {
		for {
			err := scan()
			scanFailed.Store(err != nil)
			if err != nil {
				log.Print(err)
			}
			debug.FreeOSMemory()
			time.Sleep(30 * time.Minute)
		}
	}()
	srv := http.Server{Addr: serverAddress(), Handler: routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 45 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
