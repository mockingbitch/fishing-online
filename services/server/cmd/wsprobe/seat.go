package main

// Phase 4 scenarios: accounts, two players, and the seat of an account
// across lost, hidden, replaced and resumed connections
// (docs/design/phase-4-multiplayer.md sections 2, 4 and 7).

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
)

// event is a message one client received, with its arrival time.
type event struct {
	at  time.Time
	msg *ufjv1.ServerMessage
}

// watcher reads everything a client receives in the background.
type watcher struct {
	mu     sync.Mutex
	events []event
	closed string
	done   chan struct{}
}

func watch(ctx context.Context, c *client) *watcher {
	w := &watcher{done: make(chan struct{})}
	go func() {
		defer close(w.done)
		for {
			msg, err := c.recv(ctx)
			if err != nil {
				var ce websocket.CloseError
				w.mu.Lock()
				if errors.As(err, &ce) {
					w.closed = fmt.Sprintf("close code %d reason %q", ce.Code, ce.Reason)
				} else {
					w.closed = "no close frame: " + err.Error()
				}
				w.mu.Unlock()
				return
			}
			w.mu.Lock()
			w.events = append(w.events, event{at: time.Now(), msg: msg})
			w.mu.Unlock()
		}
	}()
	return w
}

// waitFor returns the first event since index from that satisfies pick,
// polling until timeout.
func (w *watcher) waitFor(from int, timeout time.Duration, pick func(*ufjv1.ServerMessage) bool) (event, int, bool) {
	deadline := time.Now().Add(timeout)
	for {
		w.mu.Lock()
		for i := from; i < len(w.events); i++ {
			if pick(w.events[i].msg) {
				e := w.events[i]
				w.mu.Unlock()
				return e, i, true
			}
		}
		n := len(w.events)
		w.mu.Unlock()
		if time.Now().After(deadline) {
			return event{}, n, false
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (w *watcher) len() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.events)
}

func (w *watcher) since(from int) []event {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]event(nil), w.events[from:]...)
}

