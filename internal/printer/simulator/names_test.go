package simulator_test

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/prusa3d/prusa-connect/internal/printer/simulator"
)

// firmwareModel is one model as Buddy firmware describes it in
// include/common/printer_model_data.hpp.
type firmwareModel struct {
	// profile is the name the capability profiles have for the model.
	profile string
	// idStr is id_str, which the firmware sends in User-Agent-Printer.
	idStr string
	// typeCode is version, which the firmware sends as printer_type.
	typeCode string
}

// firmwareModels is copied from the firmware source and not from the package
// under test, so a wrong name in the simulator fails here.
func firmwareModels() []firmwareModel {
	return []firmwareModel{
		{profile: "MK3.5", idStr: "MK3.5", typeCode: "1.3.5"},
		{profile: "MK3.5S", idStr: "MK3.5S", typeCode: "1.3.6"},
		{profile: "MK3.9", idStr: "MK3.9", typeCode: "1.3.9"},
		{profile: "MK3.9S", idStr: "MK3.9S", typeCode: "1.3.10"},
		{profile: "MK4", idStr: "MK4", typeCode: "1.4.0"},
		{profile: "MK4S", idStr: "MK4S", typeCode: "1.4.1"},
		{profile: "MINI", idStr: "MINI", typeCode: "2.1.0"},
		{profile: "XL", idStr: "XL", typeCode: "3.1.0"},
		{profile: "IX", idStr: "iX", typeCode: "4.1.0"},
		{profile: "CoreOne", idStr: "COREONE", typeCode: "7.1.0"},
		{profile: "CoreOneL", idStr: "COREONEL", typeCode: "8.1.0"},
		{profile: "CoreOne_INDX", idStr: "COREONEINDX", typeCode: "7.10.0"},
		{profile: "CoreOneL_INDX", idStr: "COREONEL-INDX", typeCode: "8.10.0"},
	}
}

// A new profile needs its row here, with the name read from the firmware.
func TestTheFirmwareTableHasEveryModel(t *testing.T) {
	t.Parallel()

	models, err := simulator.Models()
	if err != nil {
		t.Fatalf("project the models: %v", err)
	}

	listed := make([]string, 0, len(models))
	for _, row := range firmwareModels() {
		listed = append(listed, row.profile)
	}

	slices.Sort(listed)

	if !slices.Equal(listed, models) {
		t.Fatalf("the firmware table has %v, and the simulator can be %v", listed, models)
	}
}

// Every model sends the server the name and the type code its firmware sends,
// whichever of its two names selected it.
func TestEveryModelReportsWhatItsFirmwareReports(t *testing.T) {
	t.Parallel()

	for _, row := range firmwareModels() {
		for _, selected := range []string{row.profile, row.idStr} {
			t.Run(row.profile+" selected as "+selected, func(t *testing.T) {
				t.Parallel()

				printer, said, info := introduce(t, simulator.Config{Model: selected})

				if !slices.Equal(said.models, []string{row.idStr}) {
					t.Errorf("User-Agent-Printer is %q, want %q", said.models, row.idStr)
				}

				if said.typeCode != row.typeCode {
					t.Errorf("registration reports printer_type %q, want %q", said.typeCode, row.typeCode)
				}

				if info["printer_type"] != row.typeCode {
					t.Errorf("INFO reports printer_type %v, want %q", info["printer_type"], row.typeCode)
				}

				if got := printer.Model().Name; got != row.profile {
					t.Errorf("the printer answers with the profile %q, want %q", got, row.profile)
				}

				if got := printer.ReportedModel(); got != row.idStr {
					t.Errorf("ReportedModel is %q, want %q", got, row.idStr)
				}
			})
		}
	}
}

