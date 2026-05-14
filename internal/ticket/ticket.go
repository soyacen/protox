package ticket

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"regexp"
)

// Type represents a CAS ticket type.
type Type string

const (
	TypeTGT Type = "TGT"
	TypeST  Type = "ST"
	TypePGT Type = "PGT"
	TypePT  Type = "PT"
)

// Prefix returns the standard CAS prefix for the ticket type.
func (t Type) Prefix() string {
	return string(t) + "-"
}

var ticketPattern = regexp.MustCompile(`^(TGT|ST|PGT|PT)-[A-Za-z0-9+/=_-]+$`)

// Generate creates a new ticket string like "TGT-aB3dE7fG9hJ2kL5mN8oP1qR4sT7uW0xY".
// Uses crypto/rand for 32 bytes of entropy, encoded as URL-safe base64.
func Generate(t Type) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate ticket: %w", err)
	}
	return t.Prefix() + base64.RawURLEncoding.EncodeToString(b), nil
}

// IsValidFormat checks that a ticket string matches the expected prefix and format.
func IsValidFormat(ticketID string, expectedType Type) bool {
	if !ticketPattern.MatchString(ticketID) {
		return false
	}
	prefix := expectedType.Prefix()
	return len(ticketID) > len(prefix) && ticketID[:len(prefix)] == prefix
}
