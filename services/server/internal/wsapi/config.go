// Package wsapi is the realtime endpoint of the server: GET /ws, a WebSocket
// that carries one Protobuf message per binary frame (see
// packages/game-protocol/proto/ufj/v1/game.proto).
//
// Every byte from a client is untrusted. This package enforces the transport
// limits (frame size, message rate, timeouts, origin) and translates frames
// into commands for the session package, which owns all game state.
package wsapi

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/ufj/server/internal/auth"
	"github.com/ufj/server/internal/session"
	"github.com/ufj/server/internal/uuid"
)

// Accounts is what the handshake needs from the account system;
// *auth.Service implements it. Since protocol V2 a player is an account and
// JoinSession carries no name: the identity comes from the session cookie.
type Accounts interface {
	// Verify checks the cookie's signature and expiry, without the database.
	Verify(cookie string, now time.Time) (userID uuid.UUID, epoch int32, err error)
	// LoadUser reads the account and checks the epoch: auth.ErrRevoked
	// (401) or auth.ErrUnavailable (503) on failure.
	LoadUser(ctx context.Context, id uuid.UUID, epoch int32) (auth.User, error)
}

// Config holds the transport limits of the endpoint.
type Config struct {
	// Accounts authenticates handshakes. Nil refuses every handshake with
	// 503: there is no anonymous way in (a server started without a
	// database).
	Accounts Accounts

	// LookupTimeout bounds the account lookup of one handshake (2 s).
	LookupTimeout time.Duration

	// AllowedOrigins lists the browser origins ("scheme://host[:port]",
	// lower case) that may open a socket, besides the server's own origin.
	AllowedOrigins []string

	// MaxMessageBytes is the largest frame a client may send. The biggest
	// legitimate message is a JoinSession with a 20-code-point name and a
	// zone id, well under 200 bytes.
	MaxMessageBytes int64

	// JoinTimeout is how long a connection may stay open without a
	// successful join.
	JoinTimeout time.Duration
	// IdleTimeout closes a joined connection that has sent nothing for this
	// long. A playing client sends a PlayerMove every tick.
	IdleTimeout time.Duration
	// WriteTimeout bounds one frame write to the socket.
	WriteTimeout time.Duration

	// RatePerSecond and RateBurst define a token bucket over all messages a
	// connection sends. A client that exceeds it is disconnected.
	RatePerSecond float64
	RateBurst     int

	// MaxConnections bounds open sockets, joined or not.
	MaxConnections int
	// MaxConnsPerIP bounds open sockets from one remote address (see ipKey),
	// so a single host cannot take every slot.
	MaxConnsPerIP int
	// MaxUnjoinedPerIP bounds the sockets of one remote address that have
	// not joined a session yet. It is the tighter limit: an unjoined socket
	// costs the server a slot and gives nothing back, and a real client
	// joins within milliseconds of connecting.
	MaxUnjoinedPerIP int
}

// Per-address defaults. In development every browser tab reaches the server
// through the Vite proxy and therefore from 127.0.0.1, so the default has to
// leave room for two full lakes of local tabs.
const (
	DefaultMaxConnsPerIP    = 16
	DefaultMaxUnjoinedPerIP = 8
)

// DefaultConfig returns the production limits for a given tick rate. A
// well-behaved client sends one PlayerMove per tick plus an occasional Ping,
// so the sustained allowance is twice the tick rate, and the burst allows
// the backlog of a multi-second network stall to arrive at once.
func DefaultConfig(tickRateHz int, allowedOrigins []string) Config {
	return Config{
		AllowedOrigins:  allowedOrigins,
		MaxMessageBytes: 1024,
		JoinTimeout:     10 * time.Second,
		IdleTimeout:     30 * time.Second,
		WriteTimeout:    5 * time.Second,
		RatePerSecond:   float64(2 * tickRateHz),
		RateBurst:       4 * tickRateHz,
		MaxConnections:  128,
		LookupTimeout:   2 * time.Second,

		MaxConnsPerIP:    DefaultMaxConnsPerIP,
		MaxUnjoinedPerIP: DefaultMaxUnjoinedPerIP,
	}
}

