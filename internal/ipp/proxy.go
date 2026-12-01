package ipp

import (
	"io"
	"net"
	"sync"
	"time"
)

// ProxyTCPConn performs a bidirectional copy between an incoming tunnel connection
// and a target LAN printer address (used for LAN IPP and RAW 9100 printers).
func ProxyTCPConn(clientConn net.Conn, targetAddr string) {
	defer clientConn.Close()

	targetConn, err := net.DialTimeout("tcp", targetAddr, 10*time.Second)
	if err != nil {
		return
	}
	defer targetConn.Close()

	var wg sync.WaitGroup
	wg.Add(2)

	pipe := func(dst, src net.Conn) {
		defer wg.Done()
		_, _ = io.Copy(dst, src)
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}

	go pipe(targetConn, clientConn)
	go pipe(clientConn, targetConn)
	wg.Wait()
}
