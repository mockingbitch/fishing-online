// Command wsprobe is a development tool that drives a running server over
// /ws like a game client would. It is not part of the server binary.
//
//	go run ./cmd/wsprobe -scenario demo|full|bad|slow|load [-url ws://127.0.0.1:8080/ws] [-http http://127.0.0.1:8080] [-password ...]
//
// Since protocol V2 every connection is an account: the probe logs in as
// probe01..probe24 (registering them on first use) and sends the session
// cookie with the handshake. Each new client takes the next account.
//
// Since protocol V3 a join declares the game data hash; the probe sends the
// server's own (GET /api/v1/version) unless -game-data-sha256 overrides it,
// e.g. to see the refusal REASON_GAME_DATA_MISMATCH.
//
// Scenarios:
//
//	demo  two clients join; one runs into the lake; positions seen by the other are printed
//	full  fills the session, then shows the rejection of one more client
//	bad   sends an oversized frame and a garbage frame and prints the close codes
//	slow  one client keeps sending but stops reading; snapshot cadence of a healthy client is measured
//	load  fills the session with clients that send one input per tick; cadence is measured
//	burst one client stalls for 8 ticks, sends the backlog at once and carries on; input lag is traced
//	iplimit   opens sockets from this machine until the per-address limits refuse them
//	emptyidle a joined client sends only empty messages until the server closes it
//	names     tries a list of display names and prints the verdict for each
//	fish      plays whole casts (-plan land,miss,break,lost,...) reacting only to what a client sees, tick by tick; -method float|bottom picks the fishing method
//	bottom    fish with -method bottom: reacts to the rod tip (tip_dy) and checks that every entry says BOTTOM and no float pose is sent
//	fishflood spams fishing messages to show the per-tick drag bound and the rate limit
//	fishburst sends "press reel, 3 drag clicks, release" in one burst, then a strike behind reel messages
//	signs     one client fishes at the landing; a second walks far along the bank; shows who is sent which surface signs
//	castspam  -anglers N connections cast and retrieve every tick; a bystander counts what the session broadcasts
//	auth      register/login, /me, /me/catches, logout, and what a logged-out cookie can still do (nothing)
//	two       two accounts in the lake: each sees the other join, move and fish
//	resume    a client drops its TCP connection; the watcher sees it away; it reconnects (no_takeover) into its seat
//	abandon   a client hooks a fish and drops; 25 s later the watcher gets ABANDONED and PlayerLeft
//	dup       the same account in a second tab: replaces the first (4004); no_takeover while played is refused
//	silent    a client goes silent with its socket open; an automatic reconnect takes the seat over
//	hidden    a client sends Pings only (tab hidden): away, seat held; moves again and is back (-duration 301s waits for 4006)
//	clock     one client stands still and prints the world clock, the weather, every re-anchor, WeatherChanged and period change (-duration 130s with make server-short-day shows a whole day)
//	journal   GET /me/journal, then one client plays -plan (use land,land,...) while a watcher checks it never gets CatchNews; GET /me/journal again
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/session"
)

var (
	url      = flag.String("url", "ws://127.0.0.1:8080/ws", "WebSocket URL of the server")
	zone     = flag.String("zone", "freshwater_lake_01", "zone id to join")
	scenario = flag.String("scenario", "demo", "demo, full, bad, slow, load, fish, bottom, ... (see the package comment)")
	duration = flag.Duration("duration", 10*time.Second, "how long the measuring scenarios run")
	plan     = flag.String("plan", "land,miss,break", "fish: what to try on each cast, in order: land, miss, break or lost")
	anglers  = flag.Int("anglers", 1, "fish: how many clients fish at once, each following the plan")
	quiet    = flag.Bool("quiet", false, "fish: print results only")
	reaction = flag.Int("reaction", 0, "fish: ticks the bot waits between seeing the float's signal and striking (6 is 200 ms)")
	method   = flag.String("method", "float", "fish: fishing method of every cast, float or bottom (the bottom scenario forces bottom)")
	httpBase = flag.String("http", "", "base URL of the HTTP API (default: scheme and host of -url)")
	password = flag.String("password", "probe-password-0001", "password of the probe accounts probe01..probe24")
	dataHash = flag.String("game-data-sha256", "", "game data hash sent in JoinSession (default: the server's, from GET /api/v1/version)")
)

func main() {
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), *duration+30*time.Minute)
	defer cancel()

	var err error
	switch *scenario {
	case "demo":
		err = demo(ctx)
	case "full":
		err = full(ctx)
	case "bad":
		err = bad(ctx)
	case "slow":
		err = slow(ctx)
	case "load":
		err = load(ctx)
	case "burst":
		err = burst(ctx)
	case "iplimit":
		err = iplimit(ctx)
	case "emptyidle":
		err = emptyIdle(ctx)
	case "names":
		err = names(ctx)
	case "fish":
		err = fish(ctx)
	case "bottom":
		*method = "bottom"
		err = fish(ctx)
	case "fishflood":
		err = fishFlood(ctx)
	case "fishburst":
		err = fishBurst(ctx)
	case "castspam":
		err = castSpam(ctx)
	case "signs":
		err = signsScenario(ctx)
	case "auth":
		err = authScenario(ctx)
	case "two":
		err = twoScenario(ctx)
	case "resume":
		err = resumeScenario(ctx)
	case "abandon":
		err = abandonScenario(ctx)
	case "dup":
		err = dupScenario(ctx)
	case "silent":
		err = silentScenario(ctx)
	case "hidden":
		err = hiddenScenario(ctx)
	case "journal":
		err = journalScenario(ctx)
	case "clock":
		err = clockScenario(ctx)
	default:
		err = fmt.Errorf("unknown scenario %q", *scenario)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "wsprobe:", err)
		os.Exit(1)
	}
}

type client struct {
	ws      *websocket.Conn
	tcp     *net.TCPConn
	welcome *ufjv1.Welcome
	account int // probe account number

	// What the client received, for the bandwidth figures.
	bytesTotal, snapBytes, snaps atomic.Int64
}

// dial opens a socket as the next unused probe account.
func dial(ctx context.Context) (*client, error) {
	n, err := nextAccount()
	if err != nil {
		return nil, err
	}
	return dialAccount(ctx, n)
}

// dialAccount opens a socket as probe account n and remembers the TCP
// connection underneath, so a scenario can shrink its receive buffer.
func dialAccount(ctx context.Context, n int) (*client, error) {
	cookie, err := cookieFor(ctx, n)
	if err != nil {
		return nil, err
	}
	return dialCookie(ctx, n, cookie)
}

func dialCookie(ctx context.Context, n int, cookie string) (*client, error) {
	c := &client{account: n}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
			if tcp, ok := conn.(*net.TCPConn); ok {
				c.tcp = tcp
			}
			return conn, err
		},
	}
	ws, resp, err := websocket.Dial(ctx, *url, &websocket.DialOptions{
		HTTPClient: &http.Client{Transport: transport},
		HTTPHeader: http.Header{"Cookie": []string{"ufj_session=" + cookie}},
	})
	if err != nil {
		if resp != nil {
			return nil, fmt.Errorf("dial %s as %s: HTTP %d: %w", *url, probeName(n), resp.StatusCode, err)
		}
		return nil, fmt.Errorf("dial %s as %s: %w", *url, probeName(n), err)
	}
	ws.SetReadLimit(1 << 20)
	c.ws = ws
	return c, nil
}

