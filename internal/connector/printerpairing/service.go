package printerpairing

import (
	"context"
	"crypto/ecdh"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// State is where one pairing stands.
type State string

// The states of a pairing.
const (
	// StatePreparing is the key exchange with the printer, before either side
	// shows a code.
	StatePreparing State = "preparing"
	// StateWaiting is the code on this server's page and on the printer's
	// screen, and a question on the printer nobody has answered.
	StateWaiting State = "waiting"
	// StateApproved is a person who pressed yes at the printer. The printer
	// is now registering with this server.
	StateApproved State = "approved"
	// StateAdmitted is the printer's registration, approved because of this
	// pairing.
	StateAdmitted State = "admitted"
	// StateRefused is a person who pressed cancel at the printer.
	StateRefused State = "refused"
	// StateExpired is a pairing that ran out of time: nobody answered the
	// question, or the printer did not register after the yes.
	StateExpired State = "expired"
	// StateWithdrawn is a pairing the person who started it cancelled.
	StateWithdrawn State = "withdrawn"
	// StateTampered is an exchange somebody between this server and the
	// printer changed: the printer's nonce did not open its commitment, or
	// the printer read another certificate than the one sent. No code is
	// shown, and the pairing is withdrawn on the printer.
	StateTampered State = "tampered"
	// StateFailed is a printer that answered the exchange in a way the
	// protocol does not have, or dropped the pairing before it showed a code.
	StateFailed State = "failed"
)

// terminal reports a state nothing moves a pairing out of.
func (s State) terminal() bool {
	return s != StatePreparing && s != StateWaiting && s != StateApproved
}

const (
	// QuestionWindow is how long a pairing waits for the person at the
	// printer. The firmware closes its question 60 seconds after the request,
	// and the rest is the poll that hears it closed.
	QuestionWindow = 75 * time.Second
	// RegistrationWindow is how long after a yes the printer's registration
	// is approved by the pairing. The firmware sends its proof for this long.
	RegistrationWindow = 2 * time.Minute
	// keepFinished is how long a pairing that ended can still be read, so a
	// page that was away for a moment learns how it ended.
	keepFinished = 10 * time.Minute
	// MaxOpen is how many pairings may run at once on this server. A pairing
	// costs two polls a second, and a printer runs one pairing at a time.
	MaxOpen = 8
	// defaultPollInterval is how often the printer is asked about a pairing.
	// It is the interval the firmware's own documentation gives a client.
	defaultPollInterval = 500 * time.Millisecond
)

// The errors the service reports besides the printer's own.
var (
	// ErrUnknownPairing is an id no pairing on this server answers to.
	ErrUnknownPairing = errors.New("printerpairing: no pairing has that id")
	// ErrTooMany is a server already running MaxOpen pairings.
	ErrTooMany = errors.New("printerpairing: too many pairings are open on this server")
	// ErrOpen is a printer this server already has a pairing open with.
	ErrOpen = errors.New("printerpairing: a pairing with this printer is already open")
	// ErrConnect is an address of this server, or a name, a printer cannot
	// store or use.
	ErrConnect = errors.New("printerpairing: the printer cannot use this server address")
)

// Pairing is one pairing as a caller reads it.
type Pairing struct {
	ID string
	// Code is the six digits this server and the printer both show once the
	// key exchange is done, and empty before. The person compares the two
	// before pressing yes.
	Code string
	// Printer is the address the pairing was sent to, as host:port.
	Printer string
	Connect Connect
	// TrustsAuthority is a printer asked to trust this server's own
	// authority, which it installs when the person says yes.
	TrustsAuthority bool
	State           State
	// StartedBy is the principal who started the pairing, and who the
	// printer's registration is admitted by.
	StartedBy string
	StartedAt time.Time
	// Until is when the pairing stops waiting for the current step. It is
	// zero once the pairing ended.
	Until time.Time
	// Admitted is the registration the pairing approved, once it has.
	Admitted Admitted
}

// Arrival is a registration a printer just made over a connector's wire.
type Arrival struct {
	Connector   string
	Code        string
	Fingerprint string
	Serial      string
	Model       string
	// Proof is the registration's Pairing-Proof header, empty when it had
	// none.
	Proof string
}

// Admitted is the registration a pairing approved and what it became.
type Admitted struct {
	Connector string
	Code      string
	Serial    string
	Model     string
	DeviceID  string
}

// Admit approves one registration as the principal by, and reports the device
// id the approval bound, empty when it bound none.
type Admit func(ctx context.Context, code, by string) (deviceID string, err error)

// StartRequest is what a person asked for.
type StartRequest struct {
	Printer string
	Connect Connect
	Name    string
	By      string
}

// Options builds a Service.
type Options struct {
	// Client is what reaches the printers. Nil takes NewClient(nil).
	Client *Client
	// Admit approves a registration. Nil leaves every registration to a
	// person, and the pairing then only puts this server's address on the
	// printer.
	Admit Admit
	// Authority reads the DER of this server's own authority, which a printer
	// that dials with TLS is asked to trust. Nil, or an fs.ErrNotExist, is a
	// server whose certificate a printer already trusts.
	Authority func() ([]byte, error)
	Logger    *slog.Logger
	// Now is the clock. Nil takes time.Now.
	Now func() time.Time
	// PollInterval is how often a printer is asked. Zero takes half a second.
	PollInterval time.Duration
}

// Service holds the pairings this server has open, runs each one's exchange
// with its printer, and approves the registration a pairing leads to.
//
// It is held in memory, and so are the keys of every pairing. A pairing lasts
// about a minute and needs the printer to answer this process, so a restart
// ends every pairing and the printer's registration then waits for a person,
// as one made without a pairing does.
type Service struct {
	client    *Client
	admit     Admit
	authority func() ([]byte, error)
	log       *slog.Logger
	now       func() time.Time
	interval  time.Duration

	mu    sync.Mutex
	byID  map[string]*pairing
	group sync.WaitGroup
	// closed is set by Close, after which nothing starts.
	closed bool
}

// stage is where the exchange of one pairing is, under its State.
type stage int

const (
	// awaitingKey is a printer still drawing its key.
	awaitingKey stage = iota
	// awaitingNonce is this server's nonce sent, and the printer's not yet
	// read.
	awaitingNonce
	// awaitingAnswer is the code on both screens.
	awaitingAnswer
)

// pairing is one pairing and what the service needs to move it on.
type pairing struct {
	Pairing

	printer   Printer
	printerID string
	stage     stage

	// The exchange. The private key is dropped once the shared secret is
	// derived, and the connect key once the pairing ends.
	key        *ecdh.PrivateKey
	printerKey []byte
	commit     []byte
	nonce      []byte
	authority  []byte
	context    transcriptContext
	connectKey []byte

	// claimed is set once a registration's proof matched the pairing, so a
	// pairing approves at most one.
	claimed bool
	endedAt time.Time
	stop    context.CancelFunc
}

// NewService returns a service with nothing open.
func NewService(options Options) *Service {
	client := options.Client
	if client == nil {
		client = NewClient(nil)
	}

	now := options.Now
	if now == nil {
		now = time.Now
	}

	interval := options.PollInterval
	if interval <= 0 {
		interval = defaultPollInterval
	}

	log := options.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}

	return &Service{
		client:    client,
		admit:     options.Admit,
		authority: options.Authority,
		log:       log,
		now:       now,
		interval:  interval,
		byID:      make(map[string]*pairing),
	}
}

