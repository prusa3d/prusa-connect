// Package printerpairing adds a Prusa printer from its own screen. The server
// runs the firmware's PrusaPair1 protocol with the printer over the printer's
// local API: an ECDH key agreement, after which this server's page and the
// printer both show a six-digit code a person compares before pressing yes.
// A printer that says yes stores this server's address, and this server's own
// authority when it was sent one, and registers over the xBuddy wire with a
// proof only the two ends of the exchange can compute. That registration is
// approved with no second step.
//
// The printer's half is the pairing endpoints of Buddy firmware's local API:
//
//	POST   /api/v1/pairing          {client, name, pk, connect} in, 202 {id}
//	GET    /api/v1/pairing/{id}     202 preparing, 200 keyed, confirm or approved, 403 refused, 404 gone
//	PUT    /api/v1/pairing/{id}/ca  the authority's DER, after keyed and before the nonce
//	POST   /api/v1/pairing/{id}     {nonce}, 204
//	DELETE /api/v1/pairing/{id}     204 withdrawn, 404 nothing to withdraw
//
// See ADR-20261126-qca for which registration a pairing approves, and why.
package printerpairing

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/prusa3d/prusa-connect/internal/kernel/machinetext"
)

const (
	pairingPath = "/api/v1/pairing"

	// clientName is the client the printer names on its question. The
	// firmware accepts this value and "PrusaLink", and nothing else.
	clientName = "Prusa Connect"

	// requestTimeout bounds one call to the printer. A board on the local
	// network answers in well under a second, and one that takes this long is
	// busy enough that the person would not see the question either.
	requestTimeout = 5 * time.Second

	// maxAnswerBytes is what this client reads of an answer. The firmware's
	// longest answer is a short JSON object, and a body that is not one is
	// not read further.
	maxAnswerBytes = 1 << 10

	// defaultPrinterPort is the port the printer's local API listens on.
	defaultPrinterPort = 80

	// MaxNameBytes and MaxConnectHostBytes are the firmware's limits on the
	// two strings a request carries. A longer value is refused by the printer
	// with 422, so it is refused here first, with a sentence.
	MaxNameBytes        = 20
	MaxConnectHostBytes = 20

	// MaxAuthorityBytes is the largest authority certificate the printer
	// takes.
	MaxAuthorityBytes = 2048
)

// The answers a printer gives that are not a success. A caller inspects them
// with errors.Is, and LockedOutError with errors.As.
var (
	// ErrBusy is a printer that is printing, or that shows another dialog.
	ErrBusy = errors.New("printerpairing: the printer is busy")
	// ErrPending is a printer already running another pairing.
	ErrPending = errors.New("printerpairing: the printer is already pairing with somebody")
	// ErrLockedOut is a printer that takes no pairing request for a while.
	// The error is a *LockedOutError, which says for how long.
	ErrLockedOut = errors.New("printerpairing: the printer takes no pairing request for now")
	// ErrDisabled is a printer that takes no pairing request until it
	// restarts, because a person cancelled two in a row.
	ErrDisabled = errors.New("printerpairing: pairing is off on the printer until it restarts")
	// ErrUnsupported is firmware with no pairing endpoints.
	ErrUnsupported = errors.New("printerpairing: the printer's firmware cannot pair")
	// ErrInvalid is a request the printer refused as malformed: the key, the
	// name, or the address of this server. A *InvalidError carries what the
	// printer said.
	ErrInvalid = errors.New("printerpairing: the printer refused the request")
	// ErrUnreachable is a printer this client could not get an answer from.
	ErrUnreachable = errors.New("printerpairing: the printer did not answer")
	// ErrAddressRefused is an address this client does not dial: one that is
	// not on the local network.
	ErrAddressRefused = errors.New("printerpairing: a printer is paired only on the local network")
	// ErrUnexpected is an answer the pairing endpoints never give.
	ErrUnexpected = errors.New("printerpairing: the printer gave an answer pairing does not have")
)

// LockedOutError is ErrLockedOut with the wait the printer asked for.
type LockedOutError struct {
	// RetryAfter is the printer's Retry-After, at least one second.
	RetryAfter time.Duration
}

func (e *LockedOutError) Error() string {
	return fmt.Sprintf("%s for %s", ErrLockedOut, e.RetryAfter)
}

// Unwrap makes errors.Is(err, ErrLockedOut) hold.
func (e *LockedOutError) Unwrap() error { return ErrLockedOut }

// InvalidError is ErrInvalid with the printer's own words, which name the
// field it refused.
type InvalidError struct {
	// Status is 400 for a key that is not a point and 422 for any other field.
	Status int
	// Said is the start of the printer's answer, as text.
	Said string
}

