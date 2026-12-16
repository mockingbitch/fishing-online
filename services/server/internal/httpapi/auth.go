package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ufj/server/internal/auth"
	"github.com/ufj/server/internal/clientip"
	"github.com/ufj/server/internal/origin"
	"github.com/ufj/server/internal/store"
	"github.com/ufj/server/internal/uuid"
)

// maxAuthBody is the largest request body an account endpoint reads.
const maxAuthBody = 4 << 10

// Catch history limits of GET /api/v1/me/catches.
const (
	defaultCatchLimit = 20
	minCatchLimit     = 1
	maxCatchLimit     = 50
)

// CatchLister reads a player's catch history. *store.Store implements it.
type CatchLister interface {
	RecentCatches(ctx context.Context, userID uuid.UUID, limit int) ([]store.CatchSummary, error)
}

// Accounts wires the account endpoints. A nil *Accounts (the server
// started without a database) makes every one of them answer 503.
type Accounts struct {
	Service *auth.Service
	Catches CatchLister
	// Journal serves GET /api/v1/me/journal; nil answers 503.
	Journal *Journal
	// CookieSecure sets the Secure attribute of the session cookie
	// (AUTH_COOKIE_SECURE).
	CookieSecure bool
	// Origins is the allow-list of /ws, applied to every POST that carries
	// an Origin header.
	Origins *origin.Policy
	// ClientIP finds the client behind trusted proxies (TRUSTED_PROXIES)
	// for the per-address limits; nil uses the TCP peer.
	ClientIP *clientip.Resolver
}

type accountsAPI struct {
	a   *Accounts
	api *api
}

func (h *accountsAPI) routes(mux *http.ServeMux) {
	// The per-block bucket guards the two endpoints that take a password.
	// The cookie endpoints that reach the database have a bucket per
	// session cookie instead (auth.Service.AllowCookie): never per address,
	// so another client behind the same address cannot refuse a logout.
	mux.Handle("/api/v1/auth/register", h.post(postOpts{limited: true}, h.register))
	mux.Handle("/api/v1/auth/login", h.post(postOpts{limited: true}, h.login))
	mux.Handle("/api/v1/auth/logout", h.post(postOpts{clears: true}, h.logout))
	mux.Handle("/api/v1/auth/me", getOnly(h.authed(h.me)))
	mux.Handle("/api/v1/me/catches", getOnly(h.authed(h.catches)))
	mux.Handle("/api/v1/me/journal", getOnly(h.authed(h.journal)))
}

type userBody struct {
	UserID      string `json:"userId"`
	DisplayName string `json:"displayName"`
}

type catchBody struct {
	SpeciesID  string    `json:"speciesId"`
	WeightG    int32     `json:"weightG"`
	CaughtAt   time.Time `json:"caughtAt"`
	LocationID string    `json:"locationId"`
}

func (h *accountsAPI) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     auth.CookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.a != nil && h.a.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	}
}

func (h *accountsAPI) setSession(w http.ResponseWriter, token string) {
	http.SetCookie(w, h.cookie(token, int(auth.TokenTTL/time.Second)))
}

// clearSession sends the cookie with Max-Age=0.
func (h *accountsAPI) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, h.cookie("", -1))
}

// jsonContentType accepts application/json with at most charset=utf-8.
func jsonContentType(r *http.Request) bool {
	mt, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return false
	}
	for k, v := range params {
		if k != "charset" || !strings.EqualFold(v, "utf-8") {
			return false
		}
	}
	return true
}

// postOpts: clears is set for logout, whose every response removes the
// cookie; limited puts the per-IP-block bucket in front.
type postOpts struct{ clears, limited bool }

