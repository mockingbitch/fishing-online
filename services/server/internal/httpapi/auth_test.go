package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ufj/server/internal/auth"
	"github.com/ufj/server/internal/auth/authtest"
	"github.com/ufj/server/internal/origin"
	"github.com/ufj/server/internal/store"
	"github.com/ufj/server/internal/uuid"
)

type authRig struct {
	t   *testing.T
	h   http.Handler
	svc *auth.Service
	mem *authtest.MemStore
}

func newAuthRig(t *testing.T, secure bool) *authRig {
	t.Helper()
	return newAuthRigWith(t, secure, func(c *auth.Config) { c.Limits.IPRate, c.Limits.IPBurst = 1e6, 1e6 })
}

func newAuthRigWith(t *testing.T, secure bool, tune func(*auth.Config)) *authRig {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mem := authtest.NewMemStore()
	cfg := auth.DefaultConfig([]byte("httpapi-test-key-0123456789abcdef-0123"))
	if tune != nil {
		tune(&cfg)
	}
	svc, err := auth.NewService(mem, cfg, logger)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(logger, &fakePinger{}, testInfo, nil, &Accounts{
		Service: svc, Catches: mem, CookieSecure: secure, Origins: origin.New([]string{"http://localhost:5173"}),
	}, nil)
	return &authRig{t: t, h: h, svc: svc, mem: mem}
}

type reqOpt func(*http.Request)

func withCookie(v string) reqOpt {
	return func(r *http.Request) { r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: v}) }
}
func withHeader(k, v string) reqOpt { return func(r *http.Request) { r.Header.Set(k, v) } }

func (g *authRig) call(method, target, body string, opts ...reqOpt) *httptest.ResponseRecorder {
	g.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, rd)
	req.RemoteAddr = "192.0.2.10:4000"
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, o := range opts {
		o(req)
	}
	rec := httptest.NewRecorder()
	g.h.ServeHTTP(rec, req)
	return rec
}

func sessionOf(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.CookieName {
			return c
		}
	}
	return nil
}

func errorOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body errorBody
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return body.Error
}

const regBody = `{"username":"Alice","password":"correct horse battery","displayName":"Cá Chép"}`

func (g *authRig) register() string {
	g.t.Helper()
	rec := g.call(http.MethodPost, "/api/v1/auth/register", regBody)
	if rec.Code != http.StatusCreated {
		g.t.Fatalf("register: %d %s", rec.Code, rec.Body)
	}
	return sessionOf(g.t, rec).Value
}

func TestRegisterLoginMeLogout(t *testing.T) {
	for _, secure := range []bool{true, false} {
		g := newAuthRig(t, secure)
		rec := g.call(http.MethodPost, "/api/v1/auth/register", regBody)
		if rec.Code != http.StatusCreated {
			t.Fatalf("register: %d %s", rec.Code, rec.Body)
		}
		var u struct{ UserID, DisplayName string }
		if err := json.Unmarshal(rec.Body.Bytes(), &u); err != nil || u.DisplayName != "Cá Chép" {
			t.Fatalf("register body %s", rec.Body)
		}
		if _, err := uuid.Parse(u.UserID); err != nil {
			t.Fatalf("userId %q", u.UserID)
		}
		c := sessionOf(t, rec)
		if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.MaxAge != 2592000 || c.Secure != secure {
			t.Fatalf("cookie %+v (secure %v)", c, secure)
		}
		if strings.Contains(rec.Body.String(), "alice") {
			t.Fatal("the login name is in the response")
		}
		me := g.call(http.MethodGet, "/api/v1/auth/me", "", withCookie(c.Value))
		if me.Code != 200 || !strings.Contains(me.Body.String(), u.UserID) {
			t.Fatalf("/me: %d %s", me.Code, me.Body)
		}
		login := g.call(http.MethodPost, "/api/v1/auth/login", `{"username":"alice","password":"correct horse battery"}`)
		if login.Code != 200 || sessionOf(t, login) == nil {
			t.Fatalf("login: %d %s", login.Code, login.Body)
		}
		out := g.call(http.MethodPost, "/api/v1/auth/logout", "", withCookie(c.Value))
		if out.Code != http.StatusNoContent {
			t.Fatalf("logout: %d %s", out.Code, out.Body)
		}
		if cl := sessionOf(t, out); cl == nil || cl.MaxAge != -1 || !strings.Contains(out.Header().Get("Set-Cookie"), "Max-Age=0") {
			t.Fatalf("logout cookie %v / %q", cl, out.Header().Get("Set-Cookie"))
		}
	}
}

