package main

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type bookFileInfo struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Format   string `json:"format"`
	Pages    int    `json:"pages"`
}

func fileInfo(w http.ResponseWriter, r *http.Request) {
	var path string
	var result bookFileInfo
	err := db.QueryRowContext(r.Context(), "SELECT path,pages FROM books WHERE id=? AND present=1", r.PathValue("id")).Scan(&path, &result.Pages)
	if err == sql.ErrNoRows {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	path = filepath.Clean(path)
	format := strings.ToUpper(filepath.Ext(path))
	if !filepath.IsLocal(path) || (format != ".CBZ" && format != ".CBR") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	libraryPath, err := filepath.Abs(root)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	libraryPath, err = filepath.EvalSymlinks(libraryPath)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	library, err := os.OpenRoot(libraryPath)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	defer library.Close()

	// The catalog skips symlink files and directories in the library.
	var prefix string
	var info os.FileInfo
	for component := range strings.SplitSeq(path, string(os.PathSeparator)) {
		prefix = filepath.Join(prefix, component)
		info, err = library.Lstat(prefix)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
	}
	if !info.Mode().IsRegular() {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	result.Path = filepath.Join(libraryPath, path)
	result.Size = info.Size()
	result.Modified = info.ModTime().Unix()
	result.Format = format[1:]
	respond(w, http.StatusOK, result)
}
