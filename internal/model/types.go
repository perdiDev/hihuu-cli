// Package model defines the domain, backup, and API contract structs for
// hihuu-cli, kept compatible with hihuu-app's SQLite backup JSON format and
// hihuu-backend's REST API.
package model

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// IntBool marshals as SQLite integer 0/1 to match hihuu-app's backup JSON
// format, while also accepting standard JSON booleans when decoding.
type IntBool bool

func (b IntBool) MarshalJSON() ([]byte, error) {
	if b {
		return []byte("1"), nil
	}
	return []byte("0"), nil
}

func (b *IntBool) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	switch raw {
	case "1", "true":
		*b = true
		return nil
	case "0", "false", "null":
		*b = false
		return nil
	default:
		n, err := strconv.Atoi(raw)
		if err == nil {
			*b = n != 0
			return nil
		}
		return fmt.Errorf("invalid IntBool value: %s", raw)
	}
}

// JSONString wraps a slice or struct that hihuu-app stores as a JSON-encoded
// string inside a SQLite row map (e.g., checklist_json, tags_json).
type JSONString[T any] struct {
	Value T
}

func (j JSONString[T]) MarshalJSON() ([]byte, error) {
	inner, err := json.Marshal(j.Value)
	if err != nil {
		return nil, err
	}
	return json.Marshal(string(inner))
}

func (j *JSONString[T]) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		var zero T
		j.Value = zero
		return nil
	}

	// Standard format from hihuu-app: JSON-encoded string.
	if strings.HasPrefix(raw, `"`) {
		var inner string
		if err := json.Unmarshal(data, &inner); err != nil {
			return fmt.Errorf("unmarshal JSONString wrapper: %w", err)
		}
		inner = strings.TrimSpace(inner)
		if inner == "" || inner == "null" {
			var zero T
			j.Value = zero
			return nil
		}
		return json.Unmarshal([]byte(inner), &j.Value)
	}

	// Fallback: accept already-decoded JSON value.
	return json.Unmarshal(data, &j.Value)
}

// FlexTime parses ISO-8601 timestamps emitted by Dart's DateTime.toIso8601String(),
// which may omit a timezone offset.
type FlexTime struct {
	time.Time
}

var flexTimeLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02T15:04:05.999999",
	"2006-01-02T15:04:05.999",
	"2006-01-02T15:04:05",
	"2006-01-02",
}

func (ft FlexTime) MarshalJSON() ([]byte, error) {
	if ft.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(ft.UTC().Format(time.RFC3339Nano))
}

func (ft *FlexTime) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		ft.Time = time.Time{}
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("invalid timestamp: %w", err)
	}
	s = strings.TrimSpace(s)
	if s == "" {
		ft.Time = time.Time{}
		return nil
	}
	for _, layout := range flexTimeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			ft.Time = t
			return nil
		}
	}
	return fmt.Errorf("unsupported ISO-8601 timestamp: %q", s)
}

// ValidDateKey reports whether s matches YYYY-MM-DD and represents a real calendar date.
func ValidDateKey(s string) bool {
	if len(s) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}
