package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var ole = syscall.NewLazyDLL("ole32.dll")
var dwm = syscall.NewLazyDLL("dwmapi.dll")

const appTitle = "SST Ξ NITOKIN — PCM 26 Race Modifier"
const wmExitResult = 0x8001
const wmToast = 0x8002
const wmDrag = 0x8003
const wmCoreEnded = 0x8004
const wmFailure = 0x8005

var desk struct {
	h, controller, web, env                uintptr
	url, data, errorText                   string
	height                                 int
	compact                                bool
	closing, coreEnded, started, pageReady bool
	loadingSince                           time.Time
	toast                                  chan string
	handlers                               []*comHandler
}

func wide(s string) *uint16  { p, _ := syscall.UTF16PtrFromString(s); return p }
func hrOK(r uintptr) bool    { return int32(r) >= 0 }
func hrErr(r uintptr) string { return fmt.Sprintf("0x%08X", uint32(r)) }

//go:uintptrescapes
func com(p uintptr, slot int, a ...uintptr) uintptr {
	if p == 0 {
		return 0x80004003
	}
	table := *(*uintptr)(unsafe.Pointer(p))
	fn := *(*uintptr)(unsafe.Pointer(table + uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	args := append([]uintptr{p}, a...)
	r, _, _ := syscall.SyscallN(fn, args...)
	runtime.KeepAlive(args)
	return r
}
func readCOMString(p uintptr, slot int) string {
	var s *uint16
	if !hrOK(com(p, slot, uintptr(unsafe.Pointer(&s)))) || s == nil {
		return ""
	}
	defer ole.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(s)))
	a := unsafe.Slice(s, 32768)
	n := 0
	for n < len(a) && a[n] != 0 {
		n++
	}
	return syscall.UTF16ToString(a[:n])
}

type guidBytes [16]byte
type comHandler struct {
	vt   *[4]uintptr
	iid  guidBytes
	refs atomic.Int32
	pin  runtime.Pinner
}

var unknownIID = guidBytes{0, 0, 0, 0, 0, 0, 0, 0, 0xc0, 0, 0, 0, 0, 0, 0, 0x46}

