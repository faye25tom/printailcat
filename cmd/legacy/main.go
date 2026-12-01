package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/faye25tom/printailcat/frontend"
	"github.com/faye25tom/printailcat/internal/service"
	"github.com/faye25tom/printailcat/internal/tray"
)

func main() {
	headless := flag.Bool("headless", false, "run without system tray (for servers, NAS, Raspberry Pi)")
	listenAddr := flag.String("addr", "127.0.0.1:17890", "HTTP address for local Web UI and API")
	openOnStart := flag.Bool("open", true, "open the Web UI in the default browser on startup (non-headless)")
	flag.Parse()

	svc, err := service.NewAppService()
	if err != nil {
		log.Fatalf("initialize service: %v", err)
	}

	rootCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := svc.Start(rootCtx); err != nil {
		log.Fatalf("start service: %v", err)
	}

	ln, err := net.Listen("tcp", *listenAddr)
	if err != nil {
		log.Fatalf("listen %s: %v", *listenAddr, err)
	}
	actualURL := fmt.Sprintf("http://%s", ln.Addr().String())
	log.Printf("Printailcat web console listening on %s", actualURL)

	httpSrv := &http.Server{
		Handler:           service.NewHTTPHandler(svc, frontend.Assets),
		ReadHeaderTimeout: 15 * time.Second,
	}
	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("web server error: %v", err)
		}
	}()

	shutdown := func() {
		ctx, c := context.WithTimeout(context.Background(), 3*time.Second)
		_ = httpSrv.Shutdown(ctx)
		c()
		svc.Stop()
		cancel()
	}

	if *headless {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		<-sigCh
		log.Println("shutting down...")
		shutdown()
		return
	}

	if *openOnStart {
		go func() {
			time.Sleep(400 * time.Millisecond)
			openBrowser(actualURL)
		}()
	}

	tray.RunBlocking(tray.Callbacks{
		ShowLabel: "打开 Printailcat 控制台",
		OnShow: func() {
			openBrowser(actualURL)
		},
		OnQuit: func() {
			shutdown()
			os.Exit(0)
		},
	})
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