// Close stops every poll and waits for it to return. A pairing still open
// stays on the printer's screen until the printer times it out.
func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true

	for _, item := range s.byID {
		if item.stop != nil {
			item.stop()
		}
	}
	s.mu.Unlock()

	s.group.Wait()
}

// Start opens a pairing on a printer and starts the exchange with it. It
// answers once the printer took the request, before either side has a code.
func (s *Service) Start(ctx context.Context, request StartRequest) (Pairing, error) {
	printer, err := ParsePrinter(request.Printer)
	if err != nil {
		return Pairing{}, err
	}

	if err = checkConnect(request.Connect); err != nil {
		return Pairing{}, err
	}

	if err = checkName(request.Name); err != nil {
		return Pairing{}, err
	}

	authority, err := s.readAuthority(request.Connect)
	if err != nil {
		return Pairing{}, err
	}

	if err = s.reserve(printer); err != nil {
		return Pairing{}, err
	}

	key, err := newKey()
	if err != nil {
		return Pairing{}, err
	}

	id, err := newID()
	if err != nil {
		return Pairing{}, err
	}

	exchange := transcriptContext{Name: request.Name, Connect: request.Connect}
	if authority != nil {
		exchange.CA = authorityHash(authority)
	}

	printerID, err := s.client.Start(ctx, printer, Request{
		Name: request.Name, Connect: request.Connect, PublicKey: key.PublicKey().Bytes(), CA: exchange.CA,
	})
	if err != nil {
		s.log.InfoContext(ctx, "a printer did not take a pairing request",
			"printer", printer.String(), "by", request.By, "error", err.Error())

		return Pairing{}, err
	}

	started := s.now()

	item := &pairing{
		Pairing: Pairing{
			ID:              id,
			Printer:         printer.String(),
			Connect:         request.Connect,
			TrustsAuthority: authority != nil,
			State:           StatePreparing,
			StartedBy:       request.By,
			StartedAt:       started,
			Until:           started.Add(QuestionWindow),
		},
		printer:   printer,
		printerID: printerID,
		key:       key,
		authority: authority,
		context:   exchange,
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return Pairing{}, fmt.Errorf("%w: the server is stopping", ErrUnreachable)
	}

	// The poll outlives the request that started it, and Close is what ends
	// it.
	pollCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	item.stop = stop
	s.byID[id] = item

	s.group.Go(func() { s.poll(pollCtx, item) })

	s.log.InfoContext(ctx, "a printer was asked to pair",
		"pairing", id, "printer", item.Printer, "trusts_authority", item.TrustsAuthority, "by", request.By)

	return item.Pairing, nil
}

