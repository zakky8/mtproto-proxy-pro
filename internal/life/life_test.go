package life

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zakky8/mtproto-proxy-pro/internal/model"
)

var (
	monday = time.Date(2027, 1, 4, 4, 0, 0, 0, time.UTC)
	fake   = model.Proxy{Server: "a.example", Port: 443, Secret: "ee0123456789abcdef0123456789abcdef6578616d706c652e636f6d", Type: model.TypeEE}
	plain  = model.Proxy{Server: "2001:db8::1", Port: 8080, Secret: "0123456789abcdef0123456789abcdef", Type: model.TypePlain}
)

func week(n int) time.Time { return monday.AddDate(0, 0, 7*n) }

// record adds a run of three good rounds, or one that ends with the first round.
func record(b *Book, p model.Proxy, ok bool, when time.Time) {
	if ok {
		b.Record(p.Key(), 3, 3, when)
	} else {
		b.Record(p.Key(), 1, 0, when)
	}
}

func TestSeries(t *testing.T) {
	b := &Book{Proxies: map[string]Entry{}}
	for i, ok := range []bool{true, true, false, true, true} { // a bad week ends the series, the next good one starts a new one
		record(b, fake, ok, week(i))
	}
	p := fake
	b.Apply(&p, week(4))
	if p.AliveSince != "2027-01-25" || p.Weeks != 1 || p.Tests != 13 || p.TestsOK != 12 || p.UptimePct != 92 {
		t.Errorf("got %+v", p)
	}
	record(b, fake, true, week(6)) // in week 5 the program did not run: that is not the fault of the proxy
	if b.Apply(&p, week(6)); p.AliveSince != "2027-01-25" || p.Weeks != 3 {
		t.Errorf("got %+v", p)
	}
	record(b, fake, true, week(9)) // three weeks without a run: nobody knows what was in between
	if b.Apply(&p, week(9)); p.AliveSince != "2027-03-08" || p.Weeks != 0 {
		t.Errorf("got %+v", p)
	}
	record(b, plain, false, week(9))
	if len(b.Proxies) != 1 {
		t.Error("a proxy that never worked must not be remembered")
	}
	b.Record(plain.Key(), 2, 1, week(9)) // good in the first round, silent in the second
	q := plain
	if b.Apply(&q, week(9)); q.AliveSince != "" || q.Tests != 2 || q.TestsOK != 1 {
		t.Errorf("a half good run must count as two tests, but start no series: %+v", q)
	}
}

func TestLifeGrows(t *testing.T) {
	b, last := &Book{Proxies: map[string]Entry{}}, 0
	for i := range 10 {
		record(b, fake, true, week(i))
		record(b, plain, true, week(i))
		p, q := fake, plain
		b.Apply(&p, week(i))
		b.Apply(&q, week(i))
		if p.Life <= last || p.Life > 100 {
			t.Errorf("week %d: life %d after %d", i, p.Life, last)
		}
		if q.Life >= p.Life {
			t.Errorf("week %d: the plain proxy (%d) must stand behind the disguised one (%d)", i, q.Life, p.Life)
		}
		last = p.Life
	}
	p := fake
	p.ReachableFrom = []string{"IR", "RU"}
	if b.Apply(&p, week(60)); p.Life > 100 || p.Life < 90 {
		t.Errorf("the best proxy has %d", p.Life)
	}
}

func TestAliveAndClean(t *testing.T) {
	b := &Book{Proxies: map[string]Entry{}}
	record(b, plain, true, week(0))
	record(b, fake, true, week(5))
	b.Proxies["no key"] = Entry{Last: week(5).Format(day)}
	got := b.Alive(week(6))
	if len(got) != 2 {
		t.Fatalf("got %v", got)
	}
	for _, p := range got { // also an IPv6 address must come back whole
		if p.Key() != plain.Key() && p.Key() != fake.Key() {
			t.Errorf("unknown %+v", p)
		}
	}
	b.Updated = week(5).Format(day)
	if n := b.Working(); n != 2 { // fake and the one without a key
		t.Errorf("%d worked in the last run", n)
	}
	if b.Clean(week(10)); len(b.Proxies) != 2 || b.Updated != "2027-03-15" {
		t.Errorf("after ten weeks: %+v", b)
	}
}

// The old program only looked for an open port. That may raise the chance of a long life, but it is not a test that Telegram has answered.
func TestOldRuns(t *testing.T) {
	b := &Book{Proxies: map[string]Entry{fake.Key(): {Ports: 120, Open: 118}}}
	record(b, fake, true, week(0))
	record(b, plain, true, week(0))
	p, q := fake, fake
	b.Apply(&p, week(0))
	delete(b.Proxies, fake.Key())
	record(b, fake, true, week(0))
	b.Apply(&q, week(0))
	if p.Tests != 3 || p.TestsOK != 3 || p.Weeks != 0 || p.Life <= q.Life {
		t.Errorf("with old runs %+v, without %+v", p, q)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	old := write("old.json", `{"h:443:aa": {"seen": 120, "ok": 118, "last": "2026-12-16T08:31:21Z"}, "dead:1:bb": {"seen": 9, "ok": 0}}`)
	now := write("new.json", `{"updated": "2027-01-04", "proxies": {"h:443:aa": {"since": "2027-01-04", "last": "2027-01-04", "tests": 3, "ok": 3}}}`)
	broken := write("broken.json", `{"proxies": `)
	missing := filepath.Join(dir, "missing")
	if b, from, err := Load(context.Background(), "", missing, now, old); err != nil || from != now || b.Proxies["h:443:aa"].Since != "2027-01-04" {
		t.Errorf("%s: %+v, %v", from, b, err)
	}
	if b, _, err := Load(context.Background(), old); err != nil || len(b.Proxies) != 1 || b.Proxies["h:443:aa"] != (Entry{Ports: 120, Open: 118}) {
		t.Errorf("version 1: %+v, %v", b, err)
	}
	if b, from, err := Load(context.Background(), missing); err != nil || from != "" || b.Proxies == nil {
		t.Error("the first run of all must start with an empty book")
	}
	if _, _, err := Load(context.Background(), broken, old); err == nil {
		t.Error("a broken memory must stop the run instead of being replaced")
	}
}

// The memory lies on a website. If it does not answer, the run must stop, or all proxies would start again at week zero.
func TestLoadFromTheWeb(t *testing.T) {
	old := pause
	pause = time.Millisecond
	defer func() { pause = old }()
	var status []int
	asked := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		code := status[min(asked, len(status)-1)]
		asked++
		w.WriteHeader(code)
		if code == 200 {
			io.WriteString(w, `{"updated": "2027-01-04", "proxies": {"h:443:aa": {"since": "2027-01-04", "last": "2027-01-04", "tests": 3, "ok": 3}}}`)
		}
	}))
	defer s.Close()
	for name, c := range map[string]struct {
		status  []int
		proxies int
		fault   bool
	}{
		"there":           {[]int{200}, 1, false},
		"not yet there":   {[]int{404}, 0, false},
		"tired for once":  {[]int{503, 502, 200}, 1, false},
		"down for longer": {[]int{503}, 0, true},
	} {
		status, asked = c.status, 0
		b, _, err := Load(context.Background(), s.URL)
		if (err != nil) != c.fault || err == nil && len(b.Proxies) != c.proxies {
			t.Errorf("%s: %+v, %v", name, b, err)
		}
	}
}
