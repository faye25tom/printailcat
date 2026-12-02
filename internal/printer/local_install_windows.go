//go:build windows

package printer

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procEnumPrinterDriversW = winspool.NewProc("EnumPrinterDriversW")

	shell32             = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteExW = shell32.NewProc("ShellExecuteExW")
)

type driverInfo1W struct {
	Name *uint16
}

type shellExecuteInfoW struct {
	cbSize       uint32
	fMask        uint32
	hwnd         uintptr
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     uintptr
	lpIDList     uintptr
	lpClass      *uint16
	hKeyClass    uintptr
	dwHotKey     uint32
	hIcon        uintptr
	hProcess     windows.Handle
}

const (
	seeMaskNoCloseProcess = 0x00000040
	swHide                = 0
	errorCancelled        = syscall.Errno(1223)
)

// ListLocalDrivers enumerates installed Windows printer drivers (Win7–Win11).
func ListLocalDrivers(hostDriverHint string) (LocalDriverList, error) {
	var needed, returned uint32
	r1, _, err := procEnumPrinterDriversW.Call(
		0,
		0,
		1,
		0,
		0,
		uintptr(unsafe.Pointer(&needed)),
		uintptr(unsafe.Pointer(&returned)),
	)
	if r1 == 0 && !errors.Is(err, errorInsufBuff) && needed == 0 {
		return LocalDriverList{OS: runtime.GOOS, SupportsNativeWizard: true}, fmt.Errorf("EnumPrinterDriversW size query: %w", err)
	}

	var drivers []string
	seen := make(map[string]bool)
	hasMSIPP := false

	if needed > 0 {
		buf := make([]byte, needed)
		r1, _, err = procEnumPrinterDriversW.Call(
			0,
			0,
			1,
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(needed),
			uintptr(unsafe.Pointer(&needed)),
			uintptr(unsafe.Pointer(&returned)),
		)
		if r1 == 0 {
			return LocalDriverList{OS: runtime.GOOS, SupportsNativeWizard: true}, fmt.Errorf("EnumPrinterDriversW: %w", err)
		}
		infos := unsafe.Slice((*driverInfo1W)(unsafe.Pointer(&buf[0])), int(returned))
		for _, di := range infos {
			name := strings.TrimSpace(utf16PtrToString(di.Name))
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if seen[key] {
				continue
			}
			seen[key] = true
			if strings.EqualFold(name, "Microsoft IPP Class Driver") {
				hasMSIPP = true
			}
			drivers = append(drivers, name)
		}
	}

	sort.Slice(drivers, func(i, j int) bool {
		return strings.ToLower(drivers[i]) < strings.ToLower(drivers[j])
	})

	return LocalDriverList{
		Drivers:              drivers,
		HasMicrosoftIPP:      hasMSIPP,
		SuggestedDriver:      SuggestDriver(drivers, hostDriverHint),
		SupportsNativeWizard: true,
		OS:                   runtime.GOOS,
	}, nil
}

// FindInstalledLocalPrinters returns a map[portName]printerName for OS printers
// bound to Printailcat local proxy ports.
func FindInstalledLocalPrinters() map[string]string {
	out := make(map[string]string)
	flags := uint32(printerEnumLocal)
	var needed, returned uint32
	_, _, _ = procEnumPrintersW.Call(
		uintptr(flags),
		0,
		2,
		0,
		0,
		uintptr(unsafe.Pointer(&needed)),
		uintptr(unsafe.Pointer(&returned)),
	)
	if needed == 0 {
		return out
	}
	buf := make([]byte, needed)
	r1, _, _ := procEnumPrintersW.Call(
		uintptr(flags),
		0,
		2,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(needed),
		uintptr(unsafe.Pointer(&needed)),
		uintptr(unsafe.Pointer(&returned)),
	)
	if r1 == 0 {
		return out
	}
	infos := unsafe.Slice((*printerInfo2W)(unsafe.Pointer(&buf[0])), int(returned))
	for _, pi := range infos {
		name := utf16PtrToString(pi.PrinterName)
		portName := utf16PtrToString(pi.PortName)
		if name != "" && IsPrintailcatPort(portName) {
			out[portName] = name
		}
	}
	return out
}

