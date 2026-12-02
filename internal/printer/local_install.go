package printer

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// LocalInstallRequest describes installing a paired remote Printailcat printer
// as a real operating system printer queue on the client computer.
type LocalInstallRequest struct {
	HostID       string `json:"hostId"`
	PrinterID    string `json:"printerId"`
	PrinterName  string `json:"printerName"`
	Mode         string `json:"mode"` // "raw" (vendor driver) or "ipp" (driverless)
	DriverName   string `json:"driverName"`
	InfPath      string `json:"infPath,omitempty"`
	LocalHost    string `json:"localHost,omitempty"`
	LocalPort    int    `json:"localPort,omitempty"`
	LocalRawPort int    `json:"localRawPort,omitempty"`
	ResourcePath string `json:"resourcePath,omitempty"`
	SetDefault   bool   `json:"setDefault,omitempty"`
}

// LocalInstallResult describes the installed local OS printer queue.
type LocalInstallResult struct {
	PrinterName string `json:"printerName"`
	PortName    string `json:"portName"`
	DriverName  string `json:"driverName"`
	Mode        string `json:"mode"`
	Message     string `json:"message"`
}

// LocalDriverList contains OS-installed printer drivers and UI hints.
type LocalDriverList struct {
	Drivers            []string `json:"drivers"`
	HasMicrosoftIPP    bool     `json:"hasMicrosoftIpp"`
	SuggestedDriver    string   `json:"suggestedDriver,omitempty"`
	SupportsNativeWizard bool   `json:"supportsNativeWizard"`
	OS                 string   `json:"os"`
}

// PortNameForRemote returns a deterministic, Windows-safe port name for a remote printer.
func PortNameForRemote(hostID, printerID string) string {
	sum := sha256.Sum256([]byte(hostID + ":" + printerID))
	return "Printailcat_" + hex.EncodeToString(sum[:5])
}

// IsPrintailcatPort reports whether an OS printer port/URI belongs to Printailcat's
// local proxy range, used both to match installed printers and to prevent sharing loops.
func IsPrintailcatPort(portName string) bool {
	trimmed := strings.TrimSpace(portName)
	if trimmed == "" {
		return false
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "printailcat_") {
		return true
	}
	return strings.Contains(lower, "127.0.0.1:19") || strings.Contains(lower, "localhost:19")
}

// SanitizeLocalPrinterName removes characters forbidden in Windows/CUPS printer names.
func SanitizeLocalPrinterName(name string) string {
	replacer := strings.NewReplacer(
		"\\", "_",
		"/", "_",
		",", " ",
		"!", " ",
		"\r", "",
		"\n", "",
		"\t", " ",
	)
	cleaned := strings.TrimSpace(replacer.Replace(name))
	runes := []rune(cleaned)
	if len(runes) > 80 {
		cleaned = strings.TrimSpace(string(runes[:80]))
	}
	if cleaned == "" {
		return "Printailcat Printer"
	}
	return cleaned
}

// SuggestDriver chooses the best local driver match given an optional remote driver hint.
func SuggestDriver(drivers []string, hostHint string) string {
	hint := strings.TrimSpace(strings.ToLower(hostHint))
	if hint != "" {
		for _, d := range drivers {
			if strings.EqualFold(d, hostHint) {
				return d
			}
		}
		for _, d := range drivers {
			ld := strings.ToLower(d)
			if strings.Contains(ld, hint) || strings.Contains(hint, ld) {
				return d
			}
		}
		// Match first two significant tokens (e.g. "EPSON L6260") if available.
		tokens := strings.Fields(hint)
		if len(tokens) >= 2 {
			brandModel := tokens[0] + " " + tokens[1]
			for _, d := range drivers {
				if strings.Contains(strings.ToLower(d), brandModel) {
					return d
				}
			}
		}
	}
	for _, d := range drivers {
		if strings.EqualFold(d, "Microsoft IPP Class Driver") {
			return d
		}
	}
	if len(drivers) > 0 {
		return drivers[0]
	}
	return ""
}
