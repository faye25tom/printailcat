package pairing

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

const (
	DefaultTTL  = 5 * time.Minute
	maxAttempts = 5
)

var (
	ErrNoActiveSession = errors.New("pairing window is not active")
	ErrExpired         = errors.New("pairing window has expired")
	ErrTooManyAttempts = errors.New("too many invalid PIN attempts; pairing window closed")
	ErrInvalidPIN      = errors.New("invalid pairing PIN")
	ErrInvalidInvite   = errors.New("invalid pairing URI or tailcat address")
)

// Session describes an active temporary P2P pairing window.
type Session struct {
	PIN         string    `json:"pin"`
	URI         string    `json:"uri"`
	QRCodeData  string    `json:"qrCodeData"`
	TailcatAddr string    `json:"tailcatAddr"`
	DeviceName  string    `json:"deviceName"`
	CreatedAt   time.Time `json:"createdAt"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

// Manager handles short-lived, zero-server P2P pairing sessions.
type Manager struct {
	mu       sync.Mutex
	session  *Session
	attempts int
	nowFn    func() time.Time
}

// NewManager creates a pairing window manager.
func NewManager() *Manager {
	return &Manager{
		nowFn: time.Now,
	}
}

// StartWindow opens a new pairing window with a cryptographically random 6-digit PIN.
func (m *Manager) StartWindow(tailcatAddr, deviceName string, ttl time.Duration) (*Session, error) {
	if strings.TrimSpace(tailcatAddr) == "" {
		return nil, errors.New("tailcat address is not ready yet")
	}
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	pin, err := generatePIN()
	if err != nil {
		return nil, err
	}
	uri := BuildInviteURI(tailcatAddr, pin, deviceName)
	qrPNG, err := qrcode.Encode(uri, qrcode.Medium, 256)
	if err != nil {
		return nil, fmt.Errorf("encode pairing QR: %w", err)
	}

	now := m.nowFn().UTC()
	sess := &Session{
		PIN:         pin,
		URI:         uri,
		QRCodeData:  "data:image/png;base64," + base64.StdEncoding.EncodeToString(qrPNG),
		TailcatAddr: tailcatAddr,
		DeviceName:  deviceName,
		CreatedAt:   now,
		ExpiresAt:   now.Add(ttl),
	}

	m.mu.Lock()
	m.session = sess
	m.attempts = 0
	m.mu.Unlock()

	cp := *sess
	return &cp, nil
}

// CancelWindow immediately closes any open pairing window.
func (m *Manager) CancelWindow() {
	m.mu.Lock()
	m.session = nil
	m.attempts = 0
	m.mu.Unlock()
}

// ActiveSession returns the current non-expired session, or nil if inactive.
func (m *Manager) ActiveSession() *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.session == nil {
		return nil
	}
	if m.nowFn().UTC().After(m.session.ExpiresAt) {
		m.session = nil
		m.attempts = 0
		return nil
	}
	cp := *m.session
	return &cp
}

// IsActive reports whether an unexpired pairing window is currently open.
func (m *Manager) IsActive() bool {
	return m.ActiveSession() != nil
}

// VerifyAndConsume checks the submitted PIN in constant time and closes the window
// on success or after maxAttempts failed guesses.
func (m *Manager) VerifyAndConsume(pin string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.session == nil {
		return ErrNoActiveSession
	}
	if m.nowFn().UTC().After(m.session.ExpiresAt) {
		m.session = nil
		m.attempts = 0
		return ErrExpired
	}

	clean := strings.TrimSpace(pin)
	if len(clean) == len(m.session.PIN) &&
		subtle.ConstantTimeCompare([]byte(clean), []byte(m.session.PIN)) == 1 {
		m.session = nil
		m.attempts = 0
		return nil
	}

	m.attempts++
	if m.attempts >= maxAttempts {
		m.session = nil
		m.attempts = 0
		return ErrTooManyAttempts
	}
	return ErrInvalidPIN
}

// BuildInviteURI creates a shareable printailcat://pair?... invite string.
func BuildInviteURI(tailcatAddr, pin, deviceName string) string {
	q := url.Values{}
	q.Set("addr", tailcatAddr)
	if pin != "" {
		q.Set("pin", pin)
	}
	if deviceName != "" {
		q.Set("name", deviceName)
	}
	return "printailcat://pair?" + q.Encode()
}

// ParseInvite parses either a printailcat://pair?... URI or a bare tc... address.
func ParseInvite(raw string) (addr, pin, name string, err error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", "", ErrInvalidInvite
	}
	if strings.HasPrefix(trimmed, "printailcat://") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return "", "", "", fmt.Errorf("%w: %v", ErrInvalidInvite, err)
		}
		q := u.Query()
		addr = strings.TrimSpace(q.Get("addr"))
		pin = strings.TrimSpace(q.Get("pin"))
		name = strings.TrimSpace(q.Get("name"))
		if !strings.HasPrefix(addr, "tc") || len(addr) < 10 {
			return "", "", "", ErrInvalidInvite
		}
		return addr, pin, name, nil
	}
	if strings.HasPrefix(trimmed, "tc") && len(trimmed) >= 10 && !strings.ContainsAny(trimmed, " \t\r\n") {
		return trimmed, "", "", nil
	}
	return "", "", "", ErrInvalidInvite
}

func generatePIN() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", fmt.Errorf("generate pairing PIN: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}
