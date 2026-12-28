package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFileInfo(t *testing.T) {
	t.Chdir(t.TempDir())
	previousDB, previousRoot := db, root
	openDB()
	t.Cleanup(func() {
		db.Close()
		db, root = previousDB, previousRoot
	})
	root = "library"
	if err := os.MkdirAll(filepath.Join(root, "Série"), 0700); err != nil {
		t.Fatal(err)
	}
	files := []struct {
		id, path, format string
		pages            int
	}{
		{"zip", "Série/edição 1.cbz", "CBZ", 18},
		{"rar", "edição 2.CBR", "CBR", 21},
	}
	const contents = "arquivo de teste"
	modified := time.Unix(1_800_000_000, 500)
	for _, file := range files {
		path := filepath.Join(root, file.path)
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, modified, modified); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile("outside.cbz", []byte("fora"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../outside.cbz", filepath.Join(root, "link.cbz")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("..", filepath.Join(root, "linked-dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "dir.cbz"), 0700); err != nil {
		t.Fatal(err)
	}
	outside, err := filepath.Abs("outside.cbz")
	if err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		id, path       string
		pages, present int
	}{
		{files[0].id, files[0].path, files[0].pages, 1},
		{files[1].id, files[1].path, files[1].pages, 1},
		{"removed", "removed.cbz", 2, 0},
		{"missing", "missing.cbz", 2, 1},
		{"file-link", "link.cbz", 2, 1},
		{"dir-link", "linked-dir/outside.cbz", 2, 1},
		{"traversal", "../outside.cbz", 2, 1},
		{"absolute", outside, 2, 1},
		{"directory", "dir.cbz", 2, 1},
	}
	if err := os.WriteFile(filepath.Join(root, "removed.cbz"), []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if _, err := db.Exec("INSERT INTO books(id,path,pages,present,size,stamp) VALUES(?,?,?,?,1,1)", row.id, row.path, row.pages, row.present); err != nil {
			t.Fatal(err)
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/books/{id}/info", fileInfo)
	request := func(id string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/books/"+id+"/info", nil))
		return w
	}

	for _, file := range files {
		t.Run(file.format, func(t *testing.T) {
			w := request(file.id)
			if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("status = %d, headers = %v, body = %s", w.Code, w.Header(), w.Body)
			}
			var got bookFileInfo
			if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			path, err := filepath.Abs(filepath.Join(root, file.path))
			if err != nil {
				t.Fatal(err)
			}
			path, err = filepath.EvalSymlinks(path)
			if err != nil {
				t.Fatal(err)
			}
			want := bookFileInfo{Path: path, Size: int64(len(contents)), Modified: modified.Unix(), Format: file.format, Pages: file.pages}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
	for _, id := range []string{"unknown", "removed", "missing", "file-link", "dir-link", "traversal", "absolute", "directory"} {
		t.Run(id, func(t *testing.T) {
			if w := request(id); w.Code != http.StatusNotFound {
				t.Errorf("status = %d, body = %s", w.Code, w.Body)
			}
		})
	}
}