func (c *client) send(ctx context.Context, msg *ufjv1.ClientMessage) error {
	frame, err := proto.Marshal(msg)
	if err != nil {
		return err
	}
	return c.ws.Write(ctx, websocket.MessageBinary, frame)
}

func (c *client) recv(ctx context.Context) (*ufjv1.ServerMessage, error) {
	_, frame, err := c.ws.Read(ctx)
	if err != nil {
		return nil, err
	}
	msg := &ufjv1.ServerMessage{}
	if err := proto.Unmarshal(frame, msg); err != nil {
		return nil, fmt.Errorf("undecodable server frame: %w", err)
	}
	c.bytesTotal.Add(int64(len(frame)))
	if msg.GetSnapshot() != nil {
		c.snapBytes.Add(int64(len(frame)))
		c.snaps.Add(1)
	}
	return msg, nil
}

// join sends JoinSession and returns the first reply.
//
// Protocol V2 takes the player's name from the account of the handshake,
// so name only labels the client in the probe's own output.
func (c *client) join(ctx context.Context, name string) (*ufjv1.ServerMessage, error) {
	_ = name
	return c.joinWith(ctx, false)
}

// joinWith sends JoinSession with the given no_takeover flag.
func (c *client) joinWith(ctx context.Context, noTakeover bool) (*ufjv1.ServerMessage, error) {
	hash, err := gameDataHash(ctx)
	if err != nil {
		return nil, err
	}
	err = c.send(ctx, &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_JoinSession{JoinSession: &ufjv1.JoinSession{
		ProtocolVersion: session.CurrentProtocolVersion,
		ZoneId:          *zone,
		NoTakeover:      noTakeover,
		GameDataSha256:  hash,
	}}})
	if err != nil {
		return nil, err
	}
	msg, err := c.recv(ctx)
	if err != nil {
		return nil, err
	}
	c.welcome = msg.GetWelcome()
	return msg, nil
}

func mustJoin(ctx context.Context, name string) (*client, error) {
	c, err := dial(ctx)
	if err != nil {
		return nil, err
	}
	msg, err := c.join(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("join %s: %w", name, err)
	}
	if c.welcome == nil {
		return nil, fmt.Errorf("join %s: got %v, want Welcome", name, msg)
	}
	return c, nil
}

func move(seq uint32, dirX, dirZ float32, run bool) *ufjv1.ClientMessage {
	return &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_PlayerMove{PlayerMove: &ufjv1.PlayerMove{Seq: seq, DirX: dirX, DirZ: dirZ, Run: run}}}
}

func state(snap *ufjv1.WorldSnapshot, id uint32) *ufjv1.PlayerState {
	for _, s := range snap.GetPlayers() {
		if s.GetPlayerId() == id {
			return s
		}
	}
	return nil
}

// closeOf waits for the server to end the connection and describes how.
func closeOf(ctx context.Context, c *client) string {
	for {
		_, err := c.recv(ctx)
		if err == nil {
			continue
		}
		var ce websocket.CloseError
		if errors.As(err, &ce) {
			return fmt.Sprintf("close code %d reason %q", ce.Code, ce.Reason)
		}
		return "no close frame: " + err.Error()
	}
}

// sendInputs sends one PlayerMove per tick until ctx ends.
func sendInputs(ctx context.Context, c *client, dirX, dirZ float32, run bool) {
	ticker := time.NewTicker(time.Second / time.Duration(c.welcome.GetTickRateHz()))
	defer ticker.Stop()
	for seq := uint32(1); ; seq++ {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if c.send(ctx, move(seq, dirX, dirZ, run)) != nil {
				return
			}
		}
	}
}

func demo(ctx context.Context) error {
	a, err := mustJoin(ctx, "Mover")
	if err != nil {
		return err
	}
	b, err := mustJoin(ctx, "Watcher")
	if err != nil {
		return err
	}
	w := a.welcome
	id := w.GetPlayerId()
	fmt.Printf("welcome: player %d, tick %d Hz, max %d players, spawn (%.3f, %.3f)\n",
		id, w.GetTickRateHz(), w.GetMaxPlayers(), w.GetSelf().GetX(), w.GetSelf().GetZ())
	fmt.Printf("watcher: player %d, sees %d players\n", b.welcome.GetPlayerId(), len(b.welcome.GetPlayers()))

	runCtx, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	go sendInputs(runCtx, a, 0, 1, true) // run straight at the lake
	go func() {                          // the mover must keep reading or it is dropped as slow
		for {
			if _, err := a.recv(ctx); err != nil {
				return
			}
		}
	}()

	fmt.Println("positions of the mover as seen by the watcher (every 10th tick):")
	fmt.Println("  tick    x        z       seq  moving  speed over last 10 ticks")
	var prev *ufjv1.PlayerState
	var prevTick uint64
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		msg, err := b.recv(ctx)
		if err != nil {
			return err
		}
		snap := msg.GetSnapshot()
		if snap == nil || snap.GetServerTick()%10 != 0 {
			continue
		}
		st := state(snap, id)
		speed := ""
		if prev != nil {
			dist := math.Hypot(float64(st.GetX()-prev.GetX()), float64(st.GetZ()-prev.GetZ()))
			secs := float64(snap.GetServerTick()-prevTick) / float64(w.GetTickRateHz())
			speed = fmt.Sprintf("%.3f m/s", dist/secs)
		}
		fmt.Printf("  %5d  %7.3f  %7.3f  %4d  %-6v  %s\n", snap.GetServerTick(), st.GetX(), st.GetZ(), st.GetLastInputSeq(), st.GetMoving(), speed)
		prev, prevTick = st, snap.GetServerTick()
	}
	return nil
}

func full(ctx context.Context) error {
	first, err := mustJoin(ctx, "p1")
	if err != nil {
		return err
	}
	max := int(first.welcome.GetMaxPlayers())
	clients := []*client{first}
	for len(clients) < max {
		c, err := mustJoin(ctx, fmt.Sprintf("p%d", len(clients)+1))
		if err != nil {
			return err
		}
		clients = append(clients, c)
	}
	// Keep the joined clients reading so they are not dropped as slow.
	for _, c := range clients {
		go func() {
			for {
				if _, err := c.recv(ctx); err != nil {
					return
				}
			}
		}()
	}
	fmt.Printf("%d clients joined (maxPlayers = %d)\n", len(clients), max)

	extra, err := dial(ctx)
	if err != nil {
		return err
	}
	msg, err := extra.join(ctx, "one-too-many")
	if err != nil {
		return err
	}
	fmt.Printf("client %d: %v\n", max+1, msg)
	fmt.Printf("client %d: %s\n", max+1, closeOf(ctx, extra))
	return nil
}

