// Package uuid is the 128-bit identifier of accounts, game sessions and
// catch records: random (version 4) values in the canonical text form. It is
// a few lines of code instead of a third-party module, so the server's only
// new dependency in Phase 4 stays golang.org/x/crypto.
package uuid

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
)

// UUID is an RFC 9562 identifier. The zero value is the nil UUID.
type UUID [16]byte

// Nil is the all-zero UUID.
var Nil UUID

// New returns a random version 4 UUID. crypto/rand never fails on the
// platforms Go supports, but the error is passed on rather than hidden.
func New() (UUID, error) {
	var u UUID
	if _, err := rand.Read(u[:]); err != nil {
		return Nil, fmt.Errorf("uuid: read random bytes: %w", err)
	}
	u[6] = u[6]&0x0f | 0x40 // version 4
	u[8] = u[8]&0x3f | 0x80 // RFC 9562 variant
	return u, nil
}

// String returns the canonical form xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx.
func (u UUID) String() string {
	var buf [36]byte
	hex.Encode(buf[0:8], u[0:4])
	buf[8] = '-'
	hex.Encode(buf[9:13], u[4:6])
	buf[13] = '-'
	hex.Encode(buf[14:18], u[6:8])
	buf[18] = '-'
	hex.Encode(buf[19:23], u[8:10])
	buf[23] = '-'
	hex.Encode(buf[24:], u[10:])
	return string(buf[:])
}

var errFormat = errors.New("uuid: want the form xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx")

// Parse reads the canonical form, in either letter case.
func Parse(s string) (UUID, error) {
	var u UUID
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return Nil, errFormat
	}
	parts := [...]struct{ from, to, at int }{{0, 8, 0}, {9, 13, 4}, {14, 18, 6}, {19, 23, 8}, {24, 36, 10}}
	for _, p := range parts {
		if _, err := hex.Decode(u[p.at:], []byte(s[p.from:p.to])); err != nil {
			return Nil, errFormat
		}
	}
	return u, nil
}
