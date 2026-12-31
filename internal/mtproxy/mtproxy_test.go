package mtproxy

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

const key = "00112233445566778899aabbccddeeff"

var (
	plain = key
	dd    = "dd" + key
	ee    = "ee" + key + hex.EncodeToString([]byte("www.example.com"))
)

// serve starts a server on this computer and gives every connection to f.
func serve(t *testing.T, f func(net.Conn)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _ = c.SetDeadline(time.Now().Add(5 * time.Second)); f(c) }()
		}
	}()
	return l.Addr().String()
}

func check(t *testing.T, addr, secret string) error {
	t.Helper()
	s, err := ParseSecret(secret)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return Check(ctx, c, s)
}

// proxy is the server side of the protocol, written from its description and without the code under test.
type proxy struct {
	secret string
	reply  func(nonce []byte) []byte // nil: a correct answer
	tag    uint32
	sni    string
}

func (p *proxy) handle(c net.Conn) {
	raw, _ := hex.DecodeString(p.secret)
	var rw io.ReadWriter = c
	if raw[0] == 0xee && len(raw) > 17 {
		if rw = p.disguise(c, raw[1:17]); rw == nil {
			return
		}
	}
	if len(raw) > 16 {
		raw = raw[1:17]
	}
	open := make([]byte, 64)
	if _, err := io.ReadFull(rw, open); err != nil {
		return
	}
	back := make([]byte, 48)
	for i := range back {
		back[i] = open[8+47-i]
	}
	in, out := ctr(open[8:40], raw, open[40:56]), ctr(back[:32], raw, back[32:])
	in.XORKeyStream(open, open)
	p.tag = binary.LittleEndian.Uint32(open[56:])
	if p.tag != 0xeeeeeeee && p.tag != 0xdddddddd {
		_, _ = io.Copy(io.Discard, rw) // like the real one: an unknown client is kept waiting
		return
	}
	size := make([]byte, 4)
	if _, err := io.ReadFull(rw, size); err != nil {
		return
	}
	in.XORKeyStream(size, size)
	msg := make([]byte, binary.LittleEndian.Uint32(size))
	if _, err := io.ReadFull(rw, msg); err != nil {
		return
	}
	in.XORKeyStream(msg, msg)
	if binary.LittleEndian.Uint32(msg[20:]) != 0xbe7e8ef1 || binary.LittleEndian.Uint32(msg[16:]) != 20 || msg[8]&3 != 0 {
		return
	}
	make := p.reply
	if make == nil {
		make = answer
	}
	body := make(msg[24:40])
	frame := append(binary.LittleEndian.AppendUint32(nil, uint32(len(body))), body...)
	out.XORKeyStream(frame, frame)
	_, _ = rw.Write(frame[:7]) // in two pieces, as it happens on real networks
	time.Sleep(20 * time.Millisecond)
	_, _ = rw.Write(frame[7:])
	_, _ = io.Copy(io.Discard, rw)
}

func answer(nonce []byte) []byte {
	b := make([]byte, 24)
	binary.LittleEndian.PutUint64(b[8:], uint64(time.Now().Unix())<<32|1)
	binary.LittleEndian.PutUint32(b[16:], 64)
	binary.LittleEndian.PutUint32(b[20:], 0x05162463)
	b = append(append(b, nonce...), bytes.Repeat([]byte{7}, 16)...)
	b = append(b, 8, 1, 2, 3, 4, 5, 6, 7, 8, 0, 0, 0, 0x15, 0xc4, 0xb5, 0x1c, 1, 0, 0, 0)
	return append(b, bytes.Repeat([]byte{9}, 8)...)
}

func ctr(k, secret, iv []byte) cipher.Stream {
	sum := sha256.Sum256(append(append([]byte(nil), k...), secret...))
	b, _ := aes.NewCipher(sum[:])
	return cipher.NewCTR(b, iv)
}

func mac(k []byte, parts ...[]byte) []byte {
	h := hmac.New(sha256.New, k)
	h.Write(bytes.Join(parts, nil))
	return h.Sum(nil)
}

// disguise answers the TLS greeting if it carries the right proof, else it says nothing.
func (p *proxy) disguise(c net.Conn, k []byte) io.ReadWriter {
	hello := make([]byte, 517)
	if _, err := io.ReadFull(c, hello); err != nil || !bytes.Equal(hello[:11], []byte{0x16, 3, 1, 2, 0, 1, 0, 1, 0xfc, 3, 3}) {
		return nil
	}
	p.sni = sniOf(hello)
	random := append([]byte(nil), hello[11:43]...)
	copy(hello[11:43], make([]byte, 32))
	want := mac(k, hello)
	if !bytes.Equal(random[:28], want[:28]) {
		return nil
	}
	var stamp [4]byte
	for i := range stamp {
		stamp[i] = random[28+i] ^ want[28+i]
	}
	if d := time.Now().Unix() - int64(binary.LittleEndian.Uint32(stamp[:])); d < -5 || d > 5 {
		return nil
	}
	server := append([]byte{0x16, 3, 3, 0, 122, 2, 0, 0, 118, 3, 3}, make([]byte, 32)...)
	server = append(append(append(server, 32), hello[44:76]...), 0x13, 1, 0, 0, 46, 0, 0x33, 0, 36, 0, 0x1d, 0, 32)
	server = append(append(server, bytes.Repeat([]byte{5}, 32)...), 0, 0x2b, 0, 2, 3, 4)
	server = append(server, 0x14, 3, 3, 0, 1, 1, 0x17, 3, 3, 3, 0xe8)
	server = append(server, bytes.Repeat([]byte{0xaa}, 1000)...)
	copy(server[11:], mac(k, random, server))
	_, _ = c.Write(server)
	return &records{c: c}
}

