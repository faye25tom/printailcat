package config

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadOrCreatePersistsStableKeys(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")

	s1, err := LoadOrCreateAt(cfgPath)
	if err != nil {
		t.Fatalf("LoadOrCreateAt initial: %v", err)
	}
	hk1, psk1, err := s1.HostKeys()
	if err != nil {
		t.Fatalf("HostKeys: %v", err)
	}
	ck1, err := s1.ClientKey()
	if err != nil {
		t.Fatalf("ClientKey: %v", err)
	}

	s2, err := LoadOrCreateAt(cfgPath)
	if err != nil {
		t.Fatalf("LoadOrCreateAt reload: %v", err)
	}
	hk2, psk2, err := s2.HostKeys()
	if err != nil {
		t.Fatalf("HostKeys reload: %v", err)
	}
	ck2, err := s2.ClientKey()
	if err != nil {
		t.Fatalf("ClientKey reload: %v", err)
	}

	if !hk1.Equal(hk2) {
		t.Fatalf("host node key changed across reload")
	}
	if !psk1.Equal(psk2) {
		t.Fatalf("host preshared key changed across reload")
	}
	if !ck1.Equal(ck2) {
		t.Fatalf("client node key changed across reload")
	}
}

func TestTrustedClientsAndRemoteHosts(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	s, err := LoadOrCreateAt(cfgPath)
	if err != nil {
		t.Fatalf("LoadOrCreateAt: %v", err)
	}

	if err := s.AddOrUpdateTrustedClient("nodekey:abc", "Laptop"); err != nil {
		t.Fatalf("AddOrUpdateTrustedClient: %v", err)
	}
	if err := s.AddOrUpdateTrustedClient("nodekey:abc", "Laptop-Renamed"); err != nil {
		t.Fatalf("AddOrUpdateTrustedClient update: %v", err)
	}
	snap := s.Snapshot()
	if len(snap.TrustedClients) != 1 || snap.TrustedClients[0].Name != "Laptop-Renamed" {
		t.Fatalf("unexpected trusted clients: %+v", snap.TrustedClients)
	}

	if err := s.RemoveTrustedClient("nodekey:abc"); err != nil {
		t.Fatalf("RemoveTrustedClient: %v", err)
	}
	if len(s.Snapshot().TrustedClients) != 0 {
		t.Fatalf("expected 0 trusted clients after removal")
	}

	rh, err := s.UpsertRemoteHost("Home", "tc123456")
	if err != nil {
		t.Fatalf("UpsertRemoteHost: %v", err)
	}
	if len(s.Snapshot().RemoteHosts) != 1 {
		t.Fatalf("expected 1 remote host")
	}
	if err := s.RemoveRemoteHost(rh.ID); err != nil {
		t.Fatalf("RemoveRemoteHost: %v", err)
	}
	if len(s.Snapshot().RemoteHosts) != 0 {
		t.Fatalf("expected 0 remote hosts")
	}

	raw, err := json.Marshal(s.Snapshot())
	if err != nil {
		t.Fatalf("json.Marshal snapshot: %v", err)
	}
	txt := string(raw)
	for _, needle := range []string{`"trustedClients":[]`, `"remoteHosts":[]`, `"manualPrinters":[]`} {
		if !strings.Contains(txt, needle) {
			t.Fatalf("expected %s in snapshot JSON, got: %s", needle, txt)
		}
	}
}
