package printerpairing

import (
	"crypto/ecdh"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// vector is testdata/vector.json, the vector the firmware's unit test and the
// reference client check. Its top level is a Prusa Connect context with an
// authority of its own.
type vector struct {
	ClientPrivate string `json:"client_private"`
	ClientPublic  string `json:"client_public"`
	PrinterPublic string `json:"printer_public"`
	Shared        string `json:"shared"`
	NC            string `json:"n_c"`
	NP            string `json:"n_p"`
	Commit        string `json:"commit"`
	Context       struct {
		Name string `json:"name"`
		Host string `json:"host"`
		Port int    `json:"port"`
		TLS  bool   `json:"tls"`
		CA   string `json:"ca"`
	} `json:"context"`
	CADer      string `json:"ca_der"`
	Transcript string `json:"transcript"`
	Code       string `json:"code"`
	ConnectKey string `json:"connect_key"`
	ProofFP123 string `json:"connect_proof_for_fingerprint_FP123"`
}

func unhex(t *testing.T, s string) []byte {
	t.Helper()

	b, err := hex.DecodeString(s)
	require.NoError(t, err)

	return b
}

func readVector(t *testing.T) vector {
	t.Helper()

	raw, err := os.ReadFile("testdata/vector.json")
	require.NoError(t, err)

	var v vector
	require.NoError(t, json.Unmarshal(raw, &v))

	return v
}

func TestTheProtocolMatchesTheFirmwaresVector(t *testing.T) {
	t.Parallel()

	v := readVector(t)

	private, err := ecdh.P256().NewPrivateKey(unhex(t, v.ClientPrivate))
	require.NoError(t, err)
	require.Equal(t, v.ClientPublic, hex.EncodeToString(private.PublicKey().Bytes()))

	printerKey, err := ecdh.P256().NewPublicKey(unhex(t, v.PrinterPublic))
	require.NoError(t, err)

	shared, err := private.ECDH(printerKey)
	require.NoError(t, err)
	require.Equal(t, v.Shared, hex.EncodeToString(shared))

	clientKey, printerBytes := private.PublicKey().Bytes(), printerKey.Bytes()
	nc, np := unhex(t, v.NC), unhex(t, v.NP)

	require.NoError(t, checkCommitment(unhex(t, v.Commit), np, printerBytes, clientKey))
	require.ErrorIs(t, checkCommitment(unhex(t, v.Commit), nc, printerBytes, clientKey), ErrTampered,
		"a nonce other than the committed one is a man in the middle")

	ca := authorityHash(unhex(t, v.CADer))
	require.Equal(t, v.Context.CA, hex.EncodeToString(ca))

	got := transcript(transcriptContext{
		Name:    v.Context.Name,
		Connect: Connect{Host: v.Context.Host, Port: v.Context.Port, TLS: v.Context.TLS},
		CA:      ca,
	}, clientKey, printerBytes, nc, np)
	require.Equal(t, v.Transcript, hex.EncodeToString(got))
	require.Equal(t, v.Code, sasCode(got))

	key := connectKey(got, shared)
	require.Equal(t, v.ConnectKey, hex.EncodeToString(key))
	require.Equal(t, v.ProofFP123, Proof(key, "FP123"))
	require.True(t, proofMatches(key, "FP123", v.ProofFP123))
	require.False(t, proofMatches(key, "FP124", v.ProofFP123), "the proof is bound to the fingerprint")
}

func TestTheCodeKeepsItsLeadingZeros(t *testing.T) {
	t.Parallel()

	require.Equal(t, "000042", sasCode([]byte{0, 0, 0, 42}))
}
