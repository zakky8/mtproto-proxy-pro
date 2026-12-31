// Package model defines the core proxy record shared across the pipeline.
package model

import (
	"cmp"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Secret type tags.
const (
	TypePlain = "plain" // 16-byte hex secret (legacy obfuscated)
	TypeDD    = "dd"    // dd-prefixed, random-padded
	TypeEE    = "ee"    // ee-prefixed, FakeTLS (embeds an SNI domain)
)

// StatusOK is the only status in the published list: Telegram answered through the proxy in every round.
const StatusOK = "telegram_ok"

// Proxy is one MTProto proxy and everything we learned about it.
type Proxy struct {
	Server      string `json:"server"`
	Port        int    `json:"port"`
	Secret      string `json:"secret"`
	Type        string `json:"type"`
	Country     string `json:"country"`
	LatencyMS   int    `json:"latency_ms"`
	Status      string `json:"status"`
	LastChecked string `json:"last_checked_utc"`
	ReplyMS     int    `json:"reply_ms"`             // time until an answer of Telegram arrived through the proxy
	AliveSince  string `json:"alive_since"`          // first day of the unbroken series of good weekly tests
	Weeks       int    `json:"weeks"`                // full weeks since then
	Tests       int    `json:"tests"`                // how often Telegram was asked through this proxy
	TestsOK     int    `json:"tests_ok"`             // how often the right answer came back
	UptimePct   int    `json:"uptime_pct,omitempty"` // the same in percent
	Life        int    `json:"life"`                 // 0-100: how likely the proxy lives on (package life)
	Link        string `json:"link"`
	IP          string `json:"-"` // only while a run is going on

	// ReachableFrom lists the censored countries (ISO codes) from which a computer inside could open
	// the port. Empty means not tested from inside, not blocked.
	ReachableFrom []string `json:"reachable_from,omitempty"`
}

// Key uniquely identifies a proxy for dedup purposes.
func (p Proxy) Key() string {
	return strings.ToLower(p.Server) + ":" + strconv.Itoa(p.Port) + ":" + strings.ToLower(p.Secret)
}

// TGLink renders the tg:// deep link (Telegram desktop/clients).
func (p Proxy) TGLink() string {
	return "tg://proxy?" + p.query()
}

// HTTPSLink renders the https://t.me/proxy link (works in browsers and chats on every platform).
func (p Proxy) HTTPSLink() string {
	return "https://t.me/proxy?" + p.query()
}

// query builds the proxy query string in the canonical server→port→secret order
// that Telegram clients expect. The secret is hex (safe unescaped); only the host
// is escaped. url.Values is intentionally avoided because it alphabetizes keys,
// which some Telegram clients fail to parse.
func (p Proxy) query() string {
	return "server=" + url.QueryEscape(p.Server) +
		"&port=" + strconv.Itoa(p.Port) +
		"&secret=" + p.Secret
}

// PlainKey is the secret without its form: 32 characters that are the same for all disguises of one proxy.
func (p Proxy) PlainKey() string {
	if p.Type != TypePlain && len(p.Secret) >= 34 {
		return p.Secret[2:34]
	}
	return p.Secret
}

// FakeTLSDomain decodes the SNI domain embedded in an ee (FakeTLS) secret, if present.
// ee secret = "ee" + 32 hex chars (16 bytes) + hex-encoded domain.
func (p Proxy) FakeTLSDomain() string {
	s := strings.ToLower(p.Secret)
	if !strings.HasPrefix(s, "ee") || len(s) <= 34 {
		return ""
	}
	hexDomain := s[34:]
	b, err := decodeHex(hexDomain)
	if err != nil {
		return ""
	}
	d := strings.TrimRight(string(b), "\x00")
	if !isPlausibleDomain(d) {
		return ""
	}
	return d
}

// Validate checks the proxy has the minimum viable fields.
func (p Proxy) Validate() error {
	if p.Server == "" {
		return fmt.Errorf("empty server")
	}
	if p.Port <= 0 || p.Port > 65535 {
		return fmt.Errorf("invalid port %d", p.Port)
	}
	if !validHost(p.Server) {
		return fmt.Errorf("invalid server %q", p.Server)
	}
	if !validSecret(p.Secret) {
		return fmt.Errorf("invalid secret %q", p.Secret)
	}
	return nil
}

// validHost accepts an IP literal or a hostname containing only DNS-safe
// characters. It rejects anything with whitespace or HTML/URL metacharacters,
// which is the only way junk from a poisoned source feed could otherwise reach
// the published lists (and, via them, a consumer that fails to escape it).
func validHost(s string) bool {
	if net.ParseIP(s) != nil {
		return true
	}
	if len(s) < 1 || len(s) > 253 {
		return false
	}
	for _, c := range s {
		if !(c == '.' || c == '-' || c == '_' ||
			(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}

func validSecret(s string) bool {
	s = strings.ToLower(s)
	if len(s) < 32 || len(s)%2 != 0 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// ClassifySecret returns the secret type tag. The length decides together with the first byte:
// a plain secret of 32 characters may start with "dd" or "ee" by chance.
func ClassifySecret(secret string) string {
	s := strings.ToLower(secret)
	switch {
	case len(s) > 34 && strings.HasPrefix(s, "ee"):
		return TypeEE
	case len(s) == 34 && strings.HasPrefix(s, "dd"):
		return TypeDD
	default:
		return TypePlain
	}
}

func decodeHex(s string) ([]byte, error) {
	if len(s)%2 != 0 {
		return nil, fmt.Errorf("odd length")
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(out); i++ {
		hi, ok1 := hexVal(s[i*2])
		lo, ok2 := hexVal(s[i*2+1])
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("bad hex")
		}
		out[i] = hi<<4 | lo
	}
	return out, nil
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func isPlausibleDomain(d string) bool {
	if len(d) < 3 || len(d) > 253 || !strings.Contains(d, ".") {
		return false
	}
	for _, c := range d {
		if !(c == '.' || c == '-' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}

// IsCensorshipResistant reports whether the proxy is a good candidate for blocked countries: its port
// was open from inside one, or it has the form that is hardest to block (FakeTLS on 443 with a real website).
func (p Proxy) IsCensorshipResistant() bool {
	return len(p.ReachableFrom) > 0 || p.Port == 443 && p.FakeTLSDomain() != ""
}

// SortByLife returns the proxies with the best chance of a long life first. The faster one wins a draw.
func SortByLife(in []Proxy) []Proxy {
	return sorted(in, func(a, b Proxy) int {
		return cmp.Or(b.Life-a.Life, a.ReplyMS-b.ReplyMS, strings.Compare(a.Key(), b.Key()))
	})
}

// SortByLatency returns the fastest first.
func SortByLatency(in []Proxy) []Proxy {
	return sorted(in, func(a, b Proxy) int {
		return cmp.Or(a.LatencyMS-b.LatencyMS, b.Life-a.Life, strings.Compare(a.Key(), b.Key()))
	})
}

func sorted(in []Proxy, by func(a, b Proxy) int) []Proxy {
	out := slices.Clone(in)
	slices.SortFunc(out, by)
	return out
}
