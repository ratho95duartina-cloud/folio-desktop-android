//go:build windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows/registry"
)

const (
	iconID        = 2 // RT_GROUP_ICON ID assigned by rsrc after manifest (ID 1)
	progIDPrefix  = "Folio.Reader"
	defaultWidth  = 1280
	defaultHeight = 820
)

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type windowState struct {
	X      int32 `json:"x"`
	Y      int32 `json:"y"`
	Width  int32 `json:"width"`
	Height int32 `json:"height"`
}

var (
	user32                = syscall.NewLazyDLL("user32.dll")
	procGetWindowRect     = user32.NewProc("GetWindowRect")
	procSetWindowPos      = user32.NewProc("SetWindowPos")
	procIsWindow          = user32.NewProc("IsWindow")
	procGetSystemMetrics  = user32.NewProc("GetSystemMetrics")
	procMessageBoxW       = user32.NewProc("MessageBoxW")
	procSetForegroundWnd  = user32.NewProc("SetForegroundWindow")
	associatedExtensions  = []string{".pdf", ".epub", ".txt", ".md"}
)

const (
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010
	smCxVirtual   = 78
	smCyVirtual   = 79
	smXVirtual    = 76
	smYVirtual    = 77
)

func appDataRoot() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "Folio")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func appDataDir(subdir string) string {
	dir := filepath.Join(appDataRoot(), subdir)
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func windowStatePath() string {
	return filepath.Join(appDataRoot(), "window.json")
}

func loadWindowState() (windowState, bool) {
	var st windowState
	data, err := os.ReadFile(windowStatePath())
	if err != nil {
		return st, false
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return st, false
	}
	if st.Width < 720 || st.Height < 480 {
		return st, false
	}
	vx, _, _ := procGetSystemMetrics.Call(smXVirtual)
	vy, _, _ := procGetSystemMetrics.Call(smYVirtual)
	vw, _, _ := procGetSystemMetrics.Call(smCxVirtual)
	vh, _, _ := procGetSystemMetrics.Call(smCyVirtual)
	if vw > 0 && vh > 0 {
		if st.X < int32(vx)-200 || st.X > int32(vx)+int32(vw)-100 || st.Y < int32(vy)-50 || st.Y > int32(vy)+int32(vh)-100 {
			return st, false
		}
	}
	return st, true
}

func saveWindowState(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	var r winRect
	ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	if ok == 0 {
		return
	}
	w := r.Right - r.Left
	h := r.Bottom - r.Top
	if w < 720 || h < 480 {
		return
	}
	data, err := json.Marshal(windowState{X: r.Left, Y: r.Top, Width: w, Height: h})
	if err != nil {
		return
	}
	_ = os.WriteFile(windowStatePath(), data, 0o644)
}

func restoreWindowState(hwnd uintptr) {
	st, ok := loadWindowState()
	if !ok || hwnd == 0 {
		return
	}
	_, _, _ = procSetWindowPos.Call(
		hwnd, 0,
		uintptr(st.X), uintptr(st.Y), uintptr(st.Width), uintptr(st.Height),
		swpNoZOrder|swpNoActivate,
	)
}

func showMessage(title, msg string, flags uintptr) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(msg)
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), flags)
}

func showError(title, msg string) {
	showMessage(title, msg, 0x10)
}

func registerFileAssociations() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, _ = filepath.Abs(exe)
	cmd := fmt.Sprintf(`"%s" "%%1"`, exe)
	icon := fmt.Sprintf(`"%s",0`, exe)

	for _, ext := range associatedExtensions {
		progID := progIDPrefix + strings.ToUpper(ext)
		k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+progID, registry.SET_VALUE)
		if err != nil {
			return err
		}
		_ = k.SetStringValue("", fmt.Sprintf("Folio Document (%s)", strings.ToUpper(ext)))
		_ = k.Close()

		ik, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+progID+`\DefaultIcon`, registry.SET_VALUE)
		if err == nil {
			_ = ik.SetStringValue("", icon)
			_ = ik.Close()
		}

		ck, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+progID+`\shell\open\command`, registry.SET_VALUE)
		if err != nil {
			return err
		}
		_ = ck.SetStringValue("", cmd)
		_ = ck.Close()

		ek, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+ext+`\OpenWithProgids`, registry.SET_VALUE)
		if err == nil {
			_ = ek.SetStringValue(progID, "")
			_ = ek.Close()
		}
	}
	return nil
}

