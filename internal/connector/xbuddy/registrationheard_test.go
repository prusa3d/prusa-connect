package xbuddy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/prusa3d/prusa-connect/internal/kernel/admission"
)

// A registration is reported with its Pairing-Proof, before the printer
// is given its code. An approval made there answers the printer's first poll,
// which is what lets a printer paired at its own screen join with nothing
// more from the person (ADR-20261126-qca).
func TestARegistrationIsHeardWithItsProofBeforeTheCodeIsAnswered(t *testing.T) {
	t.Parallel()

	driver := NewDriver(ModeToken, 4, 0, "", nil)
	host := &takeOne{baseline: driver.Baseline(), sessions: make(chan *Session, 1)}

	var (
		mu     sync.Mutex
		heard  []admission.Registration
		proofs []string
	)

	driver.HearRegistrations(func(ctx context.Context, registration admission.Registration, proof string) {
		mu.Lock()
		heard = append(heard, registration)
		proofs = append(proofs, proof)
		mu.Unlock()

		if _, err := driver.Approve(ctx, registration.Code, "user:alice"); err != nil {
			t.Errorf("approve the heard registration: %v", err)
		}
	})

	handler, err := driver.Handler(host)
	if err != nil {
		t.Fatalf("handler: %v", err)
	}

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	begin, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		server.URL+registerPath,
		strings.NewReader(
			`{"sn":"SN-HEARD","fingerprint":"FINGERPRINT-HEARD","printer_type":"1.4.0","firmware":"6.4.0"}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	begin.Header.Set(pairingProofHeader, strings.Repeat("ab", 32))

	begun, err := server.Client().Do(begin)
	if err != nil {
		t.Fatal(err)
	}

	_ = begun.Body.Close()

	code := begun.Header.Get(codeHeader)

	mu.Lock()
	if len(heard) != 1 {
		mu.Unlock()
		t.Fatalf("heard %d registrations, want 1", len(heard))
	}

	got, proof := heard[0], proofs[0]
	mu.Unlock()

	if got.Code != code || got.Serial != "SN-HEARD" || got.Fingerprint != "FINGERPRINT-HEARD" || got.Model != "1.4.0" {
		t.Fatalf("heard %+v for code %q", got, code)
	}

	if proof != strings.Repeat("ab", 32) {
		t.Fatalf("heard the proof %q, want the header the printer sent", proof)
	}

	poll, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+registerPath, nil)
	if err != nil {
		t.Fatal(err)
	}

	poll.Header.Set(codeHeader, code)

	polled, err := server.Client().Do(poll)
	if err != nil {
		t.Fatal(err)
	}

	_ = polled.Body.Close()

	if polled.StatusCode != http.StatusOK || polled.Header.Get(tokenHeader) == "" {
		t.Fatalf("the first poll answered %d with no token, so the approval came too late", polled.StatusCode)
	}
}

// A header longer than any proof is not handed on, so a caller cannot make the
// pairing service hash whatever it sends.
func TestAnOversizedProofIsNotHeard(t *testing.T) {
	t.Parallel()

	driver := NewDriver(ModeToken, 4, 0, "", nil)

	heard := "unset"

	driver.HearRegistrations(func(_ context.Context, _ admission.Registration, proof string) { heard = proof })

	request := httptest.NewRequest(http.MethodPost, registerPath,
		strings.NewReader(`{"sn":"SN","fingerprint":"FINGERPRINT-LONG"}`))
	request.Header.Set(pairingProofHeader, strings.Repeat("a", 65))

	driver.handleBeginRegistration(httptest.NewRecorder(), request)

	if heard != "" {
		t.Fatalf("heard the proof %q, want none", heard)
	}
}
