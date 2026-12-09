package printerpairing_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/connector/printerpairing"
	"github.com/prusa3d/prusa-connect/internal/connector/printerpairing/printerpairingtest"
)

// clock is a time a case moves by hand.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
}

// admissions records what the service approved.
type admissions struct {
	mu   sync.Mutex
	got  []string
	by   []string
	fail error
}

func (a *admissions) admit(_ context.Context, code, by string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.fail != nil {
		return "", a.fail
	}

	a.got = append(a.got, code)
	a.by = append(a.by, by)

	return "device-" + code, nil
}

func (a *admissions) approved() []string {
	a.mu.Lock()
	defer a.mu.Unlock()

	return append([]string(nil), a.got...)
}

type rig struct {
	fake    *printerpairingtest.Printer
	service *printerpairing.Service
	clock   *clock
	admit   *admissions
}

// newRig is a service whose own poll never ticks, so a case moves a pairing
// with Step and the clock alone. authority is what the service reads as its
// own authority, nil for none.
func newRig(t *testing.T, authority []byte) rig {
	t.Helper()

	r := rig{
		fake:  printerpairingtest.New(t),
		clock: &clock{now: time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)},
		admit: &admissions{},
	}

	r.service = printerpairing.NewService(printerpairing.Options{
		Client: printerpairing.NewClient(anyAddress),
		Admit:  r.admit.admit,
		Authority: func() ([]byte, error) {
			if authority == nil {
				return nil, fs.ErrNotExist
			}

			return authority, nil
		},
		Now:          r.clock.Now,
		PollInterval: time.Hour,
	})
	t.Cleanup(r.service.Close)

	return r
}

var plainConnect = printerpairing.Connect{Host: "192.168.1.50", Port: 8080}

func (r rig) startWith(t *testing.T, connect printerpairing.Connect) printerpairing.Pairing {
	t.Helper()

	started, err := r.service.Start(t.Context(), printerpairing.StartRequest{
		Printer: r.fake.Address(),
		Connect: connect,
		Name:    "Local Connect",
		By:      "user:alice",
	})
	require.NoError(t, err)
	require.Equal(t, printerpairing.StatePreparing, started.State)
	require.Empty(t, started.Code, "no code before the key exchange")

	return started
}

// show starts a pairing and steps it until both sides show the code.
func (r rig) show(t *testing.T, connect printerpairing.Connect) printerpairing.Pairing {
	t.Helper()

	started := r.startWith(t, connect)

	for range 3 {
		require.True(t, r.service.Step(t.Context(), started.ID))
	}

	read, err := r.service.Get(started.ID)
	require.NoError(t, err)
	require.Equal(t, printerpairing.StateWaiting, read.State)

	return read
}

func (r rig) state(t *testing.T, id string) printerpairing.State {
	t.Helper()

	read, err := r.service.Get(id)
	require.NoError(t, err)

	return read.State
}

func (r rig) accept(t *testing.T) printerpairingtest.Approval {
	t.Helper()

	approval, ok := r.fake.Accept()
	require.True(t, ok, "the printer showed no code to accept")

	return approval
}

func arrival(code, fingerprint, proof string) printerpairing.Arrival {
	return printerpairing.Arrival{
		Connector: "prusa-xbuddy", Code: code, Fingerprint: fingerprint, Serial: "SN1", Model: "1.3.4", Proof: proof,
	}
}

func TestBothSidesShowTheSameCode(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)
	shown := r.show(t, plainConnect)

	require.Len(t, shown.Code, 6)
	require.Equal(t, r.fake.Code(), shown.Code)
	require.False(t, shown.TrustsAuthority)
}

func TestARegistrationWithTheProofIsApprovedByWhoeverPaired(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)
	shown := r.show(t, plainConnect)
	approval := r.accept(t)

	require.False(t, r.service.Step(t.Context(), shown.ID))
	require.Equal(t, printerpairing.StateApproved, r.state(t, shown.ID))

	require.True(t, r.service.Arrived(t.Context(), arrival("REGCODE001", "FP1", approval.Proof("FP1"))))
	require.Equal(t, []string{"REGCODE001"}, r.admit.approved())
	require.Equal(t, []string{"user:alice"}, r.admit.by,
		"the printer is admitted by the person who paired it, so it is theirs")

	read, err := r.service.Get(shown.ID)
	require.NoError(t, err)
	require.Equal(t, printerpairing.StateAdmitted, read.State)
	require.Equal(t, "device-REGCODE001", read.Admitted.DeviceID)
	require.Equal(t, "SN1", read.Admitted.Serial)
}

func TestAProofIsTheYesEvenBeforeThePollHearsIt(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)
	shown := r.show(t, plainConnect)
	approval := r.accept(t)

	// The printer registers the moment the person presses yes, which can be
	// before this server's next poll. Only the printer holds the key, and it
	// sends the proof only after the yes.
	require.True(t, r.service.Arrived(t.Context(), arrival("QUICK00001", "FP2", approval.Proof("FP2"))))
	require.Equal(t, printerpairing.StateAdmitted, r.state(t, shown.ID))
	require.False(t, r.service.Step(t.Context(), shown.ID), "an admitted pairing is not polled")
}

