package model

import (
	"strings"
	"testing"
)

const (
	key16  = "0123456789abcdef0123456789abcdef"
	fake   = "ee" + key16 + "6578616d706c652e636f6d" // example.com
	padded = "dd" + key16
)

func TestSecrets(t *testing.T) {
	for _, c := range []struct{ secret, kind, domain string }{
		{key16, TypePlain, ""}, {"DD" + key16, TypeDD, ""}, {fake, TypeEE, "example.com"}, {strings.ToUpper(fake), TypeEE, "example.com"},
		{"dd" + key16[2:], TypePlain, ""}, {"ee" + key16[2:], TypePlain, ""}, // plain secrets that only look like the others
		{"ee" + key16 + "ffff", TypeEE, ""}, // no real domain
	} {
		if got := ClassifySecret(c.secret); got != c.kind {
			t.Errorf("ClassifySecret(%q) = %q, want %q", c.secret, got, c.kind)
		}
		if got := (Proxy{Secret: c.secret}).FakeTLSDomain(); got != c.domain {
			t.Errorf("FakeTLSDomain(%q) = %q, want %q", c.secret, got, c.domain)
		}
	}
}

func TestOrder(t *testing.T) {
	in := []Proxy{{Server: "c", LatencyMS: 300, Life: 90}, {Server: "a", LatencyMS: 100, Life: 20, ReplyMS: 500}, {Server: "b", LatencyMS: 100, Life: 20, ReplyMS: 400}}
	order := func(l []Proxy) (s string) {
		for _, p := range l {
			s += p.Server
		}
		return s
	}
	if got := order(SortByLife(in)); got != "cba" {
		t.Errorf("by life: %s", got)
	}
	if got := order(SortByLatency(in)); got != "abc" {
		t.Errorf("by latency: %s", got)
	}
	if order(in) != "cab" {
		t.Error("the input was changed")
	}
}

func TestResistant(t *testing.T) {
	for _, c := range []struct {
		p    Proxy
		want bool
	}{
		{Proxy{Port: 443, Secret: fake}, true}, {Proxy{Port: 8443, Secret: fake}, false}, {Proxy{Port: 443, Secret: key16}, false},
		{Proxy{Port: 8080, Secret: padded, ReachableFrom: []string{"IR"}}, true},
	} {
		if got := c.p.IsCensorshipResistant(); got != c.want {
			t.Errorf("%+v: %v", c.p, got)
		}
	}
}

func TestValidate(t *testing.T) {
	for _, host := range []string{"1.2.3.4", "proxy.example.com", "a-b_c.telbet.lol", "2001:db8::1"} {
		if err := (Proxy{Server: host, Port: 443, Secret: key16}).Validate(); err != nil {
			t.Errorf("%q was refused: %v", host, err)
		}
	}
	for _, host := range []string{"", `x"><img src=x onerror=alert(1)>`, "a b.com", "<script>", strings.Repeat("a", 254)} {
		if (Proxy{Server: host, Port: 443, Secret: key16}).Validate() == nil {
			t.Errorf("%q was accepted", host)
		}
	}
	for _, p := range []Proxy{{Server: "h", Port: 0, Secret: key16}, {Server: "h", Port: 70000, Secret: key16}, {Server: "h", Port: 443, Secret: "xyz"}, {Server: "h", Port: 443, Secret: key16[:30]}} {
		if p.Validate() == nil {
			t.Errorf("%+v was accepted", p)
		}
	}
}