// InstallLocalPrinter installs a Printailcat remote printer as a local Windows printer,
// optionally installing an INF vendor driver and prompting UAC only when needed.
func InstallLocalPrinter(req LocalInstallRequest) (LocalInstallResult, error) {
	printerName := SanitizeLocalPrinterName(req.PrinterName)
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode != "ipp" {
		mode = "raw"
	}

	localHost := strings.TrimSpace(req.LocalHost)
	if localHost == "" {
		localHost = "127.0.0.1"
	}

	driverName := strings.TrimSpace(req.DriverName)
	infPath := strings.TrimSpace(req.InfPath)
	if mode == "ipp" && driverName == "" {
		driverName = "Microsoft IPP Class Driver"
	}
	if driverName == "" {
		return LocalInstallResult{}, errors.New("请选择要安装的打印机驱动名称（或切换到免驱 IPP 模式）")
	}
	if infPath != "" {
		if _, err := os.Stat(infPath); err != nil {
			return LocalInstallResult{}, fmt.Errorf("驱动 INF 文件不存在：%s", infPath)
		}
	}

	var portName string
	if mode == "raw" {
		if req.LocalRawPort <= 0 || req.LocalRawPort > 65535 {
			return LocalInstallResult{}, errors.New("RAW 本地代理端口未就绪，请等待隧道连接完成")
		}
		portName = PortNameForRemote(req.HostID, req.PrinterID)
	} else {
		if req.LocalPort <= 0 || req.LocalPort > 65535 {
			return LocalInstallResult{}, errors.New("IPP 本地代理端口未就绪，请等待隧道连接完成")
		}
		rp := req.ResourcePath
		if rp == "" {
			rp = "/ipp/print"
		}
		if !strings.HasPrefix(rp, "/") {
			rp = "/" + rp
		}
		portName = fmt.Sprintf("http://%s:%d%s", localHost, req.LocalPort, rp)
	}

	tmpDir, err := os.MkdirTemp("", "printailcat-install-*")
	if err != nil {
		return LocalInstallResult{}, err
	}
	defer os.RemoveAll(tmpDir)

	scriptPath := filepath.Join(tmpDir, "install.ps1")
	resultPath := filepath.Join(tmpDir, "result.txt")

	psScript := buildWindowsInstallScript(winInstallScriptParams{
		ResultPath:  resultPath,
		Mode:        mode,
		PrinterName: printerName,
		PortName:    portName,
		HostAddress: localHost,
		RawPort:     req.LocalRawPort,
		DriverName:  driverName,
		InfPath:     infPath,
		SetDefault:  req.SetDefault,
	})
	if err := writePS1UTF8BOM(scriptPath, psScript); err != nil {
		return LocalInstallResult{}, err
	}
	if err := runPowerShellElevated(scriptPath, resultPath); err != nil {
		return LocalInstallResult{}, err
	}

	msg := fmt.Sprintf("已添加本机打印机「%s」(%s)", printerName, portName)
	return LocalInstallResult{
		PrinterName: printerName,
		PortName:    portName,
		DriverName:  driverName,
		Mode:        mode,
		Message:     msg,
	}, nil
}

