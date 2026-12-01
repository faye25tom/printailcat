package printer

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

// PrinterKind classifies how a printer is connected to its host.
type PrinterKind string

const (
	KindUSBLocal      PrinterKind = "usb_local"
	KindWindowsShared PrinterKind = "windows_shared"
	KindCUPS          PrinterKind = "cups"
	KindLANIPP        PrinterKind = "lan_ipp"
	KindLANRAW        PrinterKind = "lan_raw"
)

// PrinterInfo describes a local or LAN printer managed by a Host.
type PrinterInfo struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Driver          string            `json:"driver,omitempty"`
	Location        string            `json:"location,omitempty"`
	Kind            PrinterKind       `json:"kind"`
	Status          string            `json:"status"` // "idle", "printing", "offline"
	IsDefault       bool              `json:"isDefault"`
	Enabled         bool              `json:"enabled"`
	Manual          bool              `json:"manual,omitempty"`
	TargetHost      string            `json:"targetHost,omitempty"`
	TargetPort      int               `json:"targetPort,omitempty"`
	ResourcePath    string            `json:"resourcePath,omitempty"`
	Protocols       []string          `json:"protocols"`
	Formats         []string          `json:"formats"`
	ColorSupported  bool              `json:"colorSupported"`
	DuplexSupported bool              `json:"duplexSupported"`
	TXTRecords      map[string]string `json:"txtRecords,omitempty"`
}

// PrintOptions specifies job settings for printing.
type PrintOptions struct {
	JobName     string `json:"jobName"`
	Copies      int    `json:"copies"`
	Duplex      string `json:"duplex"`      // "one-sided", "two-sided-long-edge", "two-sided-short-edge"
	ColorMode   string `json:"colorMode"`   // "color", "monochrome"
	Orientation string `json:"orientation"` // "portrait", "landscape"
	Media       string `json:"media"`       // e.g. "iso_a4_210x297mm"
	Format      string `json:"format"`      // MIME type e.g. "application/pdf"
}

// PrintJob tracks a print job processed or submitted by this node.
type PrintJob struct {
	ID          string    `json:"id"`
	PrinterID   string    `json:"printerId"`
	PrinterName string    `json:"printerName"`
	JobName     string    `json:"jobName"`
	Source      string    `json:"source"`
	Direction   string    `json:"direction"` // "incoming" or "outgoing"
	Format      string    `json:"format"`
	SizeBytes   int64     `json:"sizeBytes"`
	Pages       int       `json:"pages"`
	Status      string    `json:"status"` // "pending", "rendering", "printing", "completed", "failed"
	Error       string    `json:"error,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// DeterministicID generates a stable short ID for a printer from its kind and key.
func DeterministicID(kind PrinterKind, key string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%s", kind, key)))
	return hex.EncodeToString(sum[:8])
}

// NormalizeOptions applies safe defaults to PrintOptions.
func NormalizeOptions(opts PrintOptions) PrintOptions {
	if opts.JobName == "" {
		opts.JobName = "Printailcat Document"
	}
	if opts.Copies < 1 {
		opts.Copies = 1
	}
	if opts.Copies > 99 {
		opts.Copies = 99
	}
	if opts.Duplex == "" {
		opts.Duplex = "one-sided"
	}
	if opts.ColorMode == "" {
		opts.ColorMode = "color"
	}
	if opts.Orientation == "" {
		opts.Orientation = "portrait"
	}
	if opts.Media == "" {
		opts.Media = "iso_a4_210x297mm"
	}
	if opts.Format == "" {
		opts.Format = "application/pdf"
	}
	return opts
}
