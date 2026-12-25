package simulator

import (
	"errors"
	"testing"
)

// A name the simulator does not know is an error and not an empty header, so a
// model added to the profiles alone cannot report the wrong thing.
func TestAModelWithNoFirmwareNameIsRefused(t *testing.T) {
	t.Parallel()

	unknown := Model{Name: "SIM"}

	if _, err := reportedModel(Config{}, unknown); !errors.Is(err, errNoFirmwareName) {
		t.Errorf("the error is %v, want %v", err, errNoFirmwareName)
	}

	name, err := reportedModel(Config{ReportedModel: "SIM-1"}, unknown)
	if err != nil || name != "SIM-1" {
		t.Errorf("with a reported model the name is %q and the error %v, want SIM-1", name, err)
	}
}

// ReportedModel and PrinterType contradict each other, and each works alone.
func TestAReportedModelDoesNotGoWithATypeCode(t *testing.T) {
	t.Parallel()

	_, err := New(Config{Model: "MK4", ReportedModel: "MK4S", PrinterType: "1.4.1"})
	if !errors.Is(err, errTwoIdentities) {
		t.Errorf("the error is %v, want %v", err, errTwoIdentities)
	}

	for _, cfg := range []Config{{Model: "MK4", ReportedModel: "MK4S"}, {Model: "MK4", PrinterType: "1.4.1"}} {
		if _, err = New(cfg); err != nil {
			t.Errorf("name %q and code %q: %v", cfg.ReportedModel, cfg.PrinterType, err)
		}
	}
}