func bad(ctx context.Context) error {
	c, err := dial(ctx)
	if err != nil {
		return err
	}
	if err := c.ws.Write(ctx, websocket.MessageBinary, make([]byte, 64*1024)); err != nil {
		return err
	}
	fmt.Println("64 KiB frame:  ", closeOf(ctx, c))

	c, err = dial(ctx)
	if err != nil {
		return err
	}
	if err := c.ws.Write(ctx, websocket.MessageBinary, []byte{0xff, 0xff, 0xff, 0xff, 0xff}); err != nil {
		return err
	}
	fmt.Println("garbage frame: ", closeOf(ctx, c))

	c, err = mustJoin(ctx, "Joined")
	if err != nil {
		return err
	}
	if err := c.ws.Write(ctx, websocket.MessageBinary, []byte{0xff, 0xff, 0xff, 0xff, 0xff}); err != nil {
		return err
	}
	fmt.Println("garbage frame after join: ", closeOf(ctx, c))
	return nil
}

// cadence collects the arrival times of snapshots.
type cadence struct {
	mu        sync.Mutex
	arrivals  []time.Time
	ticks     []uint64
	otherLeft []string
}

func (c *cadence) watch(ctx context.Context, cl *client) {
	for {
		msg, err := cl.recv(ctx)
		if err != nil {
			return
		}
		now := time.Now()
		c.mu.Lock()
		if snap := msg.GetSnapshot(); snap != nil {
			c.arrivals = append(c.arrivals, now)
			c.ticks = append(c.ticks, snap.GetServerTick())
		}
		if left := msg.GetPlayerLeft(); left != nil {
			c.otherLeft = append(c.otherLeft, fmt.Sprintf("player %d left at %s", left.GetPlayerId(), now.Format("15:04:05.000")))
		}
		c.mu.Unlock()
	}
}

func (c *cadence) report(label string, tickRate uint32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.arrivals) < 2 {
		fmt.Printf("%s: only %d snapshots received\n", label, len(c.arrivals))
		return
	}
	gaps := make([]float64, 0, len(c.arrivals)-1)
	missed := uint64(0)
	sum := 0.0
	for i := 1; i < len(c.arrivals); i++ {
		gap := c.arrivals[i].Sub(c.arrivals[i-1]).Seconds() * 1000
		gaps = append(gaps, gap)
		sum += gap
		missed += c.ticks[i] - c.ticks[i-1] - 1
	}
	sort.Float64s(gaps)
	span := c.arrivals[len(c.arrivals)-1].Sub(c.arrivals[0]).Seconds()
	fmt.Printf("%s: %d snapshots in %.2f s (%.2f Hz, nominal %d Hz); gap min %.2f ms, avg %.2f ms, p99 %.2f ms, max %.2f ms; skipped server ticks: %d\n",
		label, len(c.arrivals), span, float64(len(gaps))/span, tickRate,
		gaps[0], sum/float64(len(gaps)), gaps[len(gaps)*99/100], gaps[len(gaps)-1], missed)
	for _, l := range c.otherLeft {
		fmt.Printf("%s: %s\n", label, l)
	}
}

// slow fills the session, lets one client stop reading with a tiny receive
// buffer, and measures what a healthy client sees meanwhile.
func slow(ctx context.Context) error {
	healthy, err := mustJoin(ctx, "Healthy")
	if err != nil {
		return err
	}
	max := int(healthy.welcome.GetMaxPlayers())
	runCtx, stop := context.WithTimeout(ctx, *duration)
	defer stop()

	// Fillers make snapshots bigger so the stuck socket's buffers fill sooner.
	for i := 0; i < max-2; i++ {
		c, err := mustJoin(ctx, fmt.Sprintf("Filler%d", i+1))
		if err != nil {
			return err
		}
		go sendInputs(runCtx, c, 1, 0, false)
		go func() {
			for {
				if _, err := c.recv(ctx); err != nil {
					return
				}
			}
		}()
	}

	stuck, err := mustJoin(ctx, "Stuck")
	if err != nil {
		return err
	}
	if stuck.tcp != nil {
		_ = stuck.tcp.SetReadBuffer(1024)
	}
	started := time.Now()
	fmt.Printf("%s: %d clients joined; player %d (Stuck) stops reading now; healthy client is player %d\n",
		started.Format("15:04:05.000"), max, stuck.welcome.GetPlayerId(), healthy.welcome.GetPlayerId())

	// It keeps sending, so the idle timeout does not remove it first.
	go sendInputs(runCtx, stuck, 0, -1, false)

	cad := &cadence{}
	go sendInputs(runCtx, healthy, 0, -1, false)
	go cad.watch(runCtx, healthy)
	<-runCtx.Done()
	cad.report("healthy client while a stuck client is connected", healthy.welcome.GetTickRateHz())

	// What does the stuck client find when it finally reads?
	readCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	fmt.Println("stuck client, reading again:", closeOf(readCtx, stuck))
	return nil
}

// load fills the session with clients that each send one input per tick.
func load(ctx context.Context) error {
	first, err := mustJoin(ctx, "Load1")
	if err != nil {
		return err
	}
	max := int(first.welcome.GetMaxPlayers())
	clients := []*client{first}
	for len(clients) < max {
		c, err := mustJoin(ctx, fmt.Sprintf("Load%d", len(clients)+1))
		if err != nil {
			return err
		}
		clients = append(clients, c)
	}
	fmt.Printf("%d clients joined, each sending one PlayerMove per tick for %s\n", len(clients), *duration)

	runCtx, stop := context.WithTimeout(ctx, *duration)
	defer stop()
	cads := make([]*cadence, len(clients))
	var wg sync.WaitGroup
	for i, c := range clients {
		cads[i] = &cadence{}
		// Walk back and forth along the bank so players really move.
		dir := float32(1)
		if i%2 == 1 {
			dir = -1
		}
		wg.Add(2)
		go func() { defer wg.Done(); sendInputs(runCtx, c, dir, 0, i%3 == 0) }()
		go func() { defer wg.Done(); cads[i].watch(runCtx, c) }()
	}
	wg.Wait()
	for i, cad := range cads {
		cad.report(fmt.Sprintf("client %d", i+1), first.welcome.GetTickRateHz())
	}
	return nil
}

