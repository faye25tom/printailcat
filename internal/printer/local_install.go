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
	Mode         string `json:"mode"` // "pdf" (zero-driver), "raw" (vendor driver), or "ipp"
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
	Drivers              []string `json:"drivers"`
	HasMicrosoftPDF      bool     `json:"hasMicrosoftPdf"`
	MicrosoftPDFDriver   string   `json:"microsoftPdfDriver,omitempty"`
	HasMicrosoftIPP      bool     `json:"hasMicrosoftIpp"`
	MatchedVendorDriver  string   `json:"matchedVendorDriver,omitempty"`
	SuggestedDriver      string   `json:"suggestedDriver,omitempty"`
	SupportsNativeWizard bool     `json:"supportsNativeWizard"`
	OS                   string   `json:"os"`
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

// IsGenericVirtualDriver reports whether driverName is a Microsoft/generic virtual or class
// driver that does NOT speak a hardware printer's native PDL and would cause garbled output in RAW mode.
func IsGenericVirtualDriver(driverName string) bool {
	lower := strings.TrimSpace(strings.ToLower(driverName))
	if lower == "" {
		return false
	}
	if lower == "fax" {
		return true
	}
	genericSubstrings := []string{
		"microsoft print to pdf",
		"microsoft ipp class driver",
		"microsoft xps document writer",
		"universal print class driver",
		"microsoft virtual print class driver",
		"remote desktop easy print",
		"microsoft shared fax driver",
		"microsoft enhanced point and print",
		"send to microsoft onenote",
		"generic / text only",
	}
	for _, sub := range genericSubstrings {
		if strings.Contains(lower, sub) {
			return true
		}
	}
	return false
}

// MatchVendorDriver returns a real vendor driver installed locally matching hostHint,
// strictly excluding Microsoft virtual/generic drivers. Returns "" if none matches.
func MatchVendorDriver(drivers []string, hostHint string) string {
	hint := strings.TrimSpace(strings.ToLower(hostHint))
	if hint == "" || IsGenericVirtualDriver(hint) {
		return ""
	}
	var vendors []string
	for _, d := range drivers {
		if !IsGenericVirtualDriver(d) {
			vendors = append(vendors, d)
		}
	}
	for _, d := range vendors {
		if strings.EqualFold(d, hostHint) {
			return d
		}
	}
	for _, d := range vendors {
		ld := strings.ToLower(d)
		if strings.Contains(ld, hint) || strings.Contains(hint, ld) {
			return d
		}
	}
	tokens := strings.Fields(hint)
	if len(tokens) >= 2 && len([]rune(tokens[0])) >= 2 && len([]rune(tokens[1])) >= 2 {
		brandModel := tokens[0] + " " + tokens[1]
		for _, d := range vendors {
			if strings.Contains(strings.ToLower(d), brandModel) {
				return d
			}
		}
	}
	return ""
}

// SuggestDriver chooses the matched vendor driver if present, otherwise Microsoft Print To PDF
// (for zero-driver PDF printing), otherwise Microsoft IPP Class Driver, or "".
func SuggestDriver(drivers []string, hostHint string) string {
	if mv := MatchVendorDriver(drivers, hostHint); mv != "" {
		return mv
	}
	for _, d := range drivers {
		if strings.EqualFold(d, "Microsoft Print To PDF") {
			return d
		}
	}
	for _, d := range drivers {
		if strings.EqualFold(d, "Microsoft IPP Class Driver") {
			return d
		}
	}
	return ""
}
