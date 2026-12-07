package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"strings"
	"sync"
	"time"
)

// The probe plays as fixed accounts probe01..probe24, all with -password.
// Each is logged in on first use, or registered if it does not exist yet.
// A development server (Makefile) has registration limits high enough for
// that; against production limits, create the accounts beforehand.
const maxProbeAccounts = 24

var probeAccounts = struct {
	sync.Mutex
	cookies map[int]string
	next    int
}{cookies: map[int]string{}}

var apiClient = &http.Client{Timeout: 15 * time.Second}

func probeName(n int) string { return fmt.Sprintf("probe%02d", n) }

// apiBase is -http, or the scheme and host of -url.
func apiBase() string {
	if *httpBase != "" {
		return strings.TrimRight(*httpBase, "/")
	}
	u, err := neturl.Parse(*url)
	if err != nil {
		return "http://127.0.0.1:8080"
	}
	scheme := "http"
	if u.Scheme == "wss" {
		scheme = "https"
	}
	return scheme + "://" + u.Host
}

// apiCall sends one JSON request and returns status, body and the session
// cookie the server set (if any).
func apiCall(ctx context.Context, method, path string, body any, cookie string) (int, []byte, *http.Cookie, error) {
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, nil, err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, apiBase()+path, rd)
	if err != nil {
		return 0, nil, nil, err
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		req.Header.Set("Cookie", "ufj_session="+cookie)
	}
	resp, err := apiClient.Do(req)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var session *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "ufj_session" {
			session = c
		}
	}
	return resp.StatusCode, data, session, nil
}

// login logs account n in, registering it first if needed, and returns the
// cookie value.
func login(ctx context.Context, n int) (string, error) {
	user := probeName(n)
	status, body, c, err := apiCall(ctx, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": user, "password": *password}, "")
	if err != nil {
		return "", err
	}
	if status == http.StatusOK && c != nil {
		return c.Value, nil
	}
	if status != http.StatusUnauthorized {
		return "", fmt.Errorf("login %s: HTTP %d %s", user, status, strings.TrimSpace(string(body)))
	}
	status, body, c, err = apiCall(ctx, http.MethodPost, "/api/v1/auth/register",
		map[string]string{"username": user, "password": *password, "displayName": fmt.Sprintf("Probe %02d", n)}, "")
	if err != nil {
		return "", err
	}
	if status == http.StatusConflict {
		return "", fmt.Errorf("account %s exists with another password than -password", user)
	}
	if status != http.StatusCreated || c == nil {
		return "", fmt.Errorf("register %s: HTTP %d %s", user, status, strings.TrimSpace(string(body)))
	}
	fmt.Printf("(registered account %s)\n", user)
	return c.Value, nil
}

// cookieFor returns the cached cookie of account n, logging in once.
func cookieFor(ctx context.Context, n int) (string, error) {
	probeAccounts.Lock()
	defer probeAccounts.Unlock()
	if c, ok := probeAccounts.cookies[n]; ok {
		return c, nil
	}
	c, err := login(ctx, n)
	if err != nil {
		return "", err
	}
	probeAccounts.cookies[n] = c
	return c, nil
}

// forget drops a cached cookie (after a logout).
func forget(n int) {
	probeAccounts.Lock()
	delete(probeAccounts.cookies, n)
	probeAccounts.Unlock()
}

var errNoAccounts = errors.New("all probe accounts are in use (probe01..probe24)")

// nextAccount hands out the next unused account number.
func nextAccount() (int, error) {
	probeAccounts.Lock()
	defer probeAccounts.Unlock()
	if probeAccounts.next >= maxProbeAccounts {
		return 0, errNoAccounts
	}
	probeAccounts.next++
	return probeAccounts.next, nil
}