// UninstallLocalPrinter removes a previously added Printailcat local Windows printer and its TCP/IP port.
func UninstallLocalPrinter(printerName, portName string) error {
	printerName = strings.TrimSpace(printerName)
	portName = strings.TrimSpace(portName)
	if printerName == "" {
		return errors.New("打印机名称不能为空")
	}

	tmpDir, err := os.MkdirTemp("", "printailcat-uninstall-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	scriptPath := filepath.Join(tmpDir, "uninstall.ps1")
	resultPath := filepath.Join(tmpDir, "result.txt")

	var sb strings.Builder
	sb.WriteString("$ErrorActionPreference = 'Stop'\r\n")
	sb.WriteString(fmt.Sprintf("$resPath = '%s'\r\n", psEscape(resultPath)))
	sb.WriteString(fmt.Sprintf("$printerName = '%s'\r\n", psEscape(printerName)))
	sb.WriteString(fmt.Sprintf("$portName = '%s'\r\n", psEscape(portName)))
	sb.WriteString(`try {
  $wmiFilter = "Name='" + $printerName.Replace("'", "''") + "'"
  $existing = Get-WmiObject -Class Win32_Printer -Filter $wmiFilter -ErrorAction SilentlyContinue
  if ($existing) {
    $existing.Delete() | Out-Null
  }
  if ($portName -like 'Printailcat_*') {
    $pFilter = "Name='" + $portName.Replace("'", "''") + "'"
    $port = Get-WmiObject -Class Win32_TCPIPPrinterPort -Filter $pFilter -ErrorAction SilentlyContinue
    if ($port) {
      try { $port.Delete() | Out-Null } catch {}
    }
  }
  [System.IO.File]::WriteAllText($resPath, 'OK', [System.Text.Encoding]::UTF8)
} catch {
  [System.IO.File]::WriteAllText($resPath, 'ERR:' + $_.Exception.Message, [System.Text.Encoding]::UTF8)
  exit 1
}
`)
	if err := writePS1UTF8BOM(scriptPath, sb.String()); err != nil {
		return err
	}
	return runPowerShellElevated(scriptPath, resultPath)
}

// OpenPrinterProperties opens Windows' native Printer Properties dialog (Ports / Advanced / Change Driver).
func OpenPrinterProperties(printerName string) error {
	printerName = strings.TrimSpace(printerName)
	if printerName == "" {
		return errors.New("打印机名称不能为空")
	}
	return exec.Command("rundll32.exe", "printui.dll,PrintUIEntry", "/p", "/n", printerName).Start()
}

// OpenAddDriverWizard launches Windows' native Add Printer Driver Wizard so users can pick .inf drivers easily.
func OpenAddDriverWizard() error {
	return exec.Command("rundll32.exe", "printui.dll,PrintUIEntry", "/id").Start()
}

// PrintLocalTestPage triggers Windows' native Print Test Page for an installed local printer.
func PrintLocalTestPage(printerName string) error {
	printerName = strings.TrimSpace(printerName)
	if printerName == "" {
		return errors.New("打印机名称不能为空")
	}
	return exec.Command("rundll32.exe", "printui.dll,PrintUIEntry", "/k", "/n", printerName).Start()
}

type winInstallScriptParams struct {
	ResultPath  string
	Mode        string
	PrinterName string
	PortName    string
	HostAddress string
	RawPort     int
	DriverName  string
	InfPath     string
	SetDefault  bool
}

// buildWindowsInstallScript generates a PowerShell 2.0+ compatible script (works on Win7–Win11).
func buildWindowsInstallScript(p winInstallScriptParams) string {
	setDef := "$false"
	if p.SetDefault {
		setDef = "$true"
	}
	return fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$resPath = '%s'
$mode = '%s'
$printerName = '%s'
$portName = '%s'
$hostAddr = '%s'
$rawPort = %d
$driverName = '%s'
$infPath = '%s'
$setDefault = %s

try {
  if ($infPath -ne '') {
    $null = & pnputil.exe -i -a $infPath 2>&1
    $iaArgs = 'printui.dll,PrintUIEntry /ia /m "' + $driverName + '" /f "' + $infPath + '"'
    $proc = Start-Process -FilePath 'rundll32.exe' -ArgumentList $iaArgs -Wait -PassThru
    if ($proc.ExitCode -ne 0) {
      throw ("安装 INF 驱动失败 (退出码: " + $proc.ExitCode + ")，请确认驱动名称与 INF 中一致。")
    }
  }

  $existing = Get-WmiObject -Class Win32_Printer -Filter ("Name='" + $printerName.Replace("'", "''") + "'") -ErrorAction SilentlyContinue
  if ($existing) {
    $existing.Delete() | Out-Null
  }

  if ($mode -eq 'raw') {
    $pFilter = "Name='" + $portName.Replace("'", "''") + "'"
    $existingPort = Get-WmiObject -Class Win32_TCPIPPrinterPort -Filter $pFilter -ErrorAction SilentlyContinue
    if ($existingPort) {
      try { $existingPort.Delete() | Out-Null } catch {}
    }
    $portClass = [wmiclass]'Win32_TCPIPPrinterPort'
    $port = $portClass.CreateInstance()
    $port.Name = $portName
    $port.HostAddress = $hostAddr
    $port.PortNumber = [uint32]$rawPort
    $port.Protocol = [uint32]1
    $port.SNMPEnabled = $false
    $null = $port.Put()

    $prnClass = [wmiclass]'Win32_Printer'
    $prn = $prnClass.CreateInstance()
    $prn.DeviceID = $printerName
    $prn.Name = $printerName
    $prn.DriverName = $driverName
    $prn.PortName = $portName
    $prn.Network = $false
    $prn.Local = $true
    $prn.Shared = $false
    $null = $prn.Put()
  } else {
    $addCmd = Get-Command Add-Printer -ErrorAction SilentlyContinue
    if ($addCmd -and $addCmd.Parameters.ContainsKey('IppURL')) {
      Add-Printer -Name $printerName -IppURL $portName | Out-Null
    } else {
      $ifArgs = 'printui.dll,PrintUIEntry /if /b "' + $printerName + '" /r "' + $portName + '" /m "' + $driverName + '" /u'
      $proc = Start-Process -FilePath 'rundll32.exe' -ArgumentList $ifArgs -Wait -PassThru
      if ($proc.ExitCode -ne 0) {
        throw ("添加 IPP 打印机失败 (退出码: " + $proc.ExitCode + ")，Win7 建议使用 RAW 原厂驱动模式。")
      }
    }
  }

  if ($setDefault) {
    $created = Get-WmiObject -Class Win32_Printer -Filter ("Name='" + $printerName.Replace("'", "''") + "'") -ErrorAction SilentlyContinue
    if ($created) {
      $null = $created.SetDefaultPrinter()
    }
  }

  [System.IO.File]::WriteAllText($resPath, 'OK', [System.Text.Encoding]::UTF8)
} catch {
  [System.IO.File]::WriteAllText($resPath, 'ERR:' + $_.Exception.Message, [System.Text.Encoding]::UTF8)
  exit 1
}
`,
		psEscape(p.ResultPath),
		psEscape(p.Mode),
		psEscape(p.PrinterName),
		psEscape(p.PortName),
		psEscape(p.HostAddress),
		p.RawPort,
		psEscape(p.DriverName),
		psEscape(p.InfPath),
		setDef,
	)
}

func psEscape(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func writePS1UTF8BOM(path, content string) error {
	bom := []byte{0xEF, 0xBB, 0xBF}
	data := append(bom, []byte(content)...)
	return os.WriteFile(path, data, 0o600)
}

func runPowerShellElevated(scriptPath, resultPath string) error {
	if isProcessElevated() {
		cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-File", scriptPath)
		out, err := cmd.CombinedOutput()
		return parseScriptResult(resultPath, out, err)
	}

	verbW, _ := windows.UTF16PtrFromString("runas")
	fileW, _ := windows.UTF16PtrFromString("powershell.exe")
	params := fmt.Sprintf(`-NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File "%s"`, scriptPath)
	paramsW, _ := windows.UTF16PtrFromString(params)

	sei := shellExecuteInfoW{
		cbSize:       uint32(unsafe.Sizeof(shellExecuteInfoW{})),
		fMask:        seeMaskNoCloseProcess,
		lpVerb:       verbW,
		lpFile:       fileW,
		lpParameters: paramsW,
		nShow:        swHide,
	}
	r1, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if r1 == 0 {
		if errors.Is(callErr, errorCancelled) {
			return errors.New("用户取消了管理员权限授权")
		}
		return fmt.Errorf("请求管理员权限失败: %w", callErr)
	}
	if sei.hProcess != 0 {
		_, _ = windows.WaitForSingleObject(sei.hProcess, 90_000)
		_ = windows.CloseHandle(sei.hProcess)
	}
	return parseScriptResult(resultPath, nil, nil)
}

func parseScriptResult(resultPath string, cmdOut []byte, cmdErr error) error {
	raw, err := os.ReadFile(resultPath)
	if err == nil {
		txt := strings.TrimSpace(strings.TrimPrefix(string(raw), "\xef\xbb\xbf"))
		if txt == "OK" {
			return nil
		}
		if strings.HasPrefix(txt, "ERR:") {
			return errors.New(strings.TrimSpace(strings.TrimPrefix(txt, "ERR:")))
		}
	}
	if cmdErr != nil {
		msg := strings.TrimSpace(string(cmdOut))
		if msg != "" {
			return fmt.Errorf("执行打印机安装脚本失败：%s", msg)
		}
		return fmt.Errorf("执行打印机安装脚本失败：%w", cmdErr)
	}
	return errors.New("打印机安装未返回结果，请检查安全软件或 UAC 授权")
}

func isProcessElevated() bool {
	tok := windows.GetCurrentProcessToken()
	return tok.IsElevated()
}
