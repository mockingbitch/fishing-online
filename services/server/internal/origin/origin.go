// Package origin is the browser Origin rule shared by /ws and the account
// endpoints: a request may come from the server's own host or from one of
// the configured origins. A request without Origin is not from a browser
// page and is let through.
package origin

import (
	"net/http"
	"net/url"
	"strings"
)

// Policy is an allow-list of "scheme://host[:port]" origins, lower case.
type Policy struct {
	allowed map[string]struct{}
}

// New returns the policy for an already validated list (see
// wsapi.ParseOrigins).
func New(origins []string) *Policy {
	p := &Policy{allowed: make(map[string]struct{}, len(origins))}
	for _, o := range origins {
		p.allowed[strings.ToLower(o)] = struct{}{}
	}
	return p
}

// Allowed reports whether r may proceed.
func (p *Policy) Allowed(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	if err != nil || u.Host == "" {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	if p == nil {
		return false
	}
	_, ok := p.allowed[strings.ToLower(u.Scheme+"://"+u.Host)]
	return ok
}
