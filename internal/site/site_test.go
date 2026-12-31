package site

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/zakky8/mtproto-proxy-pro/internal/model"
	"github.com/zakky8/mtproto-proxy-pro/internal/publish"
)

func build(t *testing.T) (string, publish.Dataset) {
	t.Helper()
	list := []model.Proxy{
		{Server: "a.example", Port: 443, Secret: "ee0123456789abcdef0123456789abcdef6578616d706c652e636f6d", Type: model.TypeEE, Country: "DE", ReplyMS: 437, Weeks: 12, Tests: 39, TestsOK: 38, Life: 91, ReachableFrom: []string{"IR", "RU"}},
		{Server: "192.0.2.7", Port: 8080, Secret: "dd0123456789abcdef0123456789abcdef", Type: model.TypeDD, ReplyMS: 90, Tests: 3, TestsOK: 3, Life: 20},
	}
	d := publish.New(list, "2027-01-04T04:00:00Z", 3, 5)
	d.Inside, d.BlockedIn = []string{"IR", "RU"}, []string{"PK", "IR"}
	dir := t.TempDir()
	if err := Write(dir, d); err != nil {
		t.Fatal(err)
	}
	return dir, d
}

func read(t *testing.T, path ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Every language has every text, and the same number of steps and paragraphs.
func TestTexts(t *testing.T) {
	var en text
	if err := load("text/en.json", &en); err != nil {
		t.Fatal(err)
	}
	for _, l := range languages {
		var x text
		if err := load("text/"+l+".json", &x); err != nil {
			t.Fatal(err)
		}
		v, w := reflect.ValueOf(x), reflect.ValueOf(en)
		for i := range v.NumField() {
			name, f := v.Type().Field(i).Name, v.Field(i)
			if f.Kind() == reflect.Slice && f.Len() != w.Field(i).Len() || f.Kind() == reflect.String && f.String() == "" && name != "Path" {
				t.Errorf("%s: %s is missing", l, name)
			}
			holes := regexp.MustCompile(`\{\w+\}`)
			if f.Kind() == reflect.String && !sameHoles(holes.FindAllString(f.String(), -1), holes.FindAllString(w.Field(i).String(), -1)) {
				t.Errorf("%s: %s has other placeholders than the English text", l, name)
			}
		}
	}
}

func sameHoles(a, b []string) bool {
	for _, x := range [][2][]string{{a, b}, {b, a}} {
		for _, s := range x[0] {
			if !strings.Contains(strings.Join(x[1], ""), s) {
				return false
			}
		}
	}
	return true
}

func TestPages(t *testing.T) {
	dir, _ := build(t)
	outside := regexp.MustCompile(`(?:src|href)="(https?:[^"]+)"`)
	for path, want := range map[string][]string{
		"":    {`lang="en" dir="ltr"`, "38 of 39", "437 ms", "Germany", "Iran, Russia", "Computers inside Iran and Russia also", `<option value="IR">Iran</option><option value="PK">Pakistan</option>`, `"Asia/Tehran":"IR"`, "Unknown country", `aria-label="8 of 8"`, "example.com"},
		"fa/": {`lang="fa" dir="rtl"`, "\u06f3\u06f8", "\u06f4\u06f3\u06f7"},
		"ru/": {`lang="ru" dir="ltr"`, "38 из 39", "437 мс", "Иран и Россия"},
		"zh/": {`lang="zh-Hans" dir="ltr"`, "38 / 39", "437 毫秒", "伊朗和俄罗斯"},
	} {
		html := read(t, dir, path, "index.html")
		want = append(want, `<link rel="canonical" href="`+address+path+`">`, `href="tg://proxy?server=a.example&amp;port=443&amp;secret=ee01`, `hreflang="x-default"`)
		for _, w := range want {
			if !strings.Contains(html, w) {
				t.Errorf("/%s: %q is missing", path, w)
			}
		}
		if strings.Count(html, "<h1>") != 1 || strings.Count(html, `rel="alternate"`) != 5 || strings.Contains(html, "ZgotmplZ") || strings.Contains(html, "<no value>") {
			t.Errorf("/%s: wrong headings, languages or template values", path)
		}
		// Nothing may be loaded from another website: only links that a person presses may lead there.
		for _, m := range outside.FindAllStringSubmatchIndex(html, -1) {
			tag := html[strings.LastIndexByte(html[:m[0]], '<'):m[0]]
			if !strings.HasPrefix(tag, "<a ") && !strings.Contains(tag, "canonical") && !strings.Contains(tag, "alternate") {
				t.Errorf("/%s loads %s", path, html[m[2]:m[3]])
			}
		}
		for _, f := range regexp.MustCompile(`(?:src|href)="(\.[^"#]+)"`).FindAllStringSubmatch(html, -1) {
			p := filepath.Join(dir, path, f[1])
			if strings.HasSuffix(f[1], "/") {
				p = filepath.Join(p, "index.html")
			}
			if _, err := os.Stat(p); err != nil && !strings.HasSuffix(f[1], ".txt") && !strings.HasSuffix(f[1], "proxies.json") {
				t.Errorf("/%s: %s does not exist", path, f[1])
			}
		}
		for _, m := range regexp.MustCompile(`(?s)<script type="application/(?:ld\+)?json"[^>]*>(.*?)</script>`).FindAllStringSubmatch(html, -1) {
			if !json.Valid([]byte(m[1])) {
				t.Errorf("/%s: broken data %.80s", path, m[1])
			}
		}
	}
}

// A name that comes from a foreign list must never become code.
func TestHostileNames(t *testing.T) {
	d := publish.New([]model.Proxy{{Server: `x"><script>alert(1)</script>`, Port: 443, Secret: `"><img src=x>`}}, "2027-01-04T04:00:00Z", 3, 1)
	dir := t.TempDir()
	if err := Write(dir, d); err != nil {
		t.Fatal(err)
	}
	if html := read(t, dir, "index.html"); strings.Contains(html, "<script>alert") || strings.Contains(html, "<img") {
		t.Error("a foreign name was written as HTML")
	}
}

func TestShortList(t *testing.T) {
	dir, d := build(t)
	var rows [][]any
	if err := json.Unmarshal([]byte(read(t, dir, "page.json")), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != d.Count || rows[0][0] != "a.example" || rows[0][8] != "IR,RU" || rows[1][9] != 20.0 {
		t.Errorf("got %v", rows)
	}
	for _, f := range []string{"sitemap.xml", "llms.txt", "sw.js", "app.webmanifest", "favicon.svg"} {
		if read(t, dir, f) == "" {
			t.Errorf("%s is empty", f)
		}
	}
}

func TestAddress(t *testing.T) {
	for repo, want := range map[string]string{"": "https://zakky8.github.io/mtproto-proxy-pro/", "Some-One/my-list": "https://some-one.github.io/my-list/", "someone/someone.github.io": "https://someone.github.io/"} {
		t.Setenv("GITHUB_REPOSITORY", repo)
		if got := Address(); got != want {
			t.Errorf("%q: %s, want %s", repo, got, want)
		}
	}
}

func TestBlocks(t *testing.T) {
	for life, want := range map[int]int{0: 1, 1: 1, 12: 1, 13: 2, 50: 4, 51: 5, 100: 8} {
		if got := blocks(life); got != want {
			t.Errorf("blocks(%d) = %d, want %d", life, got, want)
		}
	}
}

// Without the test from inside the page must not speak of it.
func TestNoTestFromInside(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir, publish.New([]model.Proxy{{Server: "a.example", Port: 443, Secret: "0123456789abcdef0123456789abcdef"}}, "2027-01-04T04:00:00Z", 3, 1)); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"index.html", "fa/index.html", "ru/index.html", "zh/index.html", "llms.txt"} {
		if s := read(t, dir, f); strings.Contains(s, "{places}") || strings.Contains(s, "Computers inside") {
			t.Errorf("%s speaks of a test that did not take place", f)
		}
	}
}

// An empty list must be an error and not a page without proxies.
func TestEmpty(t *testing.T) {
	if err := Write(t.TempDir(), publish.New(nil, "2027-01-04T04:00:00Z", 3, 0)); err == nil {
		t.Error("no error for an empty list")
	}
}
