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
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/ufj/server/internal/auth"
	"github.com/ufj/server/internal/clientip"
	"github.com/ufj/server/internal/metrics"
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

	// MaxConnections bounds open sockets, joined or not
	// (WS_MAX_CONNECTIONS).
	MaxConnections int
	// MaxConnsPerIP bounds open sockets from one remote address (see ipKey),
	// so a single host cannot take every slot.
	MaxConnsPerIP int
	// MaxConnsPerAccount bounds open sockets of one account, joined or not
	// (WS_MAX_CONNS_PER_ACCOUNT, default 2: a tab plus the reconnect of a
	// tab whose old socket the server has not noticed dead yet, or a second
	// tab that takes the seat over). The third handshake gets 429 before
	// the upgrade: the account is known from the cookie's signature, so
	// the check needs neither the database nor a socket.
	MaxConnsPerAccount int

	// ClientIP finds the client address behind trusted proxies
	// (TRUSTED_PROXIES); nil uses the TCP peer. The same resolver serves
	// the account endpoints, so both count the same address.
	ClientIP *clientip.Resolver

	// Handshake token buckets, per address (ipKey) and per account at the
	// cookie's session epoch (security review S2, S5; keyed by epoch so a
	// logged-out cookie cannot spend the live session's tokens). Only
	// handshakes with a valid cookie signature spend tokens. A handshake costs an account lookup in
	// the database, so a client that reconnects in a loop is cut here.
	// ASSUMPTION, not measured: the client retries after 0.5, 1, 2, 4,
	// then every 8 s, and once per 20 s while waiting for an update, so a
	// player with two tabs stays far below 0.5 per second per account
	// (burst 10); 2 per second per address (burst 30) leaves room for a
	// household or a school behind one IPv4 address.
	HandshakeIPRate       float64 // WS_HANDSHAKE_IP_RATE_PER_SECOND
	HandshakeIPBurst      int     // WS_HANDSHAKE_IP_BURST
	HandshakeAccountRate  float64 // WS_HANDSHAKE_ACCOUNT_RATE_PER_SECOND
	HandshakeAccountBurst int     // WS_HANDSHAKE_ACCOUNT_BURST
	// MaxUnjoinedPerIP bounds the sockets of one remote address that have
	// not joined a session yet. It is the tighter limit: an unjoined socket
	// costs the server a slot and gives nothing back, and a real client
	// joins within milliseconds of connecting.
	MaxUnjoinedPerIP int

	// Metrics receives ufj_ws_* (docs/design/phase-7-monitoring.md
	// section 2.2). Nil turns them off.
	Metrics *metrics.Registry
}

// Per-address defaults. In development every browser tab reaches the server
// through the Vite proxy and therefore from 127.0.0.1, so the default has to
// leave room for two full lakes of local tabs.
const (
	DefaultMaxConnsPerIP      = 16
	DefaultMaxUnjoinedPerIP   = 8
	DefaultMaxConnections     = 128
	DefaultMaxConnsPerAccount = 2

	DefaultHandshakeIPRate       = 2.0
	DefaultHandshakeIPBurst      = 30
	DefaultHandshakeAccountRate  = 0.5
	DefaultHandshakeAccountBurst = 10
)

// maxHandshakeBuckets bounds the memory of each handshake bucket set; when
// full the bucket used longest ago goes (that key only gets a fresh burst).
const maxHandshakeBuckets = 100_000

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
		MaxConnections:  DefaultMaxConnections,
		LookupTimeout:   2 * time.Second,

		MaxConnsPerIP:      DefaultMaxConnsPerIP,
		MaxUnjoinedPerIP:   DefaultMaxUnjoinedPerIP,
		MaxConnsPerAccount: DefaultMaxConnsPerAccount,

		HandshakeIPRate:       DefaultHandshakeIPRate,
		HandshakeIPBurst:      DefaultHandshakeIPBurst,
		HandshakeAccountRate:  DefaultHandshakeAccountRate,
		HandshakeAccountBurst: DefaultHandshakeAccountBurst,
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

// ipKey reduces a client address ("ip" from clientip, or "ip:port") to the
// key the per-address limits count by: the IPv4 address, or the /48 prefix
// of an IPv6 address, the same unit as the login limits (auth.ipBlock).
// One subscriber can hold a /48 (and routinely a /56 or a /64), so
// counting smaller IPv6 units would let one host spread over many keys.
//
// The address is the TCP peer unless the peer is a trusted proxy
// (TRUSTED_PROXIES, package clientip). X-Forwarded-For from any other peer
// is ignored: any client can write it, and trusting it would let an
// attacker pick a fresh "address" per connection.
func ipKey(addr string) string { return clientip.Block(addr) }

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
