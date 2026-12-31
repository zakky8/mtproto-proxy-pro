// Command tgproxy builds the list of Telegram proxies and its website.
//
//	tgproxy                 collect, test in three rounds, write everything into public/
//	tgproxy -page-only      keep the published list, write only the website again
//
// A proxy gets onto the list only if Telegram answered through it in every round.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zakky8/mtproto-proxy-pro/internal/blocked"
	"github.com/zakky8/mtproto-proxy-pro/internal/geo"
	"github.com/zakky8/mtproto-proxy-pro/internal/life"
	"github.com/zakky8/mtproto-proxy-pro/internal/model"
	"github.com/zakky8/mtproto-proxy-pro/internal/publish"
	"github.com/zakky8/mtproto-proxy-pro/internal/reach"
	"github.com/zakky8/mtproto-proxy-pro/internal/site"
	"github.com/zakky8/mtproto-proxy-pro/internal/source"
	"github.com/zakky8/mtproto-proxy-pro/internal/verify"
)

// Live is the published site. The list and the memory of the last run are read from there.
var Live = site.Address()

type config struct {
	sources, out, geo, memory, list string
	pageOnly                        bool
	rounds, reach, limit, min       int
	gap                             time.Duration
	verify                          verify.Options
}

func main() {
	var c config
	flag.StringVar(&c.sources, "sources", "sources.txt", "file with the addresses of public proxy lists")
	flag.StringVar(&c.out, "out", "public", "folder for the finished site")
	flag.StringVar(&c.geo, "geo", "data/dbip-country-ipv4.csv", "table of countries, downloaded if it is missing")
	flag.StringVar(&c.memory, "memory", Live+"history.json,.state/history.json", "where to look for the memory of earlier runs, first match wins")
	flag.StringVar(&c.list, "list", Live+"proxies.json", "the finished list for -page-only, an address or a file")
	flag.BoolVar(&c.pageOnly, "page-only", false, "take the published list and only write the website again")
	flag.IntVar(&c.rounds, "rounds", 3, "how often every proxy must pass")
	flag.DurationVar(&c.gap, "gap", 5*time.Minute, "pause between two rounds")
	flag.IntVar(&c.reach, "reach", 40, "how many proxies are also tested from inside countries that block Telegram (0 = none), about 17 seconds each")
	flag.IntVar(&c.limit, "limit", 0, "test only so many candidates (0 = all)")
	flag.IntVar(&c.min, "min", 20, "fewer working proxies than this, or than a third of the last run, look like a fault: stop, and keep the published list")
	flag.IntVar(&c.verify.Concurrency, "concurrency", 200, "tests at the same time")
	flag.DurationVar(&c.verify.Timeout, "timeout", 10*time.Second, "time for one test")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	run := build
	if c.pageOnly {
		run = pageOnly
	}
	if err := run(ctx, c); err != nil {
		log.Fatalf("tgproxy: %v", err)
	}
}

