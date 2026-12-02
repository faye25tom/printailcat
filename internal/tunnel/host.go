package tunnel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/faye25tom/printailcat/internal/config"
	"github.com/faye25tom/printailcat/internal/ipp"
	"github.com/faye25tom/printailcat/internal/pairing"
	"github.com/faye25tom/printailcat/internal/printer"
	"github.com/tailscale/tailcat"
	"tailscale.com/types/key"
)

type ctxKeyPeer struct{}

// HostTunnel exposes local and LAN printers over a persistent tailcat server.
type HostTunnel struct {
	cfgStore   *config.Store
	pairingMgr *pairing.Manager
	printerMgr *printer.Manager
	version    string

	trustedKeys tailcat.KeySet
	derpCache   tailcat.DERPMapCache

	startMu      sync.Mutex
	mu           sync.Mutex
	running      bool
	srv          *tailcat.Server
	ctrlLn       net.Listener
	ctrlHTTP     *http.Server
	tailcatAddr  string
	lastErr      string
	portBindings    map[uint16]string        // port -> printerID (IPP or primary)
	printerPorts    map[string]uint16        // printerID -> port
	rawPortBindings map[uint16]string        // rawPort -> printerID
	printerRawPorts map[string]uint16        // printerID -> rawPort
	ippListeners    map[string]*chanListener // printerID -> virtual IPP HTTP listener
	nextPort        uint16
	nextRawPort     uint16
	onChange        func()
}

// NewHostTunnel creates a HostTunnel instance.
func NewHostTunnel(cfgStore *config.Store, pairingMgr *pairing.Manager, printerMgr *printer.Manager, version string) *HostTunnel {
	h := &HostTunnel{
		cfgStore:        cfgStore,
		pairingMgr:      pairingMgr,
		printerMgr:      printerMgr,
		version:         version,
		derpCache:       NewFileDERPMapCache(filepath.Dir(cfgStore.Path())),
		portBindings:    make(map[uint16]string),
		printerPorts:    make(map[string]uint16),
		rawPortBindings: make(map[uint16]string),
		printerRawPorts: make(map[string]uint16),
		ippListeners:    make(map[string]*chanListener),
		nextPort:        BasePrinterPort,
		nextRawPort:     BaseRawPrinterPort,
	}
	h.reloadTrustedKeys()
	return h
}

// SetOnChange registers a callback invoked when tunnel status or trusted peers change.
func (h *HostTunnel) SetOnChange(fn func()) {
	h.mu.Lock()
	h.onChange = fn
	h.mu.Unlock()
}

func (h *HostTunnel) notify() {
	h.mu.Lock()
	fn := h.onChange
	h.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// HostStatus summarizes the Host tunnel state.
type HostStatus struct {
	Running     bool   `json:"running"`
	TailcatAddr string `json:"tailcatAddr"`
	LastError   string `json:"lastError,omitempty"`
}

// Status returns the current Host tunnel status.
func (h *HostTunnel) Status() HostStatus {
	h.mu.Lock()
	defer h.mu.Unlock()
	return HostStatus{
		Running:     h.running,
		TailcatAddr: h.tailcatAddr,
		LastError:   h.lastErr,
	}
}

// Start boots the tailcat server and control HTTP listener.
func (h *HostTunnel) Start(ctx context.Context) error {
	h.startMu.Lock()
	defer h.startMu.Unlock()

	h.mu.Lock()
	if h.running {
		h.mu.Unlock()
		return nil
	}
	h.lastErr = ""
	h.mu.Unlock()

	h.reloadTrustedKeys()

	nk, psk, err := h.cfgStore.HostKeys()
	if err != nil {
		h.setError(err)
		return err
	}

	srv := &tailcat.Server{
		Key:          nk,
		PresharedKey: psk,
		DERPMapCache: h.derpCache,
		AllowClient:  h.allowClient,
		OnTCP:        h.onTCP,
		Logf:         func(format string, args ...any) { log.Printf("[tailcat-host] "+format, args...) },
	}

	ctrlLn, err := srv.Listen(ctx, "tcp", fmt.Sprintf(":%d", ControlPort))
	if err != nil {
		_ = srv.Close()
		h.setError(err)
		return fmt.Errorf("tailcat host listen: %w", err)
	}

	ctrlHTTP := &http.Server{
		Handler:           h.controlHandler(),
		ReadHeaderTimeout: 15 * time.Second,
		ConnContext: func(reqCtx context.Context, c net.Conn) context.Context {
			if pk, ok := srv.PeerKey(c.RemoteAddr()); ok {
				return context.WithValue(reqCtx, ctxKeyPeer{}, pk)
			}
			return reqCtx
		},
	}

	addr := string(srv.TailcatAddr())
	h.mu.Lock()
	h.srv = srv
	h.ctrlLn = ctrlLn
	h.ctrlHTTP = ctrlHTTP
	h.tailcatAddr = addr
	h.running = true
	h.lastErr = ""
	h.mu.Unlock()

	go func() {
		if err := ctrlHTTP.Serve(ctrlLn); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
			log.Printf("host control http error: %v", err)
		}
	}()

	h.notify()
	return nil
}

