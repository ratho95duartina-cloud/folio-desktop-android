//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
)

const iconID = 2 // RT_GROUP_ICON ID assigned by rsrc after manifest (ID 1)

func appDataDir(subdir string) string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "Folio", subdir)
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func showError(title, msg string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	msgBox := user32.NewProc("MessageBoxW")
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(msg)
	const mbIconError = 0x10
	_, _, _ = msgBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconError)
}

func findChromiumBrowser() string {
	programFiles := os.Getenv("ProgramFiles")
	programFilesX86 := os.Getenv("ProgramFiles(x86)")
	localAppData := os.Getenv("LOCALAPPDATA")

	candidates := []string{
		filepath.Join(programFilesX86, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(programFiles, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(programFiles, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(programFilesX86, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(localAppData, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(programFiles, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
		filepath.Join(localAppData, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
	}

	for _, p := range candidates {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

func launchFallbackBrowser(url string, wait bool) error {
	if browser := findChromiumBrowser(); browser != "" {
		profile := appDataDir("Profile")
		cmd := exec.Command(browser,
			"--app="+url,
			"--user-data-dir="+profile,
			"--window-size=1280,820",
			"--no-first-run",
			"--no-default-browser-check",
		)
		if wait {
			return cmd.Run()
		}
		return cmd.Start()
	}

	// Last resort: open in the system's default browser.
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	if err := cmd.Start(); err != nil {
		return err
	}
	if wait {
		// Keep the server alive if we had to use the default browser.
		select {}
	}
	return nil
}

func main() {
	debug := os.Getenv("FOLIO_DEBUG") == "1"
	for _, arg := range os.Args[1:] {
		if arg == "--debug" {
			debug = true
		}
	}

	url, srv, reuseExisting, err := startServer()
	if err != nil {
		showError("Folio", fmt.Sprintf("Failed to start local server:\n%v", err))
		os.Exit(1)
	}
	defer func() {
		if srv != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = srv.Shutdown(ctx)
		}
	}()

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     debug,
		DataPath:  appDataDir("WebView2"),
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  "Folio",
			Width:  1280,
			Height: 820,
			IconId: iconID,
			Center: true,
		},
	})
	if w != nil {
		defer w.Destroy()
		w.SetSize(720, 480, webview2.HintMin)
		w.Navigate(url)
		w.Run()
		return
	}

	// Fallback if WebView2 Runtime is unavailable on this Windows machine.
	if err := launchFallbackBrowser(url, !reuseExisting); err != nil {
		showError("Folio", fmt.Sprintf("Could not open WebView2 or a browser:\n%v", err))
		os.Exit(1)
	}
}
