// Package printerpairingtest is a fake printer that serves the PrusaPair1
// pairing endpoints of Buddy firmware's local API, for tests on both sides of
// a pairing. It follows lib/WUI/link_content/pairing_api.cpp, pairing.cpp and
// pairing_crypto.hpp of the firmware: one pairing at a time, a commitment to
// the printer's nonce before it sees the client's, a code from the
// transcript, and a connect key the registration proves itself with. Its
// cryptography is written apart from the package it tests, so the two check
// each other.
package printerpairingtest

import (
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The firmware's limits and the protocol's sizes.
const (
	maxName      = 20
	maxHost      = 20
	maxAuthority = 2048
	maxBody      = 256
	nonceBytes   = 16
	idBytes      = 16
	codeModulus  = 1_000_000
)

// Request is one pairing request the printer received, as it decoded it.
type Request struct {
	Client  string `json:"client"`
	Name    string `json:"name"`
	PK      string `json:"pk"`
	Connect struct {
		Host string `json:"host"`
		Port int    `json:"port"`
		TLS  bool   `json:"tls"`
		CA   string `json:"ca"`
	} `json:"connect"`
}

// Approval is what the printer holds once the person said yes: the request,
// the authority it installs, and the key its registration proves itself
// with.
type Approval struct {
	Request    Request
	Authority  []byte
	ConnectKey []byte
}

// Proof is the Pairing-Proof the printer's registration carries.
func (a Approval) Proof(fingerprint string) string {
	return hex.EncodeToString(mac(a.ConnectKey, []byte(fingerprint)))
}

type phase int

const (
	none phase = iota
	keying
	keyed
	confirming
	approved
	refused
)

// Printer is the fake. Its methods are safe to call from the test while a
// client talks to it.
type Printer struct {
	Server *httptest.Server

	mu        sync.Mutex
	phase     phase
	id        string
	request   Request
	requests  []Request
	busy      bool
	lockedFor int
	disabled  bool
	// legacy is firmware without pairing, which asks for credentials first.
	legacy bool
	// tamper makes the printer reveal a nonce other than the one it committed
	// to, which is what a client sees when somebody in the middle runs two
	// exchanges.
	tamper    bool
	withdrawn []string

	key        *ecdh.PrivateKey
	clientKey  []byte
	nonce      []byte
	peerNonce  []byte
	authority  []byte
	code       string
	connectKey []byte

	// onApprove runs when the person accepts.
	onApprove func(Approval)
}

// New starts a fake printer on loopback and stops it when the test ends.
func New(t *testing.T) *Printer {
	t.Helper()

	printer := &Printer{}
	printer.Server = httptest.NewServer(http.HandlerFunc(printer.serve))
	t.Cleanup(printer.Server.Close)

	return printer
}

// Address is the host:port the fake listens on.
func (p *Printer) Address() string {
	return strings.TrimPrefix(p.Server.URL, "http://")
}

// Busy makes the printer answer as one that prints.
func (p *Printer) Busy() { p.mu.Lock(); p.busy = true; p.mu.Unlock() }

// LockFor makes the printer refuse requests for seconds.
func (p *Printer) LockFor(seconds int) { p.mu.Lock(); p.lockedFor = seconds; p.mu.Unlock() }

// Disable makes the printer answer as one where pairing is off until reboot.
func (p *Printer) Disable() { p.mu.Lock(); p.disabled = true; p.mu.Unlock() }

// Legacy makes the printer answer as firmware with no pairing endpoints.
func (p *Printer) Legacy() { p.mu.Lock(); p.legacy = true; p.mu.Unlock() }

// Tamper makes the printer break its commitment.
func (p *Printer) Tamper() { p.mu.Lock(); p.tamper = true; p.mu.Unlock() }

// OnApprove runs do when the person accepts, before the printer answers the
// next poll. A test makes the printer register with a server from here, as
// the firmware does.
func (p *Printer) OnApprove(do func(Approval)) { p.mu.Lock(); p.onApprove = do; p.mu.Unlock() }

// Code is the code the printer shows, empty before it shows one.
func (p *Printer) Code() string {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.code
}

// Accept is the person pressing yes. It reports the approval, and false when
// no code was on the screen.
func (p *Printer) Accept() (Approval, bool) {
	p.mu.Lock()

	if p.phase != confirming {
		p.mu.Unlock()

		return Approval{}, false
	}

	p.phase = approved
	approval := Approval{Request: p.request, Authority: p.authority, ConnectKey: p.connectKey}
	do := p.onApprove
	p.mu.Unlock()

	if do != nil {
		do(approval)
	}

	return approval, true
}

// Cancel is the person pressing cancel.
func (p *Printer) Cancel() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.phase == confirming {
		p.phase = refused
	}
}