// burst traces input lag (inputs sent minus last_input_seq, i.e. latency in
// ticks) through a stall followed by a burst.
func burst(ctx context.Context) error {
	c, err := mustJoin(ctx, "Burst")
	if err != nil {
		return err
	}
	id := c.welcome.GetPlayerId()
	rate := int(c.welcome.GetTickRateHz())
	var sent atomic.Uint32

	type sample struct {
		tick uint64
		lag  int
	}
	var mu sync.Mutex
	var trace []sample
	go func() {
		for {
			msg, err := c.recv(ctx)
			if err != nil {
				return
			}
			if snap := msg.GetSnapshot(); snap != nil {
				if st := state(snap, id); st != nil {
					mu.Lock()
					trace = append(trace, sample{snap.GetServerTick(), int(sent.Load()) - int(st.GetLastInputSeq())})
					mu.Unlock()
				}
			}
		}
	}()

	const stall = 8
	steadyBefore, steadyAfter := 2*rate, 3*rate
	ticker := time.NewTicker(time.Second / time.Duration(rate))
	defer ticker.Stop()
	sendOne := func() error { return c.send(ctx, move(sent.Add(1), 1, 0, false)) }
	var burstTick uint64
	for i := 0; i < steadyBefore+stall+steadyAfter; i++ {
		<-ticker.C
		switch {
		case i < steadyBefore || i > steadyBefore+stall:
			if err := sendOne(); err != nil {
				return err
			}
		case i == steadyBefore+stall:
			// The stalled inputs and this tick's input arrive together.
			for j := 0; j <= stall; j++ {
				if err := sendOne(); err != nil {
					return err
				}
			}
			mu.Lock()
			burstTick = trace[len(trace)-1].tick
			mu.Unlock()
		}
	}
	time.Sleep(200 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	fmt.Printf("input lag in ticks (inputs sent - last_input_seq), one value per snapshot; %d Hz; stall of %d ticks, burst at server tick ~%d\n", rate, stall, burstTick)
	for start := 0; start < len(trace); start += rate {
		end := min(start+rate, len(trace))
		vals := make([]string, 0, rate)
		for _, sm := range trace[start:end] {
			vals = append(vals, fmt.Sprint(sm.lag))
		}
		fmt.Printf("  ticks %4d-%4d: %s\n", trace[start].tick, trace[end-1].tick, strings.Join(vals, " "))
	}
	return nil
}

// tryDial reports the HTTP status of a handshake (101 when it succeeds) as
// the i-th of the probe accounts counted from the last one (i = 1 is
// probe24). Each socket needs its own account: the server holds at most
// WS_MAX_CONNS_PER_ACCOUNT (2) sockets per account, and this scenario
// measures the per-address limits.
func tryDial(ctx context.Context, i int) (*client, int) {
	cookie, err := cookieFor(ctx, maxProbeAccounts+1-i)
	if err != nil {
		fmt.Println("  ", err)
		return nil, 0
	}
	ws, resp, err := websocket.Dial(ctx, *url, &websocket.DialOptions{HTTPHeader: http.Header{"Cookie": []string{"ufj_session=" + cookie}}})
	if err != nil {
		if resp != nil {
			return nil, resp.StatusCode
		}
		return nil, 0
	}
	return &client{ws: ws}, http.StatusSwitchingProtocols
}

func iplimit(ctx context.Context) error {
	fmt.Println("part 1: sockets that never join")
	var held []*client
	for i := 1; i <= 12; i++ {
		c, status := tryDial(ctx, i)
		fmt.Printf("  unjoined socket %2d: HTTP %d\n", i, status)
		if c != nil {
			held = append(held, c)
		}
	}
	for _, c := range held {
		_ = c.ws.CloseNow()
	}
	time.Sleep(300 * time.Millisecond)

	fmt.Println("part 2: fill the session with joined sockets, then open idle sockets on top")
	first, err := mustJoin(ctx, "ip1")
	if err != nil {
		return err
	}
	joined := []*client{first}
	for len(joined) < int(first.welcome.GetMaxPlayers()) {
		c, err := mustJoin(ctx, fmt.Sprintf("ip%d", len(joined)+1))
		if err != nil {
			return err
		}
		joined = append(joined, c)
	}
	for _, c := range joined {
		go sendInputs(ctx, c, 0, 0, false) // stay active
		go func() {
			for {
				if _, err := c.recv(ctx); err != nil {
					return
				}
			}
		}()
	}
	fmt.Printf("  sockets 1-%d: HTTP 101, joined\n", len(joined))
	for i := len(joined) + 1; i <= len(joined)+11; i++ {
		c, status := tryDial(ctx, i-len(joined))
		fmt.Printf("  socket %2d (idle): HTTP %d\n", i, status)
		if c != nil {
			held = append(held, c)
		}
	}
	return nil
}

func emptyIdle(ctx context.Context) error {
	c, err := mustJoin(ctx, "Squatter")
	if err != nil {
		return err
	}
	start := time.Now()
	fmt.Printf("joined as player %d; sending one empty ClientMessage per second and nothing else\n", c.welcome.GetPlayerId())
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		n := 0
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if c.send(ctx, &ufjv1.ClientMessage{}) != nil {
					return
				}
				n++
			}
		}
	}()
	result := closeOf(ctx, c)
	fmt.Printf("after %.1f s: %s\n", time.Since(start).Seconds(), result)
	return nil
}

// names checks display names against the server's rule. Since protocol V2
// the name is chosen at registration, so each one is offered to
// /api/v1/auth/register under a login name that is already taken
// (probe01): 409 means the display name passed, 400 invalid_display_name
// that it did not. No account is created.
func names(ctx context.Context) error {
	if _, err := cookieFor(ctx, 1); err != nil { // make sure probe01 exists
		return err
	}
	list := []string{
		"An", "  Nguy\u1ec5n V\u0103n A  ", "Nguye\u0302\u0303n", "<img src=x>", "c\u00e1_ch\u00e9p-99 :)",
		"", "   ", "a\u200bb", "a\u202eb",
		"\u3164", "\u2800", "\u115f", "\u1160", "\uffa0", "A\u034fB", "A\ufe0f",
		"\u0301\u0302", "\u0336abc", "a" + strings.Repeat("\u0336", 19), "...", strings.Repeat("a", 21),
	}
	for _, name := range list {
		status, body, _, err := apiCall(ctx, http.MethodPost, "/api/v1/auth/register",
			map[string]string{"username": probeName(1), "password": *password, "displayName": name}, "")
		verdict := ""
		switch {
		case err != nil:
			verdict = "error: " + err.Error()
		case status == http.StatusConflict:
			verdict = "accepted (the login name is taken, so nothing was created)"
		default:
			verdict = fmt.Sprintf("HTTP %d %s", status, strings.TrimSpace(string(body)))
		}
		fmt.Printf("  %-34s %s\n", fmt.Sprintf("%+q", name), verdict)
	}
	return nil
}

// shouldStrike is the probe's whole reading of the float. It sees one pose,
// the pose of the tick it is looking at, and answers "strike now?". The
// server sends nothing about what the float will do next, so there is nothing
// to look ahead at: this is a reaction, like a player's.
//
//   - the float lies flat (tilt >= 0.9);
//   - the float leans while being pulled down (tilt >= 0.3 and below rest);
//   - the float is clearly under water (deeper than 7 cm; nibbles and
//     touches are shallower).
//
// The thresholds are what a player learns by watching, not server knowledge,
// and they can be wrong for a species they were not learned on.
func shouldStrike(fs *ufjv1.FishingState) (bool, string) {
	switch {
	case fs.GetFloatTilt() >= 0.9:
		return true, "float lies flat"
	case fs.GetFloatTilt() >= 0.3 && fs.GetFloatDy() < 0:
		return true, "float leans and is pulled down"
	case fs.GetFloatDy() <= -0.07:
		return true, "float pulled under"
	}
	return false, ""
}

