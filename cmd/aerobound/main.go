//go:build windows

package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"

	"aerobound/internal/server"
)

func init() {
	runtime.LockOSThread()
}

func setDPIAware() {
	user32 := syscall.NewLazyDLL("user32.dll")
	if p := user32.NewProc("SetProcessDpiAwarenessContext"); p.Find() == nil {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (DPI_AWARENESS_CONTEXT)-4
		_, _, _ = p.Call(^uintptr(3))
	}
}

func setTitleBarTheme(hwnd unsafe.Pointer, dark bool) {
	const dwmwaUseImmersiveDarkMode = 20
	var val uint32
	if dark {
		val = 1
	}
	_ = windows.DwmSetWindowAttribute(
		windows.HWND(hwnd),
		dwmwaUseImmersiveDarkMode,
		unsafe.Pointer(&val),
		uint32(unsafe.Sizeof(val)),
	)
}

func setupLogging() *os.File {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = os.TempDir()
	}
	logDir := filepath.Join(cacheDir, "AeroBound")
	_ = os.MkdirAll(logDir, 0o755)
	f, err := os.OpenFile(filepath.Join(logDir, "aerobound.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err == nil {
		log.SetOutput(f)
	}
	return f
}

func resolveExportDir() string {
	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Join(filepath.Dir(exe), "exports")
		if mkErr := os.MkdirAll(dir, 0o755); mkErr == nil {
			return dir
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return os.TempDir()
	}
	return filepath.Join(home, "Downloads", "AeroBound_Exports")
}

func main() {
	serveOnly := flag.Bool("serve", false, "run local HTTP server only without opening desktop window")
	listenAddr := flag.String("addr", "127.0.0.1:0", "HTTP listen address")
	debugMode := flag.Bool("debug", false, "enable WebView2 DevTools")
	flag.Parse()

	if !*serveOnly {
		logFile := setupLogging()
		if logFile != nil {
			defer logFile.Close()
		}
		setDPIAware()
	}

	exportDir := resolveExportDir()
	handler, err := server.NewHandler(exportDir)
	if err != nil {
		log.Fatalf("failed to init server handler: %v", err)
	}

	ln, err := net.Listen("tcp", *listenAddr)
	if err != nil {
		log.Fatalf("failed to bind local port: %v", err)
	}
	srv := &http.Server{Handler: handler}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("http server error: %v", err)
		}
	}()

	targetURL := (&url.URL{
		Scheme: "http",
		Host:   ln.Addr().String(),
		Path:   "/",
	}).String()

	if *serveOnly {
		fmt.Printf("AeroBound server listening at %s (exports: %s)\n", targetURL, exportDir)
		select {}
	}

	cfgDir, err := os.UserConfigDir()
	if err != nil {
		cfgDir = os.TempDir()
	}
	dataPath := filepath.Join(cfgDir, "AeroBound", "WebView2")

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     *debugMode,
		AutoFocus: true,
		DataPath:  dataPath,
		WindowOptions: webview2.WindowOptions{
			Title:  "AeroBound — 飞机总体设计约束分析与界限线图",
			Width:  1440,
			Height: 900,
			Center: true,
		},
	})
	if w == nil {
		log.Fatal("failed to initialize WebView2 runtime")
	}
	defer w.Destroy()

	setTitleBarTheme(w.Window(), false)
	w.SetSize(1440, 900, webview2.HintNone)
	w.SetSize(1024, 680, webview2.HintMin)
	w.Navigate(targetURL)
	w.Run()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