// readAuthority is the DER a printer dialling connect is asked to trust, or
// nil for a printer dialling without TLS or a server with no authority of its
// own.
func (s *Service) readAuthority(connect Connect) ([]byte, error) {
	if !connect.TLS || s.authority == nil {
		return nil, nil
	}

	der, err := s.authority()
	if errors.Is(err, fs.ErrNotExist) || (err == nil && len(der) == 0) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read this server's own authority: %w", err)
	}

	if len(der) > MaxAuthorityBytes {
		return nil, fmt.Errorf("%w: this server's own authority is %d bytes and a printer takes at most %d",
			ErrConnect, len(der), MaxAuthorityBytes)
	}

	return der, nil
}

// reserve refuses a pairing the server cannot open: one past MaxOpen, or a
// second one to a printer that already has one open.
func (s *Service) reserve(printer Printer) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.sweepLocked()

	open := 0

	for _, item := range s.byID {
		if item.State.terminal() {
			continue
		}

		open++

		if strings.EqualFold(item.printer.String(), printer.String()) {
			return ErrOpen
		}
	}

	if open >= MaxOpen {
		return ErrTooMany
	}

	return nil
}

// Get reads one pairing.
func (s *Service) Get(id string) (Pairing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.sweepLocked()

	item, ok := s.byID[id]
	if !ok {
		return Pairing{}, fmt.Errorf("%w: %s", ErrUnknownPairing, id)
	}

	s.expireLocked(item)

	return item.Pairing, nil
}

// Cancel withdraws one pairing. A pairing the printer still runs is ended on
// the printer, and a printer that already said yes is no longer approved by
// the pairing: its registration waits for a person. A pairing that already
// ended is returned as it ended.
func (s *Service) Cancel(ctx context.Context, id string) (Pairing, error) {
	s.mu.Lock()

	item, ok := s.byID[id]
	if !ok {
		s.mu.Unlock()

		return Pairing{}, fmt.Errorf("%w: %s", ErrUnknownPairing, id)
	}

	s.expireLocked(item)

	if item.State.terminal() {
		snapshot := item.Pairing
		s.mu.Unlock()

		return snapshot, nil
	}

	asked := item.State != StateApproved

	s.endLocked(item, StateWithdrawn)
	snapshot := item.Pairing
	s.mu.Unlock()

	if asked {
		s.withdraw(ctx, item)
	}

	return snapshot, nil
}