func unregisterFileAssociations() error {
	for _, ext := range associatedExtensions {
		progID := progIDPrefix + strings.ToUpper(ext)
		if ek, err := registry.OpenKey(registry.CURRENT_USER, `Software\Classes\`+ext+`\OpenWithProgids`, registry.SET_VALUE); err == nil {
			_ = ek.DeleteValue(progID)
			_ = ek.Close()
		}
		_ = registry.DeleteKey(registry.CURRENT_USER, `Software\Classes\`+progID+`\shell\open\command`)
		_ = registry.DeleteKey(registry.CURRENT_USER, `Software\Classes\`+progID+`\shell\open`)
		_ = registry.DeleteKey(registry.CURRENT_USER, `Software\Classes\`+progID+`\shell`)
		_ = registry.DeleteKey(registry.CURRENT_USER, `Software\Classes\`+progID+`\DefaultIcon`)
		_ = registry.DeleteKey(registry.CURRENT_USER, `Software\Classes\`+progID)
	}
	return nil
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
			fmt.Sprintf("--window-size=%d,%d", defaultWidth, defaultHeight),
			"--no-first-run",
			"--no-default-browser-check",
		)
		if wait {
			return cmd.Run()
		}
		return cmd.Start()
	}

	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	if err := cmd.Start(); err != nil {
		return err
	}
	if wait {
		select {}
	}
	return nil
}

func main() {
	debug := os.Getenv("FOLIO_DEBUG") == "1"
	var fileArgs []string

	for _, arg := range os.Args[1:] {
		switch arg {
		case "--debug":
			debug = true
		case "--register-files":
			if err := registerFileAssociations(); err != nil {
				showError("Folio", fmt.Sprintf("Falha ao associar arquivos:\n%v", err))
				os.Exit(1)
			}
			showMessage("Folio", "Associações de arquivos registradas (.pdf, .epub, .txt, .md).", 0x40)
			return
		case "--unregister-files":
			if err := unregisterFileAssociations(); err != nil {
				showError("Folio", fmt.Sprintf("Falha ao remover associações:\n%v", err))
				os.Exit(1)
			}
			showMessage("Folio", "Associações de arquivos removidas.", 0x40)
			return
		default:
			if !strings.HasPrefix(arg, "-") {
				fileArgs = append(fileArgs, arg)
			}
		}
	}

	url, srv, inbox, reuseExisting, err := startServer(fileArgs)
	if err != nil {
		showError("Folio", fmt.Sprintf("Failed to start local server:\n%v", err))
		os.Exit(1)
	}
	if reuseExisting {
		return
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
			Width:  defaultWidth,
			Height: defaultHeight,
			IconId: iconID,
			Center: true,
		},
	})
	if w != nil {
		defer w.Destroy()
		hwnd := uintptr(w.Window())
		w.SetSize(720, 480, webview2.HintMin)
		restoreWindowState(hwnd)

		// Save window size/position periodically while open.
		stopSave := make(chan struct{})
		go func() {
			t := time.NewTicker(3 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-stopSave:
					return
				case <-t.C:
					alive, _, _ := procIsWindow.Call(hwnd)
					if alive != 0 {
						saveWindowState(hwnd)
					}
				}
			}
		}()

		// Notify running WebView when another instance forwards files via IPC.
		if inbox != nil {
			inbox.onNotify = func() {
				w.Dispatch(func() {
					_, _, _ = procSetForegroundWnd.Call(hwnd)
					w.Eval("window.folio && window.folio.checkDesktopInbox && window.folio.checkDesktopInbox();")
				})
			}
		}

		w.Navigate(url)
		w.Run()
		close(stopSave)
		saveWindowState(hwnd)
		return
	}

	if err := launchFallbackBrowser(url, true); err != nil {
		showError("Folio", fmt.Sprintf("Could not open WebView2 or a browser:\n%v", err))
		os.Exit(1)
	}
}
