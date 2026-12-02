//go:build windows

package appinit

import (
	"os"
	"syscall"
	"unsafe"
)

type osVersionInfoExW struct {
	OSVersionInfoSize uint32
	MajorVersion      uint32
	MinorVersion      uint32
	BuildNumber       uint32
	PlatformId        uint32
	CSDVersion        [128]uint16
	ServicePackMajor  uint16
	ServicePackMinor  uint16
	SuiteMask         uint16
	ProductType       byte
	Reserved          byte
}

func init() {
	// Guard against tailscale.com/net/tshttpproxy calling wingoes.IsWin10BuildOrGreater,
	// which panics unconditionally on Windows < 10 (e.g. Win7/8/8.1) or binaries without a
	// Win10 compatibility manifest. Disabling the "useproxy" feature before tailscale packages
	// initialize prevents the crash completely.
	if !isWindows10OrGreaterManifested() {
		next := appendDisabledFeature(os.Getenv("TS_DISABLE_FEATURE"), "useproxy")
		_ = os.Setenv("TS_DISABLE_FEATURE", next)
	}
}

func isWindows10OrGreaterManifested() bool {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	procGetVersionExW := k32.NewProc("GetVersionExW")
	if err := procGetVersionExW.Find(); err != nil {
		return false
	}
	var osv osVersionInfoExW
	osv.OSVersionInfoSize = uint32(unsafe.Sizeof(osv))
	r1, _, _ := procGetVersionExW.Call(uintptr(unsafe.Pointer(&osv)))
	if r1 == 0 {
		return false
	}
	return osv.MajorVersion == 10 && osv.MinorVersion == 0
}
