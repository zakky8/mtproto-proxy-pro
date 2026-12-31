package reach

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// The server of this test answers like check-host.net: first with the computers that take part, then with their results.
func TestCheck(t *testing.T) {
	polls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/check-tcp" && strings.HasPrefix(r.URL.Query().Get("host"), "192.0.2.9"):
			fmt.Fprint(w, `{"error": "limit_exceeded"}`)
		case r.URL.Path == "/check-tcp":
			if !slices.Contains(r.URL.Query()["node"], "ir5.node.check-host.net") {
				t.Errorf("no computer in Iran was asked: %s", r.URL.RawQuery)
			}
			fmt.Fprint(w, `{"ok": 1, "request_id": "abc", "nodes": {
				"ir5.node.check-host.net": ["ir", "Iran", "Tehran", "192.0.2.1", "AS1"],
				"ru1.node.check-host.net": ["ru", "Russia", "Moscow", "192.0.2.2", "AS2"],
				"vn1.node.check-host.net": ["vn", "Vietnam", "Hanoi", "192.0.2.3", "AS3"]}}`)
		case r.URL.Path == "/check-result/abc":
			polls++
			if polls == 1 { // the computer in Russia is still working
				fmt.Fprint(w, `{"ir5.node.check-host.net": [{"address": "198.51.100.1", "time": 0.03}], "ru1.node.check-host.net": null, "vn1.node.check-host.net": [{"address": "198.51.100.1", "time": 0.3}]}`)
				return
			}
			fmt.Fprint(w, `{"ir5.node.check-host.net": [{"address": "198.51.100.1", "time": 0.03}], "ru1.node.check-host.net": [{"error": "Connection timed out"}], "vn1.node.check-host.net": [{"address": "198.51.100.1", "time": 0.3}]}`)
		default:
			t.Errorf("unexpected question %s", r.URL)
		}
	}))
	defer s.Close()
	old := apiBase
	apiBase = s.URL
	defer func() { apiBase = old }()

	got := Check(context.Background(), []Target{{Key: "a", IP: "198.51.100.1", Port: 443}}, Options{PaceSec: 1, PollEvery: time.Millisecond, PerCheck: 5 * time.Second})
	if len(got) != 1 || !slices.Equal(got[0].Reachable, []string{"IR"}) || !slices.Equal(got[0].Asked, []string{"IR", "RU"}) {
		t.Errorf("open from Iran, closed from Russia, and Vietnam was not asked for: %+v", got)
	}
}

func TestBudget(t *testing.T) {
	asked := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked++; w.WriteHeader(500) }))
	defer s.Close()
	old := apiBase
	apiBase = s.URL
	defer func() { apiBase = old }()
	start := time.Now()
	Check(context.Background(), []Target{{Key: "a"}, {Key: "b"}, {Key: "c"}, {Key: "d"}}, Options{PaceSec: 1, Budget: 1500 * time.Millisecond})
	if asked != 2 || time.Since(start) > 4*time.Second {
		t.Errorf("%d questions in %v", asked, time.Since(start))
	}
}
