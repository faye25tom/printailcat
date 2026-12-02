package tunnel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/faye25tom/printailcat/internal/config"
	"github.com/faye25tom/printailcat/internal/discovery"
	"github.com/faye25tom/printailcat/internal/pairing"
	"github.com/faye25tom/printailcat/internal/printer"
	"github.com/tailscale/tailcat"
)

// RemotePrinterView represents a remote printer plus its local proxy URL for UI display.
type RemotePrinterView struct {
	RemotePrinterDTO
	HostID             string `json:"hostId"`
	HostName           string `json:"hostName"`
	LocalPort          int    `json:"localPort"`
	LocalURL           string `json:"localUrl"`
	LocalRawPort       int    `json:"localRawPort,omitempty"`
	LocalRawAddr       string `json:"localRawAddr,omitempty"`
	MDNSPublished      bool   `json:"mdnsPublished"`
	InstalledLocalName string `json:"installedLocalName,omitempty"`
	InstalledPortName  string `json:"installedPortName,omitempty"`
}

// RemoteHostView summarizes a paired remote host and its live connection state.
type RemoteHostView struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	TailcatAddr string              `json:"tailcatAddr"`
	Enabled     bool                `json:"enabled"`
	Status      string              `json:"status"` // "connected", "connecting", "offline"
	LatencyMs   int64               `json:"latencyMs"`
	LastError   string              `json:"lastError,omitempty"`
	LastSync    time.Time           `json:"lastSync,omitempty"`
	Printers    []RemotePrinterView `json:"printers"`
}

// ClientManager maintains persistent tailcat connections to paired remote hosts,
// exposes local proxy listeners for remote printers, and publishes them via local mDNS.
type ClientManager struct {
	cfgStore    *config.Store
	printerMgr  *printer.Manager
	broadcaster *discovery.Broadcaster
	derpCache   tailcat.DERPMapCache

	mu       sync.Mutex
	rootCtx  context.Context
	cancel   context.CancelFunc
	hosts    map[string]*hostConn
	onChange func()
}

type hostConn struct {
	cfg        config.RemoteHost
	tc         *tailcat.Client
	httpClient *http.Client
	cancel     context.CancelFunc

	mu        sync.Mutex
	status    string
	latencyMs int64
	lastErr   string
	lastSync  time.Time
	proxies   map[string]*localPrinterProxy // remote printer ID -> local proxy
}

type localPrinterProxy struct {
	dto      RemotePrinterDTO
	hostID   string
	hostName string
	ln       net.Listener
	port     int
	rawLn    net.Listener
	rawPort  int
	bindAll  bool
}

// NewClientManager creates a ClientManager.
func NewClientManager(cfgStore *config.Store, printerMgr *printer.Manager, broadcaster *discovery.Broadcaster) *ClientManager {
	return &ClientManager{
		cfgStore:    cfgStore,
		printerMgr:  printerMgr,
		broadcaster: broadcaster,
		derpCache:   NewFileDERPMapCache(filepath.Dir(cfgStore.Path())),
		hosts:       make(map[string]*hostConn),
	}
}

// SetOnChange registers a callback invoked when remote host or printer state changes.
func (m *ClientManager) SetOnChange(fn func()) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

