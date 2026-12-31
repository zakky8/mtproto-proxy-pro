// Package verify tests proxies: it connects to each one and asks Telegram a question through it (package mtproxy).
package verify

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zakky8/mtproto-proxy-pro/internal/model"
	"github.com/zakky8/mtproto-proxy-pro/internal/mtproxy"
)

// Steps say how far a proxy got. Only the last one counts as working.
const (
	StepSecret  = "bad secret"
	StepName    = "name not found"
	StepPrivate = "not a public address"
	StepConnect = "port closed"
	StepFront   = "only the disguise answers"
	StepReply   = "no reply from Telegram"
	StepOK      = "Telegram answered"
)

// Result is the outcome of one test.
type Result struct {
	Step      string
	ConnectMS int    // time to open the connection
	ReplyMS   int    // time until the answer of Telegram was complete
	IP        net.IP // for the country
}

// OK reports whether Telegram answered through the proxy.
func (r Result) OK() bool { return r.Step == StepOK }

// Options of a round.
type Options struct {
	Concurrency int
	Timeout     time.Duration // for one proxy, all steps together
	AllowLocal  bool          // tests only: also addresses of this computer
}

// Round tests every proxy once. The results have the order of the input.
func Round(ctx context.Context, proxies []model.Proxy, o Options, progress func(done int)) []Result {
	results, jobs := make([]Result, len(proxies)), make(chan int)
	var done atomic.Int64
	var wg sync.WaitGroup
	for range min(max(o.Concurrency, 1), max(len(proxies), 1)) {
		wg.Go(func() {
			for i := range jobs {
				results[i] = One(ctx, proxies[i], o)
				if n := int(done.Add(1)); progress != nil {
					progress(n)
				}
			}
		})
	}
	for i := range proxies {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return results
}

// One tests a single proxy.
func One(ctx context.Context, p model.Proxy, o Options) Result {
	secret, err := mtproxy.ParseSecret(p.Secret)
	if err != nil {
		return Result{Step: StepSecret}
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	ip := resolve(ctx, p.Server)
	if ip == nil {
		return Result{Step: StepName}
	}
	if !o.AllowLocal && !public(ip) {
		return Result{Step: StepPrivate}
	}
	start := time.Now()
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), strconv.Itoa(p.Port)))
	if err != nil {
		return Result{Step: StepConnect, IP: ip}
	}
	defer conn.Close()
	r := Result{Step: StepOK, IP: ip, ConnectMS: int(time.Since(start).Milliseconds())}
	if err := mtproxy.Check(ctx, conn, secret); errors.Is(err, mtproxy.ErrFront) {
		r.Step = StepFront
	} else if err != nil {
		r.Step = StepReply
	}
	r.ReplyMS = int(time.Since(start).Milliseconds())
	return r
}

func resolve(ctx context.Context, host string) net.IP {
	if ip := net.ParseIP(host); ip != nil {
		return ip
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil
	}
	for _, ip := range ips { // the country list knows IPv4 only
		if ip.To4() != nil {
			return ip
		}
	}
	return ips[0]
}

var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("2001:db8::/32"),
}

// public keeps a poisoned list from sending us to the network of the machine that runs the test.
func public(ip net.IP) bool {
	a, ok := netip.AddrFromSlice(ip)
	if a = a.Unmap(); !ok || !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	for _, p := range special {
		if p.Contains(a) {
			return false
		}
	}
	return true
}