func TestARegistrationWithoutTheProofWaitsForAPerson(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)
	shown := r.show(t, plainConnect)
	approval := r.accept(t)
	r.service.Step(t.Context(), shown.ID)

	require.False(t, r.service.Arrived(t.Context(), arrival("NOPROOF001", "FP3", "")))
	require.False(t, r.service.Arrived(t.Context(), arrival("OTHERFP001", "FP4", approval.Proof("FP3"))),
		"the proof is bound to the fingerprint the registration carries")
	require.False(t, r.service.Arrived(t.Context(), arrival("GUESSED001", "FP3", strings.Repeat("0", 64))))
	require.Empty(t, r.admit.approved())
	require.Equal(t, printerpairing.StateApproved, r.state(t, shown.ID), "the pairing still waits for its printer")

	require.True(
		t,
		r.service.Arrived(t.Context(), arrival("UPPER00001", "FP3", strings.ToUpper(approval.Proof("FP3")))),
		"hex is hex in either case",
	)
}

func TestAPairingApprovesOneRegistration(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)
	shown := r.show(t, plainConnect)
	approval := r.accept(t)
	r.service.Step(t.Context(), shown.ID)

	require.True(t, r.service.Arrived(t.Context(), arrival("FIRST00001", "FP5", approval.Proof("FP5"))))
	require.False(t, r.service.Arrived(t.Context(), arrival("SECOND0001", "FP5", approval.Proof("FP5"))),
		"a proof replayed is not a second printer")
	require.Equal(t, []string{"FIRST00001"}, r.admit.approved())
}

func TestARegistrationAfterTheWindowWaitsForAPerson(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)
	shown := r.show(t, plainConnect)
	approval := r.accept(t)
	r.service.Step(t.Context(), shown.ID)

	r.clock.Add(printerpairing.RegistrationWindow + time.Second)

	require.False(t, r.service.Arrived(t.Context(), arrival("LATE000001", "FP6", approval.Proof("FP6"))))
	require.Empty(t, r.admit.approved())
	require.Equal(t, printerpairing.StateExpired, r.state(t, shown.ID))
}

func TestAQuestionNobodyAnswersRunsOut(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)
	shown := r.show(t, plainConnect)

	r.clock.Add(printerpairing.QuestionWindow + time.Second)

	require.False(t, r.service.Step(t.Context(), shown.ID))
	require.Equal(t, printerpairing.StateExpired, r.state(t, shown.ID))
}

func TestAQuestionThePrinterClosedEndsThePairing(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)
	shown := r.show(t, plainConnect)

	r.fake.TimeOut()

	require.False(t, r.service.Step(t.Context(), shown.ID))
	require.Equal(t, printerpairing.StateExpired, r.state(t, shown.ID))
}

func TestAPersonWhoCancelsAtThePrinterRefuses(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)
	shown := r.show(t, plainConnect)

	r.fake.Cancel()

	require.False(t, r.service.Step(t.Context(), shown.ID))
	require.Equal(t, printerpairing.StateRefused, r.state(t, shown.ID))
}

func TestABrokenCommitmentShowsNoCode(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)
	r.fake.Tamper()
	started := r.startWith(t, plainConnect)

	require.True(t, r.service.Step(t.Context(), started.ID))
	require.True(t, r.service.Step(t.Context(), started.ID))
	require.False(t, r.service.Step(t.Context(), started.ID))

	read, err := r.service.Get(started.ID)
	require.NoError(t, err)
	require.Equal(t, printerpairing.StateTampered, read.State)
	require.Empty(t, read.Code, "a code from a broken exchange would be a code the man in the middle chose")
	require.False(t, r.fake.Open(), "the pairing was left open on the printer")
}

func TestAPrinterDiallingWithTLSIsAskedToTrustThisServersAuthority(t *testing.T) {
	t.Parallel()

	der := []byte("the authority of this server, in DER")
	r := newRig(t, der)
	tls := printerpairing.Connect{Host: "192.168.1.50", Port: 8443, TLS: true}

	shown := r.show(t, tls)
	require.True(t, shown.TrustsAuthority)
	require.Equal(t, r.fake.Code(), shown.Code, "the hash of the authority is in both transcripts")

	approval := r.accept(t)
	require.Equal(t, der, approval.Authority, "the printer installs what this server sent")
}

func TestAPrinterDiallingWithoutTLSIsAskedToTrustNothing(t *testing.T) {
	t.Parallel()

	r := newRig(t, []byte("an authority"))
	shown := r.show(t, plainConnect)

	require.False(t, shown.TrustsAuthority)
	require.Empty(t, r.fake.Requests()[0].Connect.CA)
}