// TimeOut is the question closing because nobody answered it.
func (p *Printer) TimeOut() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.forget()
}

// Requests are the pairing requests the printer took, in order.
func (p *Printer) Requests() []Request {
	p.mu.Lock()
	defer p.mu.Unlock()

	return append([]Request(nil), p.requests...)
}

// Showing reports whether a code and a question are on the screen.
func (p *Printer) Showing() bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.phase == confirming
}

// Open reports whether the printer runs a pairing at all.
func (p *Printer) Open() bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.phase != none
}

// Withdrawn are the ids a client withdrew.
func (p *Printer) Withdrawn() []string {
	p.mu.Lock()
	defer p.mu.Unlock()

	return append([]string(nil), p.withdrawn...)
}

func (p *Printer) forget() {
	p.phase, p.id = none, ""
	p.key, p.clientKey, p.nonce, p.peerNonce, p.authority, p.connectKey = nil, nil, nil, nil, nil, nil
	p.code = ""
}

func (p *Printer) serve(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.legacy {
		w.Header().Set("WWW-Authenticate", `Digest realm="Printer API"`)
		w.WriteHeader(http.StatusUnauthorized)

		return
	}

	rest, under := strings.CutPrefix(r.URL.Path, "/api/v1/pairing/")
	id, ca := strings.CutSuffix(rest, "/ca")

	switch {
	case r.URL.Path == "/api/v1/pairing" && r.Method == http.MethodPost:
		p.start(w, r)
	case under && ca && r.Method == http.MethodPut:
		p.upload(w, r, id)
	case under && !ca && r.Method == http.MethodGet:
		p.poll(w, id)
	case under && !ca && r.Method == http.MethodPost:
		p.nonceFrom(w, r, id)
	case under && !ca && r.Method == http.MethodDelete:
		p.withdraw(w, id)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (p *Printer) start(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "application/json" {
		w.WriteHeader(http.StatusUnsupportedMediaType)

		return
	}

	var request Request
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&request); err != nil {
		http.Error(w, "Couldn't parse JSON", http.StatusBadRequest)

		return
	}

	clientKey, err := base64.StdEncoding.DecodeString(request.PK)
	if err == nil {
		_, err = ecdh.P256().NewPublicKey(clientKey)
	}

	if err != nil {
		http.Error(w, "Invalid key", http.StatusBadRequest)

		return
	}

	if why := invalid(request); why != "" {
		http.Error(w, why, http.StatusUnprocessableEntity)

		return
	}

	switch {
	case p.busy:
		reason(w, http.StatusConflict, "busy")

		return
	case p.disabled:
		reason(w, http.StatusTooManyRequests, "disabled")

		return
	case p.lockedFor > 0:
		w.Header().Set("Retry-After", strconv.Itoa(p.lockedFor))
		reason(w, http.StatusTooManyRequests, "locked_out")

		return
	case p.phase != none:
		reason(w, http.StatusConflict, "pending")

		return
	}

	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)

		return
	}

	p.forget()
	p.phase, p.request, p.key, p.clientKey = keying, request, key, clientKey
	p.id = hex.EncodeToString(random(idBytes))
	p.nonce = random(nonceBytes)
	p.requests = append(p.requests, request)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_, _ = fmt.Fprintf(w, `{"id":%q}`, p.id)
}

