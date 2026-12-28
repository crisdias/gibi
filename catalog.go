package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io/fs"
	"log"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"strings"
)

var db *sql.DB
var root = "comics"

func openDB() {
	var err error
	db, err = sql.Open("sqlite", "gibi.db?_pragma=busy_timeout(5000)&_pragma=cache_size(-512)")
	if err != nil {
		log.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS books(id TEXT PRIMARY KEY, path TEXT UNIQUE, title TEXT, series TEXT, pages INTEGER, names TEXT, size INTEGER, stamp INTEGER, present INTEGER DEFAULT 1, page INTEGER DEFAULT 0, updated INTEGER DEFAULT 0, revision INTEGER DEFAULT 0)`)
	if err != nil {
		log.Fatal(err)
	}
	initSeries()
	if err = os.MkdirAll("capas", 0700); err != nil {
		log.Fatal(err)
	}
}
func cover(id, path, name string) error {
	data, e := readPage(path, name)
	if e != nil {
		return e
	}
	c, _, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil {
		return e
	}
	if c.Width < 1 || c.Height < 1 || int64(c.Width)*int64(c.Height) > 48000000 {
		return fmt.Errorf("dimensões inválidas")
	}
	src, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return e
	}
	h := 360 * c.Height / c.Width
	if h > 1000 {
		h = 1000
	}
	dst := image.NewRGBA(image.Rect(0, 0, 360, h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	target := "capas/" + id + ".jpg"
	f, e := os.CreateTemp("capas", "capa-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = jpeg.Encode(f, dst, &jpeg.Options{Quality: 83})
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), target)
}
func scan() error {
	seen := map[string]bool{}
	failures := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		ext := strings.ToLower(filepath.Ext(path))
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 || (ext != ".cbr" && ext != ".cbz") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		id := fmt.Sprintf("%x", sha256.Sum256([]byte(rel)))[:24]
		seen[id] = true
		var old int
		e := db.QueryRow("SELECT 1 FROM books WHERE id=? AND size=? AND stamp=? AND present=1", id, info.Size(), info.ModTime().UnixNano()).Scan(&old)
		if e != nil && e != sql.ErrNoRows {
			return e
		}
		if err := classify(id, path, info, e == nil); err != nil {
			return err
		}
		if e == nil {
			if _, e = os.Stat("capas/" + id + ".jpg"); e == nil {
				return nil
			}
		}
		names, e := listPages(path)
		if e != nil || len(names) == 0 {
			failures++
			log.Println("índice", rel, e)
			return nil
		}
		raw, _ := json.Marshal(names)
		_, e = db.Exec(`INSERT INTO books(id,path,title,series,pages,names,size,stamp) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET pages=excluded.pages,names=excluded.names,size=excluded.size,stamp=excluded.stamp,present=1,page=min(page,excluded.pages),revision=revision+1`, id, rel, strings.TrimSuffix(d.Name(), filepath.Ext(path)), filepath.Base(filepath.Dir(path)), len(names), string(raw), info.Size(), info.ModTime().UnixNano())
		if e != nil {
			return e
		}
		if e = cover(id, path, names[0]); e != nil {
			failures++
			log.Println("capa", rel, e)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(seen) == 0 {
		return fmt.Errorf("acervo vazio")
	}
	rows, err := db.Query("SELECT id FROM books WHERE present=1")
	if err != nil {
		return err
	}
	var gone []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		if !seen[id] {
			gone = append(gone, id)
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, id := range gone {
		if _, err = db.Exec("UPDATE books SET present=0 WHERE id=?", id); err != nil {
			return err
		}
	}
	log.Printf("%d arquivos, %d falhas", len(seen), failures)
	if failures > 0 {
		return fmt.Errorf("falha ao indexar")
	}
	return nil
}