func build(ctx context.Context, c config) error {
	now := time.Now().UTC()
	book, from, err := life.Load(ctx, strings.Split(c.memory, ",")...)
	if err != nil {
		return fmt.Errorf("the memory of the earlier runs cannot be read: %s: %w", from, err)
	}
	if book.Updated == "" { // right only as long as no list of this version is online
		var d publish.Dataset
		data, err := fetch(ctx, c.list)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err == nil && json.Unmarshal(data, &d) == nil && d.Rounds > 0 {
			return fmt.Errorf("the list of %s is online, but its memory is missing: please try again in an hour", d.GeneratedAtUTC)
		}
	}
	log.Printf("memory: %d proxies from %s", len(book.Proxies), or(from, "nowhere, this is the first run"))

	sources, err := source.Load(c.sources)
	if err != nil {
		return err
	}
	list := collect(ctx, sources, c.limit, book, now)
	if len(list) == 0 {
		return fmt.Errorf("no candidates")
	}
	countries, err := geo.Load(ctx, c.geo)
	if err != nil {
		log.Printf("countries: %v (going on without)", err)
	}

	// The slow test from inside other countries runs while the rounds wait for each other.
	var inside chan reach.Inside
	alive, candidates := list, len(list)
	least := max(1, c.min)
	if c.limit == 0 {
		least = max(least, book.Working()/3)
	}
	tests, passed, twins := map[string]int{}, map[string]int{}, map[string]string{}
	for round := 1; round <= c.rounds; round++ {
		if round > 1 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.gap):
			}
		}
		results := verify.Round(ctx, alive, c.verify, nil)
		summary(round, alive, results)
		var next []model.Proxy
		for i, r := range results {
			p := alive[i]
			tests[p.Key()]++
			if !r.OK() {
				continue
			}
			passed[p.Key()]++
			if round == 1 {
				p.LatencyMS, p.ReplyMS, p.Country, p.IP = r.ConnectMS, r.ReplyMS, countries.LookupIP(r.IP), r.IP.String()
			}
			p.LatencyMS, p.ReplyMS = min(p.LatencyMS, r.ConnectMS), min(p.ReplyMS, r.ReplyMS) // the best of all rounds
			next = append(next, p)
		}
		if len(next) < least {
			return fmt.Errorf("only %d proxies left after round %d, expected at least %d", len(next), round, least)
		}
		if alive = next; round == 1 {
			alive, twins = unique(next, book, now)
			candidates -= len(next) - len(alive)
			log.Printf("%d of them are the same proxy under another name", len(next)-len(alive))
		}
		if round == 1 && c.reach > 0 {
			inside = make(chan reach.Inside, 1)
			go func(targets []reach.Target) { inside <- reach.Countries(ctx, targets, log.Printf) }(best(alive, book, now, c.reach))
		}
	}
	for _, p := range list {
		k := p.Key()
		if kept, ok := twins[k]; ok { // the same proxy: it shares the result of the entry that went on
			k = kept
		}
		book.Record(p.Key(), tests[k], passed[k], now)
	}
	var reached reach.Inside
	if inside != nil {
		reached = <-inside
	}
	for i := range alive {
		p := &alive[i]
		p.Status, p.LastChecked, p.ReachableFrom, p.Link = model.StatusOK, now.Format(time.RFC3339), reached.Open[place(*p)], p.HTTPSLink()
		book.Apply(p, now)
	}
	book.Clean(now)

	d := publish.New(alive, now.Format(time.RFC3339), c.rounds, candidates)
	d.Inside = reached.Asked
	if d.BlockedIn, err = blocked.Countries(ctx, now); err != nil {
		log.Printf("OONI: %v (going on with the last known list)", err)
		d.BlockedIn = blocked.Fallback
	}
	if err := publish.Write(c.out, d, book); err != nil {
		return err
	}
	log.Printf("published %d of %d, %d for blocked countries, from inside %v: %v, Telegram is blocked in %v", d.Count, candidates, d.CensorshipResistant, d.Inside, d.ReachableFrom, d.BlockedIn)
	return site.Write(c.out, d)
}

// collect joins the public lists with the proxies that worked in the last weeks.
func collect(ctx context.Context, sources []string, limit int, book *life.Book, now time.Time) []model.Proxy {
	list, results := source.Collect(ctx, sources)
	for _, r := range results {
		if r.Err != nil {
			log.Printf("source failed: %s: %v", r.URL, r.Err)
		} else {
			log.Printf("%5d  %s", r.Count, r.URL)
		}
	}
	seen := map[string]bool{}
	for _, p := range list {
		seen[p.Key()] = true
	}
	for _, p := range book.Alive(now) {
		if !seen[p.Key()] {
			seen[p.Key()], list = true, append(list, p)
		}
	}
	slices.SortFunc(list, func(a, b model.Proxy) int { return strings.Compare(a.Key(), b.Key()) })
	if limit > 0 && limit < len(list) { // every n-th, so that a short test sees all kinds
		step, some := len(list)/limit, []model.Proxy(nil)
		for i := 0; i < len(list) && len(some) < limit; i += step {
			some = append(some, list[i])
		}
		list = some
	}
	log.Printf("%d candidates", len(list))
	return list
}