// shouldStrikeTip is shouldStrike for bottom fishing: the rod tip is pulled
// down at least 4 cm (a take, a pull or a run; taps and knocks stay within
// 2 cm).
func shouldStrikeTip(fs *ufjv1.FishingState) (bool, string) {
	if fs.GetTipDy() <= -0.04 {
		return true, "rod tip pulled down"
	}
	return false, ""
}

// wireCastMethod maps -method onto the wire.
func wireCastMethod() (ufjv1.FishingMethod, error) {
	switch *method {
	case "float":
		return ufjv1.FishingMethod_FISHING_METHOD_FLOAT, nil
	case "bottom":
		return ufjv1.FishingMethod_FISHING_METHOD_BOTTOM, nil
	}
	return 0, fmt.Errorf("unknown -method %q (float or bottom)", *method)
}

// tally counts what the anglers of one run got.
type tally struct {
	mu       sync.Mutex
	casts    int
	outcomes map[string]int
	hooked   map[string]int // species of the fish that were hooked
	landed   map[string]int
	signs    map[string]int
	waits    []float64
}

func (t *tally) sign(s *ufjv1.SurfaceSign) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.signs == nil {
		t.signs = map[string]int{}
	}
	t.signs[s.GetKind().String()]++
}

func (t *tally) waited(seconds float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.waits = append(t.waits, seconds)
}

func (t *tally) add(r *ufjv1.FishingResult) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.outcomes == nil {
		t.outcomes, t.hooked, t.landed = map[string]int{}, map[string]int{}, map[string]int{}
	}
	t.casts++
	t.outcomes[r.GetOutcome().String()]++
	if r.GetSpeciesId() != "" {
		t.hooked[r.GetSpeciesId()]++
	}
	if r.GetOutcome() == ufjv1.FishingResult_OUTCOME_LANDED {
		t.landed[r.GetSpeciesId()]++
	}
}

func (t *tally) print() {
	t.mu.Lock()
	defer t.mu.Unlock()
	hooked := 0
	for _, n := range t.hooked {
		hooked += n
	}
	fmt.Printf("SUMMARY: %d casts, %d hooked (%.0f%%); outcomes %v\n", t.casts, hooked, 100*float64(hooked)/float64(max(t.casts, 1)), t.outcomes)
	fmt.Printf("SUMMARY: hooked by species %v; landed by species %v\n", t.hooked, t.landed)
	if len(t.waits) > 0 {
		sorted := append([]float64(nil), t.waits...)
		sort.Float64s(sorted)
		fmt.Printf("SUMMARY: wait from landing to the bite signal: median %.1f s, shortest %.1f s, longest %.1f s over %d bites\n", sorted[len(sorted)/2], sorted[0], sorted[len(sorted)-1], len(sorted))
	}
	fmt.Printf("SUMMARY: surface signs received (all anglers together): %v\n", t.signs)
	fmt.Println("SUMMARY: the species of a fish that was not hooked is never sent, so a hook rate per species cannot be measured from a client")
}

func fishingEntry(snap *ufjv1.WorldSnapshot, id uint32) *ufjv1.FishingState {
	for _, fs := range snap.GetFishing() {
		if fs.GetPlayerId() == id {
			return fs
		}
	}
	return nil
}

func sendReel(ctx context.Context, c *client, reeling bool, drag int32) error {
	return c.send(ctx, &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_ReelInput{ReelInput: &ufjv1.ReelInput{Reeling: reeling, DragSteps: drag}}})
}

// fish plays the plan once per angler and prints what each one sees.
func fish(ctx context.Context) error {
	if _, err := wireCastMethod(); err != nil {
		return err
	}
	steps := strings.Split(*plan, ",")
	for _, st := range steps {
		switch st {
		case "land", "miss", "break", "lost":
		default:
			return fmt.Errorf("unknown plan step %q", st)
		}
	}
	var wg sync.WaitGroup
	total := &tally{}
	defer total.print()
	errs := make(chan error, *anglers)
	var clients []*client
	start := time.Now()
	defer func() { bandwidth(clients, time.Since(start)) }()
	for i := 0; i < *anglers; i++ {
		c, err := mustJoin(ctx, fmt.Sprintf("Angler%d", i+1))
		if err != nil {
			return err
		}
		clients = append(clients, c)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fishOne(ctx, c, steps, total); err != nil {
				errs <- fmt.Errorf("player %d: %w", c.welcome.GetPlayerId(), err)
			}
		}()
	}
	wg.Wait()
	close(errs)
	return <-errs
}

// bandwidth prints what each client received: the average snapshot frame
// and the bytes per second of everything.
func bandwidth(clients []*client, elapsed time.Duration) {
	if len(clients) == 0 || elapsed <= 0 {
		return
	}
	var snapBytes, snaps, total int64
	for _, c := range clients {
		snapBytes += c.snapBytes.Load()
		snaps += c.snaps.Load()
		total += c.bytesTotal.Load()
	}
	fmt.Printf("BANDWIDTH: %d clients over %.0f s: snapshot frame avg %.0f B (%d snapshots), received per client %.1f KB/s (all messages)\n",
		len(clients), elapsed.Seconds(), float64(snapBytes)/float64(max(snaps, 1)), snaps,
		float64(total)/float64(len(clients))/elapsed.Seconds()/1000)
}

