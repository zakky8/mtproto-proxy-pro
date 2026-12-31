// Package life remembers from one weekly run to the next how long a proxy has been working.
//
// The memory is a small file that is published together with the list and read again at the
// start of the next run. So nothing is written to the repository, and nothing gets lost when a
// cache is cleaned up.
package life

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/zakky8/mtproto-proxy-pro/internal/model"
)

const (
	day      = "2006-01-02"
	patience = 15 * 24 * time.Hour // a week in which the program did not run does not end a series
	forget   = 60 * 24 * time.Hour // a proxy that was dead for two months is dropped
	maxSize  = 32 << 20
	tries    = 4
)

var pause = 20 * time.Second // between two tries

// Entry is what we know about one proxy.
type Entry struct {
	Since string `json:"since,omitempty"` // first day of the series in which Telegram answered
	Last  string `json:"last,omitempty"`  // last day on which Telegram answered
	Tests int    `json:"tests"`           // how often we asked Telegram a question through it
	OK    int    `json:"ok"`              // how often the right answer came back
	Ports int    `json:"ports,omitempty"` // runs of version 1, which only looked for an open port
	Open  int    `json:"open,omitempty"`  // the good ones among them
}

// Book is the whole memory. The key is model.Proxy.Key().
type Book struct {
	Updated string           `json:"updated"`
	Proxies map[string]Entry `json:"proxies"`
}

// Load reads the first source that exists: web addresses or files. A source that does not exist is passed over, and
// without any the book is empty. Every other fault is an error: a memory that only cannot be read at the moment must
// not be replaced by an empty one, because all proxies would start again at week zero.
func Load(ctx context.Context, sources ...string) (*Book, string, error) {
	for _, s := range sources {
		if s == "" {
			continue
		}
		data, err := read(ctx, s)
		for try := 1; err != nil && !errors.Is(err, fs.ErrNotExist) && try < tries; try++ {
			select {
			case <-ctx.Done():
				return nil, s, ctx.Err()
			case <-time.After(pause):
			}
			data, err = read(ctx, s)
		}
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, s, err
		}
		b, err := parse(data)
		return b, s, err
	}
	return &Book{Proxies: map[string]Entry{}}, "", nil
}

// Fresh adds the time to an address, which passes some caches on the way. GitHub's own cache ignores it: for a while after a
// publish it can still give out old files. The program therefore compares the days of the list and of its memory.
func Fresh(address string) string { return address + "?" + strconv.FormatInt(time.Now().Unix(), 10) }

func read(ctx context.Context, source string) ([]byte, error) {
	if !strings.HasPrefix(source, "https://") && !strings.HasPrefix(source, "http://") {
		return os.ReadFile(source)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, Fresh(source), nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return io.ReadAll(io.LimitReader(resp.Body, maxSize))
	case http.StatusNotFound:
		return nil, fs.ErrNotExist
	}
	return nil, fmt.Errorf("status %d", resp.StatusCode)
}

// parse also reads the file of version 1, a plain map without the days of the series.
func parse(data []byte) (*Book, error) {
	var b Book
	if err := json.Unmarshal(data, &b); err == nil && b.Proxies != nil {
		return &b, nil
	}
	var old map[string]struct{ Seen, OK int }
	if err := json.Unmarshal(data, &old); err != nil {
		return nil, err
	}
	b.Proxies = make(map[string]Entry, len(old))
	for k, v := range old {
		if v.OK > 0 {
			b.Proxies[k] = Entry{Ports: v.Seen, Open: v.OK}
		}
	}
	return &b, nil
}

// Record adds a run: how often the proxy was tested in it and how often Telegram answered. Only a run without a fault counts for the series.
func (b *Book) Record(key string, tests, ok int, now time.Time) {
	e, known := b.Proxies[key]
	if ok == 0 && !known {
		return // never worked: not worth a line
	}
	e.Tests, e.OK = e.Tests+tests, e.OK+ok
	if ok == tests {
		if last, err := time.Parse(day, e.Last); err != nil || e.Since == "" || now.Sub(last) > patience {
			e.Since = now.Format(day)
		}
		e.Last = now.Format(day)
	} else {
		e.Since = ""
	}
	b.Proxies[key] = e
}

// Working counts the proxies that passed the last run.
func (b *Book) Working() int {
	n := 0
	for _, e := range b.Proxies {
		if e.Last != "" && e.Last == b.Updated {
			n++
		}
	}
	return n
}

// Alive lists the proxies that worked in the last two months. They are tested again even if the public lists have dropped them.
func (b *Book) Alive(now time.Time) []model.Proxy {
	var out []model.Proxy
	for key, e := range b.Proxies {
		if last, err := time.Parse(day, e.Last); err != nil || now.Sub(last) > forget {
			continue
		}
		if p, ok := fromKey(key); ok {
			out = append(out, p)
		}
	}
	return out
}

func fromKey(key string) (model.Proxy, bool) {
	i := strings.LastIndexByte(key, ':')
	if i < 0 {
		return model.Proxy{}, false
	}
	j := strings.LastIndexByte(key[:i], ':')
	if j < 0 {
		return model.Proxy{}, false
	}
	port, err := strconv.Atoi(key[j+1 : i])
	p := model.Proxy{Server: key[:j], Port: port, Secret: key[i+1:], Type: model.ClassifySecret(key[i+1:])}
	return p, err == nil && p.Validate() == nil
}

// Clean drops what is long dead, so that the file stays small.
func (b *Book) Clean(now time.Time) {
	for key, e := range b.Proxies {
		if last, err := time.Parse(day, e.Last); err != nil || now.Sub(last) > forget {
			delete(b.Proxies, key)
		}
	}
	b.Updated = now.Format(day)
}

// Apply writes what we know into the proxy, and its chance of a long life from 0 to 100:
// up to 40 for the weeks of the series, 30 for the share of good tests, 20 for a form that is hard to block, 10 for tests from inside.
func (b *Book) Apply(p *model.Proxy, now time.Time) {
	e := b.Proxies[p.Key()]
	p.AliveSince, p.Tests, p.TestsOK, p.Weeks = e.Since, e.Tests, e.OK, 0
	if since, err := time.Parse(day, e.Since); err == nil {
		p.Weeks = int(now.Sub(since).Hours() / 24 / 7)
	}
	if e.Tests > 0 {
		p.UptimePct = int(math.Round(100 * float64(e.OK) / float64(e.Tests)))
	}
	// An open port says less than an answer: four of the old runs count as one test.
	score := 40*math.Min(float64(p.Weeks), 8)/8 + 30*surely(float64(e.OK)+float64(e.Open)/4, float64(e.Tests)+float64(e.Ports)/4) + 10*math.Min(float64(len(p.ReachableFrom)), 2)/2
	switch {
	case p.FakeTLSDomain() != "" && p.Port == 443:
		score += 20
	case p.FakeTLSDomain() != "":
		score += 12
	case p.Type == model.TypeDD:
		score += 6
	}
	p.Life = int(math.Round(score))
}

// surely is the share that is certain with 95 percent (Wilson). One good test out of one says little, 100 out of 100 says a lot.
func surely(ok, n float64) float64 {
	if n <= 0 {
		return 0
	}
	const z = 1.96
	p := ok / n
	return (p + z*z/(2*n) - z*math.Sqrt(p*(1-p)/n+z*z/(4*n*n))) / (1 + z*z/n)
}