func (w *watcher) closeReason(timeout time.Duration) string {
	select {
	case <-w.done:
	case <-time.After(timeout):
		return "still open"
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.closed
}

func awayOf(id uint32) func(*ufjv1.ServerMessage) bool {
	return func(m *ufjv1.ServerMessage) bool {
		st := state(m.GetSnapshot(), id)
		return st != nil && st.GetAway()
	}
}

func presentOf(id uint32) func(*ufjv1.ServerMessage) bool {
	return func(m *ufjv1.ServerMessage) bool {
		st := state(m.GetSnapshot(), id)
		return st != nil && !st.GetAway()
	}
}

// joinAccount dials account n and joins.
func joinAccount(ctx context.Context, n int, noTakeover bool) (*client, *ufjv1.ServerMessage, error) {
	c, err := dialAccount(ctx, n)
	if err != nil {
		return nil, nil, err
	}
	msg, err := c.joinWith(ctx, noTakeover)
	if err != nil {
		return nil, nil, err
	}
	return c, msg, nil
}

// moving sends one standing-still PlayerMove per tick until the returned
// stop is called.
func moving(ctx context.Context, c *client) (stop func()) {
	mctx, cancel := context.WithCancel(ctx)
	go sendInputs(mctx, c, 0, 0, false)
	return cancel
}

func check(ok bool, format string, args ...any) error {
	if ok {
		fmt.Printf("  ok    "+format+"\n", args...)
		return nil
	}
	fmt.Printf("  FAIL  "+format+"\n", args...)
	return fmt.Errorf("check failed: "+format, args...)
}

func authScenario(ctx context.Context) error {
	n := maxProbeAccounts - 1
	user := probeName(n)
	if _, err := cookieFor(ctx, n); err != nil { // exists from here on
		return err
	}
	forget(n)
	var errs []error
	add := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	status, body, _, err := apiCall(ctx, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": user, "password": *password + "x"}, "")
	if err != nil {
		return err
	}
	add(check(status == 401, "wrong password: HTTP %d %s", status, strings.TrimSpace(string(body))))
	status2, body2, _, _ := apiCall(ctx, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "nobody_here", "password": *password}, "")
	add(check(status2 == 401 && string(body2) == string(body), "unknown name: HTTP %d, same body as a wrong password: %v", status2, string(body2) == string(body)))

	status, body, c, err := apiCall(ctx, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": user, "password": *password}, "")
	if err != nil {
		return err
	}
	add(check(status == 200 && c != nil && c.HttpOnly && c.MaxAge == 2592000, "login: HTTP %d %s, cookie HttpOnly=%v Max-Age=%d SameSite=%v Secure=%v",
		status, strings.TrimSpace(string(body)), c != nil && c.HttpOnly, maxAge(c), sameSite(c), c != nil && c.Secure))
	if c == nil {
		return errors.Join(errs...)
	}
	cookie := c.Value
	status, body, _, _ = apiCall(ctx, http.MethodGet, "/api/v1/auth/me", nil, cookie)
	add(check(status == 200 && !strings.Contains(string(body), user), "GET /me: HTTP %d %s (no login name in it)", status, strings.TrimSpace(string(body))))
	status, body, _, _ = apiCall(ctx, http.MethodGet, "/api/v1/me/catches?limit=5", nil, cookie)
	add(check(status == 200, "GET /me/catches?limit=5: HTTP %d %.200s", status, strings.TrimSpace(string(body))))

	unjoined, err := dialCookie(ctx, n, cookie)
	if err != nil {
		return err
	}
	add(check(true, "WebSocket with the cookie: HTTP 101 (not joined)"))
	w := watch(ctx, unjoined)

	status, _, cleared, _ := apiCall(ctx, http.MethodPost, "/api/v1/auth/logout", map[string]string{}, cookie)
	add(check(status == 204 && cleared != nil && cleared.MaxAge < 0, "logout: HTTP %d, cookie cleared (Max-Age=0): %v", status, cleared != nil && cleared.MaxAge < 0))
	add(check(strings.Contains(w.closeReason(5*time.Second), "4005"), "the unjoined socket of the account: %s", w.closeReason(time.Second)))
	status, _, cleared, _ = apiCall(ctx, http.MethodPost, "/api/v1/auth/logout", map[string]string{}, cookie)
	add(check(status == 401 && cleared != nil, "logout again with the old cookie: HTTP %d (cookie cleared anyway: %v)", status, cleared != nil))
	status, _, _, _ = apiCall(ctx, http.MethodGet, "/api/v1/auth/me", nil, cookie)
	add(check(status == 401, "GET /me with the old cookie: HTTP %d", status))
	status, _, _, _ = apiCall(ctx, http.MethodGet, "/api/v1/me/catches", nil, cookie)
	add(check(status == 401, "GET /me/catches with the old cookie: HTTP %d", status))
	_, err = dialCookie(ctx, n, cookie)
	add(check(err != nil && strings.Contains(err.Error(), "401"), "WebSocket with the old cookie: %v", err))
	_, resp, err := websocket.Dial(ctx, *url, nil)
	add(check(err != nil && resp != nil && resp.StatusCode == 401, "WebSocket without a cookie: HTTP %d", statusOf(resp)))
	if _, err := cookieFor(ctx, n); err != nil {
		return err
	}
	add(check(true, "log in again: ok"))
	return errors.Join(errs...)
}

func maxAge(c *http.Cookie) int {
	if c == nil {
		return 0
	}
	return c.MaxAge
}

func sameSite(c *http.Cookie) http.SameSite {
	if c == nil {
		return 0
	}
	return c.SameSite
}

func statusOf(r *http.Response) int {
	if r == nil {
		return 0
	}
	return r.StatusCode
}

func twoScenario(ctx context.Context) error {
	a, err := mustJoin(ctx, "A")
	if err != nil {
		return err
	}
	wa := watch(ctx, a)
	b, err := mustJoin(ctx, "B")
	if err != nil {
		return err
	}
	wb := watch(ctx, b)
	ida, idb := a.welcome.GetPlayerId(), b.welcome.GetPlayerId()
	var errs []error
	add := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	nameOf := func(w *ufjv1.Welcome, id uint32) string {
		for _, p := range w.GetPlayers() {
			if p.GetPlayerId() == id {
				return p.GetDisplayName()
			}
		}
		return ""
	}
	add(check(nameOf(b.welcome, ida) != "", "B's Welcome lists A as %q", nameOf(b.welcome, ida)))
	e, _, ok := wa.waitFor(0, 2*time.Second, func(m *ufjv1.ServerMessage) bool { return m.GetPlayerJoined().GetPlayer().GetPlayerId() == idb })
	add(check(ok, "A got PlayerJoined for B (%q)", e.msg.GetPlayerJoined().GetPlayer().GetDisplayName()))

	// A walks toward the lake for two seconds; B sees it move.
	mark := wb.len()
	walk, stop := context.WithTimeout(ctx, 2*time.Second)
	sendInputs(walk, a, 0, 1, false)
	stop()
	stopA := moving(ctx, a)
	defer stopA()
	time.Sleep(300 * time.Millisecond)
	evs := wb.since(mark)
	var first, last *ufjv1.PlayerState
	for _, ev := range evs {
		if st := state(ev.msg.GetSnapshot(), ida); st != nil {
			if first == nil {
				first = st
			}
			last = st
		}
	}
	moved := first != nil && last != nil && (first.GetX() != last.GetX() || first.GetZ() != last.GetZ())
	add(check(moved, "B saw A move from (%.2f, %.2f) to (%.2f, %.2f)", first.GetX(), first.GetZ(), last.GetX(), last.GetZ()))

	// A casts; B sees A's float; A retrieves; B sees the result.
	mark = wb.len()
	if err := a.send(ctx, &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_CastRequest{CastRequest: &ufjv1.CastRequest{Yaw: 0, Power: 0.5}}}); err != nil {
		return err
	}
	e, _, ok = wb.waitFor(mark, 3*time.Second, func(m *ufjv1.ServerMessage) bool {
		return fishingEntry(m.GetSnapshot(), ida).GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_WAITING
	})
	fs := fishingEntry(e.msg.GetSnapshot(), ida)
	add(check(ok, "B sees A's float on the water at (%.1f, %.1f)", fs.GetFloatX(), fs.GetFloatZ()))
	if err := a.send(ctx, &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_RetrieveRequest{RetrieveRequest: &ufjv1.RetrieveRequest{}}}); err != nil {
		return err
	}
	e, _, ok = wb.waitFor(mark, 3*time.Second, func(m *ufjv1.ServerMessage) bool { return m.GetFishingResult().GetPlayerId() == ida })
	add(check(ok && e.msg.GetFishingResult().GetOutcome() == ufjv1.FishingResult_OUTCOME_RETRIEVED, "B got A's result %v", e.msg.GetFishingResult().GetOutcome()))
	return errors.Join(errs...)
}

