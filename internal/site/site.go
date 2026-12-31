// Package site writes the web page around the list: one page for each language, all from one template.
//
// The best proxies are part of the HTML, so the page is useful before any script has run and also without scripts.
package site

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zakky8/mtproto-proxy-pro/internal/model"
	"github.com/zakky8/mtproto-proxy-pro/internal/publish"
)

//go:embed page.html style.css app.js text/*.json countries.json zones.json static
var files embed.FS

const first = 24 // proxies in the HTML

var address = Address()

// Address is where the site is published. In a copy of the project on GitHub it is the address of that copy.
func Address() string {
	owner, name, ok := strings.Cut(os.Getenv("GITHUB_REPOSITORY"), "/")
	if !ok {
		return "https://zakky8.github.io/mtproto-proxy-pro/"
	}
	owner = strings.ToLower(owner)
	if strings.EqualFold(name, owner+".github.io") {
		return "https://" + name + "/"
	}
	return "https://" + owner + ".github.io/" + name + "/"
}

var languages = []string{"en", "fa", "ru", "zh"}

type text struct {
	Lang, Dir, Name, Path, Title, Description, H1, Lead, Where, Anywhere, Other, Connect, Next, Copy, Copied             string
	Country, Answer, Weeks, Tests, Inside, Server, Of, New, Hint, Wall, List, Sort, ByLife, ByAnswer                     string
	ByCountry, More, Updated, How, HowEnd, Safe, Fail, Off, Files, FilesText, FileAll, FileBlocked, FileJSON             string
	Made, Source, Privacy, Geo, Language, Life, MS, Unknown, Open, Program, Proxy, Mask, Bare, Telegram, And, OONI, Some string
	Steps, SafeText, FailText, OffText                                                                                   []string
}

type page struct {
	T         text
	All       []text
	Address   string
	Root      string       // the way back to the first page: "" or "../"
	Style     template.CSS // inside the page: on a slow line every extra file costs a round trip
	StyleHash string
	JS        string
	Names     map[string]string
	Blocked   []option
	Best      []row
	Steps     []string
	List      string
	Wall      string
	When      string
	Generated string
	Data      template.JS
	Script    template.JS
}

type option struct{ Code, Name string }

type row struct {
	model.Proxy
	App                                        template.URL
	Name, Inside, Passed, Bar, Age, Time, Mask string
}

