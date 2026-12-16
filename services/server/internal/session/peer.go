package session

import "sync"

// CloseReason says why a peer was closed. The transport maps it to a
// WebSocket close code.
type CloseReason int

const (
	// ReasonNone means the peer is still open.
	ReasonNone CloseReason = iota
	// ReasonLeft: the client sent LeaveSession.
	ReasonLeft
	// ReasonGone: the connection ended or failed on the transport side.
	ReasonGone
	// ReasonSlow: the outbound queue was full; the client is not reading
	// fast enough.
	ReasonSlow
	// ReasonShutdown: the server is stopping.
	ReasonShutdown
	// ReasonJoinRejected: a JoinRejected was queued; flush it, then close.
	ReasonJoinRejected
	// ReasonJoinTimeout: no successful join within the allowed time.
	ReasonJoinTimeout
	// ReasonIdle: no message from the client for too long.
	ReasonIdle
	// ReasonRateLimited: the client sent messages faster than allowed.
	ReasonRateLimited
	// ReasonMalformed: a frame was not a valid ClientMessage.
	ReasonMalformed
	// ReasonReplaced: the same account joined on another connection and
	// took the seat over.
	ReasonReplaced
	// ReasonLoggedOut: the account logged out; every connection of it ends.
	ReasonLoggedOut
	// ReasonSeatReleased: the seat held for a hidden or lost player expired.
	ReasonSeatReleased
)

func (r CloseReason) String() string {
	switch r {
	case ReasonNone:
		return "none"
	case ReasonLeft:
		return "left"
	case ReasonGone:
		return "gone"
	case ReasonSlow:
		return "slow_consumer"
	case ReasonShutdown:
		return "server_shutdown"
	case ReasonJoinRejected:
		return "join_rejected"
	case ReasonJoinTimeout:
		return "join_timeout"
	case ReasonIdle:
		return "idle_timeout"
	case ReasonRateLimited:
		return "rate_limited"
	case ReasonMalformed:
		return "malformed_message"
	case ReasonReplaced:
		return "replaced"
	case ReasonLoggedOut:
		return "logged_out"
	case ReasonSeatReleased:
		return "seat_released"
	default:
		return "unknown"
	}
}

// CloseReasons returns every reason a closed peer can have: all but
// ReasonNone, in order. The metrics create one series per reason at
// startup.
func CloseReasons() []CloseReason {
	var out []CloseReason
	for r := ReasonLeft; r.String() != "unknown"; r++ {
		out = append(out, r)
	}
	return out
}

// Peer is the outbound side of one connection: a bounded queue of encoded
// frames plus a close signal. The session goroutine and the connection's
// reader put frames in; the connection's writer takes them out.
//
// Send never blocks. That is the property that keeps a slow client from
// stalling a tick.
type Peer struct {
	out  chan []byte
	done chan struct{}

	once   sync.Once
	reason CloseReason // written once inside once.Do, read after done is closed
}

// NewPeer returns a peer whose queue holds queueLen frames.
func NewPeer(queueLen int) *Peer {
	return &Peer{out: make(chan []byte, queueLen), done: make(chan struct{})}
}

// Send queues one frame. It reports false when the queue is full or the peer
// is closed; the frame is then dropped. The frame must not be modified after
// the call: broadcast frames are shared between peers.
func (p *Peer) Send(frame []byte) bool {
	select {
	case <-p.done:
		return false
	default:
	}
	select {
	case p.out <- frame:
		return true
	default:
		return false
	}
}

// Close marks the peer closed. Only the first call sets the reason.
func (p *Peer) Close(reason CloseReason) {
	p.once.Do(func() {
		p.reason = reason
		close(p.done)
	})
}

// Out is the queue the writer drains.
func (p *Peer) Out() <-chan []byte { return p.out }

// Done is closed when the peer is closed.
func (p *Peer) Done() <-chan struct{} { return p.done }

// Reason returns why the peer was closed, or ReasonNone while it is open.
func (p *Peer) Reason() CloseReason {
	select {
	case <-p.done:
		return p.reason
	default:
		return ReasonNone
	}
}
