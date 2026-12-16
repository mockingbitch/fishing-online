package wsapi

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	"github.com/ufj/server/internal/auth"
	"github.com/ufj/server/internal/logging"
	"github.com/ufj/server/internal/metrics"
	"github.com/ufj/server/internal/origin"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/ratelimit"
	"github.com/ufj/server/internal/session"
	"github.com/ufj/server/internal/uuid"
)

// Handler serves GET /ws.
type Handler struct {
	ctx      context.Context // server lifetime; cancelled at shutdown
	cfg      Config
	sessions *session.Manager
	logger   *slog.Logger
	origins  *origin.Policy

	// Handshake buckets per address key and per account.
	ipShakes      *ratelimit.Buckets
	accountShakes *ratelimit.Buckets

	mu      sync.Mutex // guards closing, open, perIP, perAccount, users, minEpoch and wg.Add against Wait
	closing bool
	wg      sync.WaitGroup
	open    int
	perIP   map[string]*ipSlots
	// perAccount counts the registered sockets of each account, joined or
	// not, from register (after the database confirmed the cookie's epoch)
	// to unregister. acquire only reads it, as an early refusal.
	perAccount map[uuid.UUID]int
	// users holds every authenticated connection, joined or not, by
	// account, so a logout can close all of them.
	users map[uuid.UUID]map[*conn]struct{}
	// minEpoch is the lowest session epoch still admitted per account;
	// it only grows.
	minEpoch map[uuid.UUID]int32

	// joinRejected and closed count JoinRejected by reason and closed
	// sockets by close reason; nil (metrics off) ignores writes.
	joinRejected *metrics.CounterVec
	closed       *metrics.CounterVec
}

// maxReasonSeries bounds each reason vec. Both reasons are enums of a
// dozen values; an unknown enum number still lands in "other" past this.
const maxReasonSeries = 32

// registerMetrics exposes the connection gauges and the reason counters.
func (h *Handler) registerMetrics(reg *metrics.Registry) {
	reg.GaugeFunc("ufj_ws_connections", "Open /ws sockets, joined or not.", func() float64 {
		h.mu.Lock()
		defer h.mu.Unlock()
		return float64(h.open)
	})
	maxConns := float64(h.cfg.MaxConnections)
	reg.GaugeFunc("ufj_ws_max_connections", "WS_MAX_CONNECTIONS: past it new sockets get 503.",
		func() float64 { return maxConns })
	h.joinRejected = reg.CounterVec("ufj_ws_join_rejected_total",
		"JoinSession refused, by JoinRejected.Reason (game_data_mismatch after a deploy: stale clients).",
		[]string{"reason"}, maxReasonSeries)
	h.closed = reg.CounterVec("ufj_ws_closed_total",
		"Sockets closed after the upgrade, by close reason (slow_consumer: bandwidth; rate_limited, malformed_message: modified clients; a frame over the size limit, close 1009, counts as gone).",
		[]string{"reason"}, maxReasonSeries)
	// Every known reason starts at 0: a series that appears on its first
	// event hides that event from increase() and rate() (the alerts).
	for n := range ufjv1.JoinRejected_Reason_name {
		h.joinRejected.With(joinRejectedLabel(ufjv1.JoinRejected_Reason(n)))
	}
	for _, r := range session.CloseReasons() {
		h.closed.With(r.String())
	}
}

// joinRejectedLabel is the enum name without REASON_, in lower case:
// REASON_GAME_DATA_MISMATCH is "game_data_mismatch".
func joinRejectedLabel(r ufjv1.JoinRejected_Reason) string {
	return strings.ToLower(strings.TrimPrefix(r.String(), "REASON_"))
}

// ipSlots counts the open sockets of one remote address.
type ipSlots struct {
	total    int
	unjoined int
}