func TestRegisterErrors(t *testing.T) {
	g := newAuthRig(t, true)
	g.register()
	cases := []struct {
		body string
		code int
		err  string
	}{
		{regBody, 409, "username_taken"},
		{`{"username":"1bad","password":"correct horse battery","displayName":"A"}`, 400, "invalid_username"},
		{`{"username":"bob","password":"short","displayName":"A"}`, 400, "invalid_password"},
		{`{"username":"bob","password":"correct horse battery","displayName":"​"}`, 400, "invalid_display_name"},
		{`{"username":"bob","password":"correct horse battery","displayName":"A","admin":true}`, 400, "invalid_body"},
		{`{"username":"bob"} {}`, 400, "invalid_body"},
		{`not json`, 400, "invalid_body"},
	}
	for _, c := range cases {
		rec := g.call(http.MethodPost, "/api/v1/auth/register", c.body)
		if rec.Code != c.code || errorOf(t, rec) != c.err {
			t.Errorf("%s: %d %s, want %d %s", c.body, rec.Code, rec.Body, c.code, c.err)
		}
	}
}

// Content-Type, body size and Origin are checked on every POST, logout
// included, and every logout response clears the cookie.
func TestPostChecks(t *testing.T) {
	g := newAuthRig(t, true)
	for _, path := range []string{"/api/v1/auth/register", "/api/v1/auth/login", "/api/v1/auth/logout"} {
		for _, ct := range []string{"", "text/plain", "application/json; charset=latin1", "application/json; foo=bar", "application/jsonx", "multipart/form-data"} {
			rec := g.call(http.MethodPost, path, "{}", withHeader("Content-Type", ct))
			if rec.Code != http.StatusUnsupportedMediaType {
				t.Errorf("%s with %q: %d", path, ct, rec.Code)
			}
			if path == "/api/v1/auth/logout" && sessionOf(t, rec) == nil {
				t.Errorf("logout 415 kept the cookie")
			}
		}
		if rec := g.call(http.MethodPost, path, "{}", withHeader("Content-Type", "Application/JSON; Charset=UTF-8")); rec.Code == http.StatusUnsupportedMediaType {
			t.Errorf("%s: charset=utf-8 refused", path)
		}
		big := `{"username":"` + strings.Repeat("a", 5000) + `"}`
		if rec := g.call(http.MethodPost, path, big); rec.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("%s with 5 KB: %d", path, rec.Code)
		}
		if rec := g.call(http.MethodPost, path, "{}", withHeader("Origin", "http://evil.example")); rec.Code != http.StatusForbidden {
			t.Errorf("%s from another origin: %d", path, rec.Code)
		}
		if rec := g.call(http.MethodGet, path, ""); rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET %s: %d", path, rec.Code)
		}
	}
	// An allowed origin passes.
	if rec := g.call(http.MethodPost, "/api/v1/auth/register", regBody, withHeader("Origin", "http://localhost:5173")); rec.Code != http.StatusCreated {
		t.Fatalf("register from the dev origin: %d %s", rec.Code, rec.Body)
	}
	// Logout takes an empty body or {} only.
	if rec := g.call(http.MethodPost, "/api/v1/auth/logout", `{"all":true}`); rec.Code != 400 || sessionOf(t, rec) == nil {
		t.Errorf("logout with a body: %d", rec.Code)
	}
	if rec := g.call(http.MethodPost, "/api/v1/me/catches", "{}"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /me/catches: %d", rec.Code)
	}
}

