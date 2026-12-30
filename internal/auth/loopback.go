// Package auth implements the Google OAuth 2.0 loopback authorization flow
// compatible with hihuu-backend's CLI redirect URI policy.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	googleAuthEndpoint = "https://accounts.google.com/o/oauth2/v2/auth"
	callbackPath       = "/callback"
)

// DefaultScopes are the baseline OIDC scopes requested during CLI login.
var DefaultScopes = []string{
	"openid",
	"email",
	"profile",
}

// LoopbackOptions configures a loopback OAuth authorization request.
type LoopbackOptions struct {
	ClientID  string
	Scopes    []string
	Port      int // 0 lets the OS pick a free ephemeral port
	NoBrowser bool
	OnAuthURL func(authURL string)
	OpenURLFn func(authURL string) error
}

// LoopbackResult contains the authorization code and exact redirect URI
// to send to hihuu-backend's POST /v1/auth/google.
type LoopbackResult struct {
	Code        string
	RedirectURI string
}

// AuthorizeLoopback starts a temporary 127.0.0.1 HTTP server at /callback,
// directs the user to Google's consent screen, validates the CSRF state,
// and returns the authorization code.
func AuthorizeLoopback(ctx context.Context, opts LoopbackOptions) (*LoopbackResult, error) {
	if strings.TrimSpace(opts.ClientID) == "" {
		return nil, errors.New("google client ID is required (set HIHUU_GOOGLE_CLIENT_ID or run `hihuu config set --google-client-id ...`)")
	}

	state, err := randomState(32)
	if err != nil {
		return nil, fmt.Errorf("generate oauth state: %w", err)
	}

	addr := fmt.Sprintf("127.0.0.1:%d", opts.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen on loopback %s: %w", addr, err)
	}
	tcpAddr := ln.Addr().(*net.TCPAddr)
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d%s", tcpAddr.Port, callbackPath)

	scopes := opts.Scopes
	if len(scopes) == 0 {
		scopes = DefaultScopes
	}
	authURL := BuildGoogleAuthURL(opts.ClientID, redirectURI, state, scopes)

	type callbackOutcome struct {
		code string
		err  error
	}
	resultCh := make(chan callbackOutcome, 1)
	var once sync.Once
	send := func(o callbackOutcome) {
		once.Do(func() { resultCh <- o })
	}

	mux := http.NewServeMux()
	mux.HandleFunc(callbackPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		q := r.URL.Query()
		if oauthErr := q.Get("error"); oauthErr != "" {
			desc := q.Get("error_description")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, "<html><body><h2>Hihuu login cancelled</h2><p>%s</p></body></html>",
				html.EscapeString(oauthErr))
			send(callbackOutcome{err: fmt.Errorf("google oauth error: %s (%s)", oauthErr, desc)})
			return
		}

		gotState := q.Get("state")
		if subtle.ConstantTimeCompare([]byte(gotState), []byte(state)) != 1 {
			http.Error(w, "Invalid state parameter", http.StatusBadRequest)
			send(callbackOutcome{err: errors.New("oauth state mismatch")})
			return
		}

		code := strings.TrimSpace(q.Get("code"))
		if code == "" {
			http.Error(w, "Missing authorization code", http.StatusBadRequest)
			send(callbackOutcome{err: errors.New("missing authorization code in callback")})
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, "<html><body><h2>Hihuu CLI login complete</h2><p>You can close this tab and return to your terminal.</p></body></html>")
		send(callbackOutcome{code: code})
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
		return nil, fmt.Errorf("oauth login cancelled: %w", ctx.Err())
	case out := <-resultCh:
		if out.err != nil {
			return nil, out.err
		}
		return &LoopbackResult{
			Code:        out.code,
			RedirectURI: redirectURI,
		}, nil
	}
}

// BuildGoogleAuthURL constructs the Google OAuth 2.0 authorization URL.
func BuildGoogleAuthURL(clientID, redirectURI, state string, scopes []string) string {
	v := url.Values{}
	v.Set("client_id", clientID)
	v.Set("redirect_uri", redirectURI)
	v.Set("response_type", "code")
	v.Set("scope", strings.Join(scopes, " "))
	v.Set("access_type", "offline")
	v.Set("prompt", "consent")
	v.Set("state", state)
	return googleAuthEndpoint + "?" + v.Encode()
}

// OpenBrowser attempts to open rawURL in the user's default browser.
func OpenBrowser(rawURL string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", rawURL)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
	default:
		cmd = exec.Command("xdg-open", rawURL)
	}
	return cmd.Start()
}

func randomState(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
