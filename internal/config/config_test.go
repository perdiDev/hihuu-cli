package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/perdidev/hihuu-cli/internal/config"
)

func TestConfigAndCredentialsStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "hihuu")
	store := &config.Store{Dir: dir}

	// Default config when file does not exist.
	cfg, err := store.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig default failed: %v", err)
	}
	if cfg.APIURL != config.DefaultAPIURL {
		t.Fatalf("got %q, want %q", cfg.APIURL, config.DefaultAPIURL)
	}

	// Save & reload config.
	if err := store.SaveConfig(config.Config{
		APIURL:         "https://api.hihuu.example/",
		GoogleClientID: "cid-123",
		DeviceName:     "linux-box",
	}); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}

	reloaded, err := store.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig reload failed: %v", err)
	}
	if reloaded.APIURL != "https://api.hihuu.example" {
		t.Fatalf("trailing slash not trimmed: %q", reloaded.APIURL)
	}
	if reloaded.GoogleClientID != "cid-123" || reloaded.DeviceName != "linux-box" {
		t.Fatalf("unexpected reloaded config: %+v", reloaded)
	}

	// Verify strict permissions on credentials file.
	if err := store.SaveCredentials(config.Credentials{
		SessionToken: "hhu_secret_token",
		SessionID:    "sess-1",
		UserID:       "u-1",
		Email:        "user@example.com",
	}); err != nil {
		t.Fatalf("SaveCredentials failed: %v", err)
	}

	info, err := os.Stat(filepath.Join(dir, "credentials.json"))
	if err != nil {
		t.Fatalf("stat credentials: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected 0600 permissions, got %o", perm)
	}

	creds, err := store.LoadCredentials()
	if err != nil {
		t.Fatalf("LoadCredentials failed: %v", err)
	}
	if creds.SessionToken != "hhu_secret_token" {
		t.Fatalf("unexpected token: %q", creds.SessionToken)
	}

	// Env override takes precedence.
	t.Setenv("HIHUU_TOKEN", "hhu_env_override")
	envCreds, err := store.LoadCredentials()
	if err != nil {
		t.Fatalf("LoadCredentials env failed: %v", err)
	}
	if envCreds.SessionToken != "hhu_env_override" {
		t.Fatalf("expected env override, got %q", envCreds.SessionToken)
	}

	// DeleteCredentials removes file cleanly.
	if err := store.DeleteCredentials(); err != nil {
		t.Fatalf("DeleteCredentials failed: %v", err)
	}
	if err := store.DeleteCredentials(); err != nil {
		t.Fatalf("second DeleteCredentials should be idempotent, got: %v", err)
	}
}
