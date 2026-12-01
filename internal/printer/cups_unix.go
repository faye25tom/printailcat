//go:build !windows

package printer

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// EnumOSPrinters discovers local printers managed by CUPS via lpstat.
func EnumOSPrinters() ([]PrinterInfo, error) {
	if _, err := exec.LookPath("lpstat"); err != nil {
		return nil, nil
	}

	defaultPrinter := ""
	if out, err := exec.Command("lpstat", "-d").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if idx := strings.Index(line, ":"); idx >= 0 {
				defaultPrinter = strings.TrimSpace(line[idx+1:])
			}
		}
	}

	out, err := exec.Command("lpstat", "-p").Output()
	if err != nil {
		return nil, nil
	}

	var printers []PrinterInfo
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "printer ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := fields[1]
		status := "idle"
		lower := strings.ToLower(line)
		if strings.Contains(lower, "disabled") || strings.Contains(lower, "offline") {
			status = "offline"
		} else if strings.Contains(lower, "printing") {
			status = "printing"
		}

		printers = append(printers, PrinterInfo{
			ID:              DeterministicID(KindCUPS, name),
			Name:            name,
			Driver:          "CUPS",
			Kind:            KindCUPS,
			Status:          status,
			IsDefault:       name == defaultPrinter,
			Enabled:         true,
			Protocols:       []string{"ipp"},
			Formats:         []string{"application/pdf", "image/jpeg", "image/png", "text/plain"},
			ColorSupported:  true,
			DuplexSupported: true,
		})
	}
	return printers, nil
}

// ExecuteOSPrint submits a print job to CUPS using the lp command.
func ExecuteOSPrint(ctx context.Context, p PrinterInfo, data []byte, opts PrintOptions) (int, error) {
	opts = NormalizeOptions(opts)
	args := []string{"-d", p.Name, "-t", opts.JobName}
	if opts.Copies > 1 {
		args = append(args, "-n", fmt.Sprintf("%d", opts.Copies))
	}
	if opts.Duplex != "" {
		args = append(args, "-o", "sides="+opts.Duplex)
	}
	if opts.ColorMode == "monochrome" {
		args = append(args, "-o", "ColorModel=Gray")
	}
	if opts.Orientation == "landscape" {
		args = append(args, "-o", "landscape")
	}

	cmd := exec.CommandContext(ctx, "lp", args...)
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("lp failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return 1, nil
}