// Stop shuts down the Host tailcat server and virtual IPP listeners.
func (h *HostTunnel) Stop() {
	h.mu.Lock()
	ctrlHTTP := h.ctrlHTTP
	ctrlLn := h.ctrlLn
	srv := h.srv
	listeners := h.ippListeners
	h.ctrlHTTP = nil
	h.ctrlLn = nil
	h.srv = nil
	h.ippListeners = make(map[string]*chanListener)
	h.running = false
	h.mu.Unlock()

	for _, ln := range listeners {
		_ = ln.Close()
	}
	if ctrlHTTP != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = ctrlHTTP.Shutdown(ctx)
		cancel()
	}
	if ctrlLn != nil {
		_ = ctrlLn.Close()
	}
	if srv != nil {
		_ = srv.Close()
	}
	h.notify()
}

// RevokeClient removes a trusted peer key from config, keyset, and drops active tunnel sessions.
func (h *HostTunnel) RevokeClient(pubKeyStr string) error {
	var pk key.NodePublic
	if err := pk.UnmarshalText([]byte(pubKeyStr)); err != nil {
		return fmt.Errorf("invalid public key %q: %w", pubKeyStr, err)
	}
	h.trustedKeys.Remove(pk)
	if err := h.cfgStore.RemoveTrustedClient(pubKeyStr); err != nil {
		return err
	}
	h.mu.Lock()
	srv := h.srv
	h.mu.Unlock()
	if srv != nil {
		srv.DisconnectClient(pk)
	}
	h.notify()
	return nil
}

func (h *HostTunnel) reloadTrustedKeys() {
	snap := h.cfgStore.Snapshot()
	for _, tc := range snap.TrustedClients {
		var pk key.NodePublic
		if err := pk.UnmarshalText([]byte(tc.PublicKey)); err == nil && !pk.IsZero() {
			h.trustedKeys.Add(pk)
		}
	}
}

func (h *HostTunnel) allowClient(k key.NodePublic) bool {
	if h.trustedKeys.Contains(k) {
		return true
	}
	return h.pairingMgr.IsActive()
}

func (h *HostTunnel) setError(err error) {
	h.mu.Lock()
	h.lastErr = err.Error()
	h.running = false
	h.mu.Unlock()
	h.notify()
}

func (h *HostTunnel) onTCP(port uint16) func(net.Conn) {
	h.mu.Lock()
	printerID, ok := h.portBindings[port]
	isRaw := false
	if !ok {
		printerID, ok = h.rawPortBindings[port]
		isRaw = ok
	}
	srv := h.srv
	h.mu.Unlock()
	if !ok || srv == nil {
		return nil
	}

	return func(c net.Conn) {
		peerKey, hasPeer := srv.PeerKey(c.RemoteAddr())
		if !hasPeer || !h.trustedKeys.Contains(peerKey) {
			_ = c.Close()
			return
		}
		p, found := h.printerMgr.GetPrinter(printerID)
		if !found || !p.Enabled {
			_ = c.Close()
			return
		}
		if isRaw {
			if p.Kind == printer.KindLANRAW {
				ipp.ProxyTCPConn(c, net.JoinHostPort(p.TargetHost, fmt.Sprint(p.TargetPort)))
				return
			}
			// OS printer: collect raw vendor driver byte stream until client closes write side,
			// then spool directly with Printailcat RAW spooler.
			_ = c.SetDeadline(time.Now().Add(3 * time.Minute))
			data, err := io.ReadAll(io.LimitReader(c, MaxQuickPrintSize))
			_ = c.Close()
			if err != nil {
				log.Printf("host raw read error for %s: %v", p.Name, err)
				return
			}
			if len(data) > 0 {
				if _, subErr := h.printerMgr.SubmitRawJob(context.Background(), p.ID, h.clientDisplayName(peerKey), data); subErr != nil {
					log.Printf("host raw spool error for %s: %v", p.Name, subErr)
				}
			}
			return
		}
		if p.Kind == printer.KindLANIPP || p.Kind == printer.KindLANRAW {
			ipp.ProxyTCPConn(c, net.JoinHostPort(p.TargetHost, fmt.Sprint(p.TargetPort)))
			return
		}

		// OS printer: serve through in-memory HTTP/IPP Everywhere virtual printer listener.
		ln := h.ensureVirtualIPPListener(p.ID)
		ln.Enqueue(c)
	}
}

