package simulator

import (
	"errors"
	"fmt"
)

// errNoFirmwareName is a model whose firmware name this package does not know.
// The profiles do not have that name, so a new model needs a row in
// firmwareNames before the simulator can be one.
var errNoFirmwareName = errors.New("the simulator does not know the name this model's firmware reports")

// errTwoIdentities is a Config that sets both ReportedModel and PrinterType. A
// printer given a PrinterType sends no name, so there is none to replace.
var errTwoIdentities = errors.New("a printer that reports only a device type code takes no reported model")

// firmwareNames is the name each model's firmware reports, by the name its
// profile has. It is id_str in include/common/printer_model_data.hpp of
// Prusa-Firmware-Buddy, copied exactly: a program that compares the name letter
// by letter sees what a real printer sends.
//
//nolint:gochecknoglobals // a fixed table, transcribed and read-only.
var firmwareNames = map[string]string{
	"MINI":          "MINI",
	"MK3.5":         "MK3.5",
	"MK3.5S":        "MK3.5S",
	"MK3.9":         "MK3.9",
	"MK3.9S":        "MK3.9S",
	"MK4":           "MK4",
	"MK4S":          "MK4S",
	"XL":            "XL",
	"IX":            "iX",
	"CoreOne":       "COREONE",
	"CoreOneL":      "COREONEL",
	"CoreOne_INDX":  "COREONEINDX",
	"CoreOneL_INDX": "COREONEL-INDX",
}

// reportedModel is the name a printer sends in the User-Agent-Printer header,
// and empty for one that sends none.
func reportedModel(cfg Config, model Model) (string, error) {
	switch {
	case cfg.PrinterType != "" && cfg.ReportedModel != "":
		return "", fmt.Errorf("%w: %q and %q", errTwoIdentities, cfg.PrinterType, cfg.ReportedModel)
	case cfg.PrinterType != "":
		return "", nil
	case cfg.ReportedModel != "":
		return cfg.ReportedModel, nil
	case model.FirmwareName == "":
		return "", fmt.Errorf("%w: %q", errNoFirmwareName, model.Name)
	default:
		return model.FirmwareName, nil
	}
}
