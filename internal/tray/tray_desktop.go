//go:build windows || linux

package tray

import (
	"runtime"
	"sync"
	"time"

	"github.com/energye/systray"
)

// Callbacks connects system tray menu clicks to the host application.
type Callbacks struct {
	ShowLabel string
	OnShow    func()
	OnQuit    func()
}

// RunAsync starts the system tray on a background goroutine (for Wails v2 on Windows/Linux).
func RunAsync(cb Callbacks) {
	go RunBlocking(cb)
}

// RunBlocking starts the system tray and blocks until Quit is called (for Win7 legacy mode).
func RunBlocking(cb Callbacks) {
	if runtime.GOOS == "windows" {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
	}

	showLabel := cb.ShowLabel
	if showLabel == "" {
		showLabel = "打开 Printailcat"
	}

	var (
		showMu   sync.Mutex
		lastShow time.Time
		quitOnce sync.Once
	)
	triggerShow := func() {
		if cb.OnShow == nil {
			return
		}
		showMu.Lock()
		now := time.Now()
		if now.Sub(lastShow) < 250*time.Millisecond {
			showMu.Unlock()
			return
		}
		lastShow = now
		showMu.Unlock()
		go cb.OnShow()
	}

	systray.Run(func() {
		if runtime.GOOS == "windows" {
			systray.SetIcon(IconICO)
		} else {
			systray.SetIcon(IconPNG)
		}
		systray.SetTitle("Printailcat")
		systray.SetTooltip("Printailcat — P2P 跨网络打印机共享")

		if runtime.GOOS == "windows" {
			systray.SetOnClick(func(menu systray.IMenu) {
				triggerShow()
			})
			systray.SetOnDClick(func(menu systray.IMenu) {
				triggerShow()
			})
			systray.SetOnRClick(func(menu systray.IMenu) {
				_ = menu.ShowMenu()
			})
		}

		mShow := systray.AddMenuItem(showLabel, "显示 Printailcat 主界面")
		mShow.Click(func() {
			triggerShow()
		})

		systray.AddSeparator()

		mQuit := systray.AddMenuItem("退出 Printailcat", "退出后台服务并关闭托盘")
		mQuit.Click(func() {
			quitOnce.Do(func() {
				go func() {
					if cb.OnQuit != nil {
						cb.OnQuit()
					}
					systray.Quit()
				}()
			})
		})
	}, func() {})
}

// Quit stops the system tray loop.
func Quit() {
	systray.Quit()
}