func newHandler(iid string, fn func(uintptr, uintptr) uintptr) uintptr {
	h := &comHandler{vt: new([4]uintptr)}
	h.refs.Store(1)
	r, _, _ := ole.NewProc("CLSIDFromString").Call(uintptr(unsafe.Pointer(wide("{"+iid+"}"))), uintptr(unsafe.Pointer(&h.iid)))
	if !hrOK(r) {
		panic("invalid COM IID")
	}
	h.vt[0] = syscall.NewCallback(func(this, riid, out uintptr) uintptr {
		if out == 0 {
			return 0x80004003
		}
		*(*uintptr)(unsafe.Pointer(out)) = 0
		if riid == 0 {
			return 0x80004002
		}
		v := *(*guidBytes)(unsafe.Pointer(riid))
		if v != unknownIID && v != h.iid {
			return 0x80004002
		}
		*(*uintptr)(unsafe.Pointer(out)) = this
		h.refs.Add(1)
		return 0
	})
	h.vt[1] = syscall.NewCallback(func(this uintptr) uintptr { return uintptr(h.refs.Add(1)) })
	h.vt[2] = syscall.NewCallback(func(this uintptr) uintptr { return uintptr(h.refs.Add(-1)) })
	h.vt[3] = syscall.NewCallback(func(this, a, b uintptr) uintptr { return fn(a, b) })
	h.pin.Pin(h)
	h.pin.Pin(h.vt)
	desk.handlers = append(desk.handlers, h)
	return uintptr(unsafe.Pointer(h))
}
func addEvent(slot int, iid string, fn func(uintptr, uintptr) uintptr) bool {
	var token int64
	return hrOK(com(desk.web, slot, newHandler(iid, fn), uintptr(unsafe.Pointer(&token))))
}
func errorBox(s string) {
	u("MessageBoxW", desk.h, uintptr(unsafe.Pointer(wide(s))), uintptr(unsafe.Pointer(wide(appTitle))), 0x10)
}
func failDesktop(s string) { desk.errorText = s; u("PostMessageW", desk.h, wmFailure, 0, 0) }
func toast(s string) {
	if desk.web != 0 && desk.pageReady {
		com(desk.web, 33, uintptr(unsafe.Pointer(wide(s))))
	} else {
		errorBox(s)
	}
}
func postToast(s string) {
	select {
	case desk.toast <- s:
		u("PostMessageW", desk.h, wmToast, 0, 0)
	default:
	}
}
func saveFile(name string, b []byte) error {
	p := filepath.Join(desk.data, name)
	if e := os.WriteFile(p+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(p+".tmp", p)
}

type windowPreferences struct {
	X       int  `json:"x"`
	Y       int  `json:"y"`
	Compact bool `json:"compact"`
	Top     bool `json:"top"`
}

func loadWindowPreferences() (windowPreferences, bool) {
	var prefs windowPreferences
	b, e := os.ReadFile(filepath.Join(desk.data, "window.json"))
	if e != nil || json.Unmarshal(b, &prefs) != nil || prefs.X < -100000 || prefs.X > 100000 || prefs.Y < -100000 || prefs.Y > 100000 {
		return windowPreferences{}, false
	}
	return prefs, true
}
func saveWindowPreferences() {
	if desk.h == 0 || u("IsIconic", desk.h) != 0 {
		return
	}
	var r rect
	if u("GetWindowRect", desk.h, uintptr(unsafe.Pointer(&r))) == 0 {
		return
	}
	style := u("GetWindowLongW", desk.h, uintptr(0xffffffec))
	prefs := windowPreferences{X: int(r.L), Y: int(r.T), Compact: desk.compact, Top: style&8 != 0}
	if b, e := json.Marshal(prefs); e == nil {
		_ = saveFile("window.json", b)
	}
}
func loadSettings() (string, string) {
	theme := "dark"
	if b, e := os.ReadFile(filepath.Join(desk.data, "theme.txt")); e == nil && strings.TrimSpace(string(b)) == "light" {
		theme = "light"
	}
	saved := "null"
	if b, e := os.ReadFile(filepath.Join(desk.data, "settings.json")); e == nil {
		var s distanceSettings
		if json.Unmarshal(b, &s) == nil && s.valid() {
			bb, _ := json.Marshal(s)
			saved = string(bb)
		}
	}
	return theme, saved
}
func exportCSV() {
	webMu.Lock()
	defer webMu.Unlock()
	if logPath == "" {
		postToast("Нет CSV для экспорта.")
		return
	}
	if logCSV != nil {
		logCSV.Flush()
		if e := logCSV.Error(); e != nil {
			postToast("Ошибка записи CSV: " + e.Error())
			return
		}
	}
	b, e := os.ReadFile(logPath)
	if e != nil {
		postToast("Не удалось прочитать CSV: " + e.Error())
		return
	}
	home, e := os.UserHomeDir()
	if e != nil {
		postToast(e.Error())
		return
	}
	dir := filepath.Join(home, "Documents", "PCM26 Race Modifier", "Exports")
	if e = os.MkdirAll(dir, 0700); e != nil {
		postToast(e.Error())
		return
	}
	name := strings.TrimSuffix(filepath.Base(logPath), ".csv") + "_" + time.Now().Format("150405.000") + ".csv"
	p := filepath.Join(dir, name)
	if e = os.WriteFile(p, b, 0600); e != nil {
		postToast(e.Error())
		return
	}
	postToast("CSV сохранён: " + p)
}
func deskMessage(s string) {
	switch s {
	case "drag":
		if u("GetAsyncKeyState", 1)&0x8000 != 0 {
			u("PostMessageW", desk.h, wmDrag, 0, 0)
		}
	case "close":
		requestDeskClose()
	case "theme:dark", "theme:light":
		if e := saveFile("theme.txt", []byte(s[6:])); e != nil {
			toast("Не удалось сохранить тему")
		}
	case "export":
		go exportCSV()
	default:
		if strings.HasPrefix(s, "layout:") {
			parts := strings.Split(s[7:], ":")
			if len(parts) != 2 || (parts[0] != "0" && parts[0] != "1") {
				return
			}
			n, e := strconv.Atoi(parts[1])
			if e == nil && n > 0 && n < 10000 {
				desk.pageReady = true
				u("KillTimer", desk.h, 1)
				changed := desk.compact != (parts[0] == "1")
				desk.compact = parts[0] == "1"
				desk.height = n
				resizeDesktop(false)
				if changed {
					saveWindowPreferences()
				}
			}
		} else if strings.HasPrefix(s, "settings:") && len(s) < 1024 {
			var d distanceSettings
			if json.Unmarshal([]byte(s[9:]), &d) == nil && d.valid() {
				b, _ := json.Marshal(d)
				if e := saveFile("settings.json", b); e != nil {
					toast("Не удалось сохранить настройки")
				}
			}
		}
	}
}
func requestDeskClose() {
	if desk.closing {
		return
	}
	saveWindowPreferences()
	desk.closing = true
	if desk.coreEnded || !desk.started {
		u("PostMessageW", desk.h, wmExitResult, 1, 0)
		return
	}
	go func() {
		webMu.Lock()
		e := cleanupWeb()
		if e == nil {
			closed = true
		}
		webMu.Unlock()
		if e != nil {
			postToast("Выход отменён: не удалось восстановить штатные значения. Закройте игру и повторите выход.")
			u("PostMessageW", desk.h, wmExitResult, 0, 0)
			return
		}
		u("PostMessageW", desk.h, wmExitResult, 1, 0)
	}()
}

type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}