func resumeScenario(ctx context.Context) error {
	watcherC, err := mustJoin(ctx, "Watcher")
	if err != nil {
		return err
	}
	w := watch(ctx, watcherC)
	defer moving(ctx, watcherC)()
	a, err := mustJoin(ctx, "Dropper")
	if err != nil {
		return err
	}
	id := a.welcome.GetPlayerId()
	stop := moving(ctx, a)
	go func() {
		for {
			if _, err := a.recv(ctx); err != nil {
				return
			}
		}
	}()
	time.Sleep(time.Second)
	var errs []error
	add := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	stop()
	mark := w.len()
	dropped := time.Now()
	_ = a.ws.CloseNow() // the TCP connection ends without a close frame
	e, _, ok := w.waitFor(mark, 5*time.Second, awayOf(id))
	add(check(ok, "watcher sees player %d away %.2f s after the drop", id, e.at.Sub(dropped).Seconds()))
	time.Sleep(2 * time.Second)

	back, msg, err := joinAccount(ctx, a.account, true)
	if err != nil {
		return err
	}
	wel := msg.GetWelcome()
	add(check(wel != nil && wel.GetResumed() && wel.GetPlayerId() == id, "reconnect with no_takeover after %.1f s: resumed=%v player %d (was %d)",
		time.Since(dropped).Seconds(), wel.GetResumed(), wel.GetPlayerId(), id))
	if wel == nil {
		return errors.Join(errs...)
	}
	back.welcome = wel
	stop = moving(ctx, back)
	defer stop()
	go func() {
		for {
			if _, err := back.recv(ctx); err != nil {
				return
			}
		}
	}()
	mark2 := w.len()
	_, _, ok = w.waitFor(mark2, 3*time.Second, presentOf(id))
	add(check(ok, "watcher sees the player back (away cleared)"))
	announced := false
	for _, ev := range w.since(mark) {
		if ev.msg.GetPlayerLeft().GetPlayerId() == id && ev.msg.GetPlayerLeft() != nil || ev.msg.GetPlayerJoined().GetPlayer().GetPlayerId() == id {
			announced = true
		}
	}
	add(check(!announced, "no PlayerLeft or PlayerJoined for the resume"))
	return errors.Join(errs...)
}