// Write puts the finished pages into dir.
func Write(dir string, d publish.Dataset) error {
	names, zones := map[string]map[string]string{}, map[string][]string{}
	if err := load("countries.json", &names); err != nil {
		return err
	}
	if err := load("zones.json", &zones); err != nil {
		return err
	}
	here := map[string]string{} // time zone -> country, only where Telegram is blocked
	for _, c := range d.BlockedIn {
		for _, z := range zones[c] {
			here[z] = c
		}
	}
	all := make([]text, len(languages))
	for i, l := range languages {
		if err := load("text/"+l+".json", &all[i]); err != nil {
			return err
		}
	}
	tpl, err := template.New("page.html").Funcs(template.FuncMap{"blocks": blocks}).ParseFS(files, "page.html")
	if err != nil {
		return err
	}
	css, err := files.ReadFile("style.css")
	if err != nil {
		return err
	}
	sum := sha256.Sum256(css)
	styleHash := "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
	js, err := asset(dir, "app.js")
	if err != nil {
		return err
	}
	when, err := time.Parse(time.RFC3339, d.GeneratedAtUTC)
	if err != nil {
		return err
	}
	var steps []string
	for i, l := range languages {
		p := page{T: all[i], All: all, Address: address, Root: "./" + strings.Repeat("../", strings.Count(all[i].Path, "/")), Style: template.CSS(css), StyleHash: styleHash, JS: js, Names: names[l], Generated: d.GeneratedAtUTC}
		p.List = p.fill(p.T.List, "n", d.Count)
		p.Wall = p.fill(p.T.Wall, "n", d.Count, "all", d.Candidates, "r", d.Rounds)
		p.When = strings.Replace(p.T.Updated, "{date}", when.Format("2006-01-02"), 1)
		for _, c := range d.BlockedIn {
			p.Blocked = append(p.Blocked, option{c, p.Names[c]})
		}
		slices.SortFunc(p.Blocked, func(a, b option) int { return strings.Compare(a.Name, b.Name) })
		for _, s := range p.T.Steps {
			if strings.Contains(s, "{places}") {
				if len(d.Inside) == 0 { // the test from inside did not take place
					continue
				}
				s = strings.Replace(s, "{places}", p.places(d.Inside), 1)
			}
			p.Steps = append(p.Steps, s)
		}
		life := make([]int, len(d.Proxies))
		for n, x := range d.Proxies {
			life[n] = x.Life
			if n < first {
				p.Best = append(p.Best, p.row(x))
			}
		}
		if i == 0 {
			steps = p.Steps
		}
		if p.Data, err = p.schema(d); err != nil {
			return err
		}
		if p.Script, err = asJS(map[string]any{"lang": p.T.Lang, "of": p.T.Of, "new": p.T.New, "ms": p.T.MS, "unknown": p.T.Unknown, "bare": p.T.Bare, "copied": p.T.Copied, "connect": p.T.Connect, "answer": p.T.Answer, "weeks": p.T.Weeks, "comma": p.comma(), "names": p.used(d), "zones": here, "list": p.T.List, "some": p.T.Some, "first": first, "life": life, "failed": max(0, d.Candidates-d.Count)}); err != nil {
			return err
		}
		var b bytes.Buffer
		if err := tpl.Execute(&b, p); err != nil {
			return err
		}
		if err := save(filepath.Join(dir, filepath.FromSlash(p.T.Path), "index.html"), b.Bytes()); err != nil {
			return err
		}
	}
	static, err := files.ReadDir("static")
	if err != nil {
		return err
	}
	for _, f := range static {
		b, err := files.ReadFile("static/" + f.Name())
		if err != nil {
			return err
		}
		if err := save(filepath.Join(dir, f.Name()), b); err != nil {
			return err
		}
	}
	return extras(dir, all, steps, d)
}

// extras are the short list for the script, the sitemap, and a text for AI services.
func extras(dir string, all []text, steps []string, d publish.Dataset) error { // steps: in English
	short := make([][]any, 0, d.Count)
	for _, x := range d.Proxies { // the same order as the wall
		short = append(short, []any{x.Server, x.Port, x.Secret, x.Country, x.ReplyMS, x.Weeks, x.TestsOK, x.Tests, strings.Join(x.ReachableFrom, ","), x.Life})
	}
	b, err := json.Marshal(short)
	if err != nil {
		return err
	}
	var m strings.Builder
	m.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">` + "\n")
	for _, t := range all {
		m.WriteString("  <url><loc>" + address + t.Path + "</loc><lastmod>" + d.GeneratedAtUTC[:10] + "</lastmod>")
		for _, o := range all {
			m.WriteString(`<xhtml:link rel="alternate" hreflang="` + o.Lang + `" href="` + address + o.Path + `"/>`)
		}
		m.WriteString("</url>\n")
	}
	m.WriteString("</urlset>\n")
	en := all[0]
	about := "# MTProto Proxy Pro\n\n> " + en.Description + "\n\n" + fmt.Sprintf("On %s, %d of %d tested proxies passed all %d rounds. ", d.GeneratedAtUTC[:10], d.Count, d.Candidates, d.Rounds) + en.HowEnd + "\n\n## " + en.How + "\n\n- " + strings.Join(steps, "\n- ") + "\n\n## " + en.Safe + "\n\n" + strings.Join(en.SafeText, " ") + "\n\n## " + en.Files + "\n\n" +
		"- [" + en.FileAll + "](" + address + "all_proxies.txt)\n- [" + en.FileBlocked + "](" + address + "censorship_resistant.txt)\n- [" + en.FileJSON + "](" + address + "proxies.json)\n\nMade by ZAKKY: https://teamzakky.com/mtproto-proxy-pro\n"
	for name, data := range map[string][]byte{"page.json": b, "sitemap.xml": []byte(m.String()), "llms.txt": []byte(about)} {
		if err := save(filepath.Join(dir, name), data); err != nil {
			return err
		}
	}
	return nil
}

