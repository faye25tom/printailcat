package tunnel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type derpCacheEntry struct {
	Data     []byte    `json:"data"`
	ETag     string    `json:"etag,omitempty"`
	StoredAt time.Time `json:"storedAt"`
}

// FileDERPMapCache implements tailcat.DERPMapCache backed by a JSON file on disk
// so DERP relay metadata survives restarts and transient network issues.
type FileDERPMapCache struct {
	mu      sync.Mutex
	path    string
	entries map[string]derpCacheEntry
	loaded  bool
}

// NewFileDERPMapCache creates a persistent DERPMapCache at <dir>/derpmap-cache.json.
func NewFileDERPMapCache(dir string) *FileDERPMapCache {
	return &FileDERPMapCache{
		path:    filepath.Join(dir, "derpmap-cache.json"),
		entries: make(map[string]derpCacheEntry),
	}
}

func (c *FileDERPMapCache) loadLocked() {
	if c.loaded {
		return
	}
	c.loaded = true
	raw, err := os.ReadFile(c.path)
	if err != nil || len(raw) == 0 {
		return
	}
	var m map[string]derpCacheEntry
	if json.Unmarshal(raw, &m) == nil && m != nil {
		c.entries = m
	}
}

func (c *FileDERPMapCache) Get(url string) (data []byte, etag string, storedAt time.Time, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadLocked()
	e, exists := c.entries[url]
	if !exists || len(e.Data) == 0 {
		return nil, "", time.Time{}, false
	}
	cp := append([]byte(nil), e.Data...)
	return cp, e.ETag, e.StoredAt, true
}

func (c *FileDERPMapCache) Put(url string, data []byte, etag string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadLocked()
	c.entries[url] = derpCacheEntry{
		Data:     append([]byte(nil), data...),
		ETag:     etag,
		StoredAt: time.Now().UTC(),
	}
	raw, err := json.Marshal(c.entries)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, c.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
