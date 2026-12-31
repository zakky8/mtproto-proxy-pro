// Package mtproxy speaks the client side of Telegram's MTProxy protocol, just far
// enough to prove that a proxy works.
//
// It connects the way a Telegram app does, asks a Telegram server for the first step
// of a key exchange (req_pq_multi) and checks that the answer (resPQ) carries our own
// random number. An open port, a wrong secret, or the website that a FakeTLS proxy hides
// behind cannot pass. Only a server that imitates Telegram on purpose could.
//
// No account, no key and no user data are involved: the question is the same for everyone.
package mtproxy

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

// Transport tags: how the messages are framed after the handshake.
const (
	tagIntermediate = 0xeeeeeeee // plain secrets
	tagPadded       = 0xdddddddd // dd and ee secrets: every message gets a random tail
)

// Constructor numbers of the only two messages we use.
const (
	reqPQMulti = 0xbe7e8ef1
	resPQ      = 0x05162463
)

// defaultDC is the Telegram data centre that we ask for. Every MTProxy can reach all of them.
const defaultDC = 2

// Errors tell at which step a proxy failed.
var (
	ErrSecret   = errors.New("secret has an unknown form")
	ErrFront    = errors.New("the TLS answer does not prove the secret: only the disguise website answered")
	ErrNoReply  = errors.New("no reply from Telegram")
	ErrBadReply = errors.New("the reply is not from Telegram")
)

// Secret is a decoded proxy secret.
type Secret struct {
	Key    []byte // always 16 bytes
	Padded bool   // dd or ee
	Domain string // ee only: the website the proxy pretends to be
}

// ParseSecret decodes a secret in hex form: 32 characters, "dd" plus 32, or "ee" plus 32 plus the domain.
func ParseSecret(s string) (Secret, error) {
	b, err := hex.DecodeString(s)
	if err != nil {
		return Secret{}, ErrSecret
	}
	switch {
	case len(b) == 16:
		return Secret{Key: b}, nil
	case len(b) == 17 && b[0] == 0xdd:
		return Secret{Key: b[1:], Padded: true}, nil
	case len(b) > 17 && b[0] == 0xee:
		domain := string(bytes.TrimRight(b[17:], "\x00"))
		if len(domain) < 3 || len(domain) > 182 { // longer names do not fit into the fixed size of the greeting
			return Secret{}, ErrSecret
		}
		return Secret{Key: b[1:17], Padded: true, Domain: domain}, nil
	}
	return Secret{}, ErrSecret
}

// Check runs the whole test on an open connection. It returns nil only if Telegram answered.
func Check(ctx context.Context, conn net.Conn, secret Secret) error {
	if d, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(d); err != nil {
			return err
		}
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) }) // a cancelled test ends at once
	defer stop()

	var rw io.ReadWriter = conn
	if secret.Domain != "" {
		t, err := dialFakeTLS(conn, secret, time.Now())
		if err != nil {
			return err
		}
		rw = t
	}

	hello, enc, dec, err := obfuscate(secret, defaultDC)
	if err != nil {
		return err
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	frame, err := frameFor(secret, request(nonce, time.Now()))
	if err != nil {
		return err
	}
	enc.XORKeyStream(frame, frame)
	if _, err := rw.Write(append(hello, frame...)); err != nil {
		return fmt.Errorf("%w: %v", ErrNoReply, err)
	}
	return readReply(rw, dec, nonce)
}

// obfuscate builds the 64 bytes that open the connection, and the two key streams that follow from them.
func obfuscate(secret Secret, dc int16) (hello []byte, enc, dec cipher.Stream, err error) {
	seed := make([]byte, 64)
	for {
		if _, err = rand.Read(seed); err != nil {
			return nil, nil, nil, err
		}
		if usable(seed) {
			break
		}
	}
	tag := uint32(tagIntermediate)
	if secret.Padded {
		tag = tagPadded
	}
	binary.LittleEndian.PutUint32(seed[56:], tag)
	binary.LittleEndian.PutUint16(seed[60:], uint16(dc))

	back := make([]byte, 48) // the key of the way back is made from the same bytes in reverse order
	for i := range back {
		back[i] = seed[55-i]
	}
	if enc, err = stream(seed[8:40], secret.Key, seed[40:56]); err != nil {
		return nil, nil, nil, err
	}
	if dec, err = stream(back[:32], secret.Key, back[32:48]); err != nil {
		return nil, nil, nil, err
	}
	sealed := make([]byte, 64)
	enc.XORKeyStream(sealed, seed)
	return append(append([]byte(nil), seed[:56]...), sealed[56:]...), enc, dec, nil
}

// usable rejects openings that a proxy would take for another protocol.
func usable(seed []byte) bool {
	if seed[0] == 0xef || binary.LittleEndian.Uint32(seed[4:]) == 0 {
		return false
	}
	switch string(seed[:4]) {
	case "HEAD", "POST", "GET ", "OPTI", "\x16\x03\x01\x02", "\xdd\xdd\xdd\xdd", "\xee\xee\xee\xee":
		return false
	}
	return true
}

func stream(key, secret, iv []byte) (cipher.Stream, error) {
	h := sha256.New()
	h.Write(key)
	h.Write(secret)
	block, err := aes.NewCipher(h.Sum(nil))
	if err != nil {
		return nil, err
	}
	return cipher.NewCTR(block, iv), nil
}

// request is an unencrypted Telegram message: no key yet (8 zero bytes), a time based number, the length, req_pq_multi.
func request(nonce []byte, now time.Time) []byte {
	m := make([]byte, 40)
	binary.LittleEndian.PutUint64(m[8:], uint64(now.Unix())<<32|uint64(now.Nanosecond())&^3) // must be divisible by 4
	binary.LittleEndian.PutUint32(m[16:], 20)
	binary.LittleEndian.PutUint32(m[20:], reqPQMulti)
	copy(m[24:], nonce)
	return m
}

func frameFor(secret Secret, msg []byte) ([]byte, error) {
	pad := 0
	if secret.Padded {
		var b [1]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, err
		}
		pad = int(b[0] & 15)
	}
	f := make([]byte, 4+len(msg)+pad)
	binary.LittleEndian.PutUint32(f, uint32(len(msg)+pad))
	copy(f[4:], msg)
	_, err := rand.Read(f[4+len(msg):])
	return f, err
}

func readReply(r io.Reader, dec cipher.Stream, nonce []byte) error {
	head := make([]byte, 4)
	if _, err := io.ReadFull(r, head); err != nil {
		return fmt.Errorf("%w: %v", ErrNoReply, err)
	}
	dec.XORKeyStream(head, head)
	n := binary.LittleEndian.Uint32(head) &^ (1 << 31)
	if n < 40 || n > 4096 { // 4 bytes would be an error number, everything else is noise
		return ErrBadReply
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return fmt.Errorf("%w: %v", ErrNoReply, err)
	}
	dec.XORKeyStream(body, body)
	if binary.LittleEndian.Uint64(body) != 0 || binary.LittleEndian.Uint32(body[20:]) != resPQ || !bytes.Equal(body[24:40], nonce) {
		return ErrBadReply
	}
	return nil
}