// hookFish casts and strikes until c has a fish on. It returns with the
// fight running; c's messages are read by w.
func hookFish(ctx context.Context, c *client, w *watcher) error {
	id := c.welcome.GetPlayerId()
	for try := 1; try <= 10; try++ {
		mark := w.len()
		if err := c.send(ctx, &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_CastRequest{CastRequest: &ufjv1.CastRequest{Yaw: 0, Power: 0.5}}}); err != nil {
			return err
		}
		fmt.Printf("  cast %d, waiting for a bite...\n", try)
		struck := false
		for i := mark; ; {
			e, at, ok := w.waitFor(i, 5*time.Minute, func(m *ufjv1.ServerMessage) bool {
				return m.GetSnapshot() != nil || m.GetFishingResult().GetPlayerId() == id || m.GetCastRejected() != nil
			})
			if !ok {
				return errors.New("no bite within 5 minutes")
			}
			i = at + 1
			if rej := e.msg.GetCastRejected(); rej != nil {
				time.Sleep(200 * time.Millisecond)
				break
			}
			if r := e.msg.GetFishingResult(); r != nil {
				fmt.Printf("  cast %d ended: %v\n", try, r.GetOutcome())
				time.Sleep(time.Second)
				break
			}
			fs := fishingEntry(e.msg.GetSnapshot(), id)
			switch fs.GetPhase() {
			case ufjv1.FishingPhase_FISHING_PHASE_BITING:
				if ok, _ := shouldStrike(fs); ok && !struck {
					struck = true
					if err := c.send(ctx, &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_StrikeRequest{StrikeRequest: &ufjv1.StrikeRequest{}}}); err != nil {
						return err
					}
				}
			case ufjv1.FishingPhase_FISHING_PHASE_FIGHTING:
				return nil
			}
		}
	}
	return errors.New("no fish hooked in 10 casts")
}

func abandonScenario(ctx context.Context) error {
	watcherC, err := mustJoin(ctx, "Watcher")
	if err != nil {
		return err
	}
	w := watch(ctx, watcherC)
	// A watcher is a player too: one that sends nothing for 5 s is lost
	// and loses its seat 20 s later, like any other.
	defer moving(ctx, watcherC)()
	a, err := mustJoin(ctx, "Angler")
	if err != nil {
		return err
	}
	id := a.welcome.GetPlayerId()
	wa := watch(ctx, a)
	stop := moving(ctx, a)
	if err := hookFish(ctx, a, wa); err != nil {
		return err
	}
	// Reel for a second so the fight is really running, then drop.
	_ = sendReel(ctx, a, true, 0)
	time.Sleep(time.Second)
	stop()
	mark := w.len()
	dropped := time.Now()
	_ = a.ws.CloseNow()
	fmt.Printf("  fish on; connection dropped mid-fight at %s\n", dropped.Format("15:04:05.000"))
	var errs []error
	add := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	// The fight is frozen while the seat is held: the watcher sees the same
	// tension and line every tick.
	time.Sleep(2 * time.Second)
	var tensions, lines = map[float32]bool{}, map[float32]bool{}
	frozenFrom := w.len()
	time.Sleep(3 * time.Second)
	for _, ev := range w.since(frozenFrom) {
		if fs := fishingEntry(ev.msg.GetSnapshot(), id); fs != nil {
			tensions[fs.GetTensionN()] = true
			lines[fs.GetLineOutM()] = true
		}
	}
	add(check(len(tensions) == 1 && len(lines) == 1, "fight frozen while away: %d distinct tensions, %d line lengths over 3 s", len(tensions), len(lines)))

	e, _, ok := w.waitFor(mark, 40*time.Second, func(m *ufjv1.ServerMessage) bool { return m.GetFishingResult().GetPlayerId() == id })
	r := e.msg.GetFishingResult()
	add(check(ok && r.GetOutcome() == ufjv1.FishingResult_OUTCOME_ABANDONED && r.GetSpeciesId() != "" && r.GetWeightG() == 0,
		"watcher got %v species=%q weight_g=%d %.1f s after the drop", r.GetOutcome(), r.GetSpeciesId(), r.GetWeightG(), e.at.Sub(dropped).Seconds()))
	e2, _, ok := w.waitFor(mark, 5*time.Second, func(m *ufjv1.ServerMessage) bool {
		return m.GetPlayerLeft() != nil && m.GetPlayerLeft().GetPlayerId() == id
	})
	add(check(ok && !e2.at.Before(e.at), "then PlayerLeft %.1f s after the drop", e2.at.Sub(dropped).Seconds()))
	// Coming back now is a new seat at a spawn point.
	back, msg, err := joinAccount(ctx, a.account, true)
	if err != nil {
		return err
	}
	defer back.ws.CloseNow()
	wel := msg.GetWelcome()
	add(check(wel != nil && !wel.GetResumed() && wel.GetPlayerId() != id, "joining again: resumed=%v, new player id %d (was %d)", wel.GetResumed(), wel.GetPlayerId(), id))
	return errors.Join(errs...)
}

