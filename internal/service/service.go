package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/faye25tom/printailcat/internal/config"
	"github.com/faye25tom/printailcat/internal/discovery"
	"github.com/faye25tom/printailcat/internal/pairing"
	"github.com/faye25tom/printailcat/internal/printer"
	"github.com/faye25tom/printailcat/internal/tunnel"
)

const Version = "0.1.4"

// AppState is the complete snapshot rendered by the desktop and web UIs.
type AppState struct {
	Version        string                   `json:"version"`
	OS             string                   `json:"os"`
	Arch           string                   `json:"arch"`
	DeviceName     string                   `json:"deviceName"`
	HostEnabled    bool                     `json:"hostEnabled"`
	LANBroadcast   bool                     `json:"lanBroadcast"`
	HostStatus     tunnel.HostStatus        `json:"hostStatus"`
	Pairing        *pairing.Session         `json:"pairing"`
	LocalPrinters  []printer.PrinterInfo    `json:"localPrinters"`
	TrustedClients []config.TrustedClient   `json:"trustedClients"`
	RemoteHosts    []tunnel.RemoteHostView  `json:"remoteHosts"`
	Jobs           []printer.PrintJob       `json:"jobs"`
}

// AppService coordinates printer discovery, P2P pairing, tailcat tunnels, and state events.
type AppService struct {
	cfgStore    *config.Store
	pairingMgr  *pairing.Manager
	printerMgr  *printer.Manager
	scanner     *discovery.Scanner
	broadcaster *discovery.Broadcaster
	hostTunnel  *tunnel.HostTunnel
	clientMgr   *tunnel.ClientManager

	mu       sync.Mutex
	rootCtx  context.Context
	cancel   context.CancelFunc
	subsMu   sync.Mutex
	subs     map[int]chan struct{}
	nextSub  int
}

// NewAppService builds and wires all Printailcat subsystems.
func NewAppService() (*AppService, error) {
	cfgStore, err := config.LoadOrCreate()
	if err != nil {
		return nil, err
	}
	pairMgr := pairing.NewManager()
	printerMgr := printer.NewManager(cfgStore)
	scanner := discovery.NewScanner(printerMgr.SetLANPrinters)
	broadcaster := discovery.NewBroadcaster()
	hostTunnel := tunnel.NewHostTunnel(cfgStore, pairMgr, printerMgr, Version)
	clientMgr := tunnel.NewClientManager(cfgStore, printerMgr, broadcaster)

	svc := &AppService{
		cfgStore:    cfgStore,
		pairingMgr:  pairMgr,
		printerMgr:  printerMgr,
		scanner:     scanner,
		broadcaster: broadcaster,
		hostTunnel:  hostTunnel,
		clientMgr:   clientMgr,
		subs:        make(map[int]chan struct{}),
	}

	printerMgr.SetOnChange(svc.emitChange)
	hostTunnel.SetOnChange(svc.emitChange)
	clientMgr.SetOnChange(svc.emitChange)
	return svc, nil
}

// Start launches background discovery, host tunnel (if enabled), and client connections.
func (s *AppService) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		return nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	s.rootCtx = runCtx
	s.cancel = cancel
	s.mu.Unlock()

	if err := s.printerMgr.RefreshOS(); err != nil {
		log.Printf("initial OS printer refresh error: %v", err)
	}
	s.scanner.Start(runCtx)
	s.clientMgr.Start(runCtx)

	if s.cfgStore.Snapshot().HostEnabled {
		go func() {
			if err := s.hostTunnel.Start(runCtx); err != nil {
				log.Printf("host tunnel start error: %v", err)
			}
		}()
	}

	// Periodically refresh OS printers and auto-retry Host tunnel if enabled but offline.
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				_ = s.printerMgr.RefreshOS()
				if s.cfgStore.Snapshot().HostEnabled && !s.hostTunnel.Status().Running {
					if err := s.hostTunnel.Start(runCtx); err != nil {
						log.Printf("host tunnel retry error: %v", err)
					}
				}
			}
		}
	}()

	return nil
}

// Stop gracefully shuts down tunnels, mDNS broadcasts, scanners, and PDF renderer.
func (s *AppService) Stop() {
	s.mu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	s.scanner.Stop()
	s.clientMgr.Stop()
	s.hostTunnel.Stop()
	printer.CloseRenderer()
}

// Subscribe returns a channel notified whenever application state updates, plus an unsubscribe func.
func (s *AppService) Subscribe() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	s.subsMu.Lock()
	id := s.nextSub
	s.nextSub++
	s.subs[id] = ch
	s.subsMu.Unlock()

	return ch, func() {
		s.subsMu.Lock()
		delete(s.subs, id)
		s.subsMu.Unlock()
	}
}

func (s *AppService) emitChange() {
	s.subsMu.Lock()
	for _, ch := range s.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	s.subsMu.Unlock()
}