func TestAWithdrawnPairingApprovesNothing(t *testing.T) {
	t.Parallel()

	t.Run("while the code is on the screen", func(t *testing.T) {
		t.Parallel()

		r := newRig(t, nil)
		shown := r.show(t, plainConnect)

		cancelled, err := r.service.Cancel(t.Context(), shown.ID)
		require.NoError(t, err)
		require.Equal(t, printerpairing.StateWithdrawn, cancelled.State)
		require.False(t, r.fake.Open(), "the pairing was left on the printer")
	})

	t.Run("after the yes", func(t *testing.T) {
		t.Parallel()

		r := newRig(t, nil)
		shown := r.show(t, plainConnect)
		approval := r.accept(t)
		r.service.Step(t.Context(), shown.ID)

		cancelled, err := r.service.Cancel(t.Context(), shown.ID)
		require.NoError(t, err)
		require.Equal(t, printerpairing.StateWithdrawn, cancelled.State)
		require.False(t, r.service.Arrived(t.Context(), arrival("AFTER00002", "FP7", approval.Proof("FP7"))))
		require.Empty(t, r.admit.approved())
	})
}

func TestAnApprovalThatFailsLeavesTheRegistrationToAPerson(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)
	r.admit.fail = errors.New("the store is gone")
	shown := r.show(t, plainConnect)
	approval := r.accept(t)
	r.service.Step(t.Context(), shown.ID)

	require.True(t, r.service.Arrived(t.Context(), arrival("FAILS00001", "FP8", approval.Proof("FP8"))))
	require.Equal(t, printerpairing.StateApproved, r.state(t, shown.ID),
		"the pairing did not admit anything, so it does not say it did")
}

func TestOnePrinterHasOnePairingOpen(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)
	r.startWith(t, plainConnect)

	_, err := r.service.Start(
		t.Context(),
		printerpairing.StartRequest{Printer: r.fake.Address(), Connect: plainConnect},
	)
	require.ErrorIs(t, err, printerpairing.ErrOpen)
}

func TestWhatThePrinterCannotUseIsRefusedBeforeItIsSent(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)

	for _, connect := range []printerpairing.Connect{
		{Host: "", Port: 8080},
		{Host: "localhost", Port: 8080},
		{Host: "127.0.0.1", Port: 8080},
		{Host: "0.0.0.0", Port: 8080},
		{Host: "192.168.1.50:8080", Port: 8080},
		{Host: "under_score", Port: 8080},
		{Host: "printers.workshop.lan", Port: 8080},
		{Host: "192.168.1.50", Port: 0},
	} {
		_, err := r.service.Start(t.Context(), printerpairing.StartRequest{Printer: r.fake.Address(), Connect: connect})
		require.ErrorIs(t, err, printerpairing.ErrConnect, connect.Host)
	}

	for _, name := range []string{"a name over twenty bytes", "tab\there", "Žluťoučký"} {
		_, err := r.service.Start(t.Context(), printerpairing.StartRequest{
			Printer: r.fake.Address(), Connect: plainConnect, Name: name,
		})
		require.ErrorIs(t, err, printerpairing.ErrConnect, name)
	}

	require.Empty(t, r.fake.Requests(), "a request the printer would refuse was sent")
}

func TestAnUnknownPairingIsNotFound(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)

	_, err := r.service.Get("nothing")
	require.ErrorIs(t, err, printerpairing.ErrUnknownPairing)

	_, err = r.service.Cancel(t.Context(), "nothing")
	require.ErrorIs(t, err, printerpairing.ErrUnknownPairing)
}

// TestThePollRunsTheExchangeOnItsOwn runs the service's own timer against the
// fake, so the loop that calls Step is covered too, and the printer registers
// from its yes as the firmware does.
func TestThePollRunsTheExchangeOnItsOwn(t *testing.T) {
	t.Parallel()

	fake := printerpairingtest.New(t)
	admitted := &admissions{}

	service := printerpairing.NewService(printerpairing.Options{
		Client:       printerpairing.NewClient(anyAddress),
		Admit:        admitted.admit,
		PollInterval: 10 * time.Millisecond,
	})
	t.Cleanup(service.Close)

	fake.OnApprove(func(approval printerpairingtest.Approval) {
		go service.Arrived(context.Background(), arrival("LOOPED0001", "FP9", approval.Proof("FP9")))
	})

	started, err := service.Start(
		t.Context(),
		printerpairing.StartRequest{Printer: fake.Address(), Connect: plainConnect},
	)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		read, readErr := service.Get(started.ID)

		return readErr == nil && read.State == printerpairing.StateWaiting && read.Code == fake.Code()
	}, 5*time.Second, 5*time.Millisecond)

	_, ok := fake.Accept()
	require.True(t, ok)

	require.Eventually(t, func() bool {
		read, readErr := service.Get(started.ID)

		return readErr == nil && read.State == printerpairing.StateAdmitted
	}, 5*time.Second, 5*time.Millisecond)

	require.Equal(t, []string{"LOOPED0001"}, admitted.approved())
}
