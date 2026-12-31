// Package publish writes the tested proxies in every form that people and programs use.
package publish

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zakky8/mtproto-proxy-pro/internal/model"
)

// Dataset is proxies.json. The names of version 1 stay, so that programs which read it go on working.
type Dataset struct {
	GeneratedAtUTC      string         `json:"generated_at_utc"`
	Count               int            `json:"count"`
	CensorshipResistant int            `json:"censorship_resistant"`
	ReachableFrom       map[string]int `json:"reachable_from"` // country -> proxies whose port was open from inside
	Countries           map[string]int `json:"countries"`
	Rounds              int            `json:"rounds"`        // tests that every proxy passed in this run
	Candidates          int            `json:"candidates"`    // proxies that were tested
	Inside              []string       `json:"tested_inside"` // countries in which computers tried the best proxies
	BlockedIn           []string       `json:"blocked_in"`    // countries in which Telegram fails today, by the tests of OONI
	Proxies             []model.Proxy  `json:"proxies"`       // the best chance of a long life first
}

// New sorts the proxies and counts them.
func New(proxies []model.Proxy, generated string, rounds, candidates int) Dataset {
	d := Dataset{GeneratedAtUTC: generated, Count: len(proxies), Rounds: rounds, Candidates: candidates, ReachableFrom: map[string]int{}, Countries: map[string]int{}, Proxies: model.SortByLife(proxies)}
	for _, p := range d.Proxies {
		d.Countries[p.Country]++
		if p.IsCensorshipResistant() {
			d.CensorshipResistant++
		}
		for _, c := range p.ReachableFrom {
			d.ReachableFrom[c]++
		}
	}
	return d
}

// Write puts all files into dir. memory is the file for the next run (package life).
func Write(dir string, d Dataset, memory any) error {
	resistant := slices.DeleteFunc(slices.Clone(d.Proxies), func(p model.Proxy) bool { return !p.IsCensorshipResistant() })
	table := "# ms     country  weeks  link\n"
	for _, p := range model.SortByLatency(d.Proxies) {
		table += fmt.Sprintf("%-8d %-8s %-6d %s\n", p.LatencyMS, p.Country, p.Weeks, p.HTTPSLink())
	}
	files := map[string]string{
		"all_proxies.txt":          links(d.Proxies),
		"censorship_resistant.txt": "# Telegram proxies for countries that block Telegram. The best chance of a long life first.\n" + links(resistant),
		"sorted_by_latency.txt":    table,
	}
	groups := map[string][]model.Proxy{}
	for _, p := range d.Proxies {
		c := p.Country
		if len(c) != 2 || c == "??" {
			c = "XX"
		}
		groups[c] = append(groups[c], p)
	}
	for c, list := range groups {
		files["by_country/"+c+".txt"] = links(list)
	}
	if err := os.RemoveAll(filepath.Join(dir, "by_country")); err != nil {
		return err
	}
	for _, name := range slices.SortedFunc(maps.Keys(files), cmp.Compare[string]) {
		if err := save(filepath.Join(dir, filepath.FromSlash(name)), []byte(files[name])); err != nil {
			return err
		}
	}
	for name, v := range map[string]any{"proxies.json": d, "history.json": memory} {
		data, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if err := save(filepath.Join(dir, name), append(data, '\n')); err != nil {
			return err
		}
	}
	return nil
}

func links(list []model.Proxy) string {
	var b strings.Builder
	for _, p := range list {
		b.WriteString(p.HTTPSLink())
		b.WriteByte('\n')
	}
	return b.String()
}

func save(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