// post wraps a POST endpoint with the checks every one of them shares:
// availability, (rate,) method, Origin, Content-Type and a 4 KiB body.
func (h *accountsAPI) post(o postOpts, next func(w http.ResponseWriter, r *http.Request, body []byte)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o.clears {
			h.clearSession(w)
		}
		if h.a == nil {
			writeJSON(w, http.StatusServiceUnavailable, errorBody{Error: "unavailable"})
			return
		}
		if o.limited {
			if err := h.a.Service.AllowRequest(h.remoteIP(r)); err != nil {
				h.writeAuthError(w, r, err)
				return
			}
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			writeJSON(w, http.StatusMethodNotAllowed, errorBody{Error: "method_not_allowed"})
			return
		}
		if !h.a.Origins.Allowed(r) {
			writeJSON(w, http.StatusForbidden, errorBody{Error: "origin_not_allowed"})
			return
		}
		if !jsonContentType(r) {
			writeJSON(w, http.StatusUnsupportedMediaType, errorBody{Error: "unsupported_media_type"})
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAuthBody))
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				writeJSON(w, http.StatusRequestEntityTooLarge, errorBody{Error: "body_too_large"})
				return
			}
			writeJSON(w, http.StatusBadRequest, errorBody{Error: "invalid_body"})
			return
		}
		next(w, r, body)
	})
}

// decodeStrict reads one JSON object into v: no unknown fields, nothing
// after it.
func decodeStrict(body []byte, v any) bool {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return false
	}
	return dec.Decode(&struct{}{}) == io.EOF
}

// remoteIP is the client address every per-address limit counts by: the
// TCP peer, or, when the peer is a trusted proxy (TRUSTED_PROXIES), the
// address it forwarded (package clientip). Forwarding headers from any
// other peer are ignored, as on /ws: any client can write them.
func (h *accountsAPI) remoteIP(r *http.Request) string {
	var res *clientip.Resolver
	if h.a != nil {
		res = h.a.ClientIP
	}
	return res.ClientIP(r)
}

// writeAuthError maps a service error to its response.
func (h *accountsAPI) writeAuthError(w http.ResponseWriter, r *http.Request, err error) {
	var limited *auth.ErrRateLimited
	switch {
	case errors.As(err, &limited):
		secs := int(math.Ceil(limited.RetryAfter.Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
		writeJSON(w, http.StatusTooManyRequests, errorBody{Error: "rate_limited"})
	case errors.Is(err, auth.ErrInvalidUsername):
		writeJSON(w, http.StatusBadRequest, errorBody{Error: "invalid_username"})
	case errors.Is(err, auth.ErrInvalidPassword):
		writeJSON(w, http.StatusBadRequest, errorBody{Error: "invalid_password"})
	case errors.Is(err, auth.ErrInvalidDisplayName):
		writeJSON(w, http.StatusBadRequest, errorBody{Error: "invalid_display_name"})
	case errors.Is(err, auth.ErrUsernameTaken):
		writeJSON(w, http.StatusConflict, errorBody{Error: "username_taken"})
	case errors.Is(err, auth.ErrInvalidCredentials):
		writeJSON(w, http.StatusUnauthorized, errorBody{Error: "invalid_credentials"})
	case errors.Is(err, auth.ErrInvalidToken), errors.Is(err, auth.ErrRevoked):
		writeUnauthorized(w)
	default: // ErrBusy, ErrUnavailable, anything unexpected
		if !errors.Is(err, auth.ErrBusy) && !errors.Is(err, auth.ErrUnavailable) {
			h.api.logger.ErrorContext(r.Context(), "account endpoint", "err", err, "path", r.URL.Path)
		}
		writeJSON(w, http.StatusServiceUnavailable, errorBody{Error: "unavailable"})
	}
}

// writeUnauthorized is the one 401 of the cookie endpoints: whatever was
// wrong with the cookie, the answer is the same.
func writeUnauthorized(w http.ResponseWriter) {
	writeJSON(w, http.StatusUnauthorized, errorBody{Error: "unauthorized"})
}

func (h *accountsAPI) register(w http.ResponseWriter, r *http.Request, body []byte) {
	var req struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		DisplayName string `json:"displayName"`
	}
	if !decodeStrict(body, &req) {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: "invalid_body"})
		return
	}
	u, token, err := h.a.Service.Register(r.Context(), req.Username, req.Password, req.DisplayName, h.remoteIP(r))
	if err != nil {
		h.writeAuthError(w, r, err)
		return
	}
	h.setSession(w, token)
	writeJSON(w, http.StatusCreated, userBody{UserID: u.ID.String(), DisplayName: u.DisplayName})
}