// GetState returns the full snapshot for the UI.
func (s *AppService) GetState() AppState {
	snap := s.cfgStore.Snapshot()
	localPrinters := s.printerMgr.ListPrinters()
	if localPrinters == nil {
		localPrinters = []printer.PrinterInfo{}
	}
	trustedClients := snap.TrustedClients
	if trustedClients == nil {
		trustedClients = []config.TrustedClient{}
	}
	remoteHosts := s.clientMgr.ListHosts()
	if remoteHosts == nil {
		remoteHosts = []tunnel.RemoteHostView{}
	}
	jobs := s.printerMgr.ListJobs()
	if jobs == nil {
		jobs = []printer.PrintJob{}
	}
	return AppState{
		Version:        Version,
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		DeviceName:     snap.DeviceName,
		HostEnabled:    snap.HostEnabled,
		LANBroadcast:   snap.LANBroadcast,
		HostStatus:     s.hostTunnel.Status(),
		Pairing:        s.pairingMgr.ActiveSession(),
		LocalPrinters:  localPrinters,
		TrustedClients: trustedClients,
		RemoteHosts:    remoteHosts,
		Jobs:           jobs,
	}
}

// SetHostEnabled starts or stops Host sharing.
func (s *AppService) SetHostEnabled(enabled bool) error {
	if err := s.cfgStore.Update(func(c *config.Config) error {
		c.HostEnabled = enabled
		return nil
	}); err != nil {
		return err
	}
	if enabled {
		s.mu.Lock()
		ctx := s.rootCtx
		s.mu.Unlock()
		if ctx == nil {
			ctx = context.Background()
		}
		go func() {
			if err := s.hostTunnel.Start(ctx); err != nil {
				log.Printf("host tunnel start error: %v", err)
			}
		}()
	} else {
		s.pairingMgr.CancelWindow()
		s.hostTunnel.Stop()
	}
	s.emitChange()
	return nil
}

// RetryHost manually triggers a Host tunnel start attempt when Host sharing is enabled.
func (s *AppService) RetryHost() error {
	if !s.cfgStore.Snapshot().HostEnabled {
		return errors.New("host sharing is disabled")
	}
	s.mu.Lock()
	ctx := s.rootCtx
	s.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	err := s.hostTunnel.Start(ctx)
	s.emitChange()
	return err
}

// StartPairing opens a 5-minute P2P pairing window.
func (s *AppService) StartPairing() (*pairing.Session, error) {
	status := s.hostTunnel.Status()
	if !status.Running || status.TailcatAddr == "" {
		return nil, errors.New("host sharing is not online yet")
	}
	snap := s.cfgStore.Snapshot()
	sess, err := s.pairingMgr.StartWindow(status.TailcatAddr, snap.DeviceName, pairing.DefaultTTL)
	if err != nil {
		return nil, err
	}
	s.emitChange()
	return sess, nil
}

// CancelPairing closes the active pairing window.
func (s *AppService) CancelPairing() {
	s.pairingMgr.CancelWindow()
	s.emitChange()
}

// RevokeClient removes authorization for a paired client.
func (s *AppService) RevokeClient(publicKey string) error {
	if err := s.hostTunnel.RevokeClient(publicKey); err != nil {
		return err
	}
	s.emitChange()
	return nil
}

// PairRemoteHost pairs this client with a remote host using an invite URI or address+PIN.
func (s *AppService) PairRemoteHost(inviteInput, pin, customName string) (config.RemoteHost, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rh, err := s.clientMgr.PairWithHost(ctx, inviteInput, pin, customName)
	if err != nil {
		return config.RemoteHost{}, err
	}
	s.emitChange()
	return rh, nil
}

// RemoveRemoteHost removes a paired remote host.
func (s *AppService) RemoveRemoteHost(hostID string) error {
	if err := s.clientMgr.RemoveHost(hostID); err != nil {
		return err
	}
	s.emitChange()
	return nil
}

// RefreshPrinters rescans local OS printers, LAN mDNS printers, and remote host catalogs.
func (s *AppService) RefreshPrinters() {
	_ = s.printerMgr.RefreshOS()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.scanner.ScanOnce(ctx)
		s.clientMgr.RefreshAll(ctx)
	}()
}

