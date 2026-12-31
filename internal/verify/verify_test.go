package verify

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/zakky8/mtproto-proxy-pro/internal/model"
)

func TestPublic(t *testing.T) {
	for ip, want := range map[string]bool{
		"8.8.8.8": true, "2a00:1450::1": true, "127.0.0.1": false, "10.1.2.3": false, "192.168.1.1": false, "169.254.169.254": false, "100.64.0.1": false,
		"0.0.0.0": false, "::1": false, "fe80::1": false, "fd00::1": false, "::ffff:127.0.0.1": false, "224.0.0.1": false, "255.255.255.255": false, "203.0.113.7": false,
	} {
		if got := public(net.ParseIP(ip)); got != want {
			t.Errorf("public(%s) = %v", ip, got)
		}
	}
}

func TestSteps(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() { // a server that listens and never answers
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(io.Discard, c) }()
		}
	}()
	free, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := free.Addr().(*net.TCPAddr).Port
	free.Close()

	const secret = "dd0123456789abcdef0123456789abcdef"
	silent := l.Addr().(*net.TCPAddr).Port
	list := []model.Proxy{{Server: "127.0.0.1", Port: silent, Secret: secret}, {Server: "127.0.0.1", Port: closed, Secret: secret}, {Server: "127.0.0.1", Port: silent, Secret: "00"}, {Server: "no-such-name.invalid", Port: 443, Secret: secret}}
	o, calls := Options{Concurrency: 3, Timeout: 2500 * time.Millisecond, AllowLocal: true}, 0
	for i, r := range Round(context.Background(), list, o, nil) {
		if want := []string{StepReply, StepConnect, StepSecret, StepName}[i]; r.Step != want || r.OK() {
			t.Errorf("%d: %q, want %q", i, r.Step, want)
		}
	}
	o.AllowLocal = false
	if r := Round(context.Background(), list[:1], o, func(int) { calls++ }); r[0].Step != StepPrivate || calls != 1 {
		t.Errorf("a private address was contacted: %+v", r)
	}
	if len(Round(context.Background(), nil, o, nil)) != 0 {
		t.Error("an empty list must give an empty result")
	}
}