func fishOne(ctx context.Context, c *client, steps []string, total *tally) error {
	id := c.welcome.GetPlayerId()
	rate := float64(c.welcome.GetTickRateHz())
	say := func(format string, args ...any) {
		if !*quiet {
			fmt.Printf("[p%d] "+format+"\n", append([]any{id}, args...)...)
		}
	}
	// Like a real client, send one PlayerMove per tick, standing still. It
	// also keeps the connection from idling out during the wait for a bite.
	moveCtx, stopMoves := context.WithCancel(ctx)
	defer stopMoves()
	go sendInputs(moveCtx, c, 0, 0, false)

	castMethod, err := wireCastMethod()
	if err != nil {
		return err
	}
	bottom := castMethod == ufjv1.FishingMethod_FISHING_METHOD_BOTTOM
	castMsg := &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_CastRequest{CastRequest: &ufjv1.CastRequest{Yaw: 0, Power: 0.5, Method: castMethod}}}
	for n, step := range steps {
		if err := c.send(ctx, castMsg); err != nil {
			return err
		}
		say("cast %d (%s): CastRequest yaw=0 power=0.5 method=%v", n+1, step, castMethod)

		var (
			phase      ufjv1.FishingPhase
			strikeTick uint64 // 0: no decision yet
			struck     bool
			reeling    bool
			landedTick uint64
			floatX     float32
			floatZ     float32
			floatSet   bool
			rest       int
			lastPrint  uint64
		)
		for done := false; !done; {
			msg, err := c.recv(ctx)
			if err != nil {
				return err
			}
			switch {
			case msg.GetCastRejected() != nil:
				if msg.GetCastRejected().GetReason() != ufjv1.CastRejected_REASON_TOO_SOON {
					return fmt.Errorf("cast rejected: %v", msg.GetCastRejected().GetReason())
				}
				// The spacing after the previous cast: ask again shortly,
				// as a client would.
				time.Sleep(100 * time.Millisecond)
				if err := c.send(ctx, castMsg); err != nil {
					return err
				}

			case msg.GetBiteSignal() != nil && msg.GetBiteSignal().GetPlayerId() == id:
				bite := msg.GetBiteSignal()
				waited := float64(bite.GetStartTick()-landedTick) / rate
				total.waited(waited)
				say("tick %d: BiteSignal after waiting %.1f s (a fish is at the bait; nothing else is known)", bite.GetStartTick(), waited)
				if step == "miss" {
					strikeTick = bite.GetStartTick() // deliberately at once
				}

			case msg.GetFishingResult() != nil && msg.GetFishingResult().GetPlayerId() == id:
				r := msg.GetFishingResult()
				fmt.Printf("[p%d] RESULT cast %d (%s): %v species=%q weight_g=%d weight_class=%q break_cause=%v fight=%.1f s\n",
					id, n+1, step, r.GetOutcome(), r.GetSpeciesId(), r.GetWeightG(), r.GetWeightClass(), r.GetBreakCause(), float64(r.GetFightTicks())/rate)
				total.add(r)
				done = true

			case msg.GetCatchNews() != nil:
				printNews(id, msg.GetCatchNews())

			case msg.GetSurfaceSign() != nil:
				sg := msg.GetSurfaceSign()
				total.sign(sg)
				where := "elsewhere on the water"
				if d := math.Hypot(float64(sg.GetX()-floatX), float64(sg.GetZ()-floatZ)); floatSet && d < 14 {
					where = fmt.Sprintf("%.1f m from my float", d)
				}
				say("tick %d: sign %v at (%.1f, %.1f), intensity %.1f, %s", sg.GetTick(), sg.GetKind(), sg.GetX(), sg.GetZ(), sg.GetIntensity(), where)

			case msg.GetSnapshot() != nil:
				snap := msg.GetSnapshot()
				fs := fishingEntry(snap, id)
				if fs == nil {
					continue
				}
				floatX, floatZ, floatSet = fs.GetFloatX(), fs.GetFloatZ(), true
				// Every entry of a cast says its method; a bottom cast never
				// moves the float and a float cast never moves the tip.
				if fs.GetMethod() != castMethod {
					return fmt.Errorf("tick %d: entry with method %v, cast with %v", snap.GetServerTick(), fs.GetMethod(), castMethod)
				}
				if bottom && (fs.GetFloatDy() != 0 || fs.GetFloatDx() != 0 || fs.GetFloatTilt() != 0) {
					return fmt.Errorf("tick %d: float pose on a bottom cast: %v", snap.GetServerTick(), fs)
				}
				if (!bottom || fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_BITING) && fs.GetTipDy() != 0 {
					return fmt.Errorf("tick %d: tip_dy %v in %v with method %v", snap.GetServerTick(), fs.GetTipDy(), fs.GetPhase(), fs.GetMethod())
				}
				if fs.GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_WAITING && landedTick == 0 {
					landedTick = snap.GetServerTick()
				}
				if fs.GetPhase() != phase {
					phase = fs.GetPhase()
					say("tick %d: %v (phase_ticks %d) float at (%.1f, %.1f) drag %.0f N", snap.GetServerTick(), phase, fs.GetPhaseTicks(), fs.GetFloatX(), fs.GetFloatZ(), fs.GetDragN())
				}
				switch phase {
				case ufjv1.FishingPhase_FISHING_PHASE_BITING:
					if bottom && strikeTick == 0 {
						say("tick %d: tip_dy %.4f m", snap.GetServerTick(), fs.GetTipDy())
					}
					if strikeTick == 0 {
						ok, why := shouldStrike(fs)
						if bottom {
							ok, why = shouldStrikeTip(fs)
						}
						if ok {
							strikeTick = snap.GetServerTick() + uint64(*reaction)
							say("tick %d: %s (dy %.3f, dx %.3f, tilt %.2f, tip %.3f) -> strike in %d ticks", snap.GetServerTick(), why, fs.GetFloatDy(), fs.GetFloatDx(), fs.GetFloatTilt(), fs.GetTipDy(), *reaction)
						}
					}
					if !struck && strikeTick != 0 && snap.GetServerTick() >= strikeTick {
						struck = true
						if err := c.send(ctx, &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_StrikeRequest{StrikeRequest: &ufjv1.StrikeRequest{}}}); err != nil {
							return err
						}
						say("tick %d: StrikeRequest", snap.GetServerTick())
					}
				case ufjv1.FishingPhase_FISHING_PHASE_FIGHTING:
					want, drag := reeling, int32(0)
					near := fs.GetTensionN() > 0.85*fs.GetBreakN()
					switch step {
					case "land":
						// Reel, but rest a third of a second whenever the
						// line is wearing; ease the drag when close to a break.
						if fs.GetWearing() {
							rest = int(rate / 3)
						} else if rest > 0 {
							rest--
						}
						want = rest == 0 && !near
						if near && fs.GetPhaseTicks()%5 == 0 {
							drag = -1
						}
					case "break":
						want = true
						if fs.GetPhaseTicks()%3 == 0 {
							drag = 5 // tighten to the maximum and haul
						}
					case "lost":
						want = false
						if fs.GetPhaseTicks()%3 == 0 {
							drag = -5 // give slack
						}
					}
					if want != reeling || drag != 0 {
						if err := sendReel(ctx, c, want, drag); err != nil {
							return err
						}
						reeling = want
					}
					if snap.GetServerTick()-lastPrint >= uint64(2*rate) {
						lastPrint = snap.GetServerTick()
						say("tick %d: fight %.0f s: tension %.1f / break %.1f N, line out %.1f m, drag %.0f N, reeling=%v wearing=%v exhausted=%v thrashing=%v",
							snap.GetServerTick(), float64(fs.GetPhaseTicks())/rate, fs.GetTensionN(), fs.GetBreakN(), fs.GetLineOutM(), fs.GetDragN(),
							fs.GetReeling(), fs.GetWearing(), fs.GetExhausted(), fs.GetThrashing())
					}
				}
			}
		}
	}
	// The CatchNews of the last fish follows its result in the same tick,
	// or later if the journal was still loading: read on for a moment.
	tail, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for {
		msg, err := c.recv(tail)
		if err != nil {
			if tail.Err() != nil && ctx.Err() == nil {
				return nil
			}
			return err
		}
		if msg.GetCatchNews() != nil {
			printNews(id, msg.GetCatchNews())
		}
	}
}

func printNews(id uint32, n *ufjv1.CatchNews) {
	fmt.Printf("[p%d] NEWS catch_tick=%d species=%q weight_g=%d personal_best=%v previous_best_g=%d new_stamps=%v\n",
		id, n.GetCatchTick(), n.GetSpeciesId(), n.GetWeightG(), n.GetPersonalBest(), n.GetPreviousBestG(), n.GetNewStamps())
}

