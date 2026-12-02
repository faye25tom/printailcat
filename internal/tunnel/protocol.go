package tunnel

import (
	"github.com/faye25tom/printailcat/internal/printer"
)

const (
	ControlPort        uint16 = 80
	BasePrinterPort    uint16 = 10000
	BaseRawPrinterPort uint16 = 12000
	MaxPrinterSlots    uint16 = 1000
	MaxQuickPrintSize         = 128 << 20 // 128 MiB
)

// PairRequest is sent by a Client to POST /api/v1/pair over tailcat.
type PairRequest struct {
	PIN        string `json:"pin"`
	DeviceName string `json:"deviceName"`
}

// PairResponse is returned by the Host after admitting the Client.
type PairResponse struct {
	HostName   string `json:"hostName"`
	PublicKey  string `json:"publicKey"`
	Admitted   bool   `json:"admitted"`
	ConfigHint string `json:"configHint,omitempty"`
}

// HostInfoResponse reports Host identity and version over /api/v1/info.
type HostInfoResponse struct {
	DeviceName string `json:"deviceName"`
	Version    string `json:"version"`
	OS         string `json:"os"`
}

// RemotePrinterDTO describes a shared printer exposed by a Host over tailcat.
type RemotePrinterDTO struct {
	ID              string              `json:"id"`
	Name            string              `json:"name"`
	Driver          string              `json:"driver,omitempty"`
	Location        string              `json:"location,omitempty"`
	Kind            printer.PrinterKind `json:"kind"`
	Status          string              `json:"status"`
	Protocol        string              `json:"protocol"` // "ipp" or "raw"
	ResourcePath    string              `json:"resourcePath"`
	VirtualPort     uint16              `json:"virtualPort"`
	RawVirtualPort  uint16              `json:"rawVirtualPort,omitempty"`
	Formats         []string            `json:"formats"`
	ColorSupported  bool                `json:"colorSupported"`
	DuplexSupported bool                `json:"duplexSupported"`
}

// PrinterCatalogResponse is returned by GET /api/v1/printers.
type PrinterCatalogResponse struct {
	HostName string             `json:"hostName"`
	Printers []RemotePrinterDTO `json:"printers"`
}

// RemotePrintResponse is returned by POST /api/v1/printers/{id}/print.
type RemotePrintResponse struct {
	Job printer.PrintJob `json:"job"`
}
