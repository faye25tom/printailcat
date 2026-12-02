package service

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/faye25tom/printailcat/internal/printer"
)

// NewHTTPHandler returns an http.Handler serving the local REST + SSE API and
// optionally an embedded frontend SPA filesystem (for Win7 / browser / headless UI).
func NewHTTPHandler(svc *AppService, staticFS fs.FS) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		writeHTTPJSON(w, http.StatusOK, svc.GetState())
	})

	mux.HandleFunc("/api/pairing/qr.png", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		sess := svc.GetState().Pairing
		if sess == nil || !strings.HasPrefix(sess.QRCodeData, "data:image/png;base64,") {
			http.NotFound(w, r)
			return
		}
		b64 := strings.TrimPrefix(sess.QRCodeData, "data:image/png;base64,")
		pngBytes, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			http.Error(w, "invalid qr code", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(pngBytes)
	})

	mux.HandleFunc("/legacy", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, legacyConsoleHTML)
	})

	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		ch, unsub := svc.Subscribe()
		defer unsub()

		sendState := func() {
			b, err := json.Marshal(svc.GetState())
			if err != nil {
				return
			}
			_, _ = fmt.Fprintf(w, "event: state\ndata: %s\n\n", b)
			flusher.Flush()
		}

		sendState()
		keepAlive := time.NewTicker(25 * time.Second)
		defer keepAlive.Stop()

		for {
			select {
			case <-r.Context().Done():
				return
			case <-ch:
				sendState()
			case <-keepAlive.C:
				_, _ = fmt.Fprint(w, ": ping\n\n")
				flusher.Flush()
			}
		}
	})

	mux.HandleFunc("/api/host/toggle", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := svc.SetHostEnabled(req.Enabled); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, svc.GetState())
	})

	mux.HandleFunc("/api/host/retry", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if err := svc.RetryHost(); err != nil {
			writeHTTPErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, svc.GetState())
	})

	mux.HandleFunc("/api/pairing/start", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		sess, err := svc.StartPairing()
		if err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, sess)
	})

	mux.HandleFunc("/api/pairing/cancel", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		svc.CancelPairing()
		writeHTTPJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/clients/revoke", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req struct {
			PublicKey string `json:"publicKey"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := svc.RevokeClient(req.PublicKey); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/remote/pair", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req struct {
			Invite string `json:"invite"`
			PIN    string `json:"pin"`
			Name   string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		rh, err := svc.PairRemoteHost(req.Invite, req.PIN, req.Name)
		if err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, rh)
	})

	mux.HandleFunc("/api/remote/remove", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req struct {
			HostID string `json:"hostId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := svc.RemoveRemoteHost(req.HostID); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/printers/refresh", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		svc.RefreshPrinters()
		writeHTTPJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/printers/toggle", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req struct {
			PrinterID string `json:"printerId"`
			Enabled   bool   `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := svc.SetPrinterShared(req.PrinterID, req.Enabled); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/printers/manual/add", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req struct {
			Name         string `json:"name"`
			Host         string `json:"host"`
			Port         int    `json:"port"`
			Protocol     string `json:"protocol"`
			ResourcePath string `json:"resourcePath"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := svc.AddManualPrinter(req.Name, req.Host, req.Port, req.Protocol, req.ResourcePath); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/printers/manual/remove", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := svc.RemoveManualPrinter(req.ID); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/print/quick", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req struct {
			HostID     string               `json:"hostId"`
			PrinterID  string               `json:"printerId"`
			DataBase64 string               `json:"dataBase64"`
			Options    printer.PrintOptions `json:"options"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 180<<20)).Decode(&req); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		job, err := svc.QuickPrintBase64(req.HostID, req.PrinterID, req.DataBase64, req.Options)
		if err != nil {
			writeHTTPErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, job)
	})

	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req struct {
			DeviceName   string `json:"deviceName"`
			LANBroadcast bool   `json:"lanBroadcast"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := svc.UpdateSettings(req.DeviceName, req.LANBroadcast); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/local/drivers", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		res, err := svc.ListLocalDrivers(r.URL.Query().Get("hint"))
		if err != nil {
			writeHTTPErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("/api/local/printers/install", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req printer.LocalInstallRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		res, err := svc.InstallRemotePrinter(req)
		if err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("/api/local/printers/uninstall", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req struct {
			PrinterName string `json:"printerName"`
			PortName    string `json:"portName"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := svc.UninstallLocalPrinter(req.PrinterName, req.PortName); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/local/printers/properties", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req struct {
			PrinterName string `json:"printerName"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := svc.OpenLocalPrinterProperties(req.PrinterName); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/local/printers/testpage", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req struct {
			PrinterName string `json:"printerName"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := svc.PrintLocalTestPage(req.PrinterName); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/local/drivers/wizard", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if err := svc.OpenAddDriverWizard(); err != nil {
			writeHTTPErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/logs", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeHTTPErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeHTTPJSON(w, http.StatusOK, map[string]any{
			"path":  LogFilePath(),
			"lines": svc.GetRecentLogs(),
		})
	})

	if staticFS != nil {
		fileServer := http.FileServer(http.FS(staticFS))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeHTTPErr(w, http.StatusNotFound, "not found")
				return
			}
			clean := strings.TrimPrefix(r.URL.Path, "/")
			if clean == "" {
				clean = "index.html"
			}
			if _, err := fs.Stat(staticFS, clean); err != nil {
				r.URL.Path = "/"
			}
			fileServer.ServeHTTP(w, r)
		})
	}

	return mux
}

func writeHTTPJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeHTTPErr(w http.ResponseWriter, status int, msg string) {
	writeHTTPJSON(w, status, map[string]string{"error": msg})
}