func (h *accountsAPI) login(w http.ResponseWriter, r *http.Request, body []byte) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeStrict(body, &req) {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: "invalid_body"})
		return
	}
	u, token, err := h.a.Service.Login(r.Context(), req.Username, req.Password, h.remoteIP(r))
	if err != nil {
		h.writeAuthError(w, r, err)
		return
	}
	h.setSession(w, token)
	writeJSON(w, http.StatusOK, userBody{UserID: u.ID.String(), DisplayName: u.DisplayName})
}

func (h *accountsAPI) logout(w http.ResponseWriter, r *http.Request, body []byte) {
	if trimmed := bytes.TrimSpace(body); len(trimmed) > 0 && !decodeStrict(trimmed, &struct{}{}) {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: "invalid_body"})
		return
	}
	// The cookie was already cleared above (postOpts.clears), whatever the
	// answer; a 429 leaves the session alive elsewhere, and the client
	// tells the player so.
	if err := h.a.Service.AllowCookie(sessionCookie(r), auth.CookieLogout); err != nil {
		h.writeAuthError(w, r, err)
		return
	}
	if err := h.a.Service.Logout(r.Context(), sessionCookie(r)); err != nil {
		h.writeAuthError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func sessionCookie(r *http.Request) string {
	c, err := r.Cookie(auth.CookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// authed runs next with the account of the request's cookie, after the
// full Authenticate (signature, expiry, database, epoch). Between the
// signature check and the database the cookie's bucket is taken
// (auth.Service.AllowCookie, security review S5): a valid cookie cannot be
// replayed into a flood of database queries, and a logged-out one cannot
// spend the live session's tokens. A bad cookie is refused before, and
// costs no query.
func (h *accountsAPI) authed(next func(w http.ResponseWriter, r *http.Request, u auth.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.a == nil {
			writeJSON(w, http.StatusServiceUnavailable, errorBody{Error: "unavailable"})
			return
		}
		cookie := sessionCookie(r)
		if err := h.a.Service.AllowCookie(cookie, auth.CookieRead); err != nil {
			h.writeAuthError(w, r, err)
			return
		}
		u, err := h.a.Service.Authenticate(r.Context(), cookie)
		if err != nil {
			h.writeAuthError(w, r, err)
			return
		}
		next(w, r, u)
	}
}

func (h *accountsAPI) me(w http.ResponseWriter, _ *http.Request, u auth.User) {
	writeJSON(w, http.StatusOK, userBody{UserID: u.ID.String(), DisplayName: u.DisplayName})
}

func (h *accountsAPI) catches(w http.ResponseWriter, r *http.Request, u auth.User) {
	limit := defaultCatchLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			// A whole number too large for an int is still out of range
			// and clamped; anything that is not a whole number is refused.
			digits := strings.TrimPrefix(raw, "-")
			if !isDigits(digits) {
				writeJSON(w, http.StatusBadRequest, errorBody{Error: "invalid_limit"})
				return
			}
			n = maxCatchLimit
			if digits != raw {
				n = minCatchLimit
			}
		}
		limit = min(max(n, minCatchLimit), maxCatchLimit)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	rows, err := h.a.Catches.RecentCatches(ctx, u.ID, limit)
	if err != nil {
		h.api.logger.ErrorContext(r.Context(), "recent catches", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, errorBody{Error: "unavailable"})
		return
	}
	out := make([]catchBody, 0, len(rows))
	for _, c := range rows {
		out = append(out, catchBody{SpeciesID: c.SpeciesID, WeightG: c.WeightG, CaughtAt: c.CaughtAt.UTC(), LocationID: c.LocationID})
	}
	writeJSON(w, http.StatusOK, out)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
