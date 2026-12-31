// Package config manages XDG-compliant configuration and secure credential
// persistence for hihuu-cli.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultAPIURL is the default Hihuu backend URL when neither config.json nor
// HIHUU_API_URL is set. Official releases or local builds can override it via:
//
//	-ldflags "-X github.com/perdidev/hihuu-cli/internal/config.DefaultAPIURL=http://127.0.0.1:8787"
var DefaultAPIURL = "https://hihuu.xihuu.biz.id"

const (
	appDirName = "hihuu"
	configFile = "config.json"
	credsFile  = "credentials.json"
)

// Config holds non-sensitive CLI configuration.
type Config struct {
	APIURL         string `json:"apiUrl"`
	GoogleClientID string `json:"googleClientId,omitempty"`
	DeviceName     string `json:"deviceName,omitempty"`
	AutoSync       bool   `json:"autoSync,omitempty"`
}

// Credentials holds the sensitive session token and account metadata.
// Persisted with 0600 file permissions inside a 0700 directory.
type Credentials struct {
	SessionToken string `json:"sessionToken"`
	SessionID    string `json:"sessionId,omitempty"`
	UserID       string `json:"userId,omitempty"`
	Email        string `json:"email,omitempty"`
	ExpiresAt    int64  `json:"expiresAt,omitempty"`
}

// Store reads and writes Config and Credentials under a base directory.
type Store struct {
	Dir string
}

// DefaultStore returns a Store rooted at os.UserConfigDir()/hihuu
// (or HIHUU_CONFIG_DIR if set).
func DefaultStore() (*Store, error) {
	if override := strings.TrimSpace(os.Getenv("HIHUU_CONFIG_DIR")); override != "" {
		return &Store{Dir: override}, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user config dir: %w", err)
	}
	return &Store{Dir: filepath.Join(base, appDirName)}, nil
}

// LoadConfig loads config.json and applies environment variable overrides
// (HIHUU_API_URL, HIHUU_GOOGLE_CLIENT_ID, HIHUU_DEVICE_NAME).
func (s *Store) LoadConfig() (Config, error) {
	cfg := Config{
		APIURL: DefaultAPIURL,
	}

	path := filepath.Join(s.Dir, configFile)
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &cfg); err != nil {
			return Config{}, fmt.Errorf("parse config %s: %w", path, err)
		}
	}

	if v := strings.TrimSpace(os.Getenv("HIHUU_API_URL")); v != "" {
		cfg.APIURL = v
	}
	if v := strings.TrimSpace(os.Getenv("HIHUU_GOOGLE_CLIENT_ID")); v != "" {
		cfg.GoogleClientID = v
	}
	if v := strings.TrimSpace(os.Getenv("HIHUU_DEVICE_NAME")); v != "" {
		cfg.DeviceName = v
	}
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("HIHUU_AUTO_SYNC"))); v != "" {
		switch v {
		case "1", "true", "yes", "on":
			cfg.AutoSync = true
		case "0", "false", "no", "off":
			cfg.AutoSync = false
		}
	}
	cfg.APIURL = strings.TrimRight(strings.TrimSpace(cfg.APIURL), "/")
	if cfg.APIURL == "" {
		cfg.APIURL = DefaultAPIURL
	}
	return cfg, nil
}

// SaveConfig atomically writes config.json with 0600 permissions.
func (s *Store) SaveConfig(cfg Config) error {
	cfg.APIURL = strings.TrimRight(strings.TrimSpace(cfg.APIURL), "/")
	if cfg.APIURL == "" {
		cfg.APIURL = DefaultAPIURL
	}
	return s.writeJSONAtomic(filepath.Join(s.Dir, configFile), cfg, 0o600)
}

// LoadCredentials loads credentials.json, applying HIHUU_TOKEN override if set.
// Returns os.ErrNotExist if neither HIHUU_TOKEN nor credentials.json exists.
func (s *Store) LoadCredentials() (Credentials, error) {
	if envToken := strings.TrimSpace(os.Getenv("HIHUU_TOKEN")); envToken != "" {
		return Credentials{SessionToken: envToken}, nil
	}

	path := filepath.Join(s.Dir, credsFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return Credentials{}, err
	}
	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return Credentials{}, fmt.Errorf("parse credentials %s: %w", path, err)
	}
	if strings.TrimSpace(creds.SessionToken) == "" {
		return Credentials{}, os.ErrNotExist
	}
	return creds, nil
}

// SaveCredentials atomically writes credentials.json with strict 0600 permissions.
func (s *Store) SaveCredentials(creds Credentials) error {
	return s.writeJSONAtomic(filepath.Join(s.Dir, credsFile), creds, 0o600)
}

// DeleteCredentials removes credentials.json if present.
func (s *Store) DeleteCredentials() error {
	err := os.Remove(filepath.Join(s.Dir, credsFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// DefaultDeviceName returns the OS hostname or "hihuu-cli" as fallback.
func DefaultDeviceName() string {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		return "hihuu-cli"
	}
	if len(host) > 120 {
		host = host[:120]
	}
	return host
}

func (s *Store) writeJSONAtomic(target string, v any, mode os.FileMode) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return fmt.Errorf("create config dir %s: %w", s.Dir, err)
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("encode json: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(s.Dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return fmt.Errorf("replace %s: %w", target, err)
	}
	cleanup = false
	return nil
}