func dupScenario(ctx context.Context) error {
	first, err := mustJoin(ctx, "Tab1")
	if err != nil {
		return err
	}
	id := first.welcome.GetPlayerId()
	w1 := watch(ctx, first)
	stop := moving(ctx, first)
	time.Sleep(500 * time.Millisecond)
	var errs []error
	add := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	auto, msg, err := joinAccount(ctx, first.account, true)
	if err != nil {
		return err
	}
	add(check(msg.GetJoinRejected().GetReason() == ufjv1.JoinRejected_REASON_ALREADY_PLAYING,
		"automatic reconnect (no_takeover) while tab 1 plays: %v; %s", msg.GetJoinRejected().GetReason(), closeOf(ctx, auto)))
	second, msg, err := joinAccount(ctx, first.account, false)
	if err != nil {
		return err
	}
	stop()
	wel := msg.GetWelcome()
	add(check(wel != nil && wel.GetResumed() && wel.GetPlayerId() == id, "second tab (no_takeover=false): resumed=%v player %d (was %d)", wel.GetResumed(), wel.GetPlayerId(), id))
	add(check(strings.Contains(w1.closeReason(5*time.Second), "4004"), "first tab: %s", w1.closeReason(time.Second)))
	_ = second.ws.CloseNow()
	return errors.Join(errs...)
}

func silentScenario(ctx context.Context) error {
	a, err := mustJoin(ctx, "Silent")
	if err != nil {
		return err
	}
	id := a.welcome.GetPlayerId()
	wa := watch(ctx, a) // keeps reading: the socket stays healthy
	stop := moving(ctx, a)
	time.Sleep(time.Second)
	stop() // the network "dies" one way: nothing reaches the server
	silentAt := time.Now()
	var errs []error
	add := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	early, msg, err := joinAccount(ctx, a.account, true)
	if err != nil {
		return err
	}
	add(check(msg.GetJoinRejected().GetReason() == ufjv1.JoinRejected_REASON_ALREADY_PLAYING, "reconnect at once: %v (the seat was played moments ago)", msg.GetJoinRejected().GetReason()))
	_ = early.ws.CloseNow()
	time.Sleep(3500*time.Millisecond - time.Since(silentAt))
	back, msg, err := joinAccount(ctx, a.account, true)
	if err != nil {
		return err
	}
	defer back.ws.CloseNow()
	wel := msg.GetWelcome()
	add(check(wel != nil && wel.GetResumed() && wel.GetPlayerId() == id, "reconnect (no_takeover) %.1f s into the silence: resumed=%v player %d (was %d)",
		time.Since(silentAt).Seconds(), wel.GetResumed(), wel.GetPlayerId(), id))
	add(check(strings.Contains(wa.closeReason(5*time.Second), "4004"), "the silent connection: %s", wa.closeReason(time.Second)))
	return errors.Join(errs...)
}

