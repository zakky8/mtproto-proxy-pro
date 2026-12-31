package source

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLoad(t *testing.T) {
	write := func(text string) string {
		p := filepath.Join(t.TempDir(), "sources.txt")
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	got, err := Load(write("# lists\n\n https://a.example/1.txt \nhttps://b.example/2.txt"))
	if err != nil || !slices.Equal(got, []string{"https://a.example/1.txt", "https://b.example/2.txt"}) {
		t.Errorf("got %v, %v", got, err)
	}
	if _, err := Load(write("# nothing here\n")); err == nil {
		t.Error("a file without an address must be an error")
	}
	if _, err := Load(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("a missing file must be an error")
	}
}

// One broken list must not take the others along, and a proxy that stands in two lists is tested once.
func TestCollect(t *testing.T) {
	const a, b = "tg://proxy?server=a.example&port=443&secret=0123456789abcdef0123456789abcdef", "tg://proxy?server=b.example&port=443&secret=0123456789abcdef0123456789abcdef"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/one":
			fmt.Fprintln(w, a)
		case "/two":
			fmt.Fprintln(w, a+"\n"+b)
		default:
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	list, results := Collect(context.Background(), []string{s.URL + "/one", s.URL + "/gone", s.URL + "/two"})
	if len(list) != 2 || results[0].Count != 1 || results[1].Err == nil || results[2].Count != 2 {
		t.Errorf("got %d proxies, %+v", len(list), results)
	}
}