// NewHandler returns the handler. When ctx is cancelled every connection is
// closed with "going away"; call Wait afterwards.
func NewHandler(ctx context.Context, sessions *session.Manager, cfg Config, logger *slog.Logger) *Handler {
	if cfg.MaxUnjoinedPerIP > cfg.MaxConnsPerIP {
		cfg.MaxUnjoinedPerIP = cfg.MaxConnsPerIP
	}
	if cfg.LookupTimeout <= 0 {
		cfg.LookupTimeout = 2 * time.Second
	}
	// Zero values (a Config not built by DefaultConfig) get the defaults:
	// a limit of zero would refuse everything.
	if cfg.MaxConnsPerAccount <= 0 {
		cfg.MaxConnsPerAccount = DefaultMaxConnsPerAccount
	}
	if cfg.HandshakeIPRate <= 0 || cfg.HandshakeIPBurst <= 0 {
		cfg.HandshakeIPRate, cfg.HandshakeIPBurst = DefaultHandshakeIPRate, DefaultHandshakeIPBurst
	}
	if cfg.HandshakeAccountRate <= 0 || cfg.HandshakeAccountBurst <= 0 {
		cfg.HandshakeAccountRate, cfg.HandshakeAccountBurst = DefaultHandshakeAccountRate, DefaultHandshakeAccountBurst
	}
	h := &Handler{
		ctx: ctx, cfg: cfg, sessions: sessions, logger: logger, origins: origin.New(cfg.AllowedOrigins),
		ipShakes:      ratelimit.New(cfg.HandshakeIPRate, cfg.HandshakeIPBurst, maxHandshakeBuckets),
		accountShakes: ratelimit.New(cfg.HandshakeAccountRate, cfg.HandshakeAccountBurst, maxHandshakeBuckets),
		perIP:         make(map[string]*ipSlots), perAccount: make(map[uuid.UUID]int),
		users: make(map[uuid.UUID]map[*conn]struct{}), minEpoch: make(map[uuid.UUID]int32),
	}
	if cfg.Metrics != nil {
		h.registerMetrics(cfg.Metrics)
	}
	return h
}

// Revoke is called after a logout moved the account to epoch: tokens of
// older epochs are refused from now on, and every connection of the account
// (joined or not) is closed with 4005. Implements auth.Revoker.
func (h *Handler) Revoke(userID uuid.UUID, epoch int32) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if epoch > h.minEpoch[userID] {
		h.minEpoch[userID] = epoch
	}
	for c := range h.users[userID] {
		c.peer.Close(session.ReasonLoggedOut)
	}
}

// RaiseMinEpoch raises the lowest epoch admitted for the account without
// closing anything: the account lookup found that a cookie's epoch is no
// longer the account's. Connections of the current epoch are untouched.
// Implements auth.Revoker.
func (h *Handler) RaiseMinEpoch(userID uuid.UUID, epoch int32) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if epoch > h.minEpoch[userID] {
		h.minEpoch[userID] = epoch
	}
}

// MinEpoch is the lowest epoch admitted for the account. Implements
// auth.Revoker.
func (h *Handler) MinEpoch(userID uuid.UUID) int32 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.minEpoch[userID]
}

// register adds an authenticated connection to the registry unless its
// epoch was revoked meanwhile (401) or the account already holds
// MaxConnsPerAccount sockets (429). The account's socket is counted here,
// once the database has confirmed the cookie's epoch, not at acquire: a
// stale cookie whose lookup is still running must not take the owner's
// place. unregister gives it back.
func (h *Handler) register(c *conn) (status int, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c.epoch < h.minEpoch[c.user.ID] {
		return http.StatusUnauthorized, false
	}
	if h.perAccount[c.user.ID] >= h.cfg.MaxConnsPerAccount {
		return http.StatusTooManyRequests, false
	}
	h.perAccount[c.user.ID]++
	set := h.users[c.user.ID]
	if set == nil {
		set = make(map[*conn]struct{})
		h.users[c.user.ID] = set
	}
	set[c] = struct{}{}
	return 0, true
}

func (h *Handler) unregister(c *conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := h.perAccount[c.user.ID] - 1; n > 0 {
		h.perAccount[c.user.ID] = n
	} else {
		delete(h.perAccount, c.user.ID)
	}
	if set := h.users[c.user.ID]; set != nil {
		delete(set, c)
		if len(set) == 0 {
			delete(h.users, c.user.ID)
		}
	}
}

// registered counts the registry entries, for tests.
func (h *Handler) registered() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, set := range h.users {
		n += len(set)
	}
	return n
}

// Wait refuses new connections and blocks until the open ones have ended or
// ctx is done.
func (h *Handler) Wait(ctx context.Context) error {
	h.mu.Lock()
	h.closing = true
	h.mu.Unlock()

	done := make(chan struct{})
	go func() {
		h.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return errors.New("websocket connections did not close in time")
	}
}