func (m *ClientManager) notify() {
	m.mu.Lock()
	fn := m.onChange
	m.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// Start initializes persistent connections for all enabled remote hosts in config.
func (m *ClientManager) Start(ctx context.Context) {
	m.mu.Lock()
	if m.cancel != nil {
		m.mu.Unlock()
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	m.rootCtx = runCtx
	m.cancel = cancel
	m.mu.Unlock()

	m.SyncWithConfig()
}

// Stop disconnects all remote host tunnels and shuts down local proxies and mDNS ads.
func (m *ClientManager) Stop() {
	m.mu.Lock()
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	hosts := m.hosts
	m.hosts = make(map[string]*hostConn)
	m.mu.Unlock()

	for _, hc := range hosts {
		hc.close()
	}
	if m.broadcaster != nil {
		m.broadcaster.Shutdown()
	}
}

// SyncWithConfig reconciles active host connections and local mDNS bindings with config.
func (m *ClientManager) SyncWithConfig() {
	snap := m.cfgStore.Snapshot()
	want := make(map[string]config.RemoteHost)
	for _, rh := range snap.RemoteHosts {
		if rh.Enabled {
			want[rh.ID] = rh
		}
	}

	m.mu.Lock()
	rootCtx := m.rootCtx
	for id, hc := range m.hosts {
		next, ok := want[id]
		if !ok || hc.cfg.TailcatAddr != next.TailcatAddr {
			hc.close()
			delete(m.hosts, id)
		} else {
			hc.cfg.Name = next.Name
		}
	}
	for id, rh := range want {
		if _, exists := m.hosts[id]; !exists && rootCtx != nil {
			hc := m.startHostConnLocked(rootCtx, rh)
			m.hosts[id] = hc
		}
	}
	m.mu.Unlock()

	m.syncBroadcaster()
	m.notify()
}

// PairWithHost parses an invite URI or tailcat address, authenticates with the Host's
// temporary PIN window, persists the paired Host, and begins syncing printers.
func (m *ClientManager) PairWithHost(ctx context.Context, inviteInput, manualPIN, customName string) (config.RemoteHost, error) {
	addr, embeddedPIN, embeddedName, err := pairing.ParseInvite(inviteInput)
	if err != nil {
		return config.RemoteHost{}, err
	}
	pin := strings.TrimSpace(manualPIN)
	if pin == "" {
		pin = embeddedPIN
	}
	if pin == "" {
		return config.RemoteHost{}, errors.New("pairing PIN is required")
	}

	ck, err := m.cfgStore.ClientKey()
	if err != nil {
		return config.RemoteHost{}, err
	}
	snap := m.cfgStore.Snapshot()

	tc := &tailcat.Client{
		Server:       tailcat.Addr(addr),
		Key:          ck,
		DERPMapCache: m.derpCache,
		Logf:         func(format string, args ...any) { log.Printf("[tailcat-pair] "+format, args...) },
	}
	defer tc.Close()

	pairCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	httpClient := newTailcatHTTPClient(tc, 20*time.Second)
	payload, _ := json.Marshal(PairRequest{
		PIN:        pin,
		DeviceName: snap.DeviceName,
	})
	req, err := http.NewRequestWithContext(pairCtx, http.MethodPost, "http://tailcat-host/api/v1/pair", bytes.NewReader(payload))
	if err != nil {
		return config.RemoteHost{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return config.RemoteHost{}, fmt.Errorf("connect to host failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	if resp.StatusCode != http.StatusOK {
		var errObj map[string]string
		_ = json.Unmarshal(body, &errObj)
		if msg := errObj["error"]; msg != "" {
			return config.RemoteHost{}, errors.New(msg)
		}
		return config.RemoteHost{}, fmt.Errorf("pairing rejected (HTTP %d)", resp.StatusCode)
	}

	var pairResp PairResponse
	if err := json.Unmarshal(body, &pairResp); err != nil {
		return config.RemoteHost{}, fmt.Errorf("invalid pairing response: %w", err)
	}

	name := strings.TrimSpace(customName)
	if name == "" {
		name = strings.TrimSpace(pairResp.HostName)
	}
	if name == "" {
		name = embeddedName
	}

	saved, err := m.cfgStore.UpsertRemoteHost(name, addr)
	if err != nil {
		return config.RemoteHost{}, err
	}
	m.SyncWithConfig()
	return saved, nil
}

// RemoveHost disconnects and removes a remote host.
func (m *ClientManager) RemoveHost(hostID string) error {
	if err := m.cfgStore.RemoveRemoteHost(hostID); err != nil {
		return err
	}
	m.SyncWithConfig()
	return nil
}

// RefreshAll forces an immediate printer catalog refresh across connected hosts.
func (m *ClientManager) RefreshAll(ctx context.Context) {
	m.mu.Lock()
	conns := make([]*hostConn, 0, len(m.hosts))
	for _, hc := range m.hosts {
		conns = append(conns, hc)
	}
	m.mu.Unlock()

	for _, hc := range conns {
		m.pollHostOnce(ctx, hc)
	}
}

// ListHosts returns the current remote hosts and their proxied printers.
func (m *ClientManager) ListHosts() []RemoteHostView {
	snap := m.cfgStore.Snapshot()

	m.mu.Lock()
	conns := make(map[string]*hostConn, len(m.hosts))
	for k, v := range m.hosts {
		conns[k] = v
	}
	m.mu.Unlock()

	installed := printer.FindInstalledLocalPrinters()

	views := make([]RemoteHostView, 0, len(snap.RemoteHosts))
	for _, rh := range snap.RemoteHosts {
		view := RemoteHostView{
			ID:          rh.ID,
			Name:        rh.Name,
			TailcatAddr: rh.TailcatAddr,
			Enabled:     rh.Enabled,
			Status:      "offline",
			Printers:    []RemotePrinterView{},
		}
		if hc, ok := conns[rh.ID]; ok {
			hc.mu.Lock()
			view.Status = hc.status
			view.LatencyMs = hc.latencyMs
			view.LastError = hc.lastErr
			view.LastSync = hc.lastSync
			for _, px := range hc.proxies {
				scheme := "ipp"
				if px.dto.Protocol == "raw" {
					scheme = "socket"
				}
				rp := px.dto.ResourcePath
				if scheme == "socket" {
					rp = ""
				}
				localURL := fmt.Sprintf("%s://127.0.0.1:%d%s", scheme, px.port, rp)
				var rawAddr string
				if px.rawPort > 0 {
					rawAddr = fmt.Sprintf("127.0.0.1:%d", px.rawPort)
				}

				expectedRawPort := printer.PortNameForRemote(rh.ID, px.dto.ID)
				expectedSocketURI := ""
				if px.rawPort > 0 {
					expectedSocketURI = fmt.Sprintf("socket://127.0.0.1:%d", px.rawPort)
				}
				expectedIPPPort := ""
				expectedIPPURI := ""
				if px.dto.Protocol == "ipp" {
					expectedIPPPort = fmt.Sprintf("http://127.0.0.1:%d%s", px.port, rp)
					expectedIPPURI = fmt.Sprintf("ipp://127.0.0.1:%d%s", px.port, rp)
				}
				installedName, installedPort := matchInstalledLocalPrinter(installed, expectedRawPort, expectedSocketURI, expectedIPPPort, expectedIPPURI)

				view.Printers = append(view.Printers, RemotePrinterView{
					RemotePrinterDTO:   px.dto,
					HostID:             rh.ID,
					HostName:           rh.Name,
					LocalPort:          px.port,
					LocalURL:           localURL,
					LocalRawPort:       px.rawPort,
					LocalRawAddr:       rawAddr,
					MDNSPublished:      true,
					InstalledLocalName: installedName,
					InstalledPortName:  installedPort,
				})
			}
			hc.mu.Unlock()
		}
		views = append(views, view)
	}
	return views
}

func matchInstalledLocalPrinter(installed map[string]string, candidates ...string) (name string, port string) {
	for p, n := range installed {
		for _, c := range candidates {
			if c != "" && strings.EqualFold(p, c) {
				return n, p
			}
		}
	}
	return "", ""
}

// QuickPrint submits a file directly to a remote printer over tailcat.
func (m *ClientManager) QuickPrint(ctx context.Context, hostID, printerID string, data []byte, opts printer.PrintOptions) (printer.PrintJob, error) {
	m.mu.Lock()
	hc, ok := m.hosts[hostID]
	m.mu.Unlock()
	if !ok {
		return printer.PrintJob{}, fmt.Errorf("remote host %q is not connected", hostID)
	}

	opts = printer.NormalizeOptions(opts)
	format := printer.DetectFormat(opts.Format, data)

	q := url.Values{}
	q.Set("jobName", opts.JobName)
	q.Set("copies", strconv.Itoa(opts.Copies))
	q.Set("duplex", opts.Duplex)
	q.Set("colorMode", opts.ColorMode)
	q.Set("orientation", opts.Orientation)
	q.Set("format", format)

	endpoint := fmt.Sprintf("http://tailcat-host/api/v1/printers/%s/print?%s", url.PathEscape(printerID), q.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return printer.PrintJob{}, err
	}
	req.Header.Set("Content-Type", format)

	resp, err := hc.httpClient.Do(req)
	if err != nil {
		return printer.PrintJob{}, fmt.Errorf("remote print failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		var errObj map[string]string
		_ = json.Unmarshal(body, &errObj)
		if msg := errObj["error"]; msg != "" {
			return printer.PrintJob{}, errors.New(msg)
		}
		return printer.PrintJob{}, fmt.Errorf("remote host returned HTTP %d", resp.StatusCode)
	}

	var parsed RemotePrintResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return printer.PrintJob{}, err
	}
	job := parsed.Job
	job.Direction = "outgoing"
	job.Source = hc.cfg.Name
	m.printerMgr.RecordOutgoingJob(job)
	return job, nil
}

func clientLogMessage(hostLabel, format string, args ...any) string {
	logArgs := make([]any, 0, len(args)+1)
	logArgs = append(logArgs, hostLabel)
	logArgs = append(logArgs, args...)
	return fmt.Sprintf("[tailcat-client:%s] "+format, logArgs...)
}

func (m *ClientManager) startHostConnLocked(parent context.Context, rh config.RemoteHost) *hostConn {
	ctx, cancel := context.WithCancel(parent)
	ck, _ := m.cfgStore.ClientKey()
	hostLabel := rh.Name
	if hostLabel == "" {
		hostLabel = rh.ID
	}
	tc := &tailcat.Client{
		Server:       tailcat.Addr(rh.TailcatAddr),
		Key:          ck,
		DERPMapCache: m.derpCache,
		Logf:         func(format string, args ...any) { log.Print(clientLogMessage(hostLabel, format, args...)) },
	}
	hc := &hostConn{
		cfg:        rh,
		tc:         tc,
		httpClient: newTailcatHTTPClient(tc, 45*time.Second),
		cancel:     cancel,
		status:     "connecting",
		proxies:    make(map[string]*localPrinterProxy),
	}

	go m.hostLoop(ctx, hc)
	return hc
}

func (m *ClientManager) hostLoop(ctx context.Context, hc *hostConn) {
	backoff := 2 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := m.pollHostOnce(ctx, hc)
		if err == nil {
			backoff = 2 * time.Second
			select {
			case <-ctx.Done():
				return
			case <-time.After(15 * time.Second):
			}
		} else {
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
		}
	}
}

func (m *ClientManager) pollHostOnce(ctx context.Context, hc *hostConn) error {
	pingCtx, cancelPing := context.WithTimeout(ctx, 10*time.Second)
	pingRes, pingErr := hc.tc.Ping(pingCtx)
	cancelPing()

	reqCtx, cancelReq := context.WithTimeout(ctx, 15*time.Second)
	defer cancelReq()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "http://tailcat-host/api/v1/printers", nil)
	if err != nil {
		return err
	}
	resp, err := hc.httpClient.Do(req)
	if err != nil {
		hc.mu.Lock()
		hc.status = "offline"
		hc.lastErr = err.Error()
		hc.mu.Unlock()
		m.notify()
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		httpErr := fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		hc.mu.Lock()
		hc.status = "offline"
		hc.lastErr = httpErr.Error()
		hc.mu.Unlock()
		m.notify()
		return httpErr
	}

	var catalog PrinterCatalogResponse
	if err := json.NewDecoder(resp.Body).Decode(&catalog); err != nil {
		return err
	}

	snap := m.cfgStore.Snapshot()
	m.reconcileProxies(ctx, hc, catalog.Printers, snap.LANBroadcast)

	hc.mu.Lock()
	hc.status = "connected"
	hc.lastErr = ""
	hc.lastSync = time.Now().UTC()
	if pingErr == nil {
		hc.latencyMs = pingRes.Latency.Milliseconds()
	}
	hc.mu.Unlock()

	m.syncBroadcaster()
	m.notify()
	return nil
}

func (m *ClientManager) reconcileProxies(ctx context.Context, hc *hostConn, remotePrinters []RemotePrinterDTO, bindAll bool) {
	want := make(map[string]RemotePrinterDTO, len(remotePrinters))
	for _, p := range remotePrinters {
		want[p.ID] = p
	}

	hc.mu.Lock()
	defer hc.mu.Unlock()

	for id, px := range hc.proxies {
		next, ok := want[id]
		if !ok || px.dto.VirtualPort != next.VirtualPort || px.dto.RawVirtualPort != next.RawVirtualPort || px.bindAll != bindAll {
			_ = px.ln.Close()
			if px.rawLn != nil {
				_ = px.rawLn.Close()
			}
			delete(hc.proxies, id)
		} else {
			px.dto = next
		}
	}

	bindIP := "127.0.0.1"
	if bindAll {
		bindIP = "0.0.0.0"
	}

	for id, p := range want {
		if _, exists := hc.proxies[id]; exists {
			continue
		}
		ln, port, err := m.listenPersistentPort(bindIP, hc.cfg.ID+":"+p.ID+":ipp", 19100)
		if err != nil {
			log.Printf("client proxy listen failed for %s: %v", p.Name, err)
			continue
		}

		var rawLn net.Listener
		rawPort := 0
		if p.Protocol == "raw" {
			rawPort = port
		} else if p.RawVirtualPort > 0 {
			if rln, rp, rerr := m.listenPersistentPort("127.0.0.1", hc.cfg.ID+":"+p.ID+":raw", 19600); rerr == nil {
				rawLn = rln
				rawPort = rp
				go serveLocalProxy(ctx, rawLn, hc.tc, p.RawVirtualPort)
			} else {
				log.Printf("client raw proxy listen failed for %s: %v", p.Name, rerr)
			}
		}

		px := &localPrinterProxy{
			dto:      p,
			hostID:   hc.cfg.ID,
			hostName: hc.cfg.Name,
			ln:       ln,
			port:     port,
			rawLn:    rawLn,
			rawPort:  rawPort,
			bindAll:  bindAll,
		}
		hc.proxies[id] = px
		go serveLocalProxy(ctx, ln, hc.tc, p.VirtualPort)
	}
}

func (m *ClientManager) listenPersistentPort(bindIP, key string, basePort int) (net.Listener, int, error) {
	if preferred, err := m.cfgStore.EnsureLocalPort(key, basePort); err == nil && preferred > 0 {
		if ln, lerr := net.Listen("tcp", net.JoinHostPort(bindIP, strconv.Itoa(preferred))); lerr == nil {
			return ln, preferred, nil
		}
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(bindIP, "0"))
	if err != nil {
		return nil, 0, err
	}
	return ln, ln.Addr().(*net.TCPAddr).Port, nil
}

func (m *ClientManager) syncBroadcaster() {
	if m.broadcaster == nil {
		return
	}
	snap := m.cfgStore.Snapshot()

	m.mu.Lock()
	conns := make([]*hostConn, 0, len(m.hosts))
	for _, hc := range m.hosts {
		conns = append(conns, hc)
	}
	m.mu.Unlock()

	var ads []discovery.AdvertisedPrinter
	for _, hc := range conns {
		hc.mu.Lock()
		for _, px := range hc.proxies {
			ads = append(ads, discovery.AdvertisedPrinter{
				Key:             hc.cfg.ID + ":" + px.dto.ID,
				InstanceName:    fmt.Sprintf("[%s] %s", hc.cfg.Name, px.dto.Name),
				Port:            px.port,
				ResourcePath:    px.dto.ResourcePath,
				Protocol:        px.dto.Protocol,
				Model:           px.dto.Driver,
				Location:        px.hostName,
				ColorSupported:  px.dto.ColorSupported,
				DuplexSupported: px.dto.DuplexSupported,
				LANBroadcast:    snap.LANBroadcast,
			})
		}
		hc.mu.Unlock()
	}
	m.broadcaster.Sync(ads)
}

func (hc *hostConn) close() {
	hc.cancel()
	hc.mu.Lock()
	for id, px := range hc.proxies {
		_ = px.ln.Close()
		if px.rawLn != nil {
			_ = px.rawLn.Close()
		}
		delete(hc.proxies, id)
	}
	hc.mu.Unlock()
	_ = hc.tc.Close()
}

func serveLocalProxy(ctx context.Context, ln net.Listener, tc *tailcat.Client, remotePort uint16) {
	for {
		localConn, err := ln.Accept()
		if err != nil {
			return
		}
		go func(lc net.Conn) {
			defer lc.Close()
			dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			remoteConn, err := tc.DialTCPPort(dialCtx, remotePort)
			cancel()
			if err != nil {
				return
			}
			defer remoteConn.Close()

			var wg sync.WaitGroup
			wg.Add(2)
			copyHalf := func(dst, src net.Conn) {
				defer wg.Done()
				_, _ = io.Copy(dst, src)
				if cw, ok := dst.(interface{ CloseWrite() error }); ok {
					_ = cw.CloseWrite()
				}
			}
			go copyHalf(remoteConn, lc)
			go copyHalf(lc, remoteConn)
			wg.Wait()
		}(localConn)
	}
}

func newTailcatHTTPClient(tc *tailcat.Client, timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return tc.DialTCPPort(ctx, ControlPort)
			},
			MaxIdleConns:    4,
			IdleConnTimeout: 30 * time.Second,
		},
	}
}
