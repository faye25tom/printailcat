package pairing

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPairingWindowAndVerify(t *testing.T) {
	mgr := NewManager()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	mgr.nowFn = func() time.Time { return now }

	sess, err := mgr.StartWindow("tcExampleAddress123456", "Office-PC", 5*time.Minute)
	if err != nil {
		t.Fatalf("StartWindow: %v", err)
	}
	if len(sess.PIN) != 6 {
		t.Fatalf("expected 6-digit PIN, got %q", sess.PIN)
	}
	if !strings.HasPrefix(sess.QRCodeData, "data:image/png;base64,") {
		t.Fatalf("expected PNG data URL QR code")
	}

	addr, pin, name, err := ParseInvite(sess.URI)
	if err != nil {
		t.Fatalf("ParseInvite: %v", err)
	}
	if addr != "tcExampleAddress123456" || pin != sess.PIN || name != "Office-PC" {
		t.Fatalf("unexpected parsed invite: addr=%q pin=%q name=%q", addr, pin, name)
	}

	if err := mgr.VerifyAndConsume("000000"); err != nil && !errors.Is(err, ErrInvalidPIN) {
		t.Fatalf("expected ErrInvalidPIN, got %v", err)
	}
	if err := mgr.VerifyAndConsume(sess.PIN); err != nil {
		t.Fatalf("expected valid PIN to succeed: %v", err)
	}
	if mgr.IsActive() {
		t.Fatalf("expected window to be consumed after success")
	}
}

func TestPairingExpiryAndLockout(t *testing.T) {
	mgr := NewManager()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	mgr.nowFn = func() time.Time { return now }

	sess, err := mgr.StartWindow("tcExampleAddress123456", "Home-PC", time.Minute)
	if err != nil {
		t.Fatalf("StartWindow: %v", err)
	}
	wrong := "999999"
	if sess.PIN == wrong {
		wrong = "888888"
	}
	for i := 0; i < maxAttempts-1; i++ {
		if err := mgr.VerifyAndConsume(wrong); !errors.Is(err, ErrInvalidPIN) {
			t.Fatalf("attempt %d: got %v", i, err)
		}
	}
	if err := mgr.VerifyAndConsume(wrong); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("expected lockout, got %v", err)
	}
	if mgr.IsActive() {
		t.Fatalf("expected window closed after lockout")
	}

	_, err = mgr.StartWindow("tcExampleAddress123456", "Home-PC", time.Minute)
	if err != nil {
		t.Fatalf("StartWindow 2: %v", err)
	}
	now = now.Add(2 * time.Minute)
	if err := mgr.VerifyAndConsume(sess.PIN); !errors.Is(err, ErrExpired) {
		t.Fatalf("expected ErrExpired, got %v", err)
	}
}