// withdraw ends the pairing on the printer.
func (s *Service) withdraw(ctx context.Context, item *pairing) {
	if err := s.client.Withdraw(ctx, item.printer, item.printerID); err != nil {
		// The question closes on its own when the printer times it out, and
		// the pairing ended here whatever the printer said.
		s.log.WarnContext(ctx, "a printer did not end a pairing",
			"pairing", item.ID, "printer", item.Printer, "error", err.Error())
	}
}

// Arrived is told about every registration a printer makes over a connector
// wire. It reports whether the registration belongs to an open pairing.
//
// A registration belongs to a pairing when its Pairing-Proof is the HMAC of
// its fingerprint under the pairing's connect key, which only the two ends of
// the key exchange hold. The firmware sends the proof only after the person
// pressed yes, so a matching proof is the yes even before this server's poll
// heard it. A pairing approves one registration, within RegistrationWindow of
// the yes. See ADR-20261126-qca.
func (s *Service) Arrived(ctx context.Context, arrival Arrival) bool {
	if arrival.Proof == "" || arrival.Code == "" {
		return false
	}

	s.mu.Lock()

	var match *pairing

	for _, item := range s.byID {
		s.expireLocked(item)

		if (item.State != StateWaiting && item.State != StateApproved) || item.claimed || item.connectKey == nil {
			continue
		}

		if proofMatches(item.connectKey, arrival.Fingerprint, arrival.Proof) {
			match = item

			break
		}
	}

	if match == nil {
		s.mu.Unlock()

		s.log.WarnContext(ctx, "a registration carried a pairing proof no open pairing gave, so it waits for a person",
			"registration", arrival.Code, "connector", arrival.Connector)

		return false
	}

	match.claimed = true

	if match.State == StateWaiting {
		match.State = StateApproved
		match.Until = s.now().Add(RegistrationWindow)
	}

	s.mu.Unlock()

	s.approve(ctx, match, arrival)

	return true
}

// approve admits a registration whose proof matched the pairing.
func (s *Service) approve(ctx context.Context, item *pairing, arrival Arrival) {
	s.mu.Lock()

	if item.State != StateApproved || s.admit == nil {
		s.mu.Unlock()

		return
	}

	by := item.StartedBy
	s.mu.Unlock()

	deviceID, err := s.admit(ctx, arrival.Code, by)
	if err != nil {
		// The registration stays where it is, waiting for a person, which is
		// what a registration with no pairing does.
		s.log.ErrorContext(ctx, "a paired printer's registration could not be approved",
			"pairing", item.ID, "registration", arrival.Code, "connector", arrival.Connector, "error", err.Error())

		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if item.State != StateApproved {
		return
	}

	item.Admitted = Admitted{
		Connector: arrival.Connector,
		Code:      arrival.Code,
		Serial:    arrival.Serial,
		Model:     arrival.Model,
		DeviceID:  deviceID,
	}
	s.endLocked(item, StateAdmitted)

	s.log.InfoContext(ctx, "a paired printer's registration was approved",
		"pairing", item.ID, "registration", arrival.Code, "connector", arrival.Connector,
		"device_id", deviceID, "by", by)
}

// poll moves the exchange on until the printer answered, the pairing was
// withdrawn, or it ran out of time.
func (s *Service) poll(ctx context.Context, item *pairing) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		if !s.Step(ctx, item.ID) {
			return
		}
	}
}