// fishFlood shows the two limits on fishing messages.
func fishFlood(ctx context.Context) error {
	c, err := mustJoin(ctx, "Flooder")
	if err != nil {
		return err
	}
	id := c.welcome.GetPlayerId()
	if err := c.send(ctx, &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_CastRequest{CastRequest: &ufjv1.CastRequest{Power: 0.5}}}); err != nil {
		return err
	}
	// Wait until the cast shows up, remember the drag.
	var before *ufjv1.FishingState
	var tick uint64
	for before == nil {
		msg, err := c.recv(ctx)
		if err != nil {
			return err
		}
		if msg.GetCastRejected() != nil {
			return fmt.Errorf("cast rejected: %v", msg.GetCastRejected().GetReason())
		}
		before, tick = fishingEntry(msg.GetSnapshot(), id), msg.GetSnapshot().GetServerTick()
	}
	fmt.Printf("tick %d: fishing, drag %.0f N\n", tick, before.GetDragN())

	// Part 1: 40 "loosen one click" messages written back to back. They are
	// well inside the rate limit (burst 120) and arrive within a tick or two.
	// The server adds the clicks of a tick up and clamps the sum to what one
	// message may do, so the drag moves by that much per tick, not by 40.
	const burst = 40
	for i := 0; i < burst; i++ {
		if err := sendReel(ctx, c, false, -1); err != nil {
			return err
		}
	}
	fmt.Printf("sent %d ReelInput{drag_steps: -1} back to back\n", burst)
	last := before.GetDragN()
	for i := 0; i < 15; i++ {
		msg, err := c.recv(ctx)
		if err != nil {
			return err
		}
		if fs := fishingEntry(msg.GetSnapshot(), id); fs != nil && fs.GetDragN() != last {
			fmt.Printf("  tick %d: drag %.0f -> %.0f N\n", msg.GetSnapshot().GetServerTick(), last, fs.GetDragN())
			last = fs.GetDragN()
		}
	}
	fmt.Printf("drag moved %.0f N in total for %d messages (one click is %s)\n", before.GetDragN()-last, burst, "dragStepN of the reel")

	// Part 2: keep writing until the server hangs up.
	var sent atomic.Int64
	start := time.Now()
	go func() {
		for sent.Load() < 5000 {
			if err := sendReel(ctx, c, sent.Load()%2 == 0, 0); err != nil {
				return
			}
			sent.Add(1)
		}
	}()
	result := closeOf(ctx, c)
	fmt.Printf("flood: connection ended after %.2f s and about %d more messages: %s\n", time.Since(start).Seconds(), sent.Load(), result)
	return nil
}

// writeBurst writes several messages in one WebSocket write each, back to
// back, so they reach the server within one tick whenever the network lets
// them.
func writeBurst(ctx context.Context, c *client, msgs ...*ufjv1.ClientMessage) error {
	for _, m := range msgs {
		if err := c.send(ctx, m); err != nil {
			return err
		}
	}
	return nil
}

func reelMsg(reeling bool, drag int32) *ufjv1.ClientMessage {
	return &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_ReelInput{ReelInput: &ufjv1.ReelInput{Reeling: reeling, DragSteps: drag}}}
}

// fishBurst reproduces the two bursts that used to lose a message.
func fishBurst(ctx context.Context) error {
	c, err := mustJoin(ctx, "Burst")
	if err != nil {
		return err
	}
	id := c.welcome.GetPlayerId()
	moveCtx, stop := context.WithCancel(ctx)
	defer stop()
	go sendInputs(moveCtx, c, 0, 0, false) // stay active while waiting for the bite
	if err := c.send(ctx, &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_CastRequest{CastRequest: &ufjv1.CastRequest{Power: 0.5}}}); err != nil {
		return err
	}
	next := func() (*ufjv1.WorldSnapshot, *ufjv1.FishingState, error) {
		for {
			msg, err := c.recv(ctx)
			if err != nil {
				return nil, nil, err
			}
			if r := msg.GetFishingResult(); r != nil && r.GetPlayerId() == id {
				return nil, nil, fmt.Errorf("cast ended early: %v", r.GetOutcome())
			}
			if cr := msg.GetCastRejected(); cr != nil {
				return nil, nil, fmt.Errorf("cast rejected: %v", cr.GetReason())
			}
			if snap := msg.GetSnapshot(); snap != nil {
				if fs := fishingEntry(snap, id); fs != nil {
					return snap, fs, nil
				}
			}
		}
	}
	snap, fs, err := next()
	if err != nil {
		return err
	}
	fmt.Printf("tick %d: fishing; reeling=%v drag=%.0f N\n", snap.GetServerTick(), fs.GetReeling(), fs.GetDragN())

	// Part 1: press reel, three drag clicks, release reel, in one burst.
	if err := writeBurst(ctx, c, reelMsg(true, 0), reelMsg(true, 1), reelMsg(true, 1), reelMsg(true, 1), reelMsg(false, 0)); err != nil {
		return err
	}
	fmt.Println("sent in one burst: ReelInput{reeling:true}, 3 x ReelInput{reeling:true, drag_steps:1}, ReelInput{reeling:false}")
	stuck := 0
	var last *ufjv1.FishingState
	for i := 0; i < 60; i++ {
		if snap, fs, err = next(); err != nil {
			return err
		}
		if i < 3 {
			fmt.Printf("  tick %d: reeling=%v drag=%.0f N\n", snap.GetServerTick(), fs.GetReeling(), fs.GetDragN())
		}
		if i >= 3 && fs.GetReeling() {
			stuck++
		}
		last = fs
	}
	fmt.Printf("after 60 snapshots: reeling=%v drag=%.0f N; snapshots with reeling=true after the third: %d\n", last.GetReeling(), last.GetDragN(), stuck)

	// Part 2: a strike sent behind four reel messages.
	fmt.Println("waiting for a bite...")
	for {
		if snap, fs, err = next(); err != nil {
			return err
		}
		if ok, why := shouldStrike(fs); ok && fs.GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_BITING {
			fmt.Printf("tick %d: %s; sending 4 x ReelInput then StrikeRequest in one burst\n", snap.GetServerTick(), why)
			break
		}
	}
	strike := &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_StrikeRequest{StrikeRequest: &ufjv1.StrikeRequest{}}}
	if err := writeBurst(ctx, c, reelMsg(true, 0), reelMsg(true, 1), reelMsg(true, -1), reelMsg(true, 0), strike); err != nil {
		return err
	}
	for i := 0; i < 10; i++ {
		msg, err := c.recv(ctx)
		if err != nil {
			return err
		}
		if r := msg.GetFishingResult(); r != nil && r.GetPlayerId() == id {
			fmt.Printf("result instead of a fight: %v\n", r.GetOutcome())
			return nil
		}
		if fs := fishingEntry(msg.GetSnapshot(), id); fs != nil && fs.GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_FIGHTING {
			fmt.Printf("tick %d: FISHING_PHASE_FIGHTING, reeling=%v: the strike behind the reel messages hooked the fish\n", msg.GetSnapshot().GetServerTick(), fs.GetReeling())
			return nil
		}
	}
	fmt.Println("no fight within 10 messages of the burst")
	return nil
}

