package httpapi

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ufj/server/internal/clientip"
	"github.com/ufj/server/internal/logging"
	"github.com/ufj/server/internal/metrics"
)

func metricsHandler(t *testing.T, level slog.Level, ws http.Handler) (http.Handler, *metrics.Registry, *bytes.Buffer) {
	t.Helper()
	var logs bytes.Buffer
	reg := metrics.NewRegistry()
	logger := logging.New(&logs, level, "text")
	return NewHandler(logger, &fakePinger{}, testInfo, ws, nil, reg), reg, &logs
}

func scrape(t *testing.T, reg *metrics.Registry) string {
	t.Helper()
	var b strings.Builder
	if err := reg.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestHTTPMetricsLabels(t *testing.T) {
	ws := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusSwitchingProtocols) })
	h, reg, _ := metricsHandler(t, slog.LevelInfo, ws)
	do(t, h, http.MethodGet, "/api/v1/version")
	do(t, h, http.MethodGet, "/api/v1/version")
	do(t, h, http.MethodPost, "/api/v1/version")    // 405
	do(t, h, http.MethodGet, "/khong-co")           // the catch-all
	do(t, h, http.MethodGet, "/users/123/secret")   // never its own label
	do(t, h, http.MethodGet, "/api/v1/auth/login")  // no accounts: 503 from the account routes
	do(t, h, http.MethodGet, "/ws")                 // counted, not timed
	do(t, h, http.MethodGet, "/api//v1/../version") // the mux redirects; no pattern
	out := scrape(t, reg)
	for _, want := range []string{
		`ufj_http_requests_total{route="/api/v1/version",code="200"} 2`,
		`ufj_http_requests_total{route="/api/v1/version",code="405"} 1`,
		`ufj_http_requests_total{route="/",code="404"} 2`,
		`ufj_http_requests_total{route="/ws",code="101"} 1`,
		`ufj_http_request_duration_seconds_count{route="/api/v1/version"} 3`,
		`ufj_http_request_duration_seconds_count{route="/"} `,
	} {
		if !strings.Contains(out, "\n"+want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, `ufj_http_request_duration_seconds_bucket{route="/ws"`) {
		t.Errorf("/ws has a duration histogram:\n%s", out)
	}
	// Searched as label text only: a duration sum can contain the digits 123 (2.0123e-05).
	if strings.Contains(out, "khong-co") || strings.Contains(out, "/users") || strings.Contains(out, "secret") {
		t.Errorf("a raw path became a label:\n%s", out)
	}
	// Every route label is a registered pattern.
	for _, m := range regexp.MustCompile(`route="([^"]*)"`).FindAllStringSubmatch(out, -1) {
		switch m[1] {
		case "/", "/api/v1/version", "/ws":
		default:
			if !slices.Contains(accountRoutes, m[1]) {
				t.Errorf("unexpected route label %q", m[1])
			}
		}
	}
}

// TestPresetRequestSeries: the series the alerts read exist at 0 before any
// request, and each preset route is a pattern the mux really registers (a
// request to it is counted under that label, not the catch-all).
func TestPresetRequestSeries(t *testing.T) {
	h, reg, _ := metricsHandler(t, slog.LevelInfo, nil)
	out := scrape(t, reg)
	for _, rc := range presetRequestSeries() {
		want := `ufj_http_requests_total{route="` + rc[0] + `",code="` + rc[1] + `"} 0`
		if !strings.Contains(out, "\n"+want+"\n") {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	for _, want := range []string{`route="/api/v1/auth/login",code="429"`, `route="/api/v1/auth/register",code="429"`,
		`route="/api/v1/me/journal",code="500"`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing preset %s", want)
		}
	}
	for _, route := range accountRoutes {
		do(t, h, http.MethodGet, route)
	}
	out = scrape(t, reg)
	for _, route := range accountRoutes {
		counted := regexp.MustCompile(`\nufj_http_requests_total\{route="` + regexp.QuoteMeta(route) + `",code="[^"]+"\} [1-9]`)
		if !counted.MatchString(out) {
			t.Errorf("a request to %s was not counted under its own route:\n%s", route, out)
		}
	}
	if strings.Contains(out, `ufj_http_requests_total{route="/",`) {
		t.Errorf("an account route fell into the catch-all:\n%s", out)
	}
}

func TestCodeLabel(t *testing.T) {
	for code, want := range map[int]string{200: "200", 429: "429", 503: "503", 418: "other", 299: "other", 599: "other"} {
		if got := codeLabel(code); got != want {
			t.Errorf("codeLabel(%d) = %q, want %q", code, got, want)
		}
	}
}

// requestIDHandler is logRequests in front of a 200, with a resolver that
// trusts the given proxies. httptest requests come from 192.0.2.1.
func requestIDHandler(t *testing.T, trusted string) (http.Handler, *bytes.Buffer) {
	t.Helper()
	res, err := clientip.Parse(trusted)
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	logger := logging.New(&logs, slog.LevelInfo, "text")
	return logRequests(logger, res, nil, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})), &logs
}

