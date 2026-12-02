package tunnel

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"sync"

	"github.com/breml/rootcerts/embedded"
	"tailscale.com/net/tlsdial"
)

var (
	mozillaOnce sync.Once
	mozillaPool *x509.CertPool
	tlsInitOnce sync.Once
)

func init() {
	InstallDefaultTLSFallback()
}

// mozillaRootPool returns a CertPool populated with the embedded Mozilla Included CA list.
func mozillaRootPool() *x509.CertPool {
	mozillaOnce.Do(func() {
		p := x509.NewCertPool()
		if p.AppendCertsFromPEM([]byte(embedded.MozillaCACertificatesPEM())) {
			mozillaPool = p
		}
	})
	return mozillaPool
}

// InstallDefaultTLSFallback configures http.DefaultTransport so outbound HTTPS
// requests (including tailcat's DERPMap fetch on older OSes like Windows 7)
// verify against system roots first and fall back to embedded Mozilla + Let's Encrypt roots.
func InstallDefaultTLSFallback() {
	tlsInitOnce.Do(func() {
		tr, ok := http.DefaultTransport.(*http.Transport)
		if !ok || tr == nil {
			return
		}
		var base *tls.Config
		if tr.TLSClientConfig != nil {
			base = tr.TLSClientConfig.Clone()
		} else {
			base = &tls.Config{}
		}
		if base.RootCAs == nil {
			base.RootCAs = mozillaRootPool()
		}
		tr.TLSClientConfig = tlsdial.Config(nil, base)
	})
}
