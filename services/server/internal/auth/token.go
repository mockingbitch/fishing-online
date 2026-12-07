package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"strings"
	"time"

	"github.com/ufj/server/internal/uuid"
)

// Session cookie (section 2.5).
const (
	CookieName = "ufj_session"
	// TokenTTL is the absolute lifetime of a session token and its cookie.
	TokenTTL = 30 * 24 * time.Hour
	// MinTokenKeyBytes is the shortest AUTH_TOKEN_KEY accepted.
	MinTokenKeyBytes = 32

	tokenVersion  = "v1"
	tokenContext  = "ufj-session-v1"
	payloadLen    = 16 + 4 + 8
	maxCookieSize = 256
)

var b64url = base64.RawURLEncoding

// signToken returns v1.<b64url(userID | epoch u32 | expUnix u64)>.<b64url(mac)>.
func signToken(key []byte, userID uuid.UUID, epoch int32, exp time.Time) string {
	var payload [payloadLen]byte
	copy(payload[:16], userID[:])
	binary.BigEndian.PutUint32(payload[16:20], uint32(epoch))
	binary.BigEndian.PutUint64(payload[20:28], uint64(exp.Unix()))
	return tokenVersion + "." + b64url.EncodeToString(payload[:]) + "." + b64url.EncodeToString(tokenMAC(key, payload[:]))
}

func tokenMAC(key, payload []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(tokenContext))
	m.Write(payload)
	return m.Sum(nil)
}

// parseToken checks the signature (hmac.Equal) and the expiry.
func parseToken(key []byte, token string, now time.Time) (uuid.UUID, int32, error) {
	if len(token) > maxCookieSize {
		return uuid.Nil, 0, ErrInvalidToken
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != tokenVersion {
		return uuid.Nil, 0, ErrInvalidToken
	}
	payload, err := b64url.DecodeString(parts[1])
	if err != nil || len(payload) != payloadLen {
		return uuid.Nil, 0, ErrInvalidToken
	}
	mac, err := b64url.DecodeString(parts[2])
	if err != nil || !hmac.Equal(mac, tokenMAC(key, payload)) {
		return uuid.Nil, 0, ErrInvalidToken
	}
	var id uuid.UUID
	copy(id[:], payload[:16])
	epoch := binary.BigEndian.Uint32(payload[16:20])
	exp := binary.BigEndian.Uint64(payload[20:28])
	if epoch > 1<<31-1 || exp > 1<<62 || !now.Before(time.Unix(int64(exp), 0)) {
		return uuid.Nil, 0, ErrInvalidToken
	}
	return id, int32(epoch), nil
}