// Why acquire refused, for the log.
const (
	limitServer  = "server"
	limitAddress = "address"
	limitAccount = "account"
)

// acquire reserves a slot for a new, not yet joined connection of account
// user from the address behind key. It answers 503 when the server as a
// whole is full or stopping and 429 when this address or this account has
// used up its own allowance.
func (h *Handler) acquire(key string, user uuid.UUID) (status int, limit string, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closing || h.ctx.Err() != nil {
		return http.StatusServiceUnavailable, limitServer, false
	}
	if h.open >= h.cfg.MaxConnections {
		return http.StatusServiceUnavailable, limitServer, false
	}
	// Early refusal only; the account's socket is counted at register.
	if h.perAccount[user] >= h.cfg.MaxConnsPerAccount {
		return http.StatusTooManyRequests, limitAccount, false
	}
	slots := h.perIP[key]
	if slots == nil {
		slots = &ipSlots{}
		h.perIP[key] = slots
	}
	if slots.total >= h.cfg.MaxConnsPerIP || slots.unjoined >= h.cfg.MaxUnjoinedPerIP {
		if slots.total == 0 {
			delete(h.perIP, key)
		}
		return http.StatusTooManyRequests, limitAddress, false
	}
	slots.total++
	slots.unjoined++
	h.open++
	h.wg.Add(1)
	return 0, "", true
}

// markJoined moves a connection out of its address's unjoined allowance.
func (h *Handler) markJoined(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if slots := h.perIP[key]; slots != nil && slots.unjoined > 0 {
		slots.unjoined--
	}
}

func (h *Handler) release(key string, joined bool) {
	h.mu.Lock()
	h.open--
	if slots := h.perIP[key]; slots != nil {
		slots.total--
		if !joined && slots.unjoined > 0 {
			slots.unjoined--
		}
		if slots.total <= 0 {
			delete(h.perIP, key)
		}
	}
	h.mu.Unlock()
	h.wg.Done()
}