// Step asks the printer once about one pairing and moves the pairing on. It
// reports whether the pairing still waits on the printer, which is when the
// poll goes on. The poll loop calls it on a timer, and a test calls it
// directly.
func (s *Service) Step(ctx context.Context, id string) bool {
	s.mu.Lock()

	item, ok := s.byID[id]
	if !ok {
		s.mu.Unlock()

		return false
	}

	s.expireLocked(item)

	if item.State != StatePreparing && item.State != StateWaiting {
		s.mu.Unlock()

		return false
	}

	at := item.stage
	s.mu.Unlock()

	answer, err := s.client.Poll(ctx, item.printer, item.printerID)
	if err != nil && !errors.Is(err, ErrUnexpected) {
		// A printer that missed one poll is asked again. The question window
		// still bounds how long.
		s.log.DebugContext(ctx, "a printer did not answer a pairing poll", "pairing", id, "error", err.Error())

		return true
	}

	if err != nil {
		return s.fail(ctx, item, at, StateFailed, err)
	}

	switch answer.Phase {
	case Preparing:
		return true
	case Keyed:
		if at != awaitingKey {
			return true
		}

		return s.keyed(ctx, item, answer)
	case Confirming:
		if at != awaitingNonce {
			return true
		}

		return s.confirming(ctx, item, answer)
	case Approved:
		if at != awaitingAnswer {
			return s.fail(ctx, item, at, StateFailed, fmt.Errorf("%w: approved before a code was shown", ErrUnexpected))
		}

		return s.move(item, at, func() {
			item.State = StateApproved
			item.Until = s.now().Add(RegistrationWindow)

			s.log.InfoContext(ctx, "a person at the printer accepted a pairing", "pairing", id)
		})
	case Refused:
		return s.move(item, at, func() { s.endLocked(item, StateRefused) })
	case Gone:
		// The printer timed the question out, or the pairing was withdrawn on
		// it, or it restarted.
		return s.move(item, at, func() { s.endLocked(item, StateExpired) })
	}

	return true
}

// keyed answers the printer's key: the authority first when there is one,
// because the printer takes no nonce before it, and then this server's nonce.
func (s *Service) keyed(ctx context.Context, item *pairing, answer Poll) bool {
	if item.authority != nil {
		if err := s.client.UploadAuthority(ctx, item.printer, item.printerID, item.authority); err != nil {
			state := StateFailed
			if errors.Is(err, ErrTampered) {
				state = StateTampered
			}

			return s.fail(ctx, item, awaitingKey, state, err)
		}
	}

	nonce, err := newNonce()
	if err != nil {
		return s.fail(ctx, item, awaitingKey, StateFailed, err)
	}

	if err = s.client.SendNonce(ctx, item.printer, item.printerID, nonce); err != nil {
		return s.fail(ctx, item, awaitingKey, StateFailed, err)
	}

	return s.move(item, awaitingKey, func() {
		item.printerKey, item.commit, item.nonce = answer.PublicKey, answer.Commit, nonce
		item.stage = awaitingNonce
	})
}

// confirming checks the printer's nonce against its commitment and derives
// the code and the connect key.
func (s *Service) confirming(ctx context.Context, item *pairing, answer Poll) bool {
	s.mu.Lock()
	key, printerKey, commit, nonce, exchange := item.key, item.printerKey, item.commit, item.nonce, item.context
	s.mu.Unlock()

	if key == nil {
		return false
	}

	clientKey := key.PublicKey().Bytes()

	if err := checkCommitment(commit, answer.Nonce, printerKey, clientKey); err != nil {
		return s.fail(ctx, item, awaitingNonce, StateTampered, err)
	}

	peer, err := ecdh.P256().NewPublicKey(printerKey)
	if err != nil {
		return s.fail(
			ctx,
			item,
			awaitingNonce,
			StateFailed,
			fmt.Errorf("%w: the printer's key: %w", ErrUnexpected, err),
		)
	}

	shared, err := key.ECDH(peer)
	if err != nil {
		return s.fail(
			ctx,
			item,
			awaitingNonce,
			StateFailed,
			fmt.Errorf("%w: the shared secret: %w", ErrUnexpected, err),
		)
	}

	sum := transcript(exchange, clientKey, printerKey, nonce, answer.Nonce)

	return s.move(item, awaitingNonce, func() {
		item.Code = sasCode(sum)
		item.connectKey = connectKey(sum, shared)
		item.key = nil
		item.State = StateWaiting
		item.stage = awaitingAnswer

		s.log.InfoContext(ctx, "a printer shows the pairing code", "pairing", item.ID)
	})
}

