package main

import (
	"archive/zip"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestProgress(t *testing.T) {
	t.Chdir(t.TempDir())
	openDB()
	defer db.Close()
	if _, err := db.Exec("INSERT INTO books(id,pages) VALUES('b',4)"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIBI_HOST", "comics.example.org")
	h := routes()
	post := func(body, origin string, want int) {
		r := httptest.NewRequest("POST", "https://comics.example.org/api/progress", strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	origin := "https://comics.example.org"
	post(`{"id":"b","page":2,"revision":0}`, "https://example.org", http.StatusForbidden)
	post(`{"id":"b","page":2,"revision":0}`, origin, 200)
	post(`{"id":"b","page":1,"revision":0}`, origin, 409)
	post(`{"id":"b","page":5,"revision":1}`, origin, 400)
	var p int
	if db.QueryRow("SELECT page FROM books").Scan(&p) != nil || p != 2 {
		t.Fatal(p)
	}
	post(`{"id":"b","revision":1}`, origin, 400)
	post(`{"id":"b","page":-1,"revision":1}`, origin, 400)
	post(`{"id":"b","page":4,"revision":1}`, origin, 200)
	post(`{"id":"b","page":0,"revision":1}`, origin, 409)
	post(`{"id":"b","page":0,"revision":2}`, origin, 200)
	if db.QueryRow("SELECT page FROM books").Scan(&p) != nil || p != 0 {
		t.Fatal(p)
	}

	// A timestamp ahead of the wall clock also exercises the same-millisecond fallback.
	const previous = int64(4000000000000)
	if _, err := db.Exec("INSERT INTO books(id,pages,page,updated) VALUES('a',4,1,?)", previous); err != nil {
		t.Fatal(err)
	}
	post(`{"id":"b","page":4,"revision":3}`, origin, 200)
	post(`{"id":"a","page":4,"revision":0}`, origin, 200)
	post(`{"id":"b","page":2,"revision":3}`, origin, 409)
	var first, second int64
	if err := db.QueryRow("SELECT updated FROM books WHERE id='b'").Scan(&first); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT updated FROM books WHERE id='a'").Scan(&second); err != nil {
		t.Fatal(err)
	}
	if first != previous+1 || second != previous+2 {
		t.Fatalf("activity dates were %d, %d", first, second)
	}
}
func TestPages(t *testing.T) {
	t.Chdir(t.TempDir())
	f, _ := os.Create("a.cbz")
	z := zip.NewWriter(f)
	for _, name := range []string{"10.jpg", "2.jpg", "ComicInfo.xml", "__MACOSX/1.jpg"} {
		w, _ := z.Create(name)
		w.Write([]byte("imagem"))
	}
	z.Close()
	f.Close()
	names, e := listPages("a.cbz")
	if e != nil || !slices.Equal(names, []string{"2.jpg", "10.jpg"}) {
		t.Fatal(names, e)
	}
}

func TestHost(t *testing.T) {
	for _, proxy := range []string{"", "comics.example.org"} {
		t.Setenv("GIBI_HOST", proxy)
		handler := routes()
		for _, host := range []string{listenAddress, "comics.example.org", "other.example.org"} {
			req := httptest.NewRequest("GET", "http://"+host+"/", nil)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			want := http.StatusForbidden
			if host == listenAddress || host == proxy {
				want = http.StatusOK
			}
			if w.Code != want {
				t.Errorf("proxy %q, host %q: got %d, want %d", proxy, host, w.Code, want)
			}
		}
	}
}

func TestContainerListener(t *testing.T) {
	t.Setenv("GIBI_LISTEN", "")
	if serverAddress() != "127.0.0.1:18459" {
		t.Fatal("native listener must stay on loopback")
	}
	t.Setenv("GIBI_LISTEN", "0.0.0.0:18459")
	t.Setenv("GIBI_HOST", "127.0.0.1:18460")
	if serverAddress() != "0.0.0.0:18459" {
		t.Fatal("container bind address ignored")
	}
	h := routes()
	for host, want := range map[string]int{"127.0.0.1:18459": 200, "127.0.0.1:18460": 200, "0.0.0.0:18459": 403, "other.example.org": 403} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/", nil))
		if w.Code != want {
			t.Errorf("host %s: got %d, want %d", host, w.Code, want)
		}
	}
}
