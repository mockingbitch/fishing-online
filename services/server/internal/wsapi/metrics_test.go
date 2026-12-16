package wsapi

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ufj/server/internal/metrics"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/session"
)

// eventuallyScrape waits until every wanted line is in the scrape: the
// server counts a close a moment after the client sees it.
func eventuallyScrape(t *testing.T, reg *metrics.Registry, want ...string) string {
	t.Helper()
	deadline := time.Now().Add(waitFor)
	for {
		var b strings.Builder
		if err := reg.WriteText(&b); err != nil {
			t.Fatal(err)
		}
		out := b.String()
		missing := ""
		for _, w := range want {
			if !strings.Contains(out, "\n"+w+"\n") {
				missing = w
				break
			}
		}
		if missing == "" {
			return out
		}
		if time.Now().After(deadline) {
			t.Fatalf("missing %q in\n%s", missing, out)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestWSMetrics(t *testing.T) {
	reg := metrics.NewRegistry()
	s := newTestServer(t, nil, func(c *Config) { c.Metrics = reg })
	// Every reason exists at 0 before its first event, so increase() in
	// the alerts sees that event.
	initial := []string{"ufj_ws_connections 0", "ufj_ws_max_connections " + itoa(DefaultMaxConnections)}
	for _, reason := range []string{"unspecified", "session_full", "protocol_version", "unknown_zone",
		"invalid_name", "already_playing", "game_data_mismatch"} {
		initial = append(initial, `ufj_ws_join_rejected_total{reason="`+reason+`"} 0`)
	}
	for _, reason := range []string{"left", "gone", "slow_consumer", "server_shutdown", "join_rejected", "join_timeout",
		"idle_timeout", "rate_limited", "malformed_message", "replaced", "logged_out", "seat_released"} {
		initial = append(initial, `ufj_ws_closed_total{reason="`+reason+`"} 0`)
	}
	out := eventuallyScrape(t, reg, initial...)
	if strings.Contains(out, `reason="unknown"`) || strings.Contains(out, `reason="none"`) || strings.Contains(out, `reason="other"`) {
		t.Errorf("unexpected preset reason:\n%s", out)
	}

	// Wrong game data: game_data_mismatch, then the socket closes as
	// join_rejected.
	bad := s.dial()
	bad.send(joinSessionMsg(session.CurrentProtocolVersion, strings.Repeat("0", 64), lakeID, false))
	if r := bad.recv().GetJoinRejected().GetReason(); r != ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH {
		t.Fatalf("reason %v", r)
	}
	bad.expectClose(CloseJoinRejected)
	eventuallyScrape(t, reg,
		`ufj_ws_join_rejected_total{reason="game_data_mismatch"} 1`,
		`ufj_ws_closed_total{reason="join_rejected"} 1`)

	// Fill the lake: open sockets show, and one more is session_full.
	for i := 0; i < s.zone.MaxPlayers; i++ {
		s.dial().join()
	}
	eventuallyScrape(t, reg, "ufj_ws_connections "+itoa(s.zone.MaxPlayers))
	late := s.dial()
	late.send(late.joinMsg())
	if r := late.recv().GetJoinRejected().GetReason(); r != ufjv1.JoinRejected_REASON_SESSION_FULL {
		t.Fatalf("reason %v", r)
	}
	late.expectClose(CloseJoinRejected)
	out = eventuallyScrape(t, reg,
		`ufj_ws_join_rejected_total{reason="session_full"} 1`,
		`ufj_ws_join_rejected_total{reason="game_data_mismatch"} 1`,
		`ufj_ws_closed_total{reason="join_rejected"} 2`,
		"ufj_ws_connections "+itoa(s.zone.MaxPlayers))
	// No user, IP or origin ever becomes a label.
	for _, forbidden := range []string{"127.0.0.1", "tester", "localhost", "user"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("%q in the metrics:\n%s", forbidden, out)
		}
	}
}

func TestJoinRejectedLabel(t *testing.T) {
	for r, want := range map[ufjv1.JoinRejected_Reason]string{
		ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH: "game_data_mismatch",
		ufjv1.JoinRejected_REASON_SESSION_FULL:       "session_full",
		ufjv1.JoinRejected_REASON_PROTOCOL_VERSION:   "protocol_version",
		ufjv1.JoinRejected_REASON_ALREADY_PLAYING:    "already_playing",
		ufjv1.JoinRejected_Reason(99):                "99",
	} {
		if got := joinRejectedLabel(r); got != want {
			t.Errorf("%v: %q, want %q", r, got, want)
		}
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