func (p page) row(x model.Proxy) row {
	r := row{Proxy: x, App: template.URL(x.TGLink()), Name: p.Names[x.Country], Passed: p.fill(p.T.Of, "ok", x.TestsOK, "all", x.Tests), Bar: p.fill(p.T.Of, "ok", blocks(x.Life), "all", 8), Age: p.T.New, Time: p.fill(p.T.MS, "n", x.ReplyMS)}
	if r.Name == "" {
		r.Name = p.T.Unknown
	}
	if r.Mask = x.FakeTLSDomain(); r.Mask == "" {
		r.Mask = p.T.Bare
	}
	if x.Weeks > 0 {
		r.Age = p.number(x.Weeks)
	}
	var in []string
	for _, c := range x.ReachableFrom {
		in = append(in, p.Names[c])
	}
	r.Inside = strings.Join(in, p.comma())
	return r
}

// places joins country names to a part of a sentence: "Iran, Russia and Turkey".
func (p page) places(codes []string) string {
	names := make([]string, len(codes))
	for i, c := range codes {
		names[i] = p.Names[c]
	}
	last := len(names) - 1
	if last < 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:last], p.comma()) + p.T.And + names[last]
}

// used are the country names that the script needs, to keep the page small.
func (p page) used(d publish.Dataset) map[string]string {
	m := map[string]string{}
	for _, x := range d.Proxies {
		for _, c := range append([]string{x.Country}, x.ReachableFrom...) {
			if n := p.Names[c]; n != "" {
				m[c] = n
			}
		}
	}
	return m
}

func (p page) comma() string {
	switch p.T.Lang {
	case "fa":
		return "\u060c "
	case "zh-Hans":
		return "\u3001"
	}
	return ", "
}

// number writes a number in the digits of the language.
func (p page) number(n int) string {
	s := strconv.Itoa(n)
	if p.T.Lang != "fa" {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r - '0' + '\u06f0'
		}
		return r
	}, s)
}

// blocks turns the life of 0 to 100 into 1 to 8 blocks.
func blocks(life int) int { return min(8, max(1, (life*8+99)/100)) }

// schema is what search engines read about the list.
func (p page) schema(d publish.Dataset) (template.JS, error) {
	me := map[string]any{"@type": "Person", "@id": "https://teamzakky.com/#zakky", "name": "ZAKKY", "url": "https://teamzakky.com/"}
	file := func(name, kind string) map[string]any {
		return map[string]any{"@type": "DataDownload", "contentUrl": address + name, "encodingFormat": kind}
	}
	return asJS(map[string]any{"@context": "https://schema.org", "@graph": []any{
		map[string]any{"@type": "WebPage", "@id": address + p.T.Path, "url": address + p.T.Path, "name": p.T.Title, "description": p.T.Description, "inLanguage": p.T.Lang, "dateModified": d.GeneratedAtUTC, "author": me, "about": map[string]any{"@id": address + "#list"}},
		map[string]any{"@type": "Dataset", "@id": address + "#list", "name": "MTProto Proxy Pro", "description": p.T.Description, "url": address, "isAccessibleForFree": true, "license": "https://github.com/zakky8/mtproto-proxy-pro/blob/main/LICENSE", "creator": me, "dateModified": d.GeneratedAtUTC,
			"distribution": []any{file("proxies.json", "application/json"), file("all_proxies.txt", "text/plain"), file("censorship_resistant.txt", "text/plain")}},
	}})
}

func asJS(v any) (template.JS, error) { // encoding/json writes <, > and & as \u003c and so on: safe inside a script element
	b, err := json.Marshal(v)
	return template.JS(b), err
}

// fill puts numbers into a text: fill("{n} ms", "n", 40).
func (p page) fill(s string, pairs ...any) string {
	for i := 0; i < len(pairs); i += 2 {
		s = strings.ReplaceAll(s, "{"+pairs[i].(string)+"}", p.number(pairs[i+1].(int)))
	}
	return s
}

func load(name string, v any) error {
	b, err := files.ReadFile(name)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// asset copies a file under a name that changes with its content, so that browsers may keep it.
func asset(dir, name string) (string, error) {
	b, err := files.ReadFile(name)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	ext := filepath.Ext(name)
	out := strings.TrimSuffix(name, ext) + "." + hex.EncodeToString(sum[:4]) + ext
	return out, save(filepath.Join(dir, out), b)
}

func save(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
