package discovery

import (
	"crypto/sha256"
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/grandcat/zeroconf"
)

// AdvertisedPrinter defines the metadata needed to announce a proxied remote printer locally.
type AdvertisedPrinter struct {
	Key             string
	InstanceName    string
	Port            int
	ResourcePath    string
	Protocol        string // "ipp" or "raw"
	Model           string
	Location        string
	ColorSupported  bool
	DuplexSupported bool
	LANBroadcast    bool
}

// Broadcaster publishes remote proxied printers on local mDNS so OS printer dialogs
// discover them automatically without manual configuration.
type Broadcaster struct {
	mu      sync.Mutex
	servers map[string]*publishedEntry
}

type publishedEntry struct {
	spec AdvertisedPrinter
	srv  *zeroconf.Server
}

// NewBroadcaster creates an mDNS service broadcaster.
func NewBroadcaster() *Broadcaster {
	return &Broadcaster{
		servers: make(map[string]*publishedEntry),
	}
}

// Sync updates advertised mDNS services to match desired exactly.
func (b *Broadcaster) Sync(desired []AdvertisedPrinter) {
	b.mu.Lock()
	defer b.mu.Unlock()

	want := make(map[string]AdvertisedPrinter, len(desired))
	for _, item := range desired {
		want[item.Key] = item
	}

	for key, existing := range b.servers {
		next, ok := want[key]
		if !ok || existing.spec != next {
			existing.srv.Shutdown()
			delete(b.servers, key)
		}
	}

	for key, item := range want {
		if _, ok := b.servers[key]; ok {
			continue
		}
		srv, err := publishOne(item)
		if err != nil {
			log.Printf("discovery: advertise %q failed: %v", item.InstanceName, err)
			continue
		}
		b.servers[key] = &publishedEntry{spec: item, srv: srv}
	}
}

// Shutdown stops all active mDNS advertisements.
func (b *Broadcaster) Shutdown() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for k, e := range b.servers {
		e.srv.Shutdown()
		delete(b.servers, k)
	}
}

func publishOne(item AdvertisedPrinter) (*zeroconf.Server, error) {
	instance := sanitizeInstanceName(item.InstanceName)
	svcType := "_ipp._tcp"
	if strings.EqualFold(item.Protocol, "raw") {
		svcType = "_pdl-datastream._tcp"
	}

	rp := strings.TrimPrefix(item.ResourcePath, "/")
	if rp == "" {
		rp = "ipp/print"
	}
	model := item.Model
	if model == "" {
		model = "Printailcat Virtual Printer"
	}
	colorFlag := "F"
	if item.ColorSupported {
		colorFlag = "T"
	}
	duplexFlag := "F"
	if item.DuplexSupported {
		duplexFlag = "T"
	}

	txt := []string{
		"txtvers=1",
		"qtotal=1",
		"rp=" + rp,
		"ty=" + model,
		"product=(" + model + ")",
		"note=" + item.Location,
		"pdl=application/pdf,image/jpeg,image/png,text/plain",
		"Color=" + colorFlag,
		"Duplex=" + duplexFlag,
		"URF=W8,SRGB24,RS300,DM1",
		"UUID=" + deterministicUUID(item.Key),
		PrintailcatTXTMarker,
	}

	if item.LANBroadcast {
		return zeroconf.Register(instance, svcType, "local.", item.Port, txt, nil)
	}
	return zeroconf.RegisterProxy(
		instance,
		svcType,
		"local.",
		item.Port,
		"printailcat-local.local.",
		[]string{"127.0.0.1"},
		txt,
		nil,
	)
}

func sanitizeInstanceName(name string) string {
	clean := strings.TrimSpace(name)
	clean = strings.ReplaceAll(clean, ".", " ")
	if clean == "" {
		clean = "Printailcat Printer"
	}
	// DNS-SD instance label must be <= 63 UTF-8 bytes.
	for len([]byte(clean)) > 63 {
		runes := []rune(clean)
		clean = string(runes[:len(runes)-1])
	}
	return clean
}

func deterministicUUID(k string) string {
	sum := sha256.Sum256([]byte("printailcat-mdns:" + k))
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}