// Wrong name and wrong password look exactly alike.
func TestLoginFailuresAreIdentical(t *testing.T) {
	g := newAuthRig(t, true)
	g.register()
	a := g.call(http.MethodPost, "/api/v1/auth/login", `{"username":"alice","password":"wrong password!"}`)
	b := g.call(http.MethodPost, "/api/v1/auth/login", `{"username":"nobody","password":"wrong password!"}`)
	if a.Code != 401 || b.Code != 401 || a.Body.String() != b.Body.String() || errorOf(t, a) != "invalid_credentials" {
		t.Fatalf("wrong password %d %q, unknown name %d %q", a.Code, a.Body, b.Code, b.Body)
	}
	if sessionOf(t, a) != nil || sessionOf(t, b) != nil {
		t.Fatal("a failed login set a cookie")
	}
	for range 4 { // five wrong passwords for alice from this address in all
		g.call(http.MethodPost, "/api/v1/auth/login", `{"username":"alice","password":"wrong password!"}`)
	}
	rec := g.call(http.MethodPost, "/api/v1/auth/login", `{"username":"alice","password":"correct horse battery"}`)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("6th attempt with the right password: %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	}
}

// A cookie of an old epoch gets the same 401 everywhere; logout cannot be
// replayed with it.
func TestRevokedCookieIsRefusedEverywhere(t *testing.T) {
	g := newAuthRig(t, true)
	old := g.register()
	if rec := g.call(http.MethodPost, "/api/v1/auth/logout", "{}", withCookie(old)); rec.Code != 204 {
		t.Fatalf("logout: %d", rec.Code)
	}
	var bodies []string
	for _, r := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/auth/logout"}, {http.MethodGet, "/api/v1/auth/me"}, {http.MethodGet, "/api/v1/me/catches"},
	} {
		rec := g.call(r.method, r.path, "", withCookie(old))
		if rec.Code != 401 {
			t.Errorf("%s with a revoked cookie: %d", r.path, rec.Code)
		}
		if r.path == "/api/v1/auth/logout" && sessionOf(t, rec) == nil {
			t.Error("logout 401 did not clear the cookie")
		}
		bodies = append(bodies, rec.Body.String())
	}
	for _, c := range []string{"", "garbage", "v1.AAAA.BBBB"} {
		var opts []reqOpt
		if c != "" {
			opts = append(opts, withCookie(c))
		}
		bodies = append(bodies, g.call(http.MethodGet, "/api/v1/auth/me", "", opts...).Body.String())
	}
	for _, b := range bodies[1:] {
		if b != bodies[0] {
			t.Fatalf("401 bodies differ: %q vs %q", b, bodies[0])
		}
	}
}

func TestMyCatches(t *testing.T) {
	g := newAuthRig(t, true)
	token := g.register()
	u, err := g.svc.Authenticate(context.Background(), token)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	for i := range 60 {
		g.mem.AddCatch(u.ID, store.CatchSummary{SpeciesID: "common_carp", WeightG: int32(1000 + i), CaughtAt: at.Add(time.Duration(i) * time.Minute), LocationID: "freshwater_lake_01"})
	}
	for _, c := range []struct {
		q    string
		want int
	}{{"", 20}, {"?limit=1", 1}, {"?limit=0", 1}, {"?limit=-5", 1}, {"?limit=50", 50}, {"?limit=51", 50}, {"?limit=99999999999999999999", 50}} {
		rec := g.call(http.MethodGet, "/api/v1/me/catches"+c.q, "", withCookie(token))
		var rows []map[string]any
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &rows) != nil || len(rows) != c.want {
			t.Errorf("%s: %d, %d rows, want %d", c.q, rec.Code, len(rows), c.want)
		}
		if c.q == "?limit=1" && (rows[0]["speciesId"] != "common_carp" || rows[0]["weightG"] != float64(1059) || rows[0]["locationId"] != "freshwater_lake_01" || rows[0]["caughtAt"] != "2026-12-03T09:59:00Z") {
			t.Errorf("row %v", rows[0])
		}
	}
	if rec := g.call(http.MethodGet, "/api/v1/me/catches?limit=abc", "", withCookie(token)); rec.Code != 400 {
		t.Errorf("limit=abc: %d", rec.Code)
	}
}