func (h *HostTunnel) ensureVirtualIPPListener(printerID string) *chanListener {
	h.mu.Lock()
	if ln, ok := h.ippListeners[printerID]; ok {
		h.mu.Unlock()
		return ln
	}
	ln := newChanListener()
	h.ippListeners[printerID] = ln
	srv := h.srv
	h.mu.Unlock()

	ippSrv := ipp.NewVirtualServer(printerID, h.printerMgr, func(r *http.Request) string {
		if pk, ok := r.Context().Value(ctxKeyPeer{}).(key.NodePublic); ok {
			return h.clientDisplayName(pk)
		}
		return "Remote IPP Peer"
	})
	httpSrv := &http.Server{
		Handler:           ippSrv,
		ReadHeaderTimeout: 15 * time.Second,
		ConnContext: func(reqCtx context.Context, c net.Conn) context.Context {
			if srv != nil {
				if pk, ok := srv.PeerKey(c.RemoteAddr()); ok {
					return context.WithValue(reqCtx, ctxKeyPeer{}, pk)
				}
			}
			return reqCtx
		},
	}
	go func() {
		_ = httpSrv.Serve(ln)
	}()
	return ln
}

func (h *HostTunnel) portForPrinter(printerID string) uint16 {
	h.mu.Lock()
	defer h.mu.Unlock()
	if p, ok := h.printerPorts[printerID]; ok {
		return p
	}
	for i := uint16(0); i < MaxPrinterSlots; i++ {
		candidate := BasePrinterPort + ((h.nextPort - BasePrinterPort + i) % MaxPrinterSlots)
		if _, used := h.portBindings[candidate]; !used {
			h.portBindings[candidate] = printerID
			h.printerPorts[printerID] = candidate
			h.nextPort = candidate + 1
			return candidate
		}
	}
	return 0
}

func (h *HostTunnel) rawPortForPrinter(printerID string) uint16 {
	h.mu.Lock()
	defer h.mu.Unlock()
	if p, ok := h.printerRawPorts[printerID]; ok {
		return p
	}
	for i := uint16(0); i < MaxPrinterSlots; i++ {
		candidate := BaseRawPrinterPort + ((h.nextRawPort - BaseRawPrinterPort + i) % MaxPrinterSlots)
		if _, used := h.rawPortBindings[candidate]; !used {
			h.rawPortBindings[candidate] = printerID
			h.printerRawPorts[printerID] = candidate
			h.nextRawPort = candidate + 1
			return candidate
		}
	}
	return 0
}

func (h *HostTunnel) controlHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/pair", h.handlePair)
	mux.HandleFunc("/api/v1/info", h.requireTrusted(h.handleInfo))
	mux.HandleFunc("/api/v1/printers", h.requireTrusted(h.handlePrinters))
	mux.HandleFunc("/api/v1/printers/", h.requireTrusted(h.handlePrinterAction))
	mux.HandleFunc("/api/v1/jobs", h.requireTrusted(h.handleJobs))
	return mux
}

func (h *HostTunnel) requireTrusted(next func(http.ResponseWriter, *http.Request, key.NodePublic)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pk, ok := r.Context().Value(ctxKeyPeer{}).(key.NodePublic)
		if !ok || pk.IsZero() || !h.trustedKeys.Contains(pk) {
			writeJSONError(w, http.StatusForbidden, "device is not paired or has been revoked")
			return
		}
		next(w, r, pk)
	}
}

func (h *HostTunnel) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	pk, ok := r.Context().Value(ctxKeyPeer{}).(key.NodePublic)
	if !ok || pk.IsZero() {
		writeJSONError(w, http.StatusForbidden, "missing peer identity")
		return
	}

	var req PairRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid pairing payload")
		return
	}

	if err := h.pairingMgr.VerifyAndConsume(req.PIN); err != nil {
		writeJSONError(w, http.StatusUnauthorized, err.Error())
		return
	}

	txt, _ := pk.MarshalText()
	pubStr := string(txt)
	h.trustedKeys.Add(pk)
	if err := h.cfgStore.AddOrUpdateTrustedClient(pubStr, req.DeviceName); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.notify()

	snap := h.cfgStore.Snapshot()
	writeJSON(w, http.StatusOK, PairResponse{
		HostName:  snap.DeviceName,
		PublicKey: pubStr,
		Admitted:  true,
	})
}

