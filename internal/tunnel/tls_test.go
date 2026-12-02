package tunnel

import (
	"net/http"
	"testing"
)

func TestMozillaRootPoolAndDefaultTransport(t *testing.T) {
	pool := mozillaRootPool()
	if pool == nil {
		t.Fatalf("expected non-nil Mozilla root pool")
	}
	InstallDefaultTLSFallback()
	tr, ok := http.DefaultTransport.(*http.Transport)
	if !ok || tr.TLSClientConfig == nil || tr.TLSClientConfig.VerifyConnection == nil {
		t.Fatalf("expected http.DefaultTransport TLSClientConfig.VerifyConnection to be configured")
	}
}

func TestFileDERPMapCacheRoundTrip(t *testing.T) {
	dir := t.TempDir()
	c1 := NewFileDERPMapCache(dir)
	if _, _, _, ok := c1.Get("https://tailcat.dev/derpmap.json"); ok {
		t.Fatalf("expected empty cache on initial Get")
	}
	payload := []byte(`{"Regions":{"1":{"RegionID":1}}}`)
	if err := c1.Put("https://tailcat.dev/derpmap.json", payload, `"etag-1"`); err != nil {
		t.Fatalf("Put: %v", err)
	}

	c2 := NewFileDERPMapCache(dir)
	got, etag, storedAt, ok := c2.Get("https://tailcat.dev/derpmap.json")
	if !ok {
		t.Fatalf("expected cache hit after reload")
	}
	if string(got) != string(payload) || etag != `"etag-1"` || storedAt.IsZero() {
		t.Fatalf("unexpected cache values: data=%q etag=%q storedAt=%v", got, etag, storedAt)
	}
}