// SetPrinterShared toggles sharing for a specific local/LAN printer.
func (s *AppService) SetPrinterShared(printerID string, enabled bool) error {
	err := s.cfgStore.Update(func(c *config.Config) error {
		if enabled {
			delete(c.DisabledPrinters, printerID)
		} else {
			c.DisabledPrinters[printerID] = true
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.emitChange()
	return nil
}

// AddManualPrinter adds a manual LAN IPP or RAW 9100 printer.
func (s *AppService) AddManualPrinter(name, host string, port int, protocol, resourcePath string) error {
	name = strings.TrimSpace(name)
	host = strings.TrimSpace(host)
	if name == "" || host == "" {
		return errors.New("printer name and host are required")
	}
	if port <= 0 || port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	if protocol != "raw" {
		protocol = "ipp"
	}
	var b [6]byte
	_, _ = rand.Read(b[:])
	id := "manual-" + hex.EncodeToString(b[:])

	err := s.cfgStore.Update(func(c *config.Config) error {
		c.ManualPrinters = append(c.ManualPrinters, config.ManualPrinter{
			ID:           id,
			Name:         name,
			Host:         host,
			Port:         port,
			Protocol:     protocol,
			ResourcePath: strings.TrimSpace(resourcePath),
		})
		return nil
	})
	if err != nil {
		return err
	}
	s.emitChange()
	return nil
}

// RemoveManualPrinter deletes a manually added printer.
func (s *AppService) RemoveManualPrinter(id string) error {
	err := s.cfgStore.Update(func(c *config.Config) error {
		filtered := c.ManualPrinters[:0]
		for _, mp := range c.ManualPrinters {
			if mp.ID != id {
				filtered = append(filtered, mp)
			}
		}
		c.ManualPrinters = filtered
		return nil
	})
	if err != nil {
		return err
	}
	s.emitChange()
	return nil
}

// UpdateSettings updates device name and LAN broadcast settings.
func (s *AppService) UpdateSettings(deviceName string, lanBroadcast bool) error {
	deviceName = strings.TrimSpace(deviceName)
	if deviceName == "" {
		return errors.New("device name cannot be empty")
	}
	err := s.cfgStore.Update(func(c *config.Config) error {
		c.DeviceName = deviceName
		c.LANBroadcast = lanBroadcast
		return nil
	})
	if err != nil {
		return err
	}
	s.clientMgr.SyncWithConfig()
	s.emitChange()
	return nil
}

// QuickPrintBase64 decodes base64 file bytes and submits a print job to a remote printer.
func (s *AppService) QuickPrintBase64(hostID, printerID, dataBase64 string, opts printer.PrintOptions) (printer.PrintJob, error) {
	raw, err := base64.StdEncoding.DecodeString(dataBase64)
	if err != nil {
		return printer.PrintJob{}, fmt.Errorf("invalid base64 payload: %w", err)
	}
	return s.QuickPrintBytes(hostID, printerID, raw, opts)
}

// QuickPrintBytes submits raw document bytes to a remote printer.
func (s *AppService) QuickPrintBytes(hostID, printerID string, data []byte, opts printer.PrintOptions) (printer.PrintJob, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	job, err := s.clientMgr.QuickPrint(ctx, hostID, printerID, data, opts)
	if err != nil {
		return printer.PrintJob{}, err
	}
	s.emitChange()
	return job, nil
}

// ListLocalDrivers lists installed OS printer drivers on the local machine.
func (s *AppService) ListLocalDrivers(hostDriverHint string) (printer.LocalDriverList, error) {
	return printer.ListLocalDrivers(hostDriverHint)
}

// InstallRemotePrinter registers a connected remote printer as a local OS printer queue.
func (s *AppService) InstallRemotePrinter(req printer.LocalInstallRequest) (printer.LocalInstallResult, error) {
	req.LocalHost = "127.0.0.1"
	for _, h := range s.clientMgr.ListHosts() {
		if h.ID != req.HostID {
			continue
		}
		for _, p := range h.Printers {
			if p.ID != req.PrinterID {
				continue
			}
			if req.LocalPort <= 0 {
				req.LocalPort = p.LocalPort
			}
			if req.LocalRawPort <= 0 {
				req.LocalRawPort = p.LocalRawPort
			}
			if req.ResourcePath == "" {
				req.ResourcePath = p.ResourcePath
			}
			if strings.TrimSpace(req.PrinterName) == "" {
				req.PrinterName = p.Name + " (Printailcat)"
			}
			break
		}
	}

	res, err := printer.InstallLocalPrinter(req)
	if err != nil {
		return printer.LocalInstallResult{}, err
	}
	_ = s.printerMgr.RefreshOS()
	s.emitChange()
	return res, nil
}

// UninstallLocalPrinter removes an installed local OS printer pointing at Printailcat.
func (s *AppService) UninstallLocalPrinter(printerName, portName string) error {
	if err := printer.UninstallLocalPrinter(printerName, portName); err != nil {
		return err
	}
	_ = s.printerMgr.RefreshOS()
	s.emitChange()
	return nil
}

// OpenLocalPrinterProperties opens Windows' native Printer Properties dialog.
func (s *AppService) OpenLocalPrinterProperties(printerName string) error {
	return printer.OpenPrinterProperties(printerName)
}

// OpenAddDriverWizard launches Windows' native Add Printer Driver wizard.
func (s *AppService) OpenAddDriverWizard() error {
	return printer.OpenAddDriverWizard()
}

// PrintLocalTestPage submits a Windows test page to the installed local printer.
func (s *AppService) PrintLocalTestPage(printerName string) error {
	return printer.PrintLocalTestPage(printerName)
}

// GetRecentLogs returns recent application log lines captured in memory.
func (s *AppService) GetRecentLogs() []string {
	lines := RecentLogs()
	if lines == nil {
		return []string{}
	}
	return lines
}