func (h *HostTunnel) handleInfo(w http.ResponseWriter, r *http.Request, _ key.NodePublic) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	snap := h.cfgStore.Snapshot()
	writeJSON(w, http.StatusOK, HostInfoResponse{
		DeviceName: snap.DeviceName,
		Version:    h.version,
	})
}

func (h *HostTunnel) handlePrinters(w http.ResponseWriter, r *http.Request, _ key.NodePublic) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	snap := h.cfgStore.Snapshot()
	printers := h.printerMgr.ListPrinters()
	out := make([]RemotePrinterDTO, 0, len(printers))

	for _, p := range printers {
		if !p.Enabled {
			continue
		}
		vport := h.portForPrinter(p.ID)
		if vport == 0 {
			continue
		}
		prot := "ipp"
		if p.Kind == printer.KindLANRAW {
			prot = "raw"
		}
		rp := p.ResourcePath
		if rp == "" && prot == "ipp" {
			rp = "/ipp/print"
		}
		var rawPort uint16
		if p.Kind != printer.KindLANIPP {
			rawPort = h.rawPortForPrinter(p.ID)
		}
		out = append(out, RemotePrinterDTO{
			ID:              p.ID,
			Name:            p.Name,
			Driver:          p.Driver,
			Location:        p.Location,
			Kind:            p.Kind,
			Status:          p.Status,
			Protocol:        prot,
			ResourcePath:    rp,
			VirtualPort:     vport,
			RawVirtualPort:  rawPort,
			Formats:         p.Formats,
			ColorSupported:  p.ColorSupported,
			DuplexSupported: p.DuplexSupported,
		})
	}

	writeJSON(w, http.StatusOK, PrinterCatalogResponse{
		HostName: snap.DeviceName,
		Printers: out,
	})
}

func (h *HostTunnel) handlePrinterAction(w http.ResponseWriter, r *http.Request, pk key.NodePublic) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/printers/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) != 2 || parts[1] != "print" {
		writeJSONError(w, http.StatusNotFound, "unknown endpoint")
		return
	}
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	printerID := parts[0]

	data, err := io.ReadAll(io.LimitReader(r.Body, MaxQuickPrintSize))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "failed to read print payload")
		return
	}
	if len(data) == 0 {
		writeJSONError(w, http.StatusBadRequest, "empty print payload")
		return
	}

	q := r.URL.Query()
	copies, _ := strconv.Atoi(q.Get("copies"))
	opts := printer.PrintOptions{
		JobName:     q.Get("jobName"),
		Copies:      copies,
		Duplex:      q.Get("duplex"),
		ColorMode:   q.Get("colorMode"),
		Orientation: q.Get("orientation"),
		Format:      r.Header.Get("Content-Type"),
	}
	if qFormat := q.Get("format"); qFormat != "" {
		opts.Format = qFormat
	}

	source := h.clientDisplayName(pk)
	job, err := h.printerMgr.SubmitJob(r.Context(), printerID, source, "incoming", data, opts)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, RemotePrintResponse{Job: job})
}

func (h *HostTunnel) handleJobs(w http.ResponseWriter, r *http.Request, _ key.NodePublic) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, h.printerMgr.ListJobs())
}

func (h *HostTunnel) clientDisplayName(pk key.NodePublic) string {
	txt, _ := pk.MarshalText()
	s := string(txt)
	snap := h.cfgStore.Snapshot()
	for _, tc := range snap.TrustedClients {
		if tc.PublicKey == s && tc.Name != "" {
			return tc.Name
		}
	}
	return pk.ShortString()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

type chanListener struct {
	conns   chan net.Conn
	closedc chan struct{}
	once    sync.Once
}

func newChanListener() *chanListener {
	return &chanListener{
		conns:   make(chan net.Conn, 16),
		closedc: make(chan struct{}),
	}
}

func (l *chanListener) Enqueue(c net.Conn) {
	select {
	case l.conns <- c:
	case <-l.closedc:
		_ = c.Close()
	}
}

func (l *chanListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closedc:
		return nil, net.ErrClosed
	}
}

func (l *chanListener) Close() error {
	l.once.Do(func() {
		close(l.closedc)
	})
	return nil
}

func (l *chanListener) Addr() net.Addr {
	return dummyAddr{}
}

type dummyAddr struct{}

func (dummyAddr) Network() string { return "tailcat" }
func (dummyAddr) String() string  { return "printailcat-ipp" }
