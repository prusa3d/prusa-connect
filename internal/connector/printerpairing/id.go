package printerpairing

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

const idBytes = 16

// newID is the id a pairing is addressed by on this server's API. It is not
// the printer's id for the same pairing: that one travels in plain HTTP on the
// local network, and this one is known only to the person who started the
// pairing.
func newID() (string, error) {
	buf := make([]byte, idBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("draw a pairing id: %w", err)
	}

	return hex.EncodeToString(buf), nil
}