// move runs change under the lock when the pairing is still at the stage the
// step started from and still open, and reports whether the poll goes on.
func (s *Service) move(item *pairing, at stage, change func()) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if item.stage != at || (item.State != StatePreparing && item.State != StateWaiting) {
		return false
	}

	change()

	return item.State == StatePreparing || item.State == StateWaiting
}

// fail ends a pairing whose exchange broke, and ends it on the printer too.
func (s *Service) fail(ctx context.Context, item *pairing, at stage, state State, err error) bool {
	s.mu.Lock()

	if item.stage != at || (item.State != StatePreparing && item.State != StateWaiting) {
		s.mu.Unlock()

		return false
	}

	s.endLocked(item, state)
	s.mu.Unlock()

	level := slog.LevelWarn
	if state == StateTampered {
		level = slog.LevelError
	}

	s.log.Log(ctx, level, "a pairing was ended because its exchange with the printer broke",
		"pairing", item.ID, "printer", item.Printer, "state", string(state), "error", err.Error())

	s.withdraw(ctx, item)

	return false
}

// expireLocked ends a pairing whose window has passed. The caller holds the
// lock.
func (s *Service) expireLocked(item *pairing) {
	if item.State.terminal() || s.now().Before(item.Until) {
		return
	}

	s.endLocked(item, StateExpired)
}

// endLocked moves a pairing into a state it does not leave, and drops its
// keys. The caller holds the lock.
func (s *Service) endLocked(item *pairing, state State) {
	item.State = state
	item.Until = time.Time{}
	item.endedAt = s.now()
	item.key = nil
	clear(item.connectKey)
	item.connectKey = nil
	item.nonce = nil

	if item.stop != nil {
		item.stop()
	}
}

// sweepLocked forgets the pairings that ended long enough ago. The caller
// holds the lock.
func (s *Service) sweepLocked() {
	cutoff := s.now().Add(-keepFinished)

	for id, item := range s.byID {
		s.expireLocked(item)

		if item.State.terminal() && item.endedAt.Before(cutoff) {
			delete(s.byID, id)
		}
	}
}

// checkConnect refuses an address of this server a printer cannot store or
// cannot use. The firmware refuses the same values with 422. Refusing them
// here says which one.
func checkConnect(connect Connect) error {
	host := connect.Host

	switch {
	case host == "":
		return fmt.Errorf("%w: no host", ErrConnect)
	case len(host) > MaxConnectHostBytes:
		return fmt.Errorf("%w: the host is %d characters and a printer takes at most %d",
			ErrConnect, len(host), MaxConnectHostBytes)
	case strings.Trim(host, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.-") != "":
		return fmt.Errorf("%w: %q is not a bare host name or IPv4 address", ErrConnect, host)
	case loopbackHost(host):
		return fmt.Errorf("%w: %q is the printer itself when the printer dials it", ErrConnect, host)
	case connect.Port < 1 || connect.Port > 65535:
		return fmt.Errorf("%w: port %d", ErrConnect, connect.Port)
	}

	return nil
}

// checkName refuses a name the printer does not show: longer than it takes,
// or with a byte that is not printable ASCII.
func checkName(name string) error {
	if len(name) > MaxNameBytes {
		return fmt.Errorf("%w: the name is %d bytes and a printer shows at most %d",
			ErrConnect, len(name), MaxNameBytes)
	}

	for i := range len(name) {
		if name[i] < ' ' || name[i] > '~' {
			return fmt.Errorf("%w: a printer shows a name of printable ASCII only", ErrConnect)
		}
	}

	return nil
}

func loopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return true
	}

	ip, err := netip.ParseAddr(host)

	return err == nil && (ip.IsLoopback() || ip.IsUnspecified())
}