func (e *InvalidError) Error() string {
	return fmt.Sprintf("%s (%d): %s", ErrInvalid, e.Status, e.Said)
}

// Unwrap makes errors.Is(err, ErrInvalid) hold.
func (e *InvalidError) Unwrap() error { return ErrInvalid }

// Connect is the address of this server as the printer stores it.
type Connect struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	TLS  bool   `json:"tls"`
}

// Request is what a printer is asked: the name it shows, this server's
// address, this server's public key, and the hash of the authority the
// printer is asked to trust, or nil.
type Request struct {
	Name      string
	Connect   Connect
	PublicKey []byte
	CA        []byte
}

type wireConnect struct {
	Connect

	CA string `json:"ca,omitempty"`
}

type wireRequest struct {
	Client  string      `json:"client"`
	Name    string      `json:"name,omitempty"`
	PK      string      `json:"pk"`
	Connect wireConnect `json:"connect"`
}

// Phase is where the printer says one pairing stands.
type Phase int

// The answers to a poll.
const (
	// Preparing is a printer still drawing its key.
	Preparing Phase = iota
	// Keyed is a printer that sent its key and its commitment, and waits for
	// this server's nonce.
	Keyed
	// Confirming is a printer that sent its nonce and shows the code.
	Confirming
	// Approved is a person who pressed yes.
	Approved
	// Refused is a person who pressed cancel.
	Refused
	// Gone is a pairing the printer does not hold: it timed out, it was
	// withdrawn, or it never existed.
	Gone
)

// Poll is one answer to a poll, with what the phase carries.
type Poll struct {
	Phase Phase
	// PublicKey and Commit come with Keyed.
	PublicKey []byte
	Commit    []byte
	// Nonce comes with Confirming.
	Nonce []byte
}

// Printer is where a printer's local API answers.
type Printer struct {
	// Host is a name or an address, as a person typed it.
	Host string
	Port int
}

// ParsePrinter reads an address a person typed: a name or an IP address, with
// an optional port. A scheme or a path is refused, because the pairing
// endpoints are at fixed paths of plain http.
func ParsePrinter(text string) (Printer, error) {
	text = strings.TrimSpace(text)
	if text == "" || strings.ContainsAny(text, "/?#@ \t") {
		return Printer{}, fmt.Errorf("%w: %q is not a printer address", ErrAddressRefused, text)
	}

	host, port := text, defaultPrinterPort

	if split, portText, err := net.SplitHostPort(text); err == nil {
		number, convErr := strconv.Atoi(portText)
		if convErr != nil || number < 1 || number > 65535 {
			return Printer{}, fmt.Errorf("%w: %q has no usable port", ErrAddressRefused, text)
		}

		host, port = split, number
	}

	host = strings.Trim(host, "[]")
	if host == "" {
		return Printer{}, fmt.Errorf("%w: %q names no host", ErrAddressRefused, text)
	}

	return Printer{Host: host, Port: port}, nil
}

// String is the address as host:port.
func (p Printer) String() string {
	return net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
}

// Client talks to the pairing endpoints of printers. The zero value is not
// usable: build one with NewClient.
type Client struct {
	http *http.Client
}

// NewClient returns a client that dials only the addresses permit accepts. A
// nil permit takes LocalNetwork.
//
// The address is checked after the name is resolved, at the moment of the
// dial, so a name that resolves to this machine or to the internet is refused
// however it is spelled. No redirect is followed and no proxy is read from the
// environment, because either would carry the request to an address the
// check did not see.
func NewClient(permit func(netip.Addr) bool) *Client {
	if permit == nil {
		permit = LocalNetwork
	}

	dialer := &net.Dialer{Timeout: requestTimeout, Control: dialGuard(permit)}

	return &Client{http: &http.Client{
		Timeout: requestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{
			DialContext:       dialer.DialContext,
			DisableKeepAlives: true,
		},
	}}
}

// LocalNetwork reports an address a printer on the local network can have: a
// private address, a link-local one, or one from the shared range a carrier or
// an overlay network such as Tailscale hands out. Loopback is refused, because
// a printer is never this machine, and the address would reach the services
// this server runs beside.
func LocalNetwork(ip netip.Addr) bool {
	ip = ip.Unmap()

	return ip.IsPrivate() || ip.IsLinkLocalUnicast() || sharedRange.Contains(ip)
}

// sharedRange is RFC 6598's shared address space.
//
//nolint:gochecknoglobals // a constant prefix; netip has no constant form.
var sharedRange = netip.MustParsePrefix("100.64.0.0/10")

func dialGuard(permit func(netip.Addr) bool) func(string, string, syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrAddressRefused, err)
		}

		ip, err := netip.ParseAddr(host)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrAddressRefused, err)
		}

		if !permit(ip.Unmap()) {
			return fmt.Errorf("%w: %s", ErrAddressRefused, ip)
		}

		return nil
	}
}