// best picks the proxies for the slow test from inside. In turn it takes one that is hard to recognise, and one that
// stands in such a country itself, because those can often be reached there. The longest living come first.
func best(list []model.Proxy, book *life.Book, now time.Time, n int) []reach.Target {
	list = slices.Clone(list)
	for i := range list {
		book.Apply(&list[i], now)
	}
	var disguised, local []model.Proxy
	for _, p := range model.SortByLife(list) {
		if p.FakeTLSDomain() != "" {
			disguised = append(disguised, p)
		} else if reach.DefaultNodes[p.Country] != nil {
			local = append(local, p)
		}
	}
	var out []reach.Target
	seen := map[string]bool{}
	for i := range max(len(disguised), len(local)) {
		for _, l := range [][]model.Proxy{disguised, local} {
			if i < len(l) && len(out) < n && !seen[place(l[i])] { // several proxies can share one door
				seen[place(l[i])] = true
				out = append(out, reach.Target{Key: place(l[i]), IP: l[i].IP, Port: l[i].Port})
			}
		}
	}
	return out
}

// unique keeps one entry for each proxy. The public lists carry many proxies several times: under several names of the
// same server, or with several disguises for the same key. The entry with the best chance of a long life stays.
func unique(list []model.Proxy, book *life.Book, now time.Time) ([]model.Proxy, map[string]string) {
	list = slices.Clone(list)
	for i := range list {
		book.Apply(&list[i], now)
	}
	var out []model.Proxy
	kept, twins := map[string]string{}, map[string]string{} // twins: dropped entry -> the one that stays
	for _, p := range model.SortByLife(list) {
		k := place(p) + " " + p.PlainKey()
		if first, ok := kept[k]; ok {
			twins[p.Key()] = first
			continue
		}
		kept[k], out = p.Key(), append(out, p)
	}
	return out, twins
}

func place(p model.Proxy) string { return net.JoinHostPort(p.IP, strconv.Itoa(p.Port)) }

func summary(round int, list []model.Proxy, results []verify.Result) {
	kinds, total := map[string]map[string]int{}, map[string]int{}
	for i, r := range results {
		if kinds[r.Step] == nil {
			kinds[r.Step] = map[string]int{}
		}
		kinds[r.Step][list[i].Type]++
		total[list[i].Type]++
	}
	log.Printf("round %d: %d tested %v", round, len(list), total)
	for _, s := range []string{verify.StepOK, verify.StepReply, verify.StepFront, verify.StepConnect, verify.StepName, verify.StepPrivate, verify.StepSecret} {
		if kinds[s] != nil {
			log.Printf("   %-28s %v", s, kinds[s])
		}
	}
}

// pageOnly copies the published files and writes the website around them. It takes seconds, not minutes.
func pageOnly(ctx context.Context, c config) error {
	var d publish.Dataset
	data, err := fetch(ctx, c.list)
	if errors.Is(err, fs.ErrNotExist) {
		log.Print("there is no published list yet: testing everything")
		return build(ctx, c)
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return err
	}
	if d.Rounds == 0 {
		log.Print("the published list comes from version 1, which only looked for open ports: testing everything")
		return build(ctx, c)
	}
	book, from, err := life.Load(ctx, strings.Split(c.memory, ",")...)
	if err != nil {
		return fmt.Errorf("the memory of the earlier runs cannot be read: %s: %w", from, err)
	}
	if day := d.GeneratedAtUTC[:min(10, len(d.GeneratedAtUTC))]; book.Updated != day && (book.Updated != "" || strings.HasPrefix(c.list, "https://")) { // only a local file may come without a memory
		return fmt.Errorf("the published list is of %s, but its memory is of %q: one of them comes from an old cache, please try again in an hour", day, book.Updated)
	}
	if err := publish.Write(c.out, d, book); err != nil {
		return err
	}
	log.Printf("kept the list of %s with %d proxies", d.GeneratedAtUTC, d.Count)
	return site.Write(c.out, d)
}

func fetch(ctx context.Context, source string) ([]byte, error) {
	if !strings.HasPrefix(source, "https://") {
		return os.ReadFile(source)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, life.Fresh(source), nil)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fs.ErrNotExist
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: status %d", source, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 32<<20))
}

func or(s, other string) string {
	if s == "" {
		return other
	}
	return s
}
