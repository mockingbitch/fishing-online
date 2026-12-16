package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/ufj/server/internal/clientip"
	"github.com/ufj/server/internal/logging"
	"github.com/ufj/server/internal/metrics"
)

// statusRecorder remembers the status code and body size of a response.
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// RequestIDHeader carries the request id: taken from nginx ($request_id)
// when well formed, generated otherwise, and sent back on the response.
const RequestIDHeader = "X-Request-ID"

// requestID returns the id the request arrived with when a trusted proxy
// (TRUSTED_PROXIES) sent it and it is exactly 32 lower-case hex characters
// (nginx's $request_id); otherwise a fresh one. A client cannot choose the
// id that goes into every log line of its request: from any other peer the
// header is ignored, and a malformed one is replaced rather than cleaned.
// A nil resolver (no account endpoints: DATABASE_OPTIONAL, tests) trusts
// nobody.
func requestID(r *http.Request, clientIP *clientip.Resolver) string {
	if id := r.Header.Get(RequestIDHeader); validRequestID(id) && clientIP.PeerTrusted(r.RemoteAddr) {
		return id
	}
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails (Go 1.24+)
	return hex.EncodeToString(b[:])
}

func validRequestID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// healthRoutes are logged at Debug when they succeed: every open client
// asks /readyz every 5 s, which would drown the Info log.
var healthRoutes = map[string]bool{"/healthz": true, "/readyz": true}

// logRequests gives every request an id (in its context, so the handlers'
// *Context log calls carry request_id, and on the response), logs it, and
// counts it in the metrics. With trusted proxies the client address they
// forwarded is logged as "client" next to the TCP peer ("remote").
func logRequests(logger *slog.Logger, clientIP *clientip.Resolver, m *httpMetrics, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := requestID(r, clientIP)
		w.Header().Set(RequestIDHeader, id)
		// The mux writes Pattern on the request it is given, so this
		// request, not the caller's, is the one to read it from.
		r = r.WithContext(logging.WithRequestID(r.Context(), id))
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK // handler returned without writing
		}
		elapsed := time.Since(start)
		route := routeLabel(r.Pattern)
		m.observe(route, rec.status, elapsed)

		level := slog.LevelInfo
		switch {
		case rec.status >= 500:
			level = slog.LevelWarn
		case rec.status < 300 && healthRoutes[route]:
			level = slog.LevelDebug
		}
		if !logger.Enabled(r.Context(), level) {
			return
		}
		attrs := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"bytes", rec.bytes,
			"duration_ms", float64(elapsed.Microseconds()) / 1000,
			"remote", r.RemoteAddr,
		}
		if clientIP != nil {
			attrs = append(attrs, "client", clientIP.ClientIP(r))
		}
		logger.Log(r.Context(), level, "http request", attrs...)
	})
}

func recoverPanics(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v == http.ErrAbortHandler {
				panic(v) // net/http's own signal to abort the response
			}
			logger.ErrorContext(r.Context(), "handler panic",
				"panic", v, "path", r.URL.Path, "stack", string(debug.Stack()))
			writeJSON(w, http.StatusInternalServerError, errorBody{Error: "internal"})
		}()
		next.ServeHTTP(w, r)
	})
}

// httpMetrics are ufj_http_requests_total{route,code} and
// ufj_http_request_duration_seconds{route}. A nil *httpMetrics ignores
// everything.
type httpMetrics struct {
	requests *metrics.CounterVec
	duration *metrics.HistogramVec
}

// requestBuckets are the bounds of ufj_http_request_duration_seconds: a
// login hashes with argon2 (tens of milliseconds to a second under load).
var requestBuckets = []time.Duration{
	5 * time.Millisecond, 25 * time.Millisecond, 100 * time.Millisecond, 250 * time.Millisecond,
	500 * time.Millisecond, time.Second, 2500 * time.Millisecond, 5 * time.Second,
}

// The route set is the mux's own registered patterns (about a dozen), the
// codes a fixed list: the bounds only catch a programming mistake.
const (
	maxRequestSeries  = 256
	maxDurationSeries = 32
)

// accountRoutes are the patterns accountsAPI.routes registers
// (TestPresetRequestSeries checks they match). The alerts HTTP5xx and
// AuthRateLimited read them.
var accountRoutes = []string{
	"/api/v1/auth/register", "/api/v1/auth/login", "/api/v1/auth/logout",
	"/api/v1/auth/me", "/api/v1/me/catches", "/api/v1/me/journal",
}

// presetRequestSeries are the route/code pairs created at 0 at startup: a
// series that appears on its first event hides that event from increase()
// and rate(). They are the pairs the alerts count: 5xx on the account
// routes, 429 on the two password endpoints.
func presetRequestSeries() [][2]string {
	var out [][2]string
	for _, route := range accountRoutes {
		out = append(out, [2]string{route, "500"}, [2]string{route, "503"})
	}
	return append(out, [2]string{"/api/v1/auth/login", "429"}, [2]string{"/api/v1/auth/register", "429"})
}

func newHTTPMetrics(reg *metrics.Registry) *httpMetrics {
	if reg == nil {
		return nil
	}
	m := &httpMetrics{
		requests: reg.CounterVec("ufj_http_requests_total",
			"HTTP requests by mux route pattern and status code (/ws counted when the socket ends, 101 for an upgrade). 5xx on the account routes and 429 on login/register exist from startup at 0.",
			[]string{"route", "code"}, maxRequestSeries),
		duration: reg.HistogramVec("ufj_http_request_duration_seconds",
			"HTTP request duration by mux route pattern; /ws is left out (its duration is the life of the socket).",
			[]string{"route"}, requestBuckets, maxDurationSeries),
	}
	for _, rc := range presetRequestSeries() {
		m.requests.With(rc[0], rc[1])
	}
	return m
}

func (m *httpMetrics) observe(route string, status int, d time.Duration) {
	if m == nil {
		return
	}
	m.requests.With(route, codeLabel(status)).Inc()
	if route != "/ws" {
		m.duration.With(route).Observe(d)
	}
}

// routeLabel is the pattern the mux matched. Every pattern is a literal
// this package registered; a request the mux answered itself (a redirect
// to a cleaned path) has none and counts under the catch-all "/". The raw
// path is never a label (design section 2.6).
func routeLabel(pattern string) string {
	if pattern == "" {
		return "/"
	}
	return pattern
}

// knownCodes are the status codes kept as their own label value; any other
// is "other".
var knownCodes = func() map[int]string {
	m := map[int]string{}
	for _, c := range []int{101, 200, 201, 204, 301, 302, 304, 307, 308, 400, 401, 403, 404, 405, 409, 413, 415, 422, 429, 500, 502, 503, 504} {
		m[c] = strconv.Itoa(c)
	}
	return m
}()

func codeLabel(status int) string {
	if s, ok := knownCodes[status]; ok {
		return s
	}
	return "other"
}