// ParseOrigins parses a comma-separated origin list such as
// "http://localhost:5173,https://play.example.com". Wildcards are not
// supported on purpose.
func ParseOrigins(list string) ([]string, error) {
	var origins []string
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		u, err := url.Parse(item)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || strings.Contains(item, "*") {
			return nil, fmt.Errorf("origin %q must look like http://host[:port] or https://host[:port]", item)
		}
		origins = append(origins, strings.ToLower(u.Scheme+"://"+u.Host))
	}
	return origins, nil
}

// ipKey reduces a TCP remote address to the key the per-address limits count
// by: the IPv4 address, or the /64 prefix of an IPv6 address (one subscriber
// normally controls a whole /64, so counting single IPv6 addresses would
// limit nothing).
//
// The key comes from the TCP peer address only. X-Forwarded-For and similar
// headers are ignored: any client can write them, and trusting them would
// let an attacker pick a fresh "address" per connection. The consequence is
// that behind a reverse proxy every client shares the proxy's address; a
// deployment behind one needs an explicit trusted-proxy setting, which does
// not exist yet.
func ipKey(remoteAddr string) string {
	if ap, err := netip.ParseAddrPort(remoteAddr); err == nil {
		addr := ap.Addr().Unmap().WithZone("")
		if addr.Is4() {
			return addr.String()
		}
		if prefix, err := addr.Prefix(64); err == nil {
			return prefix.String()
		}
	}
	// Not an ip:port (never the case for a TCP listener): count it as is, so
	// unparseable peers still share one bucket instead of escaping the limit.
	return remoteAddr
}

// Close codes sent by the server. 1xxx codes are the standard ones; 4xxx are
// private to this protocol.
const (
	CloseJoinRejected websocket.StatusCode = 4000
	CloseJoinTimeout  websocket.StatusCode = 4001
	CloseSlowConsumer websocket.StatusCode = 4002
	CloseIdleTimeout  websocket.StatusCode = 4003
	CloseReplaced     websocket.StatusCode = 4004
	CloseLoggedOut    websocket.StatusCode = 4005
	CloseSeatReleased websocket.StatusCode = 4006
)

// closeCode maps a peer close reason to a WebSocket close code. The reason's
// String is sent as the close reason text. ok is false when no close frame
// should be sent because the connection is already gone.
func closeCode(reason session.CloseReason) (code websocket.StatusCode, ok bool) {
	switch reason {
	case session.ReasonLeft:
		return websocket.StatusNormalClosure, true
	case session.ReasonShutdown:
		return websocket.StatusGoingAway, true
	case session.ReasonMalformed:
		return websocket.StatusInvalidFramePayloadData, true
	case session.ReasonRateLimited:
		return websocket.StatusPolicyViolation, true
	case session.ReasonJoinRejected:
		return CloseJoinRejected, true
	case session.ReasonJoinTimeout:
		return CloseJoinTimeout, true
	case session.ReasonSlow:
		return CloseSlowConsumer, true
	case session.ReasonIdle:
		return CloseIdleTimeout, true
	case session.ReasonReplaced:
		return CloseReplaced, true
	case session.ReasonLoggedOut:
		return CloseLoggedOut, true
	case session.ReasonSeatReleased:
		return CloseSeatReleased, true
	default:
		return 0, false
	}
}

// rateLimiter is a token bucket. It is used from one goroutine.
type rateLimiter struct {
	rate   float64 // tokens per second
	burst  float64
	tokens float64
	last   time.Time
}

func newRateLimiter(rate float64, burst int, now time.Time) *rateLimiter {
	return &rateLimiter{rate: rate, burst: float64(burst), tokens: float64(burst), last: now}
}

// allow takes one token and reports whether there was one.
func (l *rateLimiter) allow(now time.Time) bool {
	if elapsed := now.Sub(l.last).Seconds(); elapsed > 0 {
		l.tokens += elapsed * l.rate
		if l.tokens > l.burst {
			l.tokens = l.burst
		}
		l.last = now
	}
	if l.tokens < 1 {
		return false
	}
	l.tokens--
	return true
}
