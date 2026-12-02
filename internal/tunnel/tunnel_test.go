package tunnel

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/faye25tom/printailcat/internal/config"
	"github.com/faye25tom/printailcat/internal/pairing"
	"github.com/faye25tom/printailcat/internal/printer"
	"tailscale.com/types/key"
)

func TestControlAuthPairingAndRevoke(t *testing.T) {
	store, err := config.LoadOrCreateAt(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatalf("LoadOrCreateAt: %v", err)
	}
	pairMgr := pairing.NewManager()
	printerMgr := printer.NewManager(store)
	host := NewHostTunnel(store, pairMgr, printerMgr, "test")

	clientPriv := key.NewNode()
	clientPub := clientPriv.Public()

	withPeer := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), ctxKeyPeer{}, clientPub)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	ts := httptest.NewServer(withPeer(host.controlHandler()))
	defer ts.Close()

	// 1. Unpaired peer must get 403 on /api/v1/printers
	resp, err := http.Get(ts.URL + "/api/v1/printers")
	if err != nil {
		t.Fatalf("GET printers before pairing: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 before pairing, got %d", resp.StatusCode)
	}

	// 2. Start pairing window and test wrong PIN -> 401
	sess, err := pairMgr.StartWindow("tcFakeAddr123456", "Host-PC", 5*time.Minute)
	if err != nil {
		t.Fatalf("StartWindow: %v", err)
	}
	wrongPIN := "000000"
	if sess.PIN == wrongPIN {
		wrongPIN = "111111"
	}
	badBody, _ := json.Marshal(PairRequest{PIN: wrongPIN, DeviceName: "Client-PC"})
	respBad, err := http.Post(ts.URL+"/api/v1/pair", "application/json", bytes.NewReader(badBody))
	if err != nil {
		t.Fatalf("POST pair bad: %v", err)
	}
	respBad.Body.Close()
	if respBad.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on bad PIN, got %d", respBad.StatusCode)
	}

	// 3. Valid PIN -> 200 and trusted peer persisted
	goodBody, _ := json.Marshal(PairRequest{PIN: sess.PIN, DeviceName: "Client-PC"})
	respGood, err := http.Post(ts.URL+"/api/v1/pair", "application/json", bytes.NewReader(goodBody))
	if err != nil {
		t.Fatalf("POST pair good: %v", err)
	}
	respGood.Body.Close()
	if respGood.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on valid PIN, got %d", respGood.StatusCode)
	}

	// 4. Trusted peer can now list printers
	respOK, err := http.Get(ts.URL + "/api/v1/printers")
	if err != nil {
		t.Fatalf("GET printers after pairing: %v", err)
	}
	respOK.Body.Close()
	if respOK.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 after pairing, got %d", respOK.StatusCode)
	}

	// 5. Revoking client removes access -> 403
	pubText, _ := clientPub.MarshalText()
	if err := host.RevokeClient(string(pubText)); err != nil {
		t.Fatalf("RevokeClient: %v", err)
	}
	respRevoked, err := http.Get(ts.URL + "/api/v1/printers")
	if err != nil {
		t.Fatalf("GET printers after revoke: %v", err)
	}
	respRevoked.Body.Close()
	if respRevoked.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 after revoke, got %d", respRevoked.StatusCode)
	}
}

func TestClientLogMessage(t *testing.T) {
	got := clientLogMessage("Win7-PC", "dial %s failed: %d", "derp", 42)
	want := "[tailcat-client:Win7-PC] dial derp failed: 42"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if strings.Contains(got, "%!") {
		t.Fatalf("unexpected format error in %q", got)
	}

	gotPct := clientLogMessage("100%PrinterHost", "connected %s", "ok")
	wantPct := "[tailcat-client:100%PrinterHost] connected ok"
	if gotPct != wantPct {
		t.Fatalf("got %q, want %q", gotPct, wantPct)
	}
}
