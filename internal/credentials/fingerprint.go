package credentials

import (
	"encoding/hex"
	"fmt"
	"strings"
)

// NormalizeFingerprint canonicalizes a certificate fingerprint to the
// lowercase hex form the client expects: colons, spaces, and hyphens are
// ignored, and the result must be 64 hex digits (SHA-256). Users may pass
// the common colon-separated display form.
func NormalizeFingerprint(s string) (string, error) {
	clean := strings.NewReplacer(":", "", " ", "", "-", "").Replace(strings.TrimSpace(s))
	if clean == "" {
		return "", fmt.Errorf("fingerprint is empty")
	}
	if len(clean) != 64 {
		return "", fmt.Errorf("fingerprint must be 64 hex digits (SHA-256), got %d", len(clean))
	}
	if _, err := hex.DecodeString(clean); err != nil {
		return "", fmt.Errorf("fingerprint is not hex: %w", err)
	}
	return strings.ToLower(clean), nil
}

// FormatFingerprint renders a fingerprint in the familiar uppercase,
// colon-separated display form. An invalid value is returned unchanged so
// callers can still show what they were given.
func FormatFingerprint(fp string) string {
	norm, err := NormalizeFingerprint(fp)
	if err != nil {
		return fp
	}
	var b strings.Builder
	for i := 0; i < len(norm); i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(strings.ToUpper(norm[i : i+2]))
	}
	return b.String()
}
