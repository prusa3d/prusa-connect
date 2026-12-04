package printerpairing

import (
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"strings"
)

// PrusaPair1 is the firmware's pairing protocol: an ECDH key agreement on
// P-256, a commitment from the printer, and a six-digit code both sides compute
// from the transcript and a person compares. The formulas follow the
// firmware's lib/WUI/link_content/pairing_crypto.hpp, and the test vector its
// unit test checks is in testdata/vector.json.
const (
	protocolMagic = "PrusaPair1"

	// clientConnect is the client byte of the transcript for Prusa Connect.
	// PrusaLink is 0.
	clientConnect byte = 1

	// nonceBytes is the length of either side's nonce.
	nonceBytes = 16

	// codeModulus is what the first four bytes of the transcript are reduced
	// by to make the six-digit code.
	codeModulus = 1_000_000

	connectKeyLabel = "PrusaPair1 connect"
)

// ErrTampered is a printer whose nonce does not open the commitment it sent
// before it saw this server's nonce. Something between the two rewrote the
// exchange, so no code is shown.
var ErrTampered = errors.New("printerpairing: the printer's answer does not match its commitment")

// context is what the transcript binds besides the keys and the nonces: the
// exact name and server address the request carried, and the hash of this
// server's own authority when the printer is asked to trust it.
type transcriptContext struct {
	Name    string
	Connect Connect
	// CA is the SHA-256 of the authority's DER, or nil.
	CA []byte
}

// newKey draws the ephemeral key of one pairing.
func newKey() (*ecdh.PrivateKey, error) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("draw a pairing key: %w", err)
	}

	return key, nil
}

// newNonce draws this server's nonce.
func newNonce() ([]byte, error) {
	nonce := make([]byte, nonceBytes)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("draw a pairing nonce: %w", err)
	}

	return nonce, nil
}

func mac(key []byte, parts ...[]byte) []byte {
	h := hmac.New(sha256.New, key)
	for _, part := range parts {
		h.Write(part)
	}

	return h.Sum(nil)
}

// commitment is HMAC(n_p, pk_p | pk_c).
func commitment(printerNonce, printerKey, clientKey []byte) []byte {
	return mac(printerNonce, printerKey, clientKey)
}

// checkCommitment reports ErrTampered when the printer's nonce does not open
// the commitment it sent.
func checkCommitment(commit, printerNonce, printerKey, clientKey []byte) error {
	if subtle.ConstantTimeCompare(commitment(printerNonce, printerKey, clientKey), commit) != 1 {
		return ErrTampered
	}

	return nil
}

// transcript is SHA-256 over the magic, the context and both sides' keys and
// nonces, each string prefixed by its length in one byte.
func transcript(c transcriptContext, clientKey, printerKey, clientNonce, printerNonce []byte) []byte {
	h := sha256.New()
	h.Write([]byte(protocolMagic))
	h.Write([]byte{clientConnect})
	writePrefixed(h, []byte(c.Name))
	writePrefixed(h, []byte(c.Connect.Host))

	var port [2]byte

	binary.BigEndian.PutUint16(port[:], uint16(c.Connect.Port)) //nolint:gosec // checkConnect bounds the port.
	h.Write(port[:])

	tls := byte(0)
	if c.Connect.TLS {
		tls = 1
	}

	h.Write([]byte{tls})
	writePrefixed(h, c.CA)
	h.Write(clientKey)
	h.Write(printerKey)
	h.Write(clientNonce)
	h.Write(printerNonce)

	return h.Sum(nil)
}

// writePrefixed writes value after its length in one byte. checkName and
// checkConnect bound the name and the host to 20 bytes, and the authority's
// hash is 32, so the length always fits.
func writePrefixed(h hash.Hash, value []byte) {
	h.Write([]byte{byte(len(value))}) //nolint:gosec // every caller's value is under 256 bytes, see above.
	h.Write(value)
}

// sasCode is the six digits both sides show, zero-padded.
func sasCode(transcript []byte) string {
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(transcript[:4])%codeModulus)
}

// connectKey is the key the printer proves its registration with:
// HMAC(prk, "PrusaPair1 connect" | 0x01), where prk = HMAC(transcript, z).
func connectKey(transcript, shared []byte) []byte {
	prk := mac(transcript, shared)

	return mac(prk, []byte(connectKeyLabel), []byte{1})
}

// Proof is the Pairing-Proof a printer sends with its registration:
// hex(HMAC(connect_key, fingerprint)).
func Proof(key []byte, fingerprint string) string {
	return hex.EncodeToString(mac(key, []byte(fingerprint)))
}

// proofMatches compares a Pairing-Proof header with the one the key gives, in
// constant time.
func proofMatches(key []byte, fingerprint, proof string) bool {
	want := Proof(key, fingerprint)

	return subtle.ConstantTimeCompare([]byte(want), []byte(strings.ToLower(strings.TrimSpace(proof)))) == 1
}

// authorityHash is the SHA-256 of the authority's DER, as the request and the
// transcript carry it.
func authorityHash(der []byte) []byte {
	sum := sha256.Sum256(der)

	return sum[:]
}