func dpiForWindow() int {
	p := user.NewProc("GetDpiForWindow")
	if p.Find() == nil {
		d, _, _ := p.Call(desk.h)
		if d > 0 {
			return int(d)
		}
	}
	return 96
}
func resizeDesktop(center bool) {
	if desk.h == 0 || u("IsIconic", desk.h) != 0 {
		return
	}
	d := dpiForWindow()
	var info monitorInfo
	info.Size = uint32(unsafe.Sizeof(info))
	mon := u("MonitorFromWindow", desk.h, 2)
	if u("GetMonitorInfoW", mon, uintptr(unsafe.Pointer(&info))) == 0 {
		return
	}
	work := info.Work
	ww, wh := int(work.R-work.L), int(work.B-work.T)
	width := 560 * d / 96
	height := desk.height * d / 96
	if width > ww {
		width = ww
	}
	minHeight := 260 * d / 96
	if desk.compact {
		minHeight = 90 * d / 96
	}
	if height < minHeight {
		height = minHeight
	}
	if height > wh-12 {
		height = wh - 12
	}
	var r rect
	u("GetWindowRect", desk.h, uintptr(unsafe.Pointer(&r)))
	x, y := int(r.L), int(r.T)
	if center {
		x = int(work.L) + (ww-width)/2
		y = int(work.T) + (wh-height)/2
	}
	if x+width > int(work.R) {
		x = int(work.R) - width
	}
	if y+height > int(work.B) {
		y = int(work.B) - height
	}
	if x < int(work.L) {
		x = int(work.L)
	}
	if y < int(work.T) {
		y = int(work.T)
	}
	if x == int(r.L) && y == int(r.T) && width == int(r.R-r.L) && height == int(r.B-r.T) {
		return
	}
	u("SetWindowPos", desk.h, 0, uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0x14)
}
func updateBounds() {
	if desk.controller == 0 {
		return
	}
	var r rect
	u("GetClientRect", desk.h, uintptr(unsafe.Pointer(&r)))
	if r.R > 0 && r.B > 0 {
		com(desk.controller, 6, uintptr(unsafe.Pointer(&r)))
	}
}
func deskProc(h uintptr, m uint32, a, b uintptr) uintptr {
	switch m {
	case 0x0005:
		updateBounds()
		if a != 1 && desk.controller != 0 {
			com(desk.controller, 4, 1)
		}
		return 0
	case 0x0003:
		if desk.controller != 0 {
			com(desk.controller, 23)
		}
		return 0
	case 0x0232: // WM_EXITSIZEMOVE
		resizeDesktop(false)
		saveWindowPreferences()
		return 0
	case 0x02e0:
		resizeDesktop(false)
		updateBounds()
		return 0
	case 0x0010:
		requestDeskClose()
		return 0
	case 0x0002:
		u("PostQuitMessage", 0)
		return 0
	case 0x0113:
		if !desk.pageReady && time.Since(desk.loadingSince) > 25*time.Second {
			u("KillTimer", h, 1)
			failDesktop("WebView2 не завершил запуск. Проверьте установленный Evergreen Runtime.")
		}
		return 0
	case wmExitResult:
		if a == 0 {
			desk.closing = false
			return 0
		}
		if desk.controller != 0 {
			com(desk.controller, 24)
			com(desk.controller, 2)
			desk.controller = 0
		}
		if desk.web != 0 {
			com(desk.web, 2)
			desk.web = 0
		}
		if desk.env != 0 {
			com(desk.env, 2)
			desk.env = 0
		}
		u("DestroyWindow", h)
		return 0
	case wmToast:
		select {
		case s := <-desk.toast:
			toast(s)
		default:
		}
		return 0
	case wmDrag:
		if u("GetAsyncKeyState", 1)&0x8000 != 0 {
			u("ReleaseCapture")
			u("SendMessageW", h, 0xA1, 2, 0)
		}
		return 0
	case wmCoreEnded:
		desk.coreEnded = true
		if !desk.closing {
			toast("Ядро остановлено. Закройте модификатор и запустите снова.")
		}
		return 0
	case wmFailure:
		u("KillTimer", h, 1)
		errorBox(desk.errorText)
		requestDeskClose()
		return 0
	}
	return u("DefWindowProcW", h, uintptr(m), a, b)
}
func initWebController(result, ctrl uintptr) uintptr {
	if !hrOK(result) || ctrl == 0 {
		failDesktop("Не удалось создать WebView2: " + hrErr(result))
		return 0
	}
	if desk.closing {
		return 0
	}
	desk.controller = ctrl
	com(ctrl, 1)
	if !hrOK(com(ctrl, 25, uintptr(unsafe.Pointer(&desk.web)))) || desk.web == 0 {
		failDesktop("Не удалось получить WebView2.")
		return 0
	}
	var settings uintptr
	if !hrOK(com(desk.web, 3, uintptr(unsafe.Pointer(&settings)))) || settings == 0 {
		failDesktop("Не удалось получить настройки WebView2.")
		return 0
	}
	for _, slot := range []int{8, 10, 12, 14, 16, 18} {
		com(settings, slot, 0)
	}
	com(settings, 2)
	if !addEvent(7, "9ADBE429-F36D-432B-9DDC-F8881FBD76E3", func(_, args uintptr) uintptr {
		if readCOMString(args, 3) != desk.url {
			com(args, 8, 1)
		}
		return 0
	}) || !addEvent(23, "15E1C6A3-C72A-4DF3-91D7-D097FBEC6BFD", func(_, args uintptr) uintptr { com(args, 7, 2); return 0 }) || !addEvent(44, "D4C185FE-C81C-4989-97AF-2D3FA7AB5651", func(_, args uintptr) uintptr { com(args, 6, 1); return 0 }) || !addEvent(34, "57213F19-00E6-49FA-8E07-898EA01ECBD2", func(_, args uintptr) uintptr {
		if readCOMString(args, 3) == desk.url {
			deskMessage(readCOMString(args, 5))
		}
		return 0
	}) || !addEvent(25, "79E0AEA4-990B-42D9-AA1D-0FCC2E5BC7F1", func(_, args uintptr) uintptr {
		failDesktop("Ошибка процесса WebView2. Модификатор попытается восстановить значения.")
		return 0
	}) {
		failDesktop("Не удалось зарегистрировать события WebView2.")
		return 0
	}
	// All content is bundled and the existing HTTP server enforces same-origin CSP.
	theme, saved := loadSettings()
	q, _ := json.Marshal(theme)
	script := "window.__desktopTheme=" + string(q) + ";window.__desktopSettings=" + saved + ";window.__desktopCompact=" + strconv.FormatBool(desk.compact) + ";"
	cb := newHandler("B99369F3-9B11-47B5-BC6F-8E7895FCEA17", func(r, _ uintptr) uintptr {
		if !hrOK(r) {
			failDesktop("Не удалось инициализировать интерфейс: " + hrErr(r))
			return 0
		}
		if desk.closing {
			return 0
		}
		if !hrOK(com(desk.web, 5, uintptr(unsafe.Pointer(wide(desk.url))))) {
			failDesktop("Не удалось открыть локальный интерфейс.")
		}
		return 0
	})
	updateBounds()
	com(ctrl, 4, 1)
	if !hrOK(com(desk.web, 27, uintptr(unsafe.Pointer(wide(script))), cb)) {
		failDesktop("Не удалось загрузить настройки интерфейса.")
	}
	return 0
}
func main() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// A second copy must never patch the same process simultaneously.
	mutex, _, last := kernel.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(wide("Local\\SST-NITOKIN-PCM26-RaceModifier-v13"))))
	if mutex == 0 || last == syscall.Errno(183) {
		errorBox("Модификатор уже запущен.")
		return
	}
	defer k("CloseHandle", mutex)
	dpi := user.NewProc("SetProcessDpiAwarenessContext")
	if dpi.Find() == nil {
		dpi.Call(^uintptr(3))
	}
	exe, e := os.Executable()
	if e != nil {
		errorBox(e.Error())
		return
	}
	f, e := os.Open(exe)
	if e != nil {
		errorBox(e.Error())
		return
	}
	st, e := f.Stat()
	if e != nil {
		f.Close()
		errorBox(e.Error())
		return
	}
	payload, e := readLoader(f, st.Size())
	f.Close()
	if e != nil {
		errorBox("EXE не упакован. Запустите BUILD_WINDOWS.bat из архива проекта.")
		return
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		errorBox("LOCALAPPDATA недоступна.")
		return
	}
	desk.data = filepath.Join(local, "SST-NITOKIN", "PCM26-RaceModifier")
	if e = os.MkdirAll(desk.data, 0700); e != nil {
		errorBox(e.Error())
		return
	}
	dir, e := os.MkdirTemp(desk.data, "wv2-loader-")
	if e != nil {
		errorBox(e.Error())
		return
	}
	defer os.RemoveAll(dir)
	loaderPath := filepath.Join(dir, "WebView2Loader.dll")
	if e = os.WriteFile(loaderPath, payload, 0600); e != nil {
		errorBox(e.Error())
		return
	}
	dll, e := syscall.LoadDLL(loaderPath)
	if e != nil {
		errorBox("Не удалось загрузить WebView2Loader: " + e.Error())
		return
	}
	defer dll.Release()
	create, e := dll.FindProc("CreateCoreWebView2EnvironmentWithOptions")
	if e != nil {
		errorBox(e.Error())
		return
	}
	r, _, _ := ole.NewProc("CoInitializeEx").Call(0, 2)
	if !hrOK(r) {
		errorBox("COM: " + hrErr(r))
		return
	}
	defer ole.NewProc("CoUninitialize").Call()
	desk.height = 510
	prefs, hasPrefs := loadWindowPreferences()
	x, y := 100, 100
	if hasPrefs {
		x, y = prefs.X, prefs.Y
		desk.compact = prefs.Compact
		if desk.compact {
			desk.height = 108
		}
	}
	desk.toast = make(chan string, 16)
	instance := k("GetModuleHandleW", 0)
	cls := wide("PCM26RaceModifierNative13")
	icon := u("LoadIconW", instance, 1)
	if icon == 0 {
		icon = u("LoadIconW", 0, 32512)
	}
	brush := g("CreateSolidBrush", rgb(0x101622))
	defer g("DeleteObject", brush)
	wc := wc{Size: uint32(unsafe.Sizeof(wc{})), Proc: syscall.NewCallback(deskProc), Instance: instance, Icon: icon, Small: icon, Cursor: u("LoadCursorW", 0, 32512), Brush: brush, Class: uintptr(unsafe.Pointer(cls))}
	if u("RegisterClassExW", uintptr(unsafe.Pointer(&wc))) == 0 {
		errorBox("Не удалось создать класс окна.")
		return
	}
	desk.h = u("CreateWindowExW", 0x40000, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(wide(appTitle))), 0x820a0000, uintptr(x), uintptr(y), 560, uintptr(desk.height), 0, 0, instance, 0)
	if desk.h == 0 {
		errorBox("Не удалось создать окно.")
		return
	}
	pref := int32(2)
	dwm.NewProc("DwmSetWindowAttribute").Call(desk.h, 33, uintptr(unsafe.Pointer(&pref)), 4)
	resizeDesktop(!hasPrefs)
	if hasPrefs && prefs.Top {
		if u("SetWindowPos", desk.h, ^uintptr(0), 0, 0, 0, 0, 0x13) != 0 {
			top = true
		}
	}
	started := make(chan string, 1)
	done := make(chan struct{})
	desk.started = true
	go func() { runWeb(desk.h, started); close(done); u("PostMessageW", desk.h, wmCoreEnded, 0, 0) }()
	select {
	case desk.url = <-started:
	case <-done:
		errorBox("Ядро не запустилось.")
		u("DestroyWindow", desk.h)
		return
	case <-time.After(5 * time.Second):
		errorBox("Ядро не ответило.")
		u("DestroyWindow", desk.h)
		return
	}
	desk.loadingSince = time.Now()
	u("ShowWindow", desk.h, 5)
	u("SetTimer", desk.h, 1, 1000, 0)
	handler := newHandler("4E8A3389-C9D8-4BD2-B6B5-124FEE6CC14D", func(result, env uintptr) uintptr {
		if !hrOK(result) || env == 0 {
			failDesktop("Не удалось запустить WebView2: " + hrErr(result) + ". Установите Microsoft Edge WebView2 Evergreen Runtime x64.")
			return 0
		}
		if desk.closing {
			return 0
		}
		desk.env = env
		com(env, 1)
		if !hrOK(com(env, 3, desk.h, newHandler("6C4819F3-C9B7-4260-8127-C9F5BDE7F68C", initWebController))) {
			failDesktop("Не удалось начать создание WebView2.")
		}
		return 0
	})
	r, _, _ = create.Call(0, uintptr(unsafe.Pointer(wide(filepath.Join(desk.data, "WebView2")))), 0, handler)
	if !hrOK(r) {
		failDesktop("Не удалось запустить WebView2: " + hrErr(r) + ". Установите Microsoft Edge WebView2 Evergreen Runtime x64.")
	}
	var m msg
	for {
		r := u("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		u("TranslateMessage", uintptr(unsafe.Pointer(&m)))
		u("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
	select {
	case <-done:
	case <-time.After(4 * time.Second):
	}
	// COM handlers are pinned for process lifetime; WebView2 may release asynchronously.
}
