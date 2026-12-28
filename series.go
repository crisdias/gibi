package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Keep classification separate from the book ID and the reading revision.
func initSeries() {
	_, err := db.Exec(`
 CREATE TABLE IF NOT EXISTS classification (
   id TEXT PRIMARY KEY, embedded TEXT NOT NULL, size INTEGER, stamp INTEGER,
   added INTEGER NOT NULL
 );
 CREATE TABLE IF NOT EXISTS series_edits(id TEXT PRIMARY KEY, name TEXT NOT NULL);`)
	if err != nil {
		log.Fatal(err)
	}
	raw, err := os.ReadFile("komga.json")
	if os.IsNotExist(err) {
		return
	}
	if err != nil || json.Unmarshal(raw, &imported) != nil {
		log.Fatal("cannot load komga.json")
	}
}

var imported = map[string]string{}
var issueSuffix = regexp.MustCompile(`(?i)\s+(?:(?:#|no\.?\s*|v|vol\.?\s*)?\d+(?:\.\d+)?(?:\s*(?:-|–|of\b).*|\s*\(\d{4}\))?|(?:\d{4}\s+)?annual(?:\s+\d+)?(?:\s*\(\d{4}\))?)$`)
var genericFolder = regexp.MustCompile(`(?i)^(?:comics?|quadrinhos|downloads?|misc|one[ -]?shots?|avulsos?|gibis?|hq[s]?)$`)

func seriesName(id, folder, title, embedded string) string {
	// A curated directory can represent a volume or an event spanning several titles.
	for _, name := range []string{folder, embedded, imported[id]} {
		name = strings.Join(strings.Fields(name), " ")
		if name != "" && !genericFolder.MatchString(name) {
			return name
		}
	}
	if short := strings.TrimSpace(issueSuffix.ReplaceAllString(title, "")); short != "" {
		return short
	}
	return title
}

func classify(id, path string, info os.FileInfo, existing bool) error {
	var found int
	if err := db.QueryRow("SELECT count(*) FROM classification WHERE id=? AND stamp=? AND size=?", id, info.ModTime().UnixNano(), info.Size()).Scan(&found); err != nil {
		return err
	}
	if found > 0 {
		return nil
	}
	added := time.Now().UnixMilli()
	if existing {
		added = info.ModTime().UnixMilli()
	}
	_, err := db.Exec(`INSERT INTO classification(id,embedded,size,stamp,added) VALUES(?,?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET embedded=excluded.embedded,stamp=excluded.stamp,size=excluded.size`,
		id, comicSeries(path), info.Size(), info.ModTime().UnixNano(), added)
	return err
}

func setSeries(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     string
		Series *string
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil || in.Series == nil {
		w.WriteHeader(400)
		return
	}
	name := strings.Join(strings.Fields(*in.Series), " ")
	if utf8.RuneCountInString(name) > 200 {
		w.WriteHeader(400)
		return
	}
	var exists int
	if err := db.QueryRow("SELECT count(*) FROM books WHERE id=? AND present=1", in.ID).Scan(&exists); err != nil {
		w.WriteHeader(500)
		return
	}
	if exists == 0 {
		w.WriteHeader(404)
		return
	}
	if name == "" {
		if _, err := db.Exec("DELETE FROM series_edits WHERE id=?", in.ID); err != nil {
			w.WriteHeader(500)
			return
		}
	} else if _, err := db.Exec("INSERT INTO series_edits(id,name) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name", in.ID, name); err != nil {
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(204)
}

func folderFor(path, folder string) string {
	if filepath.Dir(path) == "." {
		return ""
	}
	return folder
}
