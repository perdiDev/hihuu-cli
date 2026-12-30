package auth

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func TestAuthorizeWebCallbackSuccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var capturedURL string
	code, err := AuthorizeWebCallback(ctx, WebCallbackOptions{
		APIURL:     "https://api.hihuu.app",
		DeviceName: "Test Laptop",
		OpenURLFn: func(authURL string) error {
			capturedURL = authURL
			go func() {
				u, err := url.Parse(authURL)
				if err != nil {
					return
				}
				port := u.Query().Get("port")
				state := u.Query().Get("state")
				cb := "http://127.0.0.1:" + port + "/callback?code=one-time-code-123&state=" + url.QueryEscape(state)
				resp, err := http.Get(cb)
				if err == nil {
					_ = resp.Body.Close()
				}
			}()
			return nil
		},
	})
	if err != nil {
		t.Fatalf("AuthorizeWebCallback err = %v", err)
	}
	if code != "one-time-code-123" {
		t.Fatalf("code = %q, want one-time-code-123", code)
	}
	u, err := url.Parse(capturedURL)
	if err != nil || u.Path != "/v1/auth/cli/start" || u.Query().Get("deviceName") != "Test Laptop" {
		t.Fatalf("unexpected start URL: %q (err=%v)", capturedURL, err)
	}
}