// ServeHTTP performs the handshake in the order of section 2.6, with the
// limits of the pre-release security review (S1, S2, S5) in front:
//
//  1. origin;
//  2. cookie signature and expiry, and an epoch not known to be revoked,
//     without the database (401);
//  3. the handshake bucket of the account at the cookie's epoch, then the
//     bucket of the client's address (429). Only requests with a valid
//     signature spend tokens;
//  4. a connection slot: server (503), address (429), and an early
//     check of the account's sockets (429);
//  5. the account and its epoch from the database, within LookupTimeout
//     (503 on a database error, 401 when gone or revoked);
//  6. a peer, then registration under h.mu unless the epoch was revoked
//     in the meantime (401) or the account holds MaxConnsPerAccount
//     sockets (429): the account's socket is counted only here, once the
//     database has confirmed the cookie's epoch;
//  7. the upgrade. Every failure after step 4 gives the slot back.
//
// Every 429 is answered before the upgrade, with Retry-After where a
// bucket knows when it refills. A browser cannot read the status of a
// failed WebSocket handshake: the client sees a failed connection and
// retries with its backoff.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.origins.Allowed(r) {
		h.logger.WarnContext(r.Context(), "websocket origin rejected", "origin", r.Header.Get("Origin"), "remote", r.RemoteAddr)
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return
	}
	accounts := h.cfg.Accounts
	if accounts == nil {
		http.Error(w, "accounts are not available", http.StatusServiceUnavailable)
		return
	}
	cookie, err := r.Cookie(auth.CookieName)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}
	now := time.Now()
	userID, epoch, err := accounts.Verify(cookie.Value, now)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}
	// A cookie this process knows is logged out is refused before it can
	// spend anything: neither the address's nor the account's tokens.
	if epoch < h.MinEpoch(userID) {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}
	client := h.cfg.ClientIP.ClientIP(r)
	key := ipKey(client)
	// The account's bucket comes first and is per cookie epoch: a
	// logged-out cookie the process does not know about (after a restart)
	// spends its own bucket, never the live session's, and once that is
	// empty it no longer spends the address's tokens either.
	if wait, ok := h.accountShakes.Allow(userID.String()+":"+strconv.Itoa(int(epoch)), now); !ok {
		h.logger.WarnContext(r.Context(), "websocket refused: handshake rate of one account", "user_id", userID.String(), "address", key)
		tooMany(w, wait)
		return
	}
	if wait, ok := h.ipShakes.Allow(key, now); !ok {
		h.logger.WarnContext(r.Context(), "websocket refused: handshake rate of one address", "address", key, "remote", r.RemoteAddr)
		tooMany(w, wait)
		return
	}
	status, limit, ok := h.acquire(key, userID)
	if !ok {
		switch limit {
		case limitAddress:
			h.logger.WarnContext(r.Context(), "websocket refused: too many connections from one address", "address", key)
		case limitAccount:
			h.logger.WarnContext(r.Context(), "websocket refused: too many connections of one account", "user_id", userID.String(), "address", key)
		}
		if status == http.StatusTooManyRequests {
			tooMany(w, 0)
			return
		}
		http.Error(w, http.StatusText(status), status)
		return
	}
	connLogger := h.logger.With("remote", r.RemoteAddr, "client", client)
	if id := logging.RequestID(r.Context()); id != "" {
		// The handshake's request id ties the socket's own lines (join
		// rejected, websocket closed) to its "http request" line and to
		// the lines logged with its context (Manager.Join): one key, so
		// one grep finds them all.
		connLogger = connLogger.With("request_id", id)
	}
	c := &conn{h: h, ipKey: key, epoch: epoch, logger: connLogger}
	defer func() { h.release(key, c.joined.Load()) }()

	lookupCtx, cancel := context.WithTimeout(r.Context(), h.cfg.LookupTimeout)
	user, err := accounts.LoadUser(lookupCtx, userID, epoch)
	cancel()
	if err != nil {
		code := http.StatusServiceUnavailable
		if errors.Is(err, auth.ErrRevoked) {
			code = http.StatusUnauthorized
		}
		http.Error(w, http.StatusText(code), code)
		return
	}
	c.user = user
	c.logger = c.logger.With("user_id", user.ID.String())
	c.peer = h.sessions.NewPeer()
	if status, ok := h.register(c); !ok {
		if status == http.StatusTooManyRequests {
			h.logger.WarnContext(r.Context(), "websocket refused: too many connections of one account", "user_id", userID.String(), "address", key)
			tooMany(w, 0)
			return
		}
		http.Error(w, http.StatusText(status), status)
		return
	}
	defer h.unregister(c)

	// Origin was checked above with our own rule; compression stays off
	// (frames are tiny and already binary).
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		// Accept has already written the HTTP error response.
		h.logger.DebugContext(r.Context(), "websocket handshake failed", "err", err, "remote", r.RemoteAddr)
		return
	}
	c.ws = ws
	c.serve(r.Context())
}

// tooMany answers 429, with Retry-After when the wait is known (a bucket);
// a full connection allowance has no known end and sends none.
func tooMany(w http.ResponseWriter, wait time.Duration) {
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(max(int(math.Ceil(wait.Seconds())), 1)))
	}
	http.Error(w, http.StatusText(http.StatusTooManyRequests), http.StatusTooManyRequests)
}

// conn is one WebSocket connection. Two goroutines work on it: the reader
// (the HTTP handler goroutine) and the writer. Only the writer writes to and
// closes the socket.
type conn struct {
	h      *Handler
	ipKey  string
	user   auth.User // the account of the cookie
	epoch  int32     // the cookie's session epoch
	ws     *websocket.Conn
	peer   *session.Peer
	logger *slog.Logger

	joined atomic.Bool
	// lastActive is the unix-nanosecond time of the join or of the last
	// PlayerMove, Ping or fishing message after it. Nothing else counts as activity: an empty
	// or unknown message must not keep a player slot occupied.
	lastActive atomic.Int64
}

func (c *conn) serve(parent context.Context) {
	started := time.Now()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	// CloseNow is a no-op after a close handshake; it guarantees the socket
	// is released on every path.
	defer func() { _ = c.ws.CloseNow() }()

	// Server shutdown closes the peer; the writer turns that into a close
	// frame. Joined peers are also closed by their session.
	stop := context.AfterFunc(c.h.ctx, func() { c.peer.Close(session.ReasonShutdown) })
	defer stop()

	c.ws.SetReadLimit(c.h.cfg.MaxMessageBytes)
	c.lastActive.Store(started.UnixNano())

	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		c.writeLoop(ctx)
	}()

	member, readErr := c.readLoop(ctx)

	// Whatever ended the read loop, the session must learn why and the
	// writer must stop. The first close reason wins: a peer already closed
	// for a rule break, a logout or a replacement keeps that reason, and the
	// session decides from it whether the seat is held (section 7).
	c.peer.Close(session.ReasonGone)
	if member != nil {
		member.Leave(c.peer.Reason())
	}
	<-writerDone

	attrs := []any{"reason", c.peer.Reason().String(), "duration_ms", time.Since(started).Milliseconds()}
	if member != nil {
		attrs = append(attrs, "player_id", member.PlayerID())
	}
	if readErr != nil {
		attrs = append(attrs, "read_err", readErr.Error())
	}
	c.h.closed.With(c.peer.Reason().String()).Inc()
	c.logger.Info("websocket closed", attrs...)
}