// ReportedModel replaces the name on the wire. The printer is the same machine
// under it, so a saved token still fits.
func TestAReportedModelReplacesOnlyTheName(t *testing.T) {
	t.Parallel()

	const other = "COREONE_INDX8T"

	plain, plainSaid, _ := introduce(t, simulator.Config{Model: "COREONEINDX"})
	renamed, said, info := introduce(t, simulator.Config{Model: "COREONEINDX", ReportedModel: other})

	if want := []string{"COREONEINDX"}; !slices.Equal(plainSaid.models, want) {
		t.Fatalf("without the override User-Agent-Printer is %q, want %q", plainSaid.models, want)
	}

	if !slices.Equal(said.models, []string{other}) {
		t.Errorf("User-Agent-Printer is %q, want %q", said.models, other)
	}

	if said.typeCode != "7.10.0" || info["printer_type"] != "7.10.0" {
		t.Errorf("printer_type is %q in the registration and %v in INFO, want 7.10.0",
			said.typeCode, info["printer_type"])
	}

	if renamed.Fingerprint() != plain.Fingerprint() || renamed.Serial() != plain.Serial() {
		t.Errorf("the renamed printer is %s %s, want %s %s",
			renamed.Serial(), renamed.Fingerprint(), plain.Serial(), plain.Fingerprint())
	}

	if got, want := len(renamed.Model().Commands), len(plain.Model().Commands); got != want || got == 0 {
		t.Errorf("the renamed printer answers %d commands, want %d", got, want)
	}
}

// A printer given a type code sends that code and no name, as a printer on the
// Prusa Connect SDK does.
func TestAPrinterGivenATypeCodeSendsNoName(t *testing.T) {
	t.Parallel()

	printer, said, info := introduce(t, simulator.Config{Model: "MK4", PrinterType: "1.3.1"})

	if said.typeCode != "1.3.1" || info["printer_type"] != "1.3.1" {
		t.Errorf("printer_type is %q in the registration and %v in INFO, want 1.3.1",
			said.typeCode, info["printer_type"])
	}

	if said.models != nil || printer.ReportedModel() != "" {
		t.Errorf("the printer sent the name %q and says it reports %q, want none",
			said.models, printer.ReportedModel())
	}
}

// CanTakeMMU reads a model's two names alike.
func TestCanTakeMMUReadsBothNames(t *testing.T) {
	t.Parallel()

	fitted := map[string]bool{
		"MK3.5": true, "MK3.5S": true, "MK3.9": true, "MK3.9S": true, "MK4": true, "MK4S": true,
		"CoreOne": true, "CoreOneL": true,
	}

	for _, row := range firmwareModels() {
		for _, name := range []string{row.profile, row.idStr} {
			if got := simulator.CanTakeMMU(name); got != fitted[row.profile] {
				t.Errorf("CanTakeMMU(%q) is %t, want %t", name, got, fitted[row.profile])
			}
		}
	}
}

// introduce registers and connects a printer, asks it for INFO, and returns
// what it told the host about itself.
func introduce(t *testing.T, cfg simulator.Config) (*simulator.Printer, reported, map[string]any) {
	t.Helper()

	var (
		printer *simulator.Printer
		said    reported
		info    map[string]any
	)

	synctest.Test(t, func(t *testing.T) {
		messages := make(chan observed, 64)
		sessions := make(chan string, 1)

		host := newHost(t)
		defer host.stop()

		host.onMessage = func(fingerprint string, payload map[string]any) {
			messages <- observed{fingerprint: fingerprint, payload: payload}
		}
		host.onSession = func(fingerprint string) { sessions <- fingerprint }

		cfg.BaseURL = host.baseURL()
		cfg.Dial = host.dial

		var err error

		printer, err = simulator.New(cfg)
		if err != nil {
			t.Fatalf("new printer: %v", err)
		}

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		if err = printer.Register(ctx); err != nil {
			t.Fatalf("register: %v", err)
		}

		done := make(chan error, 1)
		go func() { done <- printer.Run(ctx) }()

		fingerprint := <-sessions
		said = host.reportedBy(fingerprint)

		if _, err = host.send(fingerprint, "SEND_INFO", nil); err != nil {
			t.Fatalf("send SEND_INFO: %v", err)
		}

		info, _ = awaitEvent(t, messages, "INFO")["data"].(map[string]any)

		cancel()

		if err = <-done; err != nil {
			t.Fatalf("run: %v", err)
		}
	})

	return printer, said, info
}
