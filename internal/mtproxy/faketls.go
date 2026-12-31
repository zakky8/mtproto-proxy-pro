package mtproxy

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"time"
)

// A FakeTLS proxy looks like a normal website to everybody who does not know its secret. The proof sits in the
// "random" field of the TLS greeting: it is a fingerprint (HMAC) of the whole greeting, made with the secret.
// The proxy answers with a fingerprint over our greeting and its own answer. Anything else is just the website.

const (
	helloSize  = 517 // the size that browsers use, and the only one that the original proxy accepts
	randomAt   = 11  // record header (5), message header (4), version (2)
	maxRecord  = 16384 + 256
	recCipher  = 0x14
	recMessage = 0x16
	recData    = 0x17
)

var changeCipher = []byte{recCipher, 3, 3, 0, 1, 1}

// clientHello builds the greeting of a current browser for the given website, signed with the secret.
func clientHello(secret Secret, now time.Time) ([]byte, error) {
	noise := make([]byte, 64+3) // session number, key share, and the "grease" that browsers send to keep servers flexible
	if _, err := rand.Read(noise); err != nil {
		return nil, err
	}
	noise[63] &= 0x7f
	grease := func(i int) []byte { g := noise[64+i]&0xf0 | 0x0a; return []byte{g, g} }
	u16 := func(n int) []byte { return []byte{byte(n >> 8), byte(n)} }
	ext := func(kind int, body ...[]byte) []byte {
		b := join(body...)
		return join(u16(kind), u16(len(b)), b)
	}
	name := []byte(secret.Domain)
	exts := join(
		ext(int(binary.BigEndian.Uint16(grease(0)))),
		ext(0x0000, u16(len(name)+3), []byte{0}, u16(len(name)), name), // the website
		ext(0x0017), ext(0xff01, []byte{0}),
		ext(0x000a, u16(8), grease(1), []byte{0x00, 0x1d, 0x00, 0x17, 0x00, 0x18}),
		ext(0x000b, []byte{1, 0}), ext(0x0023),
		ext(0x0010, u16(12), []byte("\x02h2\x08http/1.1")),
		ext(0x0005, []byte{1, 0, 0, 0, 0}),
		ext(0x000d, u16(16), []byte{4, 3, 8, 4, 4, 1, 5, 3, 8, 5, 5, 1, 8, 6, 6, 1}),
		ext(0x0012),
		ext(0x0033, u16(41), grease(1), []byte{0, 1, 0}, []byte{0x00, 0x1d, 0, 32}, noise[32:64]),
		ext(0x002d, []byte{1, 1}),
		ext(0x002b, []byte{6}, grease(2), []byte{3, 4, 3, 3}),
		ext(0x001b, []byte{2, 0, 2}),
		ext(int(binary.BigEndian.Uint16(grease(0)))^0x1010, []byte{0}), // never the same number twice
	)
	suites := join(grease(0), []byte{0x13, 1, 0x13, 2, 0x13, 3, 0xc0, 0x2b, 0xc0, 0x2f, 0xc0, 0x2c, 0xc0, 0x30, 0xcc, 0xa9, 0xcc, 0xa8, 0xc0, 0x13, 0xc0, 0x14, 0, 0x9c, 0, 0x9d, 0, 0x2f, 0, 0x35})
	head := join([]byte{recMessage, 3, 1}, u16(helloSize-5), []byte{1, 0}, u16(helloSize-9), []byte{3, 3}, make([]byte, 32), []byte{32}, noise[:32], u16(len(suites)), suites, []byte{1, 0})
	pad := helloSize - len(head) - 2 - len(exts) - 4
	if pad < 0 {
		return nil, ErrSecret
	}
	exts = join(exts, ext(0x0015, make([]byte, pad)))
	hello := join(head, u16(len(exts)), exts)

	sum := sign(secret.Key, hello)
	for i, b := range binary.LittleEndian.AppendUint32(nil, uint32(now.Unix())) { // the proxy refuses old greetings
		sum[28+i] ^= b
	}
	copy(hello[randomAt:], sum)
	return hello, nil
}

// dialFakeTLS exchanges the greetings and returns the connection for the data that follows.
func dialFakeTLS(conn net.Conn, secret Secret, now time.Time) (*tlsConn, error) {
	hello, err := clientHello(secret, now)
	if err != nil {
		return nil, err
	}
	if _, err := conn.Write(hello); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoReply, err)
	}
	var answer []byte
	for _, want := range []byte{recMessage, recCipher, recData} {
		kind, rec, err := readRecord(conn)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrNoReply, err)
		}
		if kind != want {
			return nil, ErrFront
		}
		answer = append(answer, rec...)
	}
	if len(answer) < randomAt+32 {
		return nil, ErrFront
	}
	got := append([]byte(nil), answer[randomAt:randomAt+32]...)
	clear(answer[randomAt : randomAt+32])
	if !hmac.Equal(got, sign(secret.Key, hello[randomAt:randomAt+32], answer)) {
		return nil, ErrFront
	}
	return &tlsConn{conn: conn}, nil
}

func sign(key []byte, parts ...[]byte) []byte {
	h := hmac.New(sha256.New, key)
	for _, p := range parts {
		h.Write(p)
	}
	return h.Sum(nil)
}

func join(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// readRecord reads one TLS record and returns its kind and all of its bytes, header included.
func readRecord(r io.Reader) (byte, []byte, error) {
	head := make([]byte, 5)
	if _, err := io.ReadFull(r, head); err != nil {
		return 0, nil, err
	}
	n := int(binary.BigEndian.Uint16(head[3:]))
	if head[1] != 3 || n == 0 || n > maxRecord {
		return 0, nil, ErrFront
	}
	rec := append(head, make([]byte, n)...)
	_, err := io.ReadFull(r, rec[5:])
	return head[0], rec, err
}

// tlsConn wraps data into records that look like encrypted web traffic.
type tlsConn struct {
	conn    net.Conn
	started bool
	rest    []byte
}

func (c *tlsConn) Write(p []byte) (int, error) {
	var out []byte
	if !c.started {
		out, c.started = append(out, changeCipher...), true
	}
	for b := p; len(b) > 0; {
		n := min(len(b), 2878) // the piece size of the Telegram apps
		out = append(append(out, recData, 3, 3, byte(n>>8), byte(n)), b[:n]...)
		b = b[n:]
	}
	if _, err := c.conn.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *tlsConn) Read(p []byte) (int, error) {
	for len(c.rest) == 0 {
		kind, rec, err := readRecord(c.conn)
		if err != nil {
			return 0, err
		}
		switch kind {
		case recData:
			c.rest = rec[5:]
		case recCipher:
		default:
			return 0, ErrFront
		}
	}
	n := copy(p, c.rest)
	c.rest = c.rest[n:]
	return n, nil
}