func TestAccountEndpointsWithTheDatabaseDown(t *testing.T) {
	g := newAuthRig(t, true)
	token := g.register()
	g.mem.SetErr(errors.New("connection refused"))
	for _, r := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/auth/me", ""}, {http.MethodGet, "/api/v1/me/catches", ""},
		{http.MethodPost, "/api/v1/auth/logout", ""},
		{http.MethodPost, "/api/v1/auth/login", `{"username":"alice","password":"correct horse battery"}`},
		{http.MethodPost, "/api/v1/auth/register", `{"username":"bob","password":"correct horse battery","displayName":"B"}`},
	} {
		if rec := g.call(r.method, r.path, r.body, withCookie(token)); rec.Code != 503 {
			t.Errorf("%s with the database down: %d %s", r.path, rec.Code, rec.Body)
		}
	}
}

func TestAccountEndpointsWithoutAccounts(t *testing.T) {
	h, _ := newTestHandler(&fakePinger{})
	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/auth/me"}, {http.MethodGet, "/api/v1/me/catches"},
		{http.MethodPost, "/api/v1/auth/logout"}, {http.MethodPost, "/api/v1/auth/login"}, {http.MethodPost, "/api/v1/auth/register"},
	} {
		req := httptest.NewRequest(r.method, r.path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 503 {
			t.Errorf("%s without accounts: %d", r.path, rec.Code)
		}
	}
}

// The per-block bucket guards login and register only: it answers 429
// before any key or database row is touched. Endpoints that take a cookie
// are not rate limited by address, so a logout always revokes.
func TestLoginAndRegisterAreRateLimitedPerBlock(t *testing.T) {
	// Production bucket (2/s, burst 20) on a stopped clock.
	stopped := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	g := newAuthRigWith(t, true, func(c *auth.Config) { c.Now = func() time.Time { return stopped } })
	token := g.register() // one token
	for i := range 19 {
		if rec := g.call(http.MethodPost, "/api/v1/auth/login", `{"username":"!junk","password":"short"}`); rec.Code != 401 {
			t.Fatalf("request %d within the burst: %d", i+2, rec.Code)
		}
	}
	calls := g.mem.Calls["UserByUsername"] + g.mem.Calls["CreateUser"]
	for _, path := range []string{"/api/v1/auth/login", "/api/v1/auth/register"} {
		rec := g.call(http.MethodPost, path, regBody)
		if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
			t.Errorf("%s over the burst: %d Retry-After %q", path, rec.Code, rec.Header().Get("Retry-After"))
		}
	}
	if g.mem.Calls["UserByUsername"]+g.mem.Calls["CreateUser"] != calls {
		t.Error("a rate-limited request reached the database")
	}
	// The same address, bucket empty: the cookie endpoints still work, and
	// the logout revokes.
	if rec := g.call(http.MethodGet, "/api/v1/auth/me", "", withCookie(token)); rec.Code != 200 {
		t.Fatalf("/me with the bucket empty: %d", rec.Code)
	}
	if rec := g.call(http.MethodPost, "/api/v1/auth/logout", "", withCookie(token)); rec.Code != 204 {
		t.Fatalf("logout with the bucket empty: %d", rec.Code)
	}
	if rec := g.call(http.MethodGet, "/api/v1/auth/me", "", withCookie(token)); rec.Code != 401 {
		t.Fatalf("/me after the logout: %d, want 401", rec.Code)
	}
}
