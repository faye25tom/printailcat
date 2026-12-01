//go:build darwin

package tray

// Callbacks connects system tray menu clicks to the host application.
type Callbacks struct {
	ShowLabel string
	OnShow    func()
	OnQuit    func()
}

// RunAsync is a no-op on macOS when running inside Wails v2 to avoid AppDelegate collisions.
func RunAsync(_ Callbacks) {}

// RunBlocking invokes OnShow on macOS headless/legacy runs if needed.
func RunBlocking(cb Callbacks) {
	if cb.OnShow != nil {
		cb.OnShow()
	}
	select {}
}

// Quit is a no-op on macOS.
func Quit() {}