func TestRequestID(t *testing.T) {
	idRE := regexp.MustCompile(`^[0-9a-f]{32}$`)
	good := "0123456789abcdef0123456789abcdef"
	send := func(h http.Handler, id string) string {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
		if id != "" {
			req.Header.Set(RequestIDHeader, id)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Header().Get(RequestIDHeader)
	}

	// From a trusted proxy (nginx): kept, echoed, logged.
	proxied, logs := requestIDHandler(t, "192.0.2.0/24")
	if got := send(proxied, good); got != good {
		t.Fatalf("echoed id %q, want %q", got, good)
	}
	if !strings.Contains(logs.String(), "request_id="+good) {
		t.Fatalf("id not in the request log:\n%s", logs.String())
	}

	// The same header from a peer that is not a trusted proxy (or with no
	// proxy trusted at all) is ignored: a client cannot pick its id.
	for _, trusted := range []string{"10.0.0.0/8", ""} {
		h, logs := requestIDHandler(t, trusted)
		got := send(h, good)
		if got == good || !idRE.MatchString(got) {
			t.Errorf("trusted %q: client-chosen id accepted: %q", trusted, got)
		}
		if strings.Contains(logs.String(), good) {
			t.Errorf("trusted %q: client-chosen id logged:\n%s", trusted, logs.String())
		}
	}

	// From the trusted proxy, anything malformed is replaced, never logged.
	for _, bad := range []string{
		"0123456789ABCDEF0123456789ABCDEF", // upper case
		"0123456789abcdef",                 // short
		good + "0",                         // long
		"0123456789abcdef0123456789abcdeg", // not hex
		"x\" msg=\"forged\nlevel=ERROR",    // log injection
	} {
		logs.Reset()
		got := send(proxied, bad)
		if !idRE.MatchString(got) || got == bad {
			t.Errorf("%q: response id %q, want a fresh one", bad, got)
		}
		if strings.Contains(logs.String(), bad) || !strings.Contains(logs.String(), "request_id="+got) {
			t.Errorf("%q: log %s", bad, logs.String())
		}
	}

	// None: generated, and different per request.
	a, b := send(proxied, ""), send(proxied, "")
	if !idRE.MatchString(a) || !idRE.MatchString(b) || a == b {
		t.Fatalf("generated ids %q, %q", a, b)
	}
}

// TestReadinessSharedWithMetrics: the Readiness given to NewHandler is the
// one /readyz uses, so /readyz and a metric reading it (ufj_db_up) together
// ping the database at most once per cache period, however many ask at once.
func TestReadinessSharedWithMetrics(t *testing.T) {
	db := &countingPinger{delay: 20 * time.Millisecond}
	ready := NewReadiness(db, slog.New(slog.DiscardHandler))
	now := time.Unix(1_700_000_000, 0)
	var mu sync.Mutex
	ready.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	reg := metrics.NewRegistry()
	reg.GaugeFunc("ufj_db_up", "up", func() float64 {
		if ready.Ping(context.Background()) != nil {
			return 0
		}
		return 1
	})
	h := NewHandler(slog.New(slog.DiscardHandler), ready, testInfo, nil, nil, nil)

	round := func() {
		var wg sync.WaitGroup
		for i := 0; i < 200; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if i%2 == 0 {
					if out := scrape(t, reg); !strings.Contains(out, "\nufj_db_up 1\n") {
						t.Errorf("scrape: %s", out)
					}
					return
				}
				if rec := do(t, h, http.MethodGet, "/readyz"); rec.Code != http.StatusOK {
					t.Errorf("/readyz: %d", rec.Code)
				}
			}()
		}
		wg.Wait()
	}
	round()
	if n := db.calls.Load(); n != 1 {
		t.Fatalf("100 scrapes + 100 /readyz at once: %d pings, want 1", n)
	}
	mu.Lock()
	now = now.Add(readyCacheTTL)
	mu.Unlock()
	round()
	if n := db.calls.Load(); n != 2 {
		t.Fatalf("after one cache period: %d pings, want 2", n)
	}
}

type countingPinger struct {
	delay time.Duration
	calls atomic.Int64
}

func (p *countingPinger) Ping(context.Context) error {
	p.calls.Add(1)
	time.Sleep(p.delay)
	return nil
}

// TestRequestIDReachesHandlers: an error a handler logs with its request's
// context carries the same id as the "http request" line.
func TestRequestIDReachesHandlers(t *testing.T) {
	var logs bytes.Buffer
	logger := logging.New(&logs, slog.LevelInfo, "text")
	h := logRequests(logger, nil, nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logger.ErrorContext(r.Context(), "account endpoint", "err", "boom")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	rec := do(t, h, http.MethodGet, "/x")
	id := rec.Header().Get(RequestIDHeader)
	if n := strings.Count(logs.String(), "request_id="+id); n != 2 {
		t.Fatalf("id %s in %d lines, want 2:\n%s", id, n, logs.String())
	}
}

func TestHealthLoggedAtDebug(t *testing.T) {
	h, _, logs := metricsHandler(t, slog.LevelInfo, nil)
	do(t, h, http.MethodGet, "/healthz")
	do(t, h, http.MethodGet, "/readyz")
	if strings.Contains(logs.String(), "http request") {
		t.Fatalf("healthy /healthz or /readyz logged at Info:\n%s", logs)
	}
	// A failing readiness check is still an Info line (503 is Warn).
	var buf bytes.Buffer
	failing := NewHandler(logging.New(&buf, slog.LevelInfo, "text"), &fakePinger{err: ErrNotMigrated}, testInfo, nil, nil, nil)
	do(t, failing, http.MethodGet, "/readyz")
	if !strings.Contains(buf.String(), "path=/readyz") || !strings.Contains(buf.String(), "status=503") {
		t.Fatalf("failing /readyz not logged:\n%s", buf.String())
	}
	// At Debug the healthy ones appear.
	hd, _, dlogs := metricsHandler(t, slog.LevelDebug, nil)
	do(t, hd, http.MethodGet, "/healthz")
	if !strings.Contains(dlogs.String(), "level=DEBUG") || !strings.Contains(dlogs.String(), "path=/healthz") {
		t.Fatalf("/healthz not logged at Debug:\n%s", dlogs)
	}
}
