package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalSeries(t *testing.T) {
	old := imported
	defer func() { imported = old }()
	imported = map[string]string{"a": "Historical"}
	for _, c := range []struct{ id, folder, title, xml, want string }{
		{"a", "Orbit (vol. 3)", "Orbit 001", "Orbit", "Orbit (vol. 3)"},
		{"a", "One-Shots", "Orbit 001", "Nova", "Nova"},
		{"a", "", "Orbit 001", "", "Historical"},
		{"b", "Comics", "Orbit 001 (2025)", "", "Orbit"},
		{"b", "", "Orbit v01 - First", "", "Orbit"},
		{"b", "Avulsos", "Orbit 2025 Annual (2025)", "", "Orbit"},
		{"b", "Misc", "1984", "", "1984"},
	} {
		if got := seriesName(c.id, c.folder, c.title, c.xml); got != c.want {
			t.Errorf("%+v got %s", c, got)
		}
	}
}
func TestSeriesOverride(t *testing.T) {
	t.Chdir(t.TempDir())
	openDB()
	defer db.Close()
	if _, err := db.Exec("insert into books(id,title,series,path,pages,page,revision) values ('id','Orbit 1','Orbit','Orbit/1.cbz',15,6,3)"); err != nil {
		t.Fatal(err)
	}
	h := routes()
	for _, name := range []string{"Reprints", ""} {
		r := httptest.NewRequest("POST", "http://"+listenAddress+"/api/series", strings.NewReader(`{"id":"id","series":"`+name+`"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 204 {
			t.Fatal(w.Code)
		}
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+listenAddress+"/api/books", nil))
		if name == "" {
			name = "Orbit"
		}
		for _, part := range []string{`"series":"` + name + `"`, `"page":6`, `"revision":3`} {
			if !strings.Contains(w.Body.String(), part) {
				t.Fatal(w.Body.String())
			}
		}
	}
}