// castSpam lets -anglers connections cast and retrieve in every tick while a
// bystander counts the frames the session sends it.
func castSpam(ctx context.Context) error {
	watcher, err := mustJoin(ctx, "Bystander")
	if err != nil {
		return err
	}
	rate := time.Duration(watcher.welcome.GetTickRateHz())
	runCtx, stop := context.WithTimeout(ctx, *duration)
	defer stop()
	go sendInputs(runCtx, watcher, 0, 0, false)

	var tooSoon, accepted, results atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < *anglers; i++ {
		c, err := mustJoin(ctx, fmt.Sprintf("Spammer%d", i+1))
		if err != nil {
			return err
		}
		id := c.welcome.GetPlayerId()
		wg.Add(2)
		go func() { // reader
			defer wg.Done()
			for {
				msg, err := c.recv(runCtx)
				if err != nil {
					return
				}
				if msg.GetCastRejected().GetReason() == ufjv1.CastRejected_REASON_TOO_SOON {
					tooSoon.Add(1)
				}
				if r := msg.GetFishingResult(); r != nil && r.GetPlayerId() == id {
					results.Add(1)
				}
			}
		}()
		go func() { // writer: CastRequest + RetrieveRequest every tick
			defer wg.Done()
			t := time.NewTicker(time.Second / rate)
			defer t.Stop()
			castMsg := &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_CastRequest{CastRequest: &ufjv1.CastRequest{Power: 0.5}}}
			retrieve := &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_RetrieveRequest{RetrieveRequest: &ufjv1.RetrieveRequest{}}}
			for {
				select {
				case <-runCtx.Done():
					return
				case <-t.C:
					if writeBurst(runCtx, c, castMsg, retrieve) != nil {
						return
					}
					accepted.Add(1)
				}
			}
		}()
	}

	frames, fishingResults, snapshots := 0, 0, 0
	start := time.Now()
	for {
		msg, err := watcher.recv(runCtx)
		if err != nil {
			break
		}
		frames++
		switch {
		case msg.GetFishingResult() != nil:
			fishingResults++
		case msg.GetSnapshot() != nil:
			snapshots++
		}
	}
	secs := time.Since(start).Seconds()
	wg.Wait()
	fmt.Printf("%d connections sent CastRequest+RetrieveRequest every tick for %.1f s (%d pairs in total)\n", *anglers, secs, accepted.Load())
	fmt.Printf("spammers: %d of their casts ended in a FishingResult, %d were refused with REASON_TOO_SOON\n", results.Load(), tooSoon.Load())
	fmt.Printf("bystander: %.1f frames/s in total: %.1f snapshots/s, %.2f FishingResult/s (%.2f per spamming connection per second)\n",
		float64(frames)/secs, float64(snapshots)/secs, float64(fishingResults)/secs, float64(fishingResults)/secs/float64(max(*anglers, 1)))
	return nil
}

// signsScenario shows who is sent which surface signs. A fishes from the
// landing; B runs east along the bank for 25 s, far out of sight of A's
// float, and stands there. Both then count the signs they receive.
func signsScenario(ctx context.Context) error {
	a, err := mustJoin(ctx, "Angler")
	if err != nil {
		return err
	}
	b, err := mustJoin(ctx, "Walker")
	if err != nil {
		return err
	}
	aID, bID := a.welcome.GetPlayerId(), b.welcome.GetPlayerId()
	runCtx, stop := context.WithTimeout(ctx, *duration+25*time.Second)
	defer stop()

	walkCtx, stopWalk := context.WithTimeout(runCtx, 25*time.Second)
	defer stopWalk()
	go func() {
		sendInputs(walkCtx, b, 1, 0, true) // run east
		sendInputs(runCtx, b, 0, 0, false) // then stand
	}()
	go sendInputs(runCtx, a, 0, 0, false)
	castMsg := &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_CastRequest{CastRequest: &ufjv1.CastRequest{Power: 0.5}}}
	if err := a.send(ctx, castMsg); err != nil {
		return err
	}

	type view struct {
		mu               sync.Mutex
		x, z             float32
		floatX, floatZ   float32
		floatSet         bool
		total, nearFloat int
		farthest         float64
		kinds            map[string]int
	}
	var floatMu sync.Mutex
	var aFloatX, aFloatZ float32
	aFloatSet := false
	watch := func(c *client, id uint32, v *view, recast bool, from time.Time) {
		v.kinds = map[string]int{}
		for {
			msg, err := c.recv(runCtx)
			if err != nil {
				return
			}
			if snap := msg.GetSnapshot(); snap != nil {
				if st := state(snap, id); st != nil {
					v.mu.Lock()
					v.x, v.z = st.GetX(), st.GetZ()
					v.mu.Unlock()
				}
				if fs := fishingEntry(snap, aID); fs != nil {
					floatMu.Lock()
					aFloatX, aFloatZ, aFloatSet = fs.GetFloatX(), fs.GetFloatZ(), true
					floatMu.Unlock()
				}
			}
			if r := msg.GetFishingResult(); r != nil && recast && r.GetPlayerId() == id {
				go func() { // cast again after the cooldown
					time.Sleep(1200 * time.Millisecond)
					_ = c.send(runCtx, castMsg)
				}()
			}
			if s := msg.GetSurfaceSign(); s != nil && !time.Now().Before(from) {
				v.mu.Lock()
				v.total++
				v.kinds[s.GetKind().String()]++
				v.farthest = math.Max(v.farthest, math.Hypot(float64(s.GetX()-v.x), float64(s.GetZ()-v.z)))
				floatMu.Lock()
				if aFloatSet && math.Hypot(float64(s.GetX()-aFloatX), float64(s.GetZ()-aFloatZ)) < 14 {
					v.nearFloat++
				}
				floatMu.Unlock()
				v.mu.Unlock()
			}
		}
	}
	va, vb := &view{}, &view{}
	var wg sync.WaitGroup
	wg.Add(2)
	counting := time.Now().Add(25 * time.Second) // once B has arrived
	go func() { defer wg.Done(); watch(a, aID, va, true, counting) }()
	go func() { defer wg.Done(); watch(b, bID, vb, false, counting) }()
	wg.Wait()

	floatMu.Lock()
	defer floatMu.Unlock()
	dist := math.Hypot(float64(vb.x-aFloatX), float64(vb.z-aFloatZ))
	fmt.Printf("A (player %d) stands at (%.1f, %.1f), float at (%.1f, %.1f)\n", aID, va.x, va.z, aFloatX, aFloatZ)
	fmt.Printf("B (player %d) ended at (%.1f, %.1f), %.1f m from A's float\n", bID, vb.x, vb.z, dist)
	fmt.Printf("counted from the moment B stopped walking, for %s:\n", *duration)
	fmt.Printf("A received %d signs %v; %d of them within 14 m of A's float; farthest %.1f m from A\n", va.total, va.kinds, va.nearFloat, va.farthest)
	fmt.Printf("B received %d signs %v; %d of them within 14 m of A's float; farthest %.1f m from B\n", vb.total, vb.kinds, vb.nearFloat, vb.farthest)
	return nil
}
