//go:build !windows

package printer

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
)

var nonQueueCharRe = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// ListLocalDrivers returns CUPS queue driver modes on macOS and Linux.
func ListLocalDrivers(_ string) (LocalDriverList, error) {
	return LocalDriverList{
		Drivers:              []string{"everywhere", "raw"},
		HasMicrosoftIPP:      true,
		SuggestedDriver:      "everywhere",
		SupportsNativeWizard: false,
		OS:                   runtime.GOOS,
	}, nil
}

// FindInstalledLocalPrinters returns map[deviceURI]queueName for CUPS printers pointing at Printailcat proxies.
func FindInstalledLocalPrinters() map[string]string {
	out := make(map[string]string)
	if _, err := exec.LookPath("lpstat"); err != nil {
		return out
	}
	raw, err := exec.Command("lpstat", "-v").Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		prefix := strings.TrimSpace(line[:idx])
		uri := strings.TrimSpace(line[idx+1:])
		if !IsPrintailcatPort(uri) {
			continue
		}
		fields := strings.Fields(prefix)
		if len(fields) >= 3 {
			out[uri] = fields[len(fields)-1]
		}
	}
	return out
}

// InstallLocalPrinter registers a remote Printailcat printer into local CUPS via lpadmin.
func InstallLocalPrinter(req LocalInstallRequest) (LocalInstallResult, error) {
	if _, err := exec.LookPath("lpadmin"); err != nil {
		return LocalInstallResult{}, errors.New("未找到 CUPS lpadmin 命令，请先安装 cups")
	}

	displayName := SanitizeLocalPrinterName(req.PrinterName)
	queueName := sanitizeCUPSQueue(displayName, req.HostID, req.PrinterID)

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "pdf" {
		mode = "ipp"
	}
	if mode != "raw" {
		mode = "ipp"
	}

	localHost := strings.TrimSpace(req.LocalHost)
	if localHost == "" {
		localHost = "127.0.0.1"
	}

	var uri, model string
	if mode == "raw" {
		if req.LocalRawPort <= 0 {
			return LocalInstallResult{}, errors.New("RAW 本地代理端口未就绪")
		}
		uri = fmt.Sprintf("socket://%s:%d", localHost, req.LocalRawPort)
		model = "raw"
	} else {
		if req.LocalPort <= 0 {
			return LocalInstallResult{}, errors.New("IPP 本地代理端口未就绪")
		}
		rp := req.ResourcePath
		if rp == "" {
			rp = "/ipp/print"
		}
		if !strings.HasPrefix(rp, "/") {
			rp = "/" + rp
		}
		uri = fmt.Sprintf("ipp://%s:%d%s", localHost, req.LocalPort, rp)
		model = "everywhere"
	}

	args := []string{"-p", queueName, "-D", displayName, "-v", uri, "-m", model, "-E"}
	out, err := exec.Command("lpadmin", args...).CombinedOutput()
	if err != nil {
		return LocalInstallResult{}, fmt.Errorf("lpadmin 失败: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if req.SetDefault {
		_ = exec.Command("lpoptions", "-d", queueName).Run()
	}

	return LocalInstallResult{
		PrinterName: queueName,
		PortName:    uri,
		DriverName:  model,
		Mode:        mode,
		Message:     fmt.Sprintf("已通过 CUPS 添加打印机「%s」(%s)", displayName, uri),
	}, nil
}

// UninstallLocalPrinter removes a CUPS printer queue added by Printailcat.
func UninstallLocalPrinter(printerName, _ string) error {
	if _, err := exec.LookPath("lpadmin"); err != nil {
		return errors.New("未找到 CUPS lpadmin 命令")
	}
	out, err := exec.Command("lpadmin", "-x", strings.TrimSpace(printerName)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("删除 CUPS 打印机失败: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// OpenPrinterProperties is only implemented on Windows.
func OpenPrinterProperties(_ string) error {
	return errors.New("此操作仅支持 Windows 系统，请在系统设置的打印机面板中管理")
}

// OpenAddDriverWizard is only implemented on Windows.
func OpenAddDriverWizard() error {
	return errors.New("此操作仅支持 Windows 系统")
}

// PrintLocalTestPage is only implemented on Windows.
func PrintLocalTestPage(_ string) error {
	return errors.New("此操作仅支持 Windows 系统")
}

func sanitizeCUPSQueue(displayName, hostID, printerID string) string {
	s := nonQueueCharRe.ReplaceAllString(displayName, "_")
	s = strings.Trim(s, "_")
	if len(s) < 3 {
		return PortNameForRemote(hostID, printerID)
	}
	if len(s) > 48 {
		s = s[:48]
	}
	return s
}
