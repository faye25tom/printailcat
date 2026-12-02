package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "github.com/faye25tom/printailcat/internal/appinit"
	"github.com/tailscale/tailcat"
	"tailscale.com/types/key"
)

const (
	// EnvConfigDir overrides the directory where Printailcat stores config.json.
	EnvConfigDir = "PRINTAILCAT_CONFIG_DIR"
	defaultPort  = 17890
)

// TrustedClient represents a remote client device authorized via P2P pairing.
type TrustedClient struct {
	PublicKey string    `json:"publicKey"`
	Name      string    `json:"name"`
	PairedAt  time.Time `json:"pairedAt"`
	LastSeen  time.Time `json:"lastSeen,omitempty"`
}

// RemoteHost represents a paired remote Printailcat host.
type RemoteHost struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	TailcatAddr string    `json:"tailcatAddr"`
	Enabled     bool      `json:"enabled"`
	AddedAt     time.Time `json:"addedAt"`
}

// ManualPrinter represents a user-specified LAN IPP or RAW 9100 printer.
type ManualPrinter struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	Protocol     string `json:"protocol"` // "ipp" or "raw"
	ResourcePath string `json:"resourcePath,omitempty"`
}

// Config stores persistent Printailcat settings and cryptographic identities.
type Config struct {
	DeviceName       string          `json:"deviceName"`
	HostEnabled      bool            `json:"hostEnabled"`
	HostNodeKey      string          `json:"hostNodeKey"`
	HostPresharedKey string          `json:"hostPresharedKey"`
	ClientNodeKey    string          `json:"clientNodeKey"`
	TrustedClients   []TrustedClient `json:"trustedClients"`
	RemoteHosts      []RemoteHost    `json:"remoteHosts"`
	DisabledPrinters map[string]bool `json:"disabledPrinters"`
	ManualPrinters   []ManualPrinter `json:"manualPrinters"`
	LANBroadcast     bool            `json:"lanBroadcast"`
	WebPort          int             `json:"webPort"`
	LocalPortMap     map[string]int  `json:"localPortMap,omitempty"`
}

// Store manages thread-safe access and atomic persistence of Config.
type Store struct {
	mu   sync.RWMutex
	path string
	cfg  *Config
}

// Dir resolves the Printailcat configuration directory.
func Dir() (string, error) {
	if override := os.Getenv(EnvConfigDir); override != "" {
		return override, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(base, "printailcat"), nil
}

// LoadOrCreate reads config.json from the configuration directory or creates
// a new default configuration with generated persistent WireGuard keys.
func LoadOrCreate() (*Store, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	return LoadOrCreateAt(filepath.Join(dir, "config.json"))
}

// LoadOrCreateAt reads or initializes a configuration file at an explicit path.
func LoadOrCreateAt(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create config dir: %w", err)
	}

	s := &Store{path: path}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read config: %w", err)
	}

	cfg := &Config{
		HostEnabled:      true,
		TrustedClients:   []TrustedClient{},
		RemoteHosts:      []RemoteHost{},
		DisabledPrinters: map[string]bool{},
		ManualPrinters:   []ManualPrinter{},
		WebPort:          defaultPort,
		LocalPortMap:     map[string]int{},
	}

	dirty := false
	if len(data) > 0 {
		if err := json.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
	} else {
		dirty = true
	}

	if ensureDefaults(cfg) {
		dirty = true
	}

	s.cfg = cfg
	if dirty {
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func ensureDefaults(cfg *Config) bool {
	changed := false
	if cfg.DeviceName == "" {
		host, err := os.Hostname()
		if err != nil || host == "" {
			host = "Printailcat-Node"
		}
		cfg.DeviceName = host
		changed = true
	}
	if cfg.WebPort <= 0 {
		cfg.WebPort = defaultPort
		changed = true
	}
	if cfg.DisabledPrinters == nil {
		cfg.DisabledPrinters = map[string]bool{}
		changed = true
	}
	if cfg.TrustedClients == nil {
		cfg.TrustedClients = []TrustedClient{}
	}
	if cfg.RemoteHosts == nil {
		cfg.RemoteHosts = []RemoteHost{}
	}
	if cfg.ManualPrinters == nil {
		cfg.ManualPrinters = []ManualPrinter{}
	}
	if cfg.LocalPortMap == nil {
		cfg.LocalPortMap = map[string]int{}
		changed = true
	}

	var nodeKey key.NodePrivate
	if cfg.HostNodeKey == "" || nodeKey.UnmarshalText([]byte(cfg.HostNodeKey)) != nil || nodeKey.IsZero() {
		nk := key.NewNode()
		txt, _ := nk.MarshalText()
		cfg.HostNodeKey = string(txt)
		changed = true
	}

	var psk tailcat.PresharedKey
	if cfg.HostPresharedKey == "" || psk.UnmarshalText([]byte(cfg.HostPresharedKey)) != nil || psk.IsZero() {
		pk := tailcat.NewPresharedKey()
		txt, _ := pk.MarshalText()
		cfg.HostPresharedKey = string(txt)
		changed = true
	}

	var clKey key.NodePrivate
	if cfg.ClientNodeKey == "" || clKey.UnmarshalText([]byte(cfg.ClientNodeKey)) != nil || clKey.IsZero() {
		ck := key.NewNode()
		txt, _ := ck.MarshalText()
		cfg.ClientNodeKey = string(txt)
		changed = true
	}

	return changed
}

// Path returns the backing config file path.
func (s *Store) Path() string {
	return s.path
}

// Snapshot returns a deep-enough copy of the current configuration.
func (s *Store) Snapshot() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneConfig(s.cfg)
}