// readLoop reads client messages until the connection ends or a rule is
// broken. It returns the session membership, if the client joined, so the
// caller can clean it up, and the read error that ended the loop, if any.
func (c *conn) readLoop(ctx context.Context) (*session.Member, error) {
	limiter := newRateLimiter(c.h.cfg.RatePerSecond, c.h.cfg.RateBurst, time.Now())
	var member *session.Member

	for {
		typ, data, err := c.ws.Read(ctx)
		if err != nil {
			// Covers: client closed, network error, frame over the size
			// limit (the library answers that with close code 1009), and the
			// writer closing the socket.
			return member, err
		}
		now := time.Now()
		if !limiter.allow(now) {
			c.peer.Close(session.ReasonRateLimited)
			return member, nil
		}
		if typ != websocket.MessageBinary {
			c.peer.Close(session.ReasonMalformed)
			return member, nil
		}
		var msg ufjv1.ClientMessage
		if err := proto.Unmarshal(data, &msg); err != nil {
			c.peer.Close(session.ReasonMalformed)
			return member, nil
		}

		switch payload := msg.GetPayload().(type) {
		case *ufjv1.ClientMessage_JoinSession:
			if member != nil {
				continue // already joined: ignored
			}
			j := payload.JoinSession
			m, reason, err := c.h.sessions.Join(ctx, session.JoinRequest{
				ProtocolVersion: j.GetProtocolVersion(),
				ZoneID:          j.GetZoneId(),
				UserID:          c.user.ID,
				DisplayName:     c.user.DisplayName,
				NoTakeover:      j.GetNoTakeover(),
				GameDataSHA256:  j.GetGameDataSha256(),
			}, c.peer)
			if err != nil {
				c.peer.Close(session.ReasonShutdown)
				return nil, nil
			}
			if m == nil {
				c.rejectJoin(reason)
				return nil, nil
			}
			member = m
			c.lastActive.Store(now.UnixNano())
			c.joined.Store(true)
			c.h.markJoined(c.ipKey)

		case *ufjv1.ClientMessage_PlayerMove:
			if member == nil {
				continue // before a successful join: ignored
			}
			c.lastActive.Store(now.UnixNano())
			mv := payload.PlayerMove
			err := member.Move(ctx, session.MoveInput{
				Seq:  mv.GetSeq(),
				DirX: float64(mv.GetDirX()),
				DirZ: float64(mv.GetDirZ()),
				Run:  mv.GetRun(),
				Yaw:  float64(mv.GetYaw()),
			})
			if err != nil {
				return member, nil
			}

		case *ufjv1.ClientMessage_Ping:
			if member == nil {
				continue
			}
			c.lastActive.Store(now.UnixNano())
			if err := member.Ping(ctx, payload.Ping.GetClientTimeMs()); err != nil {
				return member, nil
			}

		case *ufjv1.ClientMessage_CastRequest:
			if member == nil {
				continue
			}
			req := payload.CastRequest
			if !c.fish(ctx, member, now, session.FishCommand{
				Kind:   session.FishCast,
				Yaw:    float64(req.GetYaw()),
				Power:  float64(req.GetPower()),
				Method: req.GetMethod(), // untrusted; the room checks it
				BaitID: req.GetBaitId(), // untrusted; the room checks it
			}) {
				return member, nil
			}

		case *ufjv1.ClientMessage_StrikeRequest:
			if member == nil {
				continue
			}
			if !c.fish(ctx, member, now, session.FishCommand{Kind: session.FishStrike}) {
				return member, nil
			}

		case *ufjv1.ClientMessage_ReelInput:
			if member == nil {
				continue
			}
			in := payload.ReelInput
			if !c.fish(ctx, member, now, session.FishCommand{
				Kind:      session.FishReel,
				Reeling:   in.GetReeling(),
				DragSteps: in.GetDragSteps(),
			}) {
				return member, nil
			}

		case *ufjv1.ClientMessage_RetrieveRequest:
			if member == nil {
				continue
			}
			if !c.fish(ctx, member, now, session.FishCommand{Kind: session.FishRetrieve}) {
				return member, nil
			}

		case *ufjv1.ClientMessage_LeaveSession:
			if member == nil {
				continue
			}
			// Close the peer here, before the caller's cleanup can mark it
			// "gone": the session processes Leave asynchronously.
			c.peer.Close(session.ReasonLeft)
			member.Leave(session.ReasonLeft)
			return member, nil

		default:
			// Empty payload or a message type from a newer protocol: ignored,
			// and deliberately not counted as activity.
		}
	}
}

