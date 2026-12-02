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
	"runtime/debug"
	"syscall"
	"time"

	_ "github.com/faye25tom/printailcat/internal/appinit"
	"github.com/faye25tom/printailcat/frontend"
	"github.com/faye25tom/printailcat/internal/service"
	"github.com/faye25tom/printailcat/internal/tray"
)

func main() {
	headless := flag.Bool("headless", false, "run without system tray (for servers, NAS, Raspberry Pi)")
	listenAddr := flag.String("addr", "127.0.0.1:17890", "HTTP address for local Web UI and API")
	openOnStart := flag.Bool("open", true, "open the Web UI in the default browser on startup (non-headless)")
	flag.Parse()

	logPath, closeLog := service.InitLogging(*headless)
	defer closeLog()

	defer func() {
		if r := recover(); r != nil {
			log.Printf("PANIC: %v\n%s", r, string(debug.Stack()))
			notifyFatal(*headless, "Printailcat 异常退出", fmt.Sprintf("发生未捕获异常：%v\n\n日志文件：%s", r, logPath))
			os.Exit(1)
		}
	}()

	ln, err := net.Listen("tcp", *listenAddr)
	if err != nil {
		if !*headless && isExistingPrintailcat(*listenAddr) {
			url := fmt.Sprintf("http://%s", *listenAddr)
			log.Printf("Printailcat already running at %s; opening browser", url)
			openBrowser(url)
			time.Sleep(300 * time.Millisecond)
			return
		}
		log.Printf("listen %s failed: %v", *listenAddr, err)
		notifyFatal(*headless, "Printailcat 启动失败", fmt.Sprintf("无法监听 %s：%v\n日志：%s", *listenAddr, err, logPath))
		os.Exit(1)
	}

	svc, err := service.NewAppService()
	if err != nil {
		_ = ln.Close()
		log.Printf("initialize service failed: %v", err)
		notifyFatal(*headless, "Printailcat 初始化失败", fmt.Sprintf("%v\n日志：%s", err, logPath))
		os.Exit(1)
	}

	rootCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := svc.Start(rootCtx); err != nil {
		_ = ln.Close()
		log.Printf("start service failed: %v", err)
		notifyFatal(*headless, "Printailcat 启动服务失败", fmt.Sprintf("%v\n日志：%s", err, logPath))
		os.Exit(1)
	}

	actualURL := fmt.Sprintf("http://%s", ln.Addr().String())
	log.Printf("Printailcat web console listening on %s (log: %s)", actualURL, logPath)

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

func isExistingPrintailcat(addr string) bool {
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Get("http://" + addr + "/api/state")
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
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
