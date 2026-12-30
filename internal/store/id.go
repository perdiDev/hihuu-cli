package store

import (
	"crypto/rand"
	"fmt"
	"strings"
)

// NewID generates a random RFC 4122 UUID v4 string, matching hihuu-app IDs.
func NewID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate uuid: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// ShortID returns a compact 8-character prefix for display in CLI tables.
func ShortID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}

// ResolveIDPrefix resolves a full ID or unambiguous prefix against a list of
// candidate IDs. Exact matches always take precedence.
func ResolveIDPrefix(ids []string, query string) (string, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return "", fmt.Errorf("id is required")
	}
	lowerQ := strings.ToLower(q)

	var matches []string
	for _, id := range ids {
		if id == q || strings.EqualFold(id, q) {
			return id, nil
		}
		if strings.HasPrefix(strings.ToLower(id), lowerQ) {
			matches = append(matches, id)
		}
	}

	switch len(matches) {
	case 0:
		return "", fmt.Errorf("no item found matching id %q", q)
	case 1:
		return matches[0], nil
	default:
		preview := matches
		if len(preview) > 5 {
			preview = preview[:5]
		}
		return "", fmt.Errorf("ambiguous id prefix %q matches %d items (%s)", q, len(matches), strings.Join(preview, ", "))
	}
}
