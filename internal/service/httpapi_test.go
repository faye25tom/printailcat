package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/faye25tom/printailcat/internal/config"
)

func TestHTTPStateHasNonNullSlicesAndLegacyUI(t *testing.T) {
	t.Setenv(config.EnvConfigDir, t.TempDir())

	svc, err := NewAppService()
	if err != nil {
		t.Fatalf("NewAppService: %v", err)
	}
	handler := NewHTTPHandler(svc, nil)

	// 1. /api/state must never return null arrays and must set Cache-Control: no-store
	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/state status=%d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("expected Cache-Control no-store, got %q", cc)
	}
	body := rec.Body.String()
	for _, bad := range []string{
		`"trustedClients":null`,
		`"remoteHosts":null`,
		`"localPrinters":null`,
		`"jobs":null`,
	} {
		if strings.Contains(body, bad) {
			t.Fatalf("GET /api/state contains %s: %s", bad, body)
		}
	}
	var decoded AppState
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("unmarshal AppState: %v", err)
	}
	if decoded.TrustedClients == nil || decoded.RemoteHosts == nil || decoded.LocalPrinters == nil || decoded.Jobs == nil {
		t.Fatalf("expected non-nil slices in decoded AppState")
	}

	// 2. /legacy must serve ES5 IE-compatible HTML
	reqLegacy := httptest.NewRequest(http.MethodGet, "/legacy", nil)
	recLegacy := httptest.NewRecorder()
	handler.ServeHTTP(recLegacy, reqLegacy)
	if recLegacy.Code != http.StatusOK {
		t.Fatalf("GET /legacy status=%d", recLegacy.Code)
	}
	html := recLegacy.Body.String()
	if !strings.Contains(html, `X-UA-Compatible`) {
		t.Fatalf("expected X-UA-Compatible meta tag in /legacy")
	}
	if !strings.Contains(html, `retryHost()`) {
		t.Fatalf("expected retryHost() helper in /legacy")
	}
	for _, es6Token := range []string{"const ", "let ", "=>"} {
		if strings.Contains(html, es6Token) {
			t.Fatalf("/legacy contains non-ES5 token %q", es6Token)
		}
	}

	// 3. /api/pairing/qr.png returns 404 when no pairing window is active
	reqQR := httptest.NewRequest(http.MethodGet, "/api/pairing/qr.png", nil)
	recQR := httptest.NewRecorder()
	handler.ServeHTTP(recQR, reqQR)
	if recQR.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for inactive QR endpoint, got %d", recQR.Code)
	}
}
