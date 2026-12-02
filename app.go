package main

import (
	"context"
	"log"
	"sync"
	"sync/atomic"

	"github.com/faye25tom/printailcat/internal/config"
	"github.com/faye25tom/printailcat/internal/pairing"
	"github.com/faye25tom/printailcat/internal/printer"
	"github.com/faye25tom/printailcat/internal/service"
	"github.com/faye25tom/printailcat/internal/tray"
	"github.com/faye25tom/printailcat/internal/tunnel"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App exposes Printailcat service methods to the Wails v2 frontend.
type App struct {
	ctx      context.Context
	mu       sync.Mutex
	svc      *service.AppService
	quitting atomic.Bool
	unsub    func()
}

func NewApp() *App {
	return &App{}
}

func (a *App) ensureService() (*service.AppService, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.svc != nil {
		return a.svc, nil
	}
	svc, err := service.NewAppService()
	if err != nil {
		return nil, err
	}
	a.svc = svc
	return svc, nil
}

func (a *App) getCtx() context.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ctx
}

func (a *App) showWindow() {
	ctx := a.getCtx()
	if ctx == nil {
		return
	}
	if runtime.WindowIsMinimised(ctx) {
		runtime.WindowUnminimise(ctx)
	}
	runtime.WindowShow(ctx)
	// Briefly toggle always-on-top so Windows raises the window above foreground-locked apps.
	runtime.WindowSetAlwaysOnTop(ctx, true)
	runtime.WindowSetAlwaysOnTop(ctx, false)
}

func (a *App) onSecondInstanceLaunch(_ options.SecondInstanceData) {
	log.Printf("second Printailcat instance detected; restoring main window")
	a.showWindow()
}

func (a *App) startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	a.mu.Unlock()
	_, _ = service.InitLogging(false)

	svc, err := a.ensureService()
	if err != nil {
		log.Printf("initialize printailcat service: %v", err)
		return
	}
	if err := svc.Start(ctx); err != nil {
		log.Printf("start printailcat service: %v", err)
	}

	ch, unsub := svc.Subscribe()
	a.unsub = unsub
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-ch:
				if !ok {
					return
				}
				runtime.EventsEmit(ctx, "state:changed")
			}
		}
	}()

	tray.RunAsync(tray.Callbacks{
		ShowLabel: "显示主窗口",
		OnShow:    a.showWindow,
		OnQuit: func() {
			a.quitting.Store(true)
			runtime.Quit(ctx)
		},
	})
}

func (a *App) beforeClose(ctx context.Context) bool {
	if a.quitting.Load() {
		return false
	}
	runtime.WindowHide(ctx)
	return true
}

func (a *App) shutdown(_ context.Context) {
	if a.unsub != nil {
		a.unsub()
	}
	a.mu.Lock()
	svc := a.svc
	a.mu.Unlock()
	if svc != nil {
		svc.Stop()
	}
	tray.Quit()
}

func (a *App) GetState() service.AppState {
	svc, err := a.ensureService()
	if err != nil {
		return service.AppState{
			Version:        service.Version,
			LocalPrinters:  []printer.PrinterInfo{},
			TrustedClients: []config.TrustedClient{},
			RemoteHosts:    []tunnel.RemoteHostView{},
			Jobs:           []printer.PrintJob{},
		}
	}
	return svc.GetState()
}

func (a *App) SetHostEnabled(enabled bool) error {
	svc, err := a.ensureService()
	if err != nil {
		return err
	}
	return svc.SetHostEnabled(enabled)
}

func (a *App) RetryHost() error {
	svc, err := a.ensureService()
	if err != nil {
		return err
	}
	return svc.RetryHost()
}

func (a *App) StartPairing() (*pairing.Session, error) {
	svc, err := a.ensureService()
	if err != nil {
		return nil, err
	}
	return svc.StartPairing()
}

func (a *App) CancelPairing() {
	if svc, err := a.ensureService(); err == nil {
		svc.CancelPairing()
	}
}

func (a *App) RevokeClient(publicKey string) error {
	svc, err := a.ensureService()
	if err != nil {
		return err
	}
	return svc.RevokeClient(publicKey)
}

func (a *App) PairRemoteHost(invite, pin, name string) (config.RemoteHost, error) {
	svc, err := a.ensureService()
	if err != nil {
		return config.RemoteHost{}, err
	}
	return svc.PairRemoteHost(invite, pin, name)
}

func (a *App) RemoveRemoteHost(hostID string) error {
	svc, err := a.ensureService()
	if err != nil {
		return err
	}
	return svc.RemoveRemoteHost(hostID)
}

func (a *App) RefreshPrinters() {
	if svc, err := a.ensureService(); err == nil {
		svc.RefreshPrinters()
	}
}

func (a *App) SetPrinterShared(printerID string, enabled bool) error {
	svc, err := a.ensureService()
	if err != nil {
		return err
	}
	return svc.SetPrinterShared(printerID, enabled)
}

func (a *App) AddManualPrinter(name, host string, port int, protocol, resourcePath string) error {
	svc, err := a.ensureService()
	if err != nil {
		return err
	}
	return svc.AddManualPrinter(name, host, port, protocol, resourcePath)
}

func (a *App) RemoveManualPrinter(id string) error {
	svc, err := a.ensureService()
	if err != nil {
		return err
	}
	return svc.RemoveManualPrinter(id)
}

func (a *App) UpdateSettings(deviceName string, lanBroadcast bool) error {
	svc, err := a.ensureService()
	if err != nil {
		return err
	}
	return svc.UpdateSettings(deviceName, lanBroadcast)
}

func (a *App) QuickPrintBase64(hostID, printerID, dataBase64 string, opts printer.PrintOptions) (printer.PrintJob, error) {
	svc, err := a.ensureService()
	if err != nil {
		return printer.PrintJob{}, err
	}
	return svc.QuickPrintBase64(hostID, printerID, dataBase64, opts)
}

func (a *App) ListLocalDrivers(hostDriverHint string) (printer.LocalDriverList, error) {
	svc, err := a.ensureService()
	if err != nil {
		return printer.LocalDriverList{}, err
	}
	return svc.ListLocalDrivers(hostDriverHint)
}

func (a *App) InstallRemotePrinter(req printer.LocalInstallRequest) (printer.LocalInstallResult, error) {
	svc, err := a.ensureService()
	if err != nil {
		return printer.LocalInstallResult{}, err
	}
	return svc.InstallRemotePrinter(req)
}

func (a *App) UninstallLocalPrinter(printerName, portName string) error {
	svc, err := a.ensureService()
	if err != nil {
		return err
	}
	return svc.UninstallLocalPrinter(printerName, portName)
}

func (a *App) OpenLocalPrinterProperties(printerName string) error {
	svc, err := a.ensureService()
	if err != nil {
		return err
	}
	return svc.OpenLocalPrinterProperties(printerName)
}

func (a *App) OpenAddDriverWizard() error {
	svc, err := a.ensureService()
	if err != nil {
		return err
	}
	return svc.OpenAddDriverWizard()
}

func (a *App) PrintLocalTestPage(printerName string) error {
	svc, err := a.ensureService()
	if err != nil {
		return err
	}
	return svc.PrintLocalTestPage(printerName)
}

func (a *App) GetRecentLogs() []string {
	svc, err := a.ensureService()
	if err != nil {
		return []string{}
	}
	return svc.GetRecentLogs()
}
