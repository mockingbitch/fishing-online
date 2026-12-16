package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakePinger struct {
	err   error
	calls int
}

func (f *fakePinger) Ping(context.Context) error {
	f.calls++
	return f.err
}

var testInfo = BuildInfo{Version: "0.0.0", Phase: "0", Commit: "abc123", GameDataSHA256: strings.Repeat("ab", 32)}

func newTestHandler(db Pinger) (http.Handler, *bytes.Buffer) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	return NewHandler(logger, db, testInfo, nil, nil, nil), &logs
}

func do(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var got map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body %q is not a JSON object of strings: %v", rec.Body.String(), err)
	}
	return got
}

func assertBody(t *testing.T, got, want map[string]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("body = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("body = %v, want %v", got, want)
		}
	}
}

func TestHealthzDoesNotTouchDatabase(t *testing.T) {
	db := &fakePinger{err: errors.New("db is down")}
	h, _ := newTestHandler(db)

	rec := do(t, h, http.MethodGet, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	assertBody(t, decode(t, rec), map[string]string{"status": "ok"})
	if db.calls != 0 {
		t.Errorf("healthz pinged the database %d times, want 0", db.calls)
	}
}

func TestReadyzOK(t *testing.T) {
	db := &fakePinger{}
	h, _ := newTestHandler(db)

	rec := do(t, h, http.MethodGet, "/readyz")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	assertBody(t, decode(t, rec), map[string]string{"status": "ok", "db": "ok"})
	if db.calls != 1 {
		t.Errorf("ping calls = %d, want 1", db.calls)
	}
}

// slowPinger counts pings (safely across goroutines) and holds each one
// until release is closed.
type slowPinger struct {
	calls   atomic.Int32
	release chan struct{}
}

func (p *slowPinger) Ping(ctx context.Context) error {
	p.calls.Add(1)
	select {
	case <-p.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// TestReadyzSharesOnePing: /readyz is open to browsers, so many requests
// at once must cost one database ping, and requests within the cache TTL
// none (security review S5).
func TestReadyzSharesOnePing(t *testing.T) {
	db := &slowPinger{release: make(chan struct{})}
	h, _ := newTestHandler(db)
	const callers = 50
	codes := make(chan int, callers)
	for range callers {
		go func() { codes <- do(t, h, http.MethodGet, "/readyz").Code }()
	}
	// Let every caller arrive while the first ping is held.
	deadline := time.Now().Add(2 * time.Second)
	for db.calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	close(db.release)
	for range callers {
		if code := <-codes; code != http.StatusOK {
			t.Fatalf("status %d, want 200", code)
		}
	}
	for range 20 {
		if code := do(t, h, http.MethodGet, "/readyz").Code; code != http.StatusOK {
			t.Fatalf("cached: status %d", code)
		}
	}
	if n := db.calls.Load(); n != 1 {
		t.Fatalf("%d pings for %d requests within the TTL, want 1", n, callers+20)
	}
}

// TestReadinessCacheExpires: after the TTL the next request pings again,
// and a failure is cached (and logged) like a success.
func TestReadinessCacheExpires(t *testing.T) {
	db := &fakePinger{err: errors.New("down")}
	var logs bytes.Buffer
	r := NewReadiness(db, slog.New(slog.NewTextHandler(&logs, nil)))
	now := time.Unix(1000, 0)
	r.now = func() time.Time { return now }
	for range 3 {
		if err := r.Ping(context.Background()); err == nil {
			t.Fatal("want the ping error")
		}
	}
	if db.calls != 1 || strings.Count(logs.String(), "readiness check failed") != 1 {
		t.Fatalf("calls %d, logs %q; want one ping and one log line", db.calls, logs.String())
	}
	now = now.Add(readyCacheTTL)
	db.err = nil
	if err := r.Ping(context.Background()); err != nil || db.calls != 2 {
		t.Fatalf("after the TTL: %v, calls %d", err, db.calls)
	}
}

func TestReadyzUnavailable(t *testing.T) {
	const secret = "postgres://ufj:hunter2@10.0.0.7:5432/ufj"
	cases := []struct {
		name   string
		err    error
		reason string
	}{
		{"connection refused", errors.New("dial " + secret + ": connection refused"), "unreachable"},
		{"deadline", context.DeadlineExceeded, "timeout"},
		{"wrapped deadline", errors.Join(errors.New("ping"), context.DeadlineExceeded), "timeout"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, logs := newTestHandler(&fakePinger{err: tc.err})

			rec := do(t, h, http.MethodGet, "/readyz")
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want 503", rec.Code)
			}
			assertBody(t, decode(t, rec), map[string]string{"status": "unavailable", "db": tc.reason})
			if strings.Contains(rec.Body.String(), "hunter2") {
				t.Errorf("response leaks the underlying error: %s", rec.Body.String())
			}
			if !strings.Contains(logs.String(), "readiness check failed") {
				t.Errorf("failure was not logged; logs: %s", logs.String())
			}
		})
	}
}

func TestVersion(t *testing.T) {
	h, _ := newTestHandler(&fakePinger{})

	rec := do(t, h, http.MethodGet, "/api/v1/version")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	// No goVersion (security review N1).
	want := map[string]any{"version": "0.0.0", "phase": "0", "commit": "abc123", "gameDataSha256": testInfo.GameDataSHA256, "gameDataFixtures": []any{}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v, want %v", got, want)
	}

	// Fixture data names its fixtures.
	info := testInfo
	info.GameDataFixtures = []string{"short-day"}
	h = NewHandler(slog.New(slog.DiscardHandler), &fakePinger{}, info, nil, nil, nil)
	rec = do(t, h, http.MethodGet, "/api/v1/version")
	if !strings.Contains(rec.Body.String(), `"gameDataFixtures":["short-day"]`) {
		t.Errorf("body %s does not list the fixture", rec.Body.String())
	}
}

func TestUnknownRouteIsJSON404(t *testing.T) {
	h, _ := newTestHandler(&fakePinger{})
	for _, target := range []string{"/", "/nope", "/api/v1/nope", "/healthz/extra", "/api/v1/version/"} {
		rec := do(t, h, http.MethodGet, target)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", target, rec.Code)
			continue
		}
		assertBody(t, decode(t, rec), map[string]string{"error": "not_found"})
	}
}