// fish forwards a decoded fishing message to the session. Like a move or a
// ping it counts as activity for the idle timeout. It reports false when the
// connection should end (session stopped or context cancelled).
func (c *conn) fish(ctx context.Context, member *session.Member, now time.Time, cmd session.FishCommand) bool {
	c.lastActive.Store(now.UnixNano())
	return member.Fish(ctx, cmd) == nil
}

// rejectJoin queues a JoinRejected and marks the peer so the writer flushes
// it and then closes the socket.
func (c *conn) rejectJoin(reason ufjv1.JoinRejected_Reason) {
	frame, err := proto.Marshal(&ufjv1.ServerMessage{Payload: &ufjv1.ServerMessage_JoinRejected{
		JoinRejected: &ufjv1.JoinRejected{Reason: reason},
	}})
	if err != nil {
		c.logger.Error("encode JoinRejected", "err", err)
	} else {
		c.peer.Send(frame)
	}
	c.h.joinRejected.With(joinRejectedLabel(reason)).Inc()
	c.logger.Info("join rejected", "reason", reason.String())
	c.peer.Close(session.ReasonJoinRejected)
}

// writeLoop is the only writer of the socket. It drains the peer queue,
// enforces the join and idle timeouts, and performs the close.
func (c *conn) writeLoop(ctx context.Context) {
	cfg := c.h.cfg
	timer := time.NewTimer(cfg.JoinTimeout)
	defer timer.Stop()

	for {
		select {
		case <-c.peer.Done():
			c.closeSocket(ctx)
			return

		case frame := <-c.peer.Out():
			if !c.write(ctx, frame) {
				return
			}

		case <-timer.C:
			if !c.joined.Load() {
				c.peer.Close(session.ReasonJoinTimeout)
				continue
			}
			idle := time.Since(time.Unix(0, c.lastActive.Load()))
			if idle >= cfg.IdleTimeout {
				c.peer.Close(session.ReasonIdle)
				continue
			}
			timer.Reset(cfg.IdleTimeout - idle)
		}
	}
}

// write sends one frame with the write deadline. On failure the connection
// is dead: the socket is dropped, which also ends the read loop.
func (c *conn) write(ctx context.Context, frame []byte) bool {
	wctx, cancel := context.WithTimeout(ctx, c.h.cfg.WriteTimeout)
	err := c.ws.Write(wctx, websocket.MessageBinary, frame)
	cancel()
	if err != nil {
		c.peer.Close(session.ReasonGone)
		_ = c.ws.CloseNow()
		return false
	}
	return true
}

// closeSocket ends the connection according to why the peer was closed.
func (c *conn) closeSocket(ctx context.Context) {
	reason := c.peer.Reason()
	if reason == session.ReasonJoinRejected {
		// Deliver the JoinRejected that was queued before the close.
		for flushed := false; !flushed; {
			select {
			case frame := <-c.peer.Out():
				if !c.write(ctx, frame) {
					return
				}
			default:
				flushed = true
			}
		}
	}
	code, ok := closeCode(reason)
	if !ok {
		_ = c.ws.CloseNow()
		return
	}
	// Close sends the close frame and waits a bounded time (5 s in the
	// library) for the client's reply. An error only means the client did
	// not complete the handshake; the socket is closed either way.
	if err := c.ws.Close(code, reason.String()); err != nil {
		c.logger.Debug("websocket close handshake", "err", err, "reason", reason.String())
	}
}
