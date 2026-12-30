package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// WebCallbackOptions configures the backend-mediated web login flow.
// The backend handles Google OAuth and redirects back to 127.0.0.1:<port>/callback
// with a short-lived one-time exchange code.
type WebCallbackOptions struct {
	APIURL     string
	DeviceName string
	Port       int // 0 picks an ephemeral port
	NoBrowser  bool
	OnAuthURL  func(authURL string)
	OpenURLFn  func(authURL string) error
}

// AuthorizeWebCallback starts a local loopback listener, opens the backend's
// /v1/auth/cli/start URL, validates CSRF state, and returns the one-time exchange code.
func AuthorizeWebCallback(ctx context.Context, opts WebCallbackOptions) (string, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.APIURL), "/")
	if baseURL == "" {
		return "", errors.New("API URL is required (run `hihuu config set --api-url ...` or set HIHUU_API_URL)")
	}

	state, err := randomState(32)
	if err != nil {
		return "", fmt.Errorf("generate oauth state: %w", err)
	}

	addr := fmt.Sprintf("127.0.0.1:%d", opts.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", fmt.Errorf("listen on loopback %s: %w", addr, err)
	}
	tcpAddr := ln.Addr().(*net.TCPAddr)

	startURL, err := url.Parse(baseURL + "/v1/auth/cli/start")
	if err != nil {
		_ = ln.Close()
		return "", fmt.Errorf("invalid API URL %q: %w", baseURL, err)
	}
	q := startURL.Query()
	q.Set("port", fmt.Sprintf("%d", tcpAddr.Port))
	q.Set("state", state)
	if name := strings.TrimSpace(opts.DeviceName); name != "" {
		q.Set("deviceName", name)
	}
	startURL.RawQuery = q.Encode()
	authURL := startURL.String()

	type outcome struct {
		code string
		err  error
	}
	resultCh := make(chan outcome, 1)
	var once sync.Once
	send := func(o outcome) {
		once.Do(func() { resultCh <- o })
	}

	mux := http.NewServeMux()
	mux.HandleFunc(callbackPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		qp := r.URL.Query()
		if oauthErr := qp.Get("error"); oauthErr != "" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, "<html><body><h2>Hihuu login cancelled</h2><p>%s</p></body></html>",
				html.EscapeString(oauthErr))
			send(outcome{err: fmt.Errorf("login cancelled: %s", oauthErr)})
			return
		}
		if subtle.ConstantTimeCompare([]byte(qp.Get("state")), []byte(state)) != 1 {
			http.Error(w, "Invalid state parameter", http.StatusBadRequest)
			send(outcome{err: errors.New("oauth state mismatch")})
			return
		}
		code := strings.TrimSpace(qp.Get("code"))
		if code == "" {
			http.Error(w, "Missing exchange code", http.StatusBadRequest)
			send(outcome{err: errors.New("missing exchange code in callback")})
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, "<html><body><h2>Hihuu CLI login complete</h2><p>You can close this tab and return to your terminal.</p></body></html>")
		send(outcome{code: code})
	})

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = srv.Serve(ln)
	}()
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	if opts.OnAuthURL != nil {
		opts.OnAuthURL(authURL)
	}
	if !opts.NoBrowser {
		opener := opts.OpenURLFn
		if opener == nil {
			opener = OpenBrowser
		}
		_ = opener(authURL)
	}

	select {
	case <-ctx.Done():
		return "", fmt.Errorf("web login cancelled: %w", ctx.Err())
	case out := <-resultCh:
		if out.err != nil {
			return "", out.err
		}
		return out.code, nil
	}
}