// Start opens a pairing on the printer and returns the id the printer gave
// it. The printer draws its key after answering, so the question is not on
// its screen yet.
func (c *Client) Start(ctx context.Context, printer Printer, request Request) (string, error) {
	wire := wireRequest{
		Client:  clientName,
		Name:    request.Name,
		PK:      base64.StdEncoding.EncodeToString(request.PublicKey),
		Connect: wireConnect{Connect: request.Connect},
	}

	if request.CA != nil {
		wire.Connect.CA = base64.StdEncoding.EncodeToString(request.CA)
	}

	body, err := json.Marshal(wire)
	if err != nil {
		return "", fmt.Errorf("encode the pairing request: %w", err)
	}

	answer, err := c.call(ctx, http.MethodPost, printer, pairingPath, "application/json", body)
	if err != nil {
		return "", err
	}

	switch answer.status {
	case http.StatusAccepted:
		var started struct {
			ID string `json:"id"`
		}

		if json.Unmarshal(answer.body, &started) != nil || started.ID == "" || !idShape(started.ID) {
			return "", fmt.Errorf("%w: a start with no id", ErrUnexpected)
		}

		return started.ID, nil
	case http.StatusConflict:
		if answer.reason() == "busy" {
			return "", ErrBusy
		}

		return "", ErrPending
	case http.StatusTooManyRequests:
		if answer.reason() == "disabled" {
			return "", ErrDisabled
		}

		return "", &LockedOutError{RetryAfter: answer.retryAfter}
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return "", &InvalidError{Status: answer.status, Said: answer.text()}
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusMethodNotAllowed,
		http.StatusUnsupportedMediaType:
		// Firmware with no pairing asks for credentials first, and answers
		// 401. A build that routes /api/v1 without the pairing paths answers
		// 404.
		return "", fmt.Errorf("%w: it answered %d", ErrUnsupported, answer.status)
	default:
		return "", fmt.Errorf("%w: %d to the request", ErrUnexpected, answer.status)
	}
}

// idShape is the firmware's id: hex, short enough to sit in a path.
func idShape(id string) bool {
	const maxID = 64

	if len(id) > maxID {
		return false
	}

	for _, r := range id {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return false
		}
	}

	return true
}

// Poll asks where one pairing stands.
func (c *Client) Poll(ctx context.Context, printer Printer, id string) (Poll, error) {
	answer, err := c.call(ctx, http.MethodGet, printer, pairingPath+"/"+url.PathEscape(id), "", nil)
	if err != nil {
		return Poll{Phase: Gone}, err
	}

	switch answer.status {
	case http.StatusAccepted:
		return Poll{Phase: Preparing}, nil
	case http.StatusOK:
		return answer.poll()
	case http.StatusForbidden:
		return Poll{Phase: Refused}, nil
	case http.StatusNotFound:
		return Poll{Phase: Gone}, nil
	default:
		return Poll{Phase: Gone}, fmt.Errorf("%w: %d to a poll", ErrUnexpected, answer.status)
	}
}

// UploadAuthority sends the DER of the authority whose hash the request
// carried. The printer checks the hash, and installs the certificate only
// when the person says yes.
func (c *Client) UploadAuthority(ctx context.Context, printer Printer, id string, der []byte) error {
	answer, err := c.call(ctx, http.MethodPut, printer, pairingPath+"/"+url.PathEscape(id)+"/ca",
		"application/pkix-cert", der)
	if err != nil {
		return err
	}

	switch answer.status {
	case http.StatusNoContent, http.StatusOK:
		return nil
	case http.StatusUnprocessableEntity:
		// The printer hashed what arrived and it was not what the request
		// named, so something on the way changed it. The printer dropped the
		// pairing.
		return fmt.Errorf("%w: the printer read another certificate than the one this server sent", ErrTampered)
	case http.StatusRequestEntityTooLarge:
		return &InvalidError{Status: answer.status, Said: "the certificate is larger than the printer takes"}
	default:
		return fmt.Errorf("%w: %d to the certificate", ErrUnexpected, answer.status)
	}
}

// SendNonce sends this server's nonce, after which the printer shows the code.
func (c *Client) SendNonce(ctx context.Context, printer Printer, id string, nonce []byte) error {
	body, err := json.Marshal(struct {
		Nonce string `json:"nonce"`
	}{base64.StdEncoding.EncodeToString(nonce)})
	if err != nil {
		return fmt.Errorf("encode the nonce: %w", err)
	}

	answer, err := c.call(ctx, http.MethodPost, printer, pairingPath+"/"+url.PathEscape(id), "application/json", body)
	if err != nil {
		return err
	}

	switch answer.status {
	case http.StatusNoContent, http.StatusOK:
		return nil
	default:
		return fmt.Errorf("%w: %d to the nonce", ErrUnexpected, answer.status)
	}
}