// records is a second, simple version of the record layer.
type records struct {
	c   net.Conn
	buf bytes.Buffer
}

func (r *records) Read(p []byte) (int, error) {
	for r.buf.Len() == 0 {
		h := make([]byte, 5)
		if _, err := io.ReadFull(r.c, h); err != nil {
			return 0, err
		}
		b := make([]byte, int(h[3])<<8|int(h[4]))
		if _, err := io.ReadFull(r.c, b); err != nil {
			return 0, err
		}
		if h[0] == 0x17 {
			r.buf.Write(b)
		}
	}
	return r.buf.Read(p)
}

func (r *records) Write(p []byte) (int, error) {
	_, err := r.c.Write(append([]byte{0x17, 3, 3, byte(len(p) >> 8), byte(len(p))}, p...))
	return len(p), err
}

// sniOf lets Go's own TLS server read the greeting. It would refuse a greeting that is not well formed.
func sniOf(hello []byte) (name string) {
	a, b := net.Pipe()
	defer a.Close()
	go func() { _, _ = a.Write(hello); _, _ = io.Copy(io.Discard, a) }()
	_ = b.SetDeadline(time.Now().Add(time.Second))
	_ = tls.Server(b, &tls.Config{GetConfigForClient: func(i *tls.ClientHelloInfo) (*tls.Config, error) {
		name = i.ServerName + " " + strings.Join(i.SupportedProtos, ",")
		return nil, errors.New("seen")
	}}).Handshake()
	b.Close()
	return name
}

func TestWorkingProxies(t *testing.T) {
	for name, c := range map[string]struct {
		secret string
		tag    uint32
	}{"plain": {plain, 0xeeeeeeee}, "padded": {dd, 0xdddddddd}, "disguised": {ee, 0xdddddddd}} {
		t.Run(name, func(t *testing.T) {
			p := &proxy{secret: c.secret}
			addr := serve(t, p.handle)
			for range 25 { // the opening is random, so once is not enough
				if err := check(t, addr, c.secret); err != nil {
					t.Fatal(err)
				}
			}
			if p.tag != c.tag {
				t.Errorf("transport %x, want %x", p.tag, c.tag)
			}
			if c.secret == ee && p.sni != "www.example.com h2,http/1.1" {
				t.Errorf("a TLS server reads %q", p.sni)
			}
		})
	}
}

func TestWrongSecret(t *testing.T) {
	other := "ff" + key[2:]
	for have, ask := range map[string]string{plain: other, dd: "dd" + other, ee: "ee" + other + ee[34:]} {
		if err := check(t, serve(t, (&proxy{secret: have}).handle), ask); err == nil {
			t.Errorf("%s: a wrong secret passed", ask)
		}
	}
}

// The old test took a finished TLS handshake for a working proxy. The website behind the disguise passes that, too.
func TestWebsiteIsNotAProxy(t *testing.T) {
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"www.example.com"}, NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	conf := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: k}}}
	addr := serve(t, func(c net.Conn) { _ = tls.Server(c, conf).Handshake(); _, _ = io.Copy(io.Discard, c) })
	c, err := tls.Dial("tcp", addr, &tls.Config{ServerName: "www.example.com", InsecureSkipVerify: true})
	if err != nil {
		t.Fatalf("the website itself must work: %v", err)
	}
	c.Close()
	if err := check(t, addr, ee); !errors.Is(err, ErrFront) {
		t.Errorf("got %v, want %v", err, ErrFront)
	}
}

func TestSilenceAndNoise(t *testing.T) {
	silent := func(c net.Conn) { _, _ = io.Copy(io.Discard, c) }
	noise := func(c net.Conn) { _, _ = io.CopyN(c, rand.Reader, 4096); _, _ = io.Copy(io.Discard, c) }
	closed := func(net.Conn) {}
	for name, f := range map[string]func(net.Conn){"silent": silent, "noise": noise, "closed": closed} {
		for _, s := range []string{plain, dd, ee} {
			if err := check(t, serve(t, f), s); err == nil {
				t.Errorf("%s server passed with %s", name, s[:4])
			}
		}
	}
}

func TestReplyMustBeOurs(t *testing.T) {
	for name, f := range map[string]func([]byte) []byte{
		"foreign nonce":   func([]byte) []byte { return answer(bytes.Repeat([]byte{1}, 16)) },
		"error number":    func([]byte) []byte { return []byte{0x6c, 0xfe, 0xff, 0xff} },
		"another message": func(n []byte) []byte { b := answer(n); b[20]++; return b },
	} {
		if err := check(t, serve(t, (&proxy{secret: dd, reply: f}).handle), dd); !errors.Is(err, ErrBadReply) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestCancelEndsAtOnce(t *testing.T) {
	addr := serve(t, func(c net.Conn) { _, _ = io.Copy(io.Discard, c) })
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	s, _ := ParseSecret(dd)
	start := time.Now()
	if Check(ctx, c, s) == nil || time.Since(start) > time.Second {
		t.Errorf("a cancelled test took %s", time.Since(start))
	}
}

func TestParseSecret(t *testing.T) {
	for _, bad := range []string{"", "zz", key[:30], "dd" + key[:28], "ee" + key, "ab" + key, "ee" + key + strings.Repeat("61", 200)} {
		if _, err := ParseSecret(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if s, err := ParseSecret(ee + "00"); err != nil || s.Domain != "www.example.com" || !s.Padded {
		t.Errorf("got %+v, %v", s, err)
	}
}