func TestWrongMethodIs405(t *testing.T) {
	h, _ := newTestHandler(&fakePinger{})
	for _, target := range []string{"/healthz", "/readyz", "/api/v1/version"} {
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
			rec := do(t, h, method, target)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s status = %d, want 405", method, target, rec.Code)
				continue
			}
			if allow := rec.Header().Get("Allow"); allow != "GET, HEAD" {
				t.Errorf("%s %s Allow = %q, want \"GET, HEAD\"", method, target, allow)
			}
			assertBody(t, decode(t, rec), map[string]string{"error": "method_not_allowed"})
		}
	}
}

func TestHeadIsAllowed(t *testing.T) {
	h, _ := newTestHandler(&fakePinger{})
	if rec := do(t, h, http.MethodHead, "/healthz"); rec.Code != http.StatusOK {
		t.Errorf("HEAD /healthz status = %d, want 200", rec.Code)
	}
}

func TestRequestsAreLogged(t *testing.T) {
	h, logs := newTestHandler(&fakePinger{})
	do(t, h, http.MethodGet, "/api/v1/version")

	out := logs.String()
	for _, want := range []string{"http request", "method=GET", "path=/api/v1/version", "status=200"} {
		if !strings.Contains(out, want) {
			t.Errorf("log line misses %q: %s", want, out)
		}
	}
}

func TestPanicBecomesJSON500(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	h := logRequests(logger, nil, nil, recoverPanics(logger, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})))

	rec := do(t, h, http.MethodGet, "/anything")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	assertBody(t, decode(t, rec), map[string]string{"error": "internal"})
	if !strings.Contains(logs.String(), "handler panic") || !strings.Contains(logs.String(), "status=500") {
		t.Errorf("panic not logged as expected: %s", logs.String())
	}
}

// TestOverRealServer runs the handler behind net/http's own server on a
// loopback listener, so header and body framing are checked end to end.
func TestOverRealServer(t *testing.T) {
	h, _ := newTestHandler(&fakePinger{})
	srv := httptest.NewServer(h)
	defer srv.Close()

	resp, err := srv.Client().Get(srv.URL + "/api/v1/version")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"phase":"0"`) {
		t.Errorf("status = %d body = %s", resp.StatusCode, body)
	}
}

func TestReadyzNotMigrated(t *testing.T) {
	h, _ := newTestHandler(&fakePinger{err: fmt.Errorf("readiness: %w", ErrNotMigrated)})
	rec := do(t, h, http.MethodGet, "/readyz")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	assertBody(t, decode(t, rec), map[string]string{"status": "unavailable", "db": "not_migrated"})
}