// Withdraw ends a pairing on the printer and closes its question. A printer
// that no longer holds it is not an error, because it is gone either way.
func (c *Client) Withdraw(ctx context.Context, printer Printer, id string) error {
	answer, err := c.call(ctx, http.MethodDelete, printer, pairingPath+"/"+url.PathEscape(id), "", nil)
	if err != nil {
		return err
	}

	switch answer.status {
	case http.StatusNoContent, http.StatusOK, http.StatusNotFound:
		return nil
	default:
		return fmt.Errorf("%w: %d to a withdrawal", ErrUnexpected, answer.status)
	}
}

// answer is what this client keeps of a response.
type answer struct {
	status     int
	body       []byte
	retryAfter time.Duration
}

func (a answer) reason() string {
	var said struct {
		Reason string `json:"reason"`
	}

	if json.Unmarshal(a.body, &said) != nil {
		return ""
	}

	return said.Reason
}

// The lengths of what a 200 to a poll carries: an uncompressed P-256 point,
// an HMAC-SHA256 and a nonce.
const (
	publicKeyBytes = 65
	commitBytes    = 32
	// maxStateShown is how much of a state the protocol does not have is
	// quoted in an error.
	maxStateShown = 32
)

// poll reads a 200 to a poll.
func (a answer) poll() (Poll, error) {
	var said struct {
		State  string `json:"state"`
		PK     string `json:"pk"`
		Commit string `json:"commit"`
		Nonce  string `json:"nonce"`
	}

	if err := json.Unmarshal(a.body, &said); err != nil {
		return Poll{Phase: Gone}, fmt.Errorf("%w: a poll answer that is not JSON", ErrUnexpected)
	}

	decode := func(field, value string, size int) ([]byte, error) {
		raw, err := base64.StdEncoding.DecodeString(value)
		if err != nil || len(raw) != size {
			return nil, fmt.Errorf("%w: %s is not %d bytes of base64", ErrUnexpected, field, size)
		}

		return raw, nil
	}

	switch said.State {
	case "keyed":
		key, err := decode("pk", said.PK, publicKeyBytes)
		if err != nil {
			return Poll{Phase: Gone}, err
		}

		commit, err := decode("commit", said.Commit, commitBytes)
		if err != nil {
			return Poll{Phase: Gone}, err
		}

		return Poll{Phase: Keyed, PublicKey: key, Commit: commit}, nil
	case "confirm":
		nonce, err := decode("nonce", said.Nonce, nonceBytes)
		if err != nil {
			return Poll{Phase: Gone}, err
		}

		return Poll{Phase: Confirming, Nonce: nonce}, nil
	case "approved":
		return Poll{Phase: Approved}, nil
	default:
		return Poll{Phase: Gone}, fmt.Errorf("%w: state %q", ErrUnexpected, machinetext.Clip(said.State, maxStateShown))
	}
}

// text is the printer's answer as one short line, for a log and for the
// person who typed a value it refused.
func (a answer) text() string {
	const maxSaid = 120

	return machinetext.Clip(strings.ToValidUTF8(strings.Join(strings.Fields(string(a.body)), " "), ""), maxSaid)
}

func (c *Client) call(
	ctx context.Context, method string, printer Printer, path, contentType string, body []byte,
) (answer, error) {
	target := url.URL{Scheme: "http", Host: printer.String(), Path: path}

	request, err := http.NewRequestWithContext(ctx, method, target.String(), bytes.NewReader(body))
	if err != nil {
		return answer{}, fmt.Errorf("%w: %w", ErrAddressRefused, err)
	}

	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}

	response, err := c.http.Do(request)
	if err != nil {
		if errors.Is(err, ErrAddressRefused) {
			return answer{}, fmt.Errorf("%w: %s", ErrAddressRefused, printer.Host)
		}

		return answer{}, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}

	defer func() {
		// The body is read to its bound before this runs, and a failure to
		// close a response the client has finished with changes nothing.
		_ = response.Body.Close()
	}()

	read, err := io.ReadAll(io.LimitReader(response.Body, maxAnswerBytes))
	if err != nil {
		return answer{}, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}

	return answer{
		status:     response.StatusCode,
		body:       read,
		retryAfter: retryAfterOf(response.Header.Get("Retry-After")),
	}, nil
}

// retryAfterOf is a Retry-After in seconds, and one second when the printer
// sent none it could be read from: the firmware sends at least one.
func retryAfterOf(value string) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || seconds < 1 {
		return time.Second
	}

	return time.Duration(seconds) * time.Second
}
