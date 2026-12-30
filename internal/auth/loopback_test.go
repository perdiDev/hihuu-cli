package auth_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/perdidev/hihuu-cli/internal/auth"
)

func TestAuthorizeLoopbackSuccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	res, err := auth.AuthorizeLoopback(ctx, auth.LoopbackOptions{
		ClientID:  "test-client-id.apps.googleusercontent.com",
		NoBrowser: false,
		OpenURLFn: func(authURL string) error {
			// Simulate browser redirect back to local callback with matching state.
			go func() {
				u, err := url.Parse(authURL)
				if err != nil {
					return
				}
				q := u.Query()
				cbURL := q.Get("redirect_uri") + "?code=auth-code-xyz&state=" + url.QueryEscape(q.Get("state"))
				resp, err := http.Get(cbURL)
				if err == nil {
					_ = resp.Body.Close()
				}
			}()
			return nil
		},
	})
	if err != nil {
		t.Fatalf("AuthorizeLoopback failed: %v", err)
	}
	if res.Code != "auth-code-xyz" {
		t.Fatalf("got code %q, want %q", res.Code, "auth-code-xyz")
	}
	if !strings.HasPrefix(res.RedirectURI, "http://127.0.0.1:") || !strings.HasSuffix(res.RedirectURI, "/callback") {
		t.Fatalf("unexpected redirect URI: %q", res.RedirectURI)
	}
}

func TestAuthorizeLoopbackRejectsStateMismatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := auth.AuthorizeLoopback(ctx, auth.LoopbackOptions{
		ClientID: "test-client-id",
		OpenURLFn: func(authURL string) error {
			go func() {
				u, _ := url.Parse(authURL)
				cbURL := u.Query().Get("redirect_uri") + "?code=abc&state=tampered"
				resp, err := http.Get(cbURL)
				if err == nil {
					_ = resp.Body.Close()
				}
			}()
			return nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "state mismatch") {
		t.Fatalf("expected state mismatch error, got: %v", err)
	}
}
