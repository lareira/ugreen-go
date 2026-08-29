package client

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// PinnedFingerprint returns the recorded certificate fingerprint (hex
// SHA-256 of the leaf certificate), or "" if pinning is not enabled or no
// connection has been made yet.
func (c *Client) PinnedFingerprint() string {
	c.pinMu.Lock()
	defer c.pinMu.Unlock()
	return c.pin
}

// verifyPin implements trust-on-first-use pinning: it records the server's
// leaf-certificate fingerprint on the first connection and rejects later
// connections whose fingerprint differs.
func (c *Client) verifyPin(rawCerts [][]byte, _ [][]*x509.Certificate) error {
	if len(rawCerts) == 0 {
		return errors.New("client: no peer certificate to pin")
	}
	sum := sha256.Sum256(rawCerts[0])
	fp := hex.EncodeToString(sum[:])
	c.pinMu.Lock()
	defer c.pinMu.Unlock()
	if c.pin == "" {
		c.pin = fp
		return nil
	}
	if !strings.EqualFold(c.pin, fp) {
		return fmt.Errorf("client: certificate fingerprint mismatch: got %s, pinned %s", fp, c.pin)
	}
	return nil
}