// Update mutates the configuration atomically and persists it to disk.
func (s *Store) Update(fn func(*Config) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	candidate := cloneConfig(s.cfg)
	if err := fn(&candidate); err != nil {
		return err
	}
	ensureDefaults(&candidate)
	s.cfg = &candidate
	return s.saveLocked()
}

// HostKeys returns the parsed persistent host node private key and preshared key.
func (s *Store) HostKeys() (key.NodePrivate, tailcat.PresharedKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var nk key.NodePrivate
	if err := nk.UnmarshalText([]byte(s.cfg.HostNodeKey)); err != nil {
		return key.NodePrivate{}, tailcat.PresharedKey{}, fmt.Errorf("invalid host node key: %w", err)
	}
	var psk tailcat.PresharedKey
	if err := psk.UnmarshalText([]byte(s.cfg.HostPresharedKey)); err != nil {
		return key.NodePrivate{}, tailcat.PresharedKey{}, fmt.Errorf("invalid host preshared key: %w", err)
	}
	return nk, psk, nil
}

// ClientKey returns the parsed persistent client node private key.
func (s *Store) ClientKey() (key.NodePrivate, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var ck key.NodePrivate
	if err := ck.UnmarshalText([]byte(s.cfg.ClientNodeKey)); err != nil {
		return key.NodePrivate{}, fmt.Errorf("invalid client node key: %w", err)
	}
	return ck, nil
}

// AddOrUpdateTrustedClient inserts or refreshes a paired client entry.
func (s *Store) AddOrUpdateTrustedClient(pubKey, name string) error {
	return s.Update(func(c *Config) error {
		now := time.Now().UTC()
		for i := range c.TrustedClients {
			if c.TrustedClients[i].PublicKey == pubKey {
				if name != "" {
					c.TrustedClients[i].Name = name
				}
				c.TrustedClients[i].LastSeen = now
				return nil
			}
		}
		if name == "" {
			name = "Remote Device"
		}
		c.TrustedClients = append(c.TrustedClients, TrustedClient{
			PublicKey: pubKey,
			Name:      name,
			PairedAt:  now,
			LastSeen:  now,
		})
		return nil
	})
}

// RemoveTrustedClient deletes a paired client by public key.
func (s *Store) RemoveTrustedClient(pubKey string) error {
	return s.Update(func(c *Config) error {
		filtered := c.TrustedClients[:0]
		for _, tc := range c.TrustedClients {
			if tc.PublicKey != pubKey {
				filtered = append(filtered, tc)
			}
		}
		c.TrustedClients = filtered
		return nil
	})
}

// UpsertRemoteHost adds or updates a remote host by Tailcat address.
func (s *Store) UpsertRemoteHost(name, tailcatAddr string) (RemoteHost, error) {
	var saved RemoteHost
	err := s.Update(func(c *Config) error {
		for i := range c.RemoteHosts {
			if c.RemoteHosts[i].TailcatAddr == tailcatAddr {
				if name != "" {
					c.RemoteHosts[i].Name = name
				}
				c.RemoteHosts[i].Enabled = true
				saved = c.RemoteHosts[i]
				return nil
			}
		}
		if name == "" {
			name = "Remote Host"
		}
		saved = RemoteHost{
			ID:          randomID(),
			Name:        name,
			TailcatAddr: tailcatAddr,
			Enabled:     true,
			AddedAt:     time.Now().UTC(),
		}
		c.RemoteHosts = append(c.RemoteHosts, saved)
		return nil
	})
	return saved, err
}

// RemoveRemoteHost deletes a paired remote host by ID.
func (s *Store) RemoveRemoteHost(id string) error {
	return s.Update(func(c *Config) error {
		filtered := c.RemoteHosts[:0]
		for _, rh := range c.RemoteHosts {
			if rh.ID != id {
				filtered = append(filtered, rh)
			}
		}
		c.RemoteHosts = filtered
		return nil
	})
}

// EnsureLocalPort returns a deterministic, persistent localhost proxy port for key,
// allocating the lowest unused port in [basePort, basePort+499] if not yet assigned.
func (s *Store) EnsureLocalPort(key string, basePort int) (int, error) {
	if existing := s.Snapshot().LocalPortMap[key]; existing > 0 {
		return existing, nil
	}
	var assigned int
	err := s.Update(func(c *Config) error {
		if c.LocalPortMap == nil {
			c.LocalPortMap = map[string]int{}
		}
		if existing := c.LocalPortMap[key]; existing > 0 {
			assigned = existing
			return nil
		}
		used := make(map[int]bool, len(c.LocalPortMap))
		for _, p := range c.LocalPortMap {
			used[p] = true
		}
		for candidate := basePort; candidate < basePort+500; candidate++ {
			if !used[candidate] {
				c.LocalPortMap[key] = candidate
				assigned = candidate
				return nil
			}
		}
		return fmt.Errorf("no free persistent port slots available near %d", basePort)
	})
	return assigned, err
}

func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}

func cloneConfig(src *Config) Config {
	out := *src
	out.TrustedClients = make([]TrustedClient, len(src.TrustedClients))
	copy(out.TrustedClients, src.TrustedClients)
	out.RemoteHosts = make([]RemoteHost, len(src.RemoteHosts))
	copy(out.RemoteHosts, src.RemoteHosts)
	out.ManualPrinters = make([]ManualPrinter, len(src.ManualPrinters))
	copy(out.ManualPrinters, src.ManualPrinters)
	out.DisabledPrinters = make(map[string]bool, len(src.DisabledPrinters))
	for k, v := range src.DisabledPrinters {
		out.DisabledPrinters[k] = v
	}
	out.LocalPortMap = make(map[string]int, len(src.LocalPortMap))
	for k, v := range src.LocalPortMap {
		out.LocalPortMap[k] = v
	}
	return out
}

func randomID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