func hiddenScenario(ctx context.Context) error {
	watcherC, err := mustJoin(ctx, "Watcher")
	if err != nil {
		return err
	}
	w := watch(ctx, watcherC)
	keepWatcher := moving(ctx, watcherC)
	defer keepWatcher()
	a, err := mustJoin(ctx, "Hidden")
	if err != nil {
		return err
	}
	id := a.welcome.GetPlayerId()
	wa := watch(ctx, a)
	stop := moving(ctx, a)
	time.Sleep(time.Second)
	stop()
	hiddenAt := time.Now()
	var errs []error
	add := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	// Tab hidden: a Ping a second (setInterval keeps running), no moves.
	pctx, stopPing := context.WithCancel(ctx)
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-pctx.Done():
				return
			case <-t.C:
				_ = a.send(ctx, &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_Ping{Ping: &ufjv1.Ping{ClientTimeMs: uint64(time.Now().UnixMilli())}}})
			}
		}
	}()
	mark := w.len()
	e, _, ok := w.waitFor(mark, 6*time.Second, awayOf(id))
	add(check(ok, "watcher sees the hidden player away %.1f s after the last move", e.at.Sub(hiddenAt).Seconds()))
	if *duration >= 301*time.Second {
		_, _, ok := w.waitFor(mark, *duration, func(m *ufjv1.ServerMessage) bool {
			return m.GetPlayerLeft() != nil && m.GetPlayerLeft().GetPlayerId() == id
		})
		add(check(ok, "seat released after %.0f s hidden; hidden connection: %s", time.Since(hiddenAt).Seconds(), wa.closeReason(5*time.Second)))
		stopPing()
		return errors.Join(errs...)
	}
	time.Sleep(*duration)
	left := false
	for _, ev := range w.since(mark) {
		if ev.msg.GetPlayerLeft() != nil && ev.msg.GetPlayerLeft().GetPlayerId() == id {
			left = true
		}
	}
	add(check(!left && wa.closeReason(0) == "still open", "after %.0f s hidden the seat is still held (connection %s)", time.Since(hiddenAt).Seconds(), wa.closeReason(0)))
	stopPing()
	mark = w.len()
	stop = moving(ctx, a)
	defer stop()
	_, _, ok = w.waitFor(mark, 3*time.Second, presentOf(id))
	add(check(ok, "the tab shows again and moves: away cleared"))
	fmt.Println("  (run with -duration 301s to see the seat released with 4006 after 300 s hidden)")
	return errors.Join(errs...)
}

// journalScenario: the angler's journal over HTTP before and after it plays
// the plan; a watcher in the same lake must see the angler's results (with
// their weight class) and never a CatchNews.
func journalScenario(ctx context.Context) error {
	a, err := mustJoin(ctx, "Journal")
	if err != nil {
		return err
	}
	cookie, err := cookieFor(ctx, a.account)
	if err != nil {
		return err
	}
	getJournal := func(label string) error {
		status, body, _, err := apiCall(ctx, http.MethodGet, "/api/v1/me/journal", nil, cookie)
		if err != nil {
			return err
		}
		fmt.Printf("JOURNAL %s (%s): HTTP %d %s\n", label, probeName(a.account), status, strings.TrimSpace(string(body)))
		if status != http.StatusOK {
			return fmt.Errorf("GET /me/journal: HTTP %d", status)
		}
		return nil
	}
	if err := getJournal("before"); err != nil {
		return err
	}
	b, err := mustJoin(ctx, "Watcher")
	if err != nil {
		return err
	}
	wb := watch(ctx, b)
	moveCtx, stopMoves := context.WithCancel(ctx)
	defer stopMoves()
	go sendInputs(moveCtx, b, 0, 0, false)

	if err := fishOne(ctx, a, strings.Split(*plan, ","), &tally{}); err != nil {
		return err
	}
	if err := getJournal("after"); err != nil {
		return err
	}
	ida := a.welcome.GetPlayerId()
	news, results := 0, 0
	for _, e := range wb.since(0) {
		if e.msg.GetCatchNews() != nil {
			news++
		}
		if r := e.msg.GetFishingResult(); r != nil && r.GetPlayerId() == ida {
			results++
			fmt.Printf("WATCHER sees p%d %v species=%q weight_g=%d weight_class=%q\n", ida, r.GetOutcome(), r.GetSpeciesId(), r.GetWeightG(), r.GetWeightClass())
		}
	}
	fmt.Printf("WATCHER: %d results of p%d, %d CatchNews (must be 0)\n", results, ida, news)
	if news != 0 {
		return fmt.Errorf("the watcher received %d CatchNews meant for someone else", news)
	}
	return nil
}
