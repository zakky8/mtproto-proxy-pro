package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zakky8/mtproto-proxy-pro/internal/life"
	"github.com/zakky8/mtproto-proxy-pro/internal/model"
)

func TestBest(t *testing.T) {
	const key, web = "0123456789abcdef0123456789abcdef", "6578616d706c652e636f6d"
	fake := func(ip string, port int) model.Proxy {
		return model.Proxy{Server: ip, IP: ip, Port: port, Secret: "ee" + key + web, Type: model.TypeEE, Country: "DE"}
	}
	plain := func(ip, country string) model.Proxy {
		return model.Proxy{Server: ip, IP: ip, Port: 8880, Secret: key, Type: model.TypePlain, Country: country}
	}
	other := fake("192.0.2.1", 443)
	other.Secret = "ee" + "f" + key[1:] + web // a second secret behind the same door
	list := []model.Proxy{fake("192.0.2.1", 443), other, fake("192.0.2.2", 443), plain("198.51.100.1", "IR"), plain("198.51.100.2", "FI"), plain("198.51.100.3", "IR")}
	book, _, _ := life.Load(t.Context())
	got := best(list, book, time.Now(), 10)
	seen := map[string]int{}
	for _, x := range got {
		seen[x.Key]++
	}
	for _, want := range []string{"192.0.2.1:443", "192.0.2.2:443", "198.51.100.1:8880", "198.51.100.3:8880"} {
		if seen[want] != 1 {
			t.Errorf("%s is tested %d times", want, seen[want])
		}
	}
	if len(got) != 4 {
		t.Errorf("a plain proxy in Finland says nothing about Iran: %v", got)
	}
	if short := best(list, book, time.Now(), 2); len(short) != 2 || short[0].Port != 443 || short[1].Port != 8880 {
		t.Errorf("both kinds must take turns: %v", short)
	}
}

func TestUnique(t *testing.T) {
	const key = "0123456789abcdef0123456789abcdef"
	p := func(server, secret string, port int) model.Proxy {
		return model.Proxy{Server: server, IP: "192.0.2.1", Port: port, Secret: secret, Type: model.ClassifySecret(secret)}
	}
	list := []model.Proxy{
		p("a.example", key, 443), p("b.example", "dd"+key, 443), p("192.0.2.1", "ee"+key+"6578616d706c652e636f6d", 443), // one proxy, three forms
		p("a.example", key, 8443), p("a.example", "f"+key[1:], 443), // another port, another key
	}
	book, _, _ := life.Load(t.Context())
	got, twins := unique(list, book, time.Now())
	if len(got) != 3 || got[0].Type != model.TypeEE {
		t.Errorf("got %+v", got)
	}
	// The dropped entries share the results of the one that stays.
	if len(twins) != 2 || twins[list[0].Key()] != list[2].Key() || twins[list[1].Key()] != list[2].Key() {
		t.Errorf("twins %v", twins)
	}
}

// If the list is online but its memory is not, nothing may be published: all proxies would start again at week zero.
func TestMissingMemoryStops(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/list.json" {
			w.WriteHeader(404)
			return
		}
		io.WriteString(w, `{"generated_at_utc": "2027-01-11T03:20:00Z", "count": 1, "rounds": 3, "proxies": [{"server": "192.0.2.1", "port": 443, "secret": "0123456789abcdef0123456789abcdef"}]}`)
	}))
	defer s.Close()
	old := http.DefaultTransport
	http.DefaultTransport = s.Client().Transport
	defer func() { http.DefaultTransport = old }()
	c := config{out: filepath.Join(t.TempDir(), "public"), list: s.URL + "/list.json", memory: s.URL + "/history.json", sources: "missing", rounds: 3}
	for name, run := range map[string]func(context.Context, config) error{"page": pageOnly, "list": build} {
		if err := run(t.Context(), c); err == nil || !strings.Contains(err.Error(), "memory") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := os.Stat(c.out); err == nil {
		t.Error("something was written")
	}
}

// The list of version 1 contains proxies that never gave an answer from Telegram. A change of the page must not keep it, but test everything again.
func TestOldListIsNotKept(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	c := config{out: filepath.Join(dir, "public"), sources: write("sources.txt", "# none\n"), memory: filepath.Join(dir, "missing"), geo: write("geo.csv", ""), rounds: 3}
	c.list = write("one.json", `{"generated_at_utc": "2026-12-31T13:14:51Z", "count": 1, "proxies": [{"server": "192.0.2.1", "port": 443, "secret": "0123456789abcdef0123456789abcdef", "status": "reachable"}]}`)
	if err := pageOnly(t.Context(), c); err == nil || !strings.Contains(err.Error(), "sources.txt contains no address") {
		t.Errorf("the old list was not tested again: %v", err)
	}
	if _, err := os.Stat(c.out); err == nil {
		t.Error("something was written although nothing was tested")
	}
	c.list = write("two.json", `{"generated_at_utc": "2027-01-04T03:20:00Z", "count": 1, "rounds": 3, "candidates": 2, "proxies": [{"server": "192.0.2.1", "port": 443, "secret": "0123456789abcdef0123456789abcdef", "status": "telegram_ok", "life": 40}]}`)
	if err := pageOnly(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(c.out, "index.html")); err != nil || !strings.Contains(string(b), "192.0.2.1") {
		t.Errorf("the new list was not kept: %v", err)
	}
}

// Right after a publish a cache can give out the new list with the old memory. They must not be published together.
func TestListAndMemoryBelongTogether(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	c := config{out: filepath.Join(dir, "public"), list: write("list.json", `{"generated_at_utc": "2027-01-11T03:20:00Z", "count": 1, "rounds": 3, "proxies": [{"server": "192.0.2.1", "port": 443, "secret": "0123456789abcdef0123456789abcdef"}]}`)}
	c.memory = write("history.json", `{"updated": "2027-01-04", "proxies": {"192.0.2.1:443:0123456789abcdef0123456789abcdef": {"since": "2027-01-04", "last": "2027-01-04", "tests": 3, "ok": 3}}}`)
	if err := pageOnly(t.Context(), c); err == nil || !strings.Contains(err.Error(), "old cache") {
		t.Errorf("a list of 11 January was published with the memory of 4 January: %v", err)
	}
	c.memory = write("history.json", `{"updated": "2027-01-11", "proxies": {"192.0.2.1:443:0123456789abcdef0123456789abcdef": {"since": "2027-01-04", "last": "2027-01-11", "tests": 6, "ok": 6}}}`)
	if err := pageOnly(t.Context(), c); err != nil {
		t.Error(err)
	}
}