func invalid(request Request) string {
	switch {
	case request.Client != "Prusa Connect" && request.Client != "PrusaLink":
		return "Invalid client"
	case len(request.Name) > maxName || strings.IndexFunc(request.Name, func(r rune) bool { return r < ' ' || r > '~' }) >= 0:
		return "Invalid name"
	case request.Client == "Prusa Connect" && (request.Connect.Host == "" || len(request.Connect.Host) > maxHost ||
		strings.Trim(request.Connect.Host, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.-") != ""):
		return "Invalid Connect host"
	case request.Client == "Prusa Connect" && (request.Connect.Port < 1 || request.Connect.Port > 65535):
		return "Invalid Connect port"
	case request.Connect.CA != "" && !request.Connect.TLS:
		return "A CA needs TLS"
	}

	if request.Connect.CA != "" {
		if hash, err := base64.StdEncoding.DecodeString(request.Connect.CA); err != nil || len(hash) != sha256.Size {
			return "Invalid CA hash"
		}
	}

	return ""
}

func (p *Printer) poll(w http.ResponseWriter, id string) {
	if p.phase == none || id != p.id {
		w.WriteHeader(http.StatusNotFound)

		return
	}

	switch p.phase {
	case keying:
		// The first poll finds the printer still drawing its key.
		p.phase = keyed
		w.WriteHeader(http.StatusAccepted)
	case keyed:
		commit := mac(p.nonce, p.key.PublicKey().Bytes(), p.clientKey)
		answer(w, map[string]string{
			"state":  "keyed",
			"pk":     base64.StdEncoding.EncodeToString(p.key.PublicKey().Bytes()),
			"commit": base64.StdEncoding.EncodeToString(commit),
		})
	case confirming:
		nonce := p.nonce
		if p.tamper {
			nonce = random(nonceBytes)
		}

		answer(w, map[string]string{"state": "confirm", "nonce": base64.StdEncoding.EncodeToString(nonce)})
	case approved:
		answer(w, map[string]string{"state": "approved"})
	case refused:
		p.forget()
		w.WriteHeader(http.StatusForbidden)
	case none:
	}
}

func (p *Printer) upload(w http.ResponseWriter, r *http.Request, id string) {
	switch {
	case p.phase == none || id != p.id:
		w.WriteHeader(http.StatusNotFound)

		return
	case p.phase != keyed || p.peerNonce != nil || p.authority != nil || p.request.Connect.CA == "":
		w.WriteHeader(http.StatusConflict)

		return
	case r.ContentLength < 1 || r.ContentLength > maxAuthority:
		w.WriteHeader(http.StatusRequestEntityTooLarge)

		return
	}

	der, err := io.ReadAll(io.LimitReader(r.Body, maxAuthority))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	sum := sha256.Sum256(der)
	if base64.StdEncoding.EncodeToString(sum[:]) != p.request.Connect.CA {
		p.forget()
		w.WriteHeader(http.StatusUnprocessableEntity)

		return
	}

	p.authority = der
	w.WriteHeader(http.StatusNoContent)
}

func (p *Printer) nonceFrom(w http.ResponseWriter, r *http.Request, id string) {
	if r.Header.Get("Content-Type") != "application/json" {
		w.WriteHeader(http.StatusUnsupportedMediaType)

		return
	}

	if p.phase == none || id != p.id {
		w.WriteHeader(http.StatusNotFound)

		return
	}

	if p.phase != keyed || (p.request.Connect.CA != "" && p.authority == nil) {
		w.WriteHeader(http.StatusConflict)

		return
	}

	var body struct {
		Nonce string `json:"nonce"`
	}

	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	nonce, err := base64.StdEncoding.DecodeString(body.Nonce)
	if err != nil || len(nonce) != nonceBytes {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	peer, err := ecdh.P256().NewPublicKey(p.clientKey)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	shared, err := p.key.ECDH(peer)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	p.peerNonce = nonce
	sum := p.transcript()
	p.code = fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[:4])%codeModulus)
	p.connectKey = mac(mac(sum, shared), []byte("PrusaPair1 connect"), []byte{1})
	p.phase = confirming

	w.WriteHeader(http.StatusNoContent)
}

func (p *Printer) transcript() []byte {
	client := byte(0)
	if p.request.Client == "Prusa Connect" {
		client = 1
	}

	var ca []byte
	if p.request.Connect.CA != "" {
		ca, _ = base64.StdEncoding.DecodeString(p.request.Connect.CA)
	}

	tls := byte(0)
	if p.request.Connect.TLS {
		tls = 1
	}

	port := binary.BigEndian.AppendUint16(nil, uint16(p.request.Connect.Port)) //nolint:gosec // invalid bounds it.

	// invalid bounds the name and the host to 20 bytes, and the hash is 32.
	name, host := []byte(p.request.Name), []byte(p.request.Connect.Host)

	h := sha256.New()
	for _, part := range [][]byte{
		[]byte("PrusaPair1"),
		{client, byte(len(name))}, name, //nolint:gosec // bounded, see above.
		{byte(len(host))}, host, //nolint:gosec // bounded, see above.
		port, {tls, byte(len(ca))}, ca, //nolint:gosec // bounded, see above.
		p.clientKey, p.key.PublicKey().Bytes(), p.peerNonce, p.nonce,
	} {
		h.Write(part)
	}

	return h.Sum(nil)
}

func (p *Printer) withdraw(w http.ResponseWriter, id string) {
	if p.phase == none || id != p.id {
		w.WriteHeader(http.StatusNotFound)

		return
	}

	p.forget()
	p.withdrawn = append(p.withdrawn, id)

	w.WriteHeader(http.StatusNoContent)
}

func mac(key []byte, parts ...[]byte) []byte {
	h := hmac.New(sha256.New, key)
	for _, part := range parts {
		h.Write(part)
	}

	return h.Sum(nil)
}

func random(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)

	return b
}

func answer(w http.ResponseWriter, body map[string]string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func reason(w http.ResponseWriter, status int, why string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"reason":"` + why + `"}`))
}
