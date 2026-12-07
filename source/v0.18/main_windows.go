package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")

//go:uintptrescapes
func u(n string, a ...uintptr) uintptr { r, _, _ := user.NewProc(n).Call(a...); return r }

//go:uintptrescapes
func k(n string, a ...uintptr) uintptr { r, _, _ := kernel.NewProc(n).Call(a...); return r }

//go:uintptrescapes
func ke(n string, a ...uintptr) (uintptr, error) {
	r, _, e := kernel.NewProc(n).Call(a...)
	return r, e
}
func snapshot(flags, pid uintptr) (uintptr, error) {
	for i := 0; i < 4; i++ {
		h, e := ke("CreateToolhelp32Snapshot", flags, pid)
		if h != ^uintptr(0) && h != 0 {
			return h, nil
		}
		if e != syscall.Errno(24) || i == 3 {
			return 0, e
		}
		time.Sleep(10 * time.Millisecond)
	}
	return 0, fmt.Errorf("snapshot unavailable")
}

//go:uintptrescapes
func g(n string, a ...uintptr) uintptr { r, _, _ := gdi.NewProc(n).Call(a...); return r }

var ring [128]*uint16
var ri int

func w(s string) uintptr {
	p, _ := syscall.UTF16PtrFromString(s)
	ring[ri%len(ring)] = p
	ri++
	return uintptr(unsafe.Pointer(p))
}

func rgb(c uint32) uintptr { return uintptr((c&255)<<16 | c&0xff00 | c>>16&255) }

type procEntry struct {
	Size, Usage, PID        uint32
	Heap                    uintptr
	Module, Threads, Parent uint32
	Pri                     int32
	Flags                   uint32
	Exe                     [260]uint16
}
type modEntry struct {
	Size, Module, PID, Global, Process uint32
	Base                               uintptr
	BaseSize                           uint32
	Handle                             uintptr
	Name                               [256]uint16
	Path                               [260]uint16
}
type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }
type msg struct {
	H       uintptr
	M       uint32
	W, L    uintptr
	Time    uint32
	P       point
	Private uint32
}
type wc struct {
	Size, Style                                       uint32
	Proc                                              uintptr
	ClsExtra, WndExtra                                int32
	Instance, Icon, Cursor, Brush, Menu, Class, Small uintptr
}
type drawItem struct {
	Type, ID, ItemID, Action, State uint32
	H, DC                           uintptr
	R                               rect
	Data                            uintptr
}
type proc struct {
	pid     uint32
	base, h uintptr
	path    string
	hash    string
	profile *profile
}

func (m *proc) alive() bool { return m != nil && m.h != 0 && k("WaitForSingleObject", m.h, 0) == 0x102 }
func (m *proc) close() {
	if m != nil && m.h != 0 {
		k("CloseHandle", m.h)
		m.h = 0
	}
}
func (m *proc) read(a uintptr, n int) ([]byte, error) {
	b := make([]byte, n)
	var got uintptr
	if !m.alive() || k("ReadProcessMemory", m.h, a, uintptr(unsafe.Pointer(&b[0])), uintptr(n), uintptr(unsafe.Pointer(&got))) == 0 || got != uintptr(n) {
		return nil, fmt.Errorf("Память недоступна (%X)", a)
	}
	return b, nil
}
func (m *proc) writeCode(a uintptr, v byte) error { return m.writeCodeBytes(a, []byte{v}) }
func (m *proc) writeCodeBytes(a uintptr, b []byte) error {
	if e := validateCodeWriteSize(len(b)); e != nil {
		return e
	}
	n := uintptr(len(b))
	if !m.alive() {
		return fmt.Errorf("Игра завершена")
	}
	var old, unused uint32
	var wrote uintptr
	if k("VirtualProtectEx", m.h, a, n, 0x40, uintptr(unsafe.Pointer(&old))) == 0 {
		return fmt.Errorf("Не удалось изменить защиту страницы")
	}
	ok := k("WriteProcessMemory", m.h, a, uintptr(unsafe.Pointer(&b[0])), n, uintptr(unsafe.Pointer(&wrote)))
	flush := k("FlushInstructionCache", m.h, a, n)
	rest := k("VirtualProtectEx", m.h, a, n, uintptr(old), uintptr(unsafe.Pointer(&unused)))
	if ok == 0 || wrote != n || flush == 0 || rest == 0 {
		return fmt.Errorf("Ошибка записи / защиты. Проверьте состояние, при необходимости перезапустите игру")
	}
	return nil
}
func discover() (*proc, error) {
	h, err := snapshot(2, 0)
	if err != nil {
		return nil, fmt.Errorf("Список процессов недоступен: %v", err)
	}
	defer k("CloseHandle", h)
	var e procEntry
	e.Size = uint32(unsafe.Sizeof(e))
	var found []*proc
	var candidates []string
	var failures []string
	ok, firstErr := ke("Process32FirstW", h, uintptr(unsafe.Pointer(&e)))
	if ok == 0 {
		return nil, fmt.Errorf("Process32FirstW: %v", firstErr)
	}
	for ok != 0 {
		name := syscall.UTF16ToString(e.Exe[:])
		if isGameCandidate(name) {
			candidates = append(candidates, fmt.Sprintf("%s (%d)", name, e.PID))
			hmod, er := snapshot(0x18, uintptr(e.PID))
			if er != nil {
				failures = append(failures, fmt.Sprintf("PID %d: %v", e.PID, er))
			} else {
				var me modEntry
				me.Size = uint32(unsafe.Sizeof(me))
				x, meErr := ke("Module32FirstW", hmod, uintptr(unsafe.Pointer(&me)))
				if x == 0 {
					failures = append(failures, fmt.Sprintf("PID %d: %v", e.PID, meErr))
				}
				for x != 0 {
					if strings.EqualFold(syscall.UTF16ToString(me.Name[:]), "GameCyclingDLL_Master.dll") {
						found = append(found, &proc{pid: e.PID, base: me.Base, path: syscall.UTF16ToString(me.Path[:])})
						break
					}
					x, meErr = ke("Module32NextW", hmod, uintptr(unsafe.Pointer(&me)))
					if x == 0 && meErr != syscall.Errno(18) {
						failures = append(failures, fmt.Sprintf("PID %d: %v", e.PID, meErr))
					}
				}
				k("CloseHandle", hmod)
			}
		}
		ok, firstErr = ke("Process32NextW", h, uintptr(unsafe.Pointer(&e)))
	}
	if firstErr != syscall.Errno(18) {
		return nil, fmt.Errorf("Перечисление процессов: %v", firstErr)
	}
	if len(found) > 1 {
		return nil, fmt.Errorf("Найдено %d процессов с DLL. Оставьте одну игру", len(found))
	}
	if len(found) == 0 {
		if len(candidates) == 0 {
			return nil, fmt.Errorf("Процесс PCM*.exe не найден")
		}
		if len(failures) > 0 {
			return nil, fmt.Errorf("PCM найден, ошибка доступа к DLL: %s", failures[0])
		}
		return nil, fmt.Errorf("PCM найден (%d), ожидание GameCyclingDLL_Master.dll", len(candidates))
	}

	m := found[0]
	st, err := os.Stat(m.path)
	if err != nil || st.Size() > 32<<20 {
		return nil, fmt.Errorf("DLL недоступна")
	}
	b, err := os.ReadFile(m.path)
	if err != nil {
		return nil, err
	}
	m.hash = fmt.Sprintf("%x", sha256.Sum256(b))
	m.profile = profileForHash(m.hash)
	if m.profile == nil {
		return nil, fmt.Errorf("Неизвестная DLL: %s…", m.hash[:12])
	}
	m.h, err = ke("OpenProcess", 0x100410, 0, uintptr(m.pid))
	if m.h == 0 {
		return nil, fmt.Errorf("OpenProcess: %v. Проверьте права запуска", err)
	}
	if err = m.profile.verifyPair(m, m.base, stock); err != nil {
		m.close()
		return nil, err
	}
	return m, nil
}
func (m *proc) pointer(a uintptr) (uintptr, error) {
	b, e := m.read(a, 8)
	if e != nil {
		return 0, e
	}
	v := uintptr(binary.LittleEndian.Uint64(b))
	if v < 0x10000 || v >= 0x800000000000 {
		return 0, fmt.Errorf("Гонка ещё не загружена")
	}
	return v, nil
}
func (m *proc) i32(a uintptr) (uint32, error) {
	b, e := m.read(a, 4)
	if e != nil {
		return 0, e
	}
	return binary.LittleEndian.Uint32(b), nil
}

type context struct {
	root, gm, client, server, mgr uintptr
	mode                          string
}

func (m *proc) race() (c context, e error) {
	if c.root, e = m.pointer(m.base + m.profile.rootRVA); e != nil {
		return
	}
	if c.gm, e = m.pointer(c.root + 0xb08); e != nil {
		return
	}
	vt, err := m.pointer(c.gm)
	if err != nil {
		return c, err
	}
	switch vt - m.base {
	case m.profile.cyclistVT:
		c.mode = "Pro Cyclist"
		v, err := m.i32(c.gm + 0xe78)
		if err != nil || v != 2 {
			return c, fmt.Errorf("Ожидание карьеры гонщика")
		}
	case m.profile.teamVT:
		c.mode = "Карьера за команду"
		v, err := m.i32(c.gm + 0xe78)
		if err != nil || v != 1 {
			return c, fmt.Errorf("Ожидание карьеры команды")
		}
	case m.profile.quickVT:
		c.mode = "Быстрая гонка"
	default:
		return c, fmt.Errorf("Неподдерживаемый режим")
	}
	if c.client, e = m.pointer(c.root + 0xb18); e != nil {
		return
	}
	if c.server, e = m.pointer(c.root + 0xb10); e != nil {
		return
	}
	if c.mgr, e = m.pointer(c.server + 0x710); e != nil {
		return
	}
	vt, e = m.pointer(c.mgr)
	if e != nil {
		return
	}
	if vt != m.base+m.profile.roadVT {
		return c, fmt.Errorf("Требуется шоссейная 3D-гонка (не ITT / TTT)")
	}
	n, e := m.i32(c.mgr + 0x5168)
	if e != nil || n == 0 || n > 200 {
		return c, fmt.Errorf("Участники ещё не загружены")
	}
	return c, nil
}

var hwnd, instance, background, normal, bold, large uintptr
var stat, modeLabel, curLabel, detail, status, applyBtn, restoreBtn, themeBtn, topBtn uintptr
var choices [3]uintptr
var minusBtn, plusBtn, baseEdit, targetEdit, calcBtn, distanceLabel uintptr
var calibratedBaseline float64
var diagLabel, diagStatus, logBtn, markBtn uintptr
var logFile *os.File
var logCSV *csv.Writer
var logPath string
var logStart time.Time
var logCount int
var logOwner context
var logSession *proc
var logID int32
var logHaveID bool
var logLastSample time.Time
var buttons []uintptr
var labels []uintptr
var dark = true
var top = false
var session *proc
var selected = byte(10)
var active = stock
var activeCoefficients = stockCoefficients()
var activeFull bool
var owner context
var ready bool
var uncertain bool
var current context
var samples int
var last context

func bg() uint32 {
	if dark {
		return 0x0f141e
	}
	return 0xf1f5f9
}
func fg() uint32 {
	if dark {
		return 0xe2e8f0
	}
	return 0x172033
}
func secondary() uint32 {
	if dark {
		return 0x94a3b8
	}
	return 0x475569
}
func panel() uint32 {
	if dark {
		return 0x1c2536
	}
	return 0xffffff
}
func label(s string, x, y, width, height int, font uintptr) uintptr {
	h := u("CreateWindowExW", 0, w("STATIC"), w(s), 0x50000000, uintptr(x), uintptr(y), uintptr(width), uintptr(height), hwnd, 0, instance, 0)
	u("SendMessageW", h, 0x30, font, 1)
	labels = append(labels, h)
	return h
}
func btn(s string, x, y, width, height, id int) uintptr {
	h := u("CreateWindowExW", 0, w("BUTTON"), w(s), 0x5001000b, uintptr(x), uintptr(y), uintptr(width), uintptr(height), hwnd, uintptr(id), instance, 0)
	u("SendMessageW", h, 0x30, normal, 1)
	buttons = append(buttons, h)
	return h
}
func edit(x, y, width, height, id int) uintptr {
	h := u("CreateWindowExW", 0x200, w("EDIT"), w(""), 0x50010080, uintptr(x), uintptr(y), uintptr(width), uintptr(height), hwnd, uintptr(id), instance, 0)
	u("SendMessageW", h, 0x30, normal, 1)
	u("SendMessageW", h, 0xc5, 12, 0)
	return h
}
func inputText(h uintptr) string {
	var buf [32]uint16
	u("GetWindowTextW", h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:])
}
func calculateDistance() {
	b, e := parseKM(inputText(baseEdit))
	if e != nil {
		set(status, "Штатный порог: "+e.Error())
		return
	}
	d, e := parseKM(inputText(targetEdit))
	if e != nil {
		set(status, "Желаемый порог: "+e.Error())
		return
	}
	n, e := coefficientForKM(b, d)
	if e != nil {
		set(status, e.Error())
		return
	}
	calibratedBaseline = b
	selected = n
	set(status, fmt.Sprintf("Выбрано %.1f км по калибровке; точность зависит от этапа.", estimatedKM(b, n)))
	update()
}
func set(h uintptr, s string) {
	if webMode {
		if h != 0 {
			uiText[h] = s
		}
		return
	}
	u("SetWindowTextW", h, w(s))
}
func enable(h uintptr, v bool) {
	if webMode {
		return
	}
	a := uintptr(0)
	if v {
		a = 1
	}
	u("EnableWindow", h, a)
}
func update() {
	enable(logBtn, logFile != nil || ready && session != nil)
	enable(markBtn, logFile != nil)
	enable(applyBtn, ready && !uncertain && active == stock && selected != stock)
	adjustable := active == stock && !uncertain
	enable(minusBtn, adjustable && selected > stock)
	enable(plusBtn, adjustable && selected < maxValue)
	enable(calcBtn, adjustable)
	enable(baseEdit, adjustable)
	enable(targetEdit, adjustable)
	if calibratedBaseline > 0 {
		set(distanceLabel, fmt.Sprintf("×%.2f · ориентир %.1f км (штатно %.1f км)", float64(selected)/6, estimatedKM(calibratedBaseline, selected), calibratedBaseline))
	} else {
		set(distanceLabel, fmt.Sprintf("×%.2f · для расчёта км укажите штатный порог", float64(selected)/6))
	}
	enable(restoreBtn, session != nil && (active != stock || uncertain))
	for _, h := range choices {
		enable(h, active == stock && !uncertain)
		if !webMode {
			u("InvalidateRect", h, 0, 1)
		}
	}
	if session == nil {
		set(curLabel, fmt.Sprintf("Штатно: 6/2 · Выбрано: %d · Память: —", selected))
	} else {
		sim, alt, err := session.profile.simulation().observedAdaptive(session, session.base, activeCoefficients)
		simText, simAlt := "—", "—"
		if err == nil {
			simText = strconv.Itoa(int(sim))
			simAlt = strconv.Itoa(int(alt))
		}
		cliText, cliAlt := "—", "—"
		if b, e := session.read(session.base+session.profile.guardRVA, len(session.profile.guard)); e == nil && session.profile.guardMatchesMixed(b, b[patchOffset], b[altUIOffset]) {
			cliText = strconv.Itoa(int(b[patchOffset]))
			cliAlt = strconv.Itoa(int(b[altUIOffset]))
		}
		set(curLabel, fmt.Sprintf("UI/сим.: %s/%s · Альт.: %s/%s · Выбрано: %d", cliText, simText, cliAlt, simAlt, selected))
	}
	if activeFull && !uncertain {
		set(curLabel, "Вся дистанция: прямой допуск UI / симуляции")
	}
	if uncertain {
		set(curLabel, "Состояние записи неизвестно — восстановите или перезапустите игру")
	}
}
func restore() error {
	if session == nil || !session.alive() {
		active = stock
		activeCoefficients = stockCoefficients()
		activeFull = false
		uncertain = false
		return nil
	}
	if active == stock && !uncertain {
		return nil
	}
	if activeFull {
		if e := session.profile.changeFull(session, session.base, false); e != nil {
			return e
		}
	} else if e := session.profile.restoreCoefficients(session, session.base, activeCoefficients); e != nil {
		return e
	}
	active = stock
	activeCoefficients = stockCoefficients()
	activeFull = false
	uncertain = false
	return nil
}
func poll() {
	if session != nil && !session.alive() {
		session.close()
		session = nil
		active = stock
		activeCoefficients = stockCoefficients()
		activeFull = false
		uncertain = false
		ready = false
		samples = 0
		set(status, "Игра завершена. Патч больше не действует.")
	}
	if session == nil {
		m, e := discover()
		if e != nil {
			if strings.HasPrefix(e.Error(), "Неизвестная DLL:") {
				set(stat, "Игра найдена · несовместимая DLL")
			} else {
				set(stat, "Подключение: ожидание игры / DLL")
			}
			set(modeLabel, "Режим: —")
			set(status, e.Error())
			update()
			return
		}
		session = m
		set(stat, fmt.Sprintf("Подключено · PID %d · %s", m.pid, m.profile.name))
		set(status, "DLL проверена. Запустите одиночную шоссейную гонку.")
	}
	c, e := session.race()
	if e != nil {
		ready = false
		samples = 0
		set(modeLabel, e.Error())
	} else {
		if c == last {
			samples++
		} else {
			samples = 1
		}
		last = c
		current = c
		ready = samples >= 2
		set(modeLabel, "Режим: "+c.mode+" · шоссе")
	}
	if active != stock || uncertain {
		if !ready || current != owner {
			if e = restore(); e != nil {
				uncertain = true
				set(status, "Не удалось восстановить: "+e.Error())
			} else {
				set(status, "Контекст гонки изменился. Штатное значение восстановлено.")
			}
		} else if e = verifyActive(); e != nil {
			uncertain = true
			set(status, "Проверка памяти не пройдена. Остановите игру и восстановите.")
		}
	}
	update()
}
func apply() {
	if !ready || session == nil || active != stock || uncertain || selected == stock {
		return
	}
	expectedSession, expectedContext := session, current
	if !webMode && u("MessageBoxW", hwnd, w("Только одиночная шоссейная гонка. Поставьте гонку на паузу. Патч экспериментальный: меняет проверку дистанции в интерфейсе и симуляции для всех гонщиков. Другие условия сохраняются. Подтвердить?"), w("Подтверждение"), 0x24|0x100) != 6 {
		return
	}
	if session != expectedSession || !ready || current != expectedContext || active != stock || uncertain {
		set(status, "Контекст изменился. Повторите проверку.")
		return
	}
	c, e := session.race()
	if e != nil || c != current {
		set(status, "Контекст изменился. Повторите проверку.")
		return
	}
	h := k("OpenProcess", 0x100438, 0, uintptr(session.pid))
	if h == 0 {
		set(status, "Нет разрешения на запись в процесс.")
		return
	}
	if !session.alive() {
		k("CloseHandle", h)
		return
	}
	old := session.h
	session.h = h
	k("CloseHandle", old)
	if !session.alive() {
		return
	}
	c, e = session.race()
	if e != nil || c != current {
		set(status, "Контекст изменился.")
		return
	}
	if e = session.profile.verifyPair(session, session.base, stock); e != nil {
		set(status, e.Error())
		return
	}
	rows, err := session.profile.readRaceSamples(session, session.base, c.client, c.mode == "Pro Cyclist")
	if err != nil {
		set(status, err.Error())
		return
	}
	session.profile.addTelemetry(session, session.base, c.client, c.mgr, rows)
	coeff, note, err := session.profile.calibrate(selected, rows)
	if err != nil {
		set(status, "Калибровка: "+err.Error())
		return
	}
	owner = c
	activeCoefficients = coeff
	active = selected
	uncertain = true
	if e = session.profile.applyCoefficients(session, session.base, coeff); e != nil {
		set(status, "Ошибка: "+e.Error())
		if er := restore(); er != nil {
			set(status, "Перезапустите игру: "+er.Error())
		}
		update()
		return
	}
	uncertain = false
	diagnosticTick("APPLY")
	set(status, "Адаптивная коррекция: "+note+". Проверьте приказ; при смене точки — сброс и повторное применение.")
	update()
}
func refreshTheme() {
	old := background
	background = g("CreateSolidBrush", rgb(bg()))
	u("SetClassLongPtrW", hwnd, ^uintptr(9), background)
	if old != 0 {
		g("DeleteObject", old)
	}
	for _, h := range append(labels, buttons...) {
		if !webMode {
			u("InvalidateRect", h, 0, 1)
		}
	}
	u("InvalidateRect", hwnd, 0, 1)
	if dark {
		set(themeBtn, "Светлая тема")
	} else {
		set(themeBtn, "Тёмная тема")
	}
}
func draw(d *drawItem) {
	c := panel()
	tc := fg()
	if d.ID == 20 || d.ID >= 10 && d.ID <= 12 && selected == byte(8+2*(d.ID-10)) {
		c = 0x2563eb
		tc = 0xffffff
	}
	if d.State&4 != 0 {
		c = bg()
		tc = secondary()
	}
	if d.State&1 != 0 {
		c = 0x475569
	}
	b := g("CreateSolidBrush", rgb(c))
	u("FillRect", d.DC, uintptr(unsafe.Pointer(&d.R)), b)
	g("DeleteObject", b)
	g("SetBkMode", d.DC, 1)
	g("SetTextColor", d.DC, rgb(tc))
	g("SelectObject", d.DC, normal)
	var s [128]uint16
	u("GetWindowTextW", d.H, uintptr(unsafe.Pointer(&s[0])), 128)
	u("DrawTextW", d.DC, uintptr(unsafe.Pointer(&s[0])), ^uintptr(0), uintptr(unsafe.Pointer(&d.R)), 0x25)
	if d.State&0x10 != 0 {
		u("DrawFocusRect", d.DC, uintptr(unsafe.Pointer(&d.R)))
	}
}
func window(h uintptr, m uint32, a, b uintptr) uintptr {
	switch m {
	case 0x111:
		switch a & 0xffff {
		case 10, 11, 12:
			selected = byte(8 + 2*(a&0xffff-10))
			update()
		case 13:
			if active == stock && !uncertain && selected > stock {
				selected--
				update()
			}
		case 14:
			if active == stock && !uncertain && selected < maxValue {
				selected++
				update()
			}
		case 15:
			if active == stock && !uncertain {
				calculateDistance()
			}
		case 30, 31:
			if a>>16 == 0x300 {
				calibratedBaseline = 0
				if distanceLabel != 0 {
					update()
				}
			}
		case 20:
			apply()
		case 21:
			if e := restore(); e != nil {
				uncertain = true
				set(status, e.Error())
			} else {
				set(status, "Все четыре проверки восстановлены.")
				diagnosticTick("RESTORE")
			}
			update()
		case 22:
			dark = !dark
			refreshTheme()
		case 23:
			top = !top
			v := ^uintptr(0)
			if !top {
				v = ^uintptr(1)
			}
			u("SetWindowPos", h, v, 0, 0, 0, 0, 3)
			if top {
				set(topBtn, "Поверх окон: да")
			} else {
				set(topBtn, "Поверх окон: нет")
			}
		case 24:
			poll()
		case 25:
			if logFile != nil {
				stopLog("Запись завершена")
			} else {
				startLog()
			}
		case 26:
			diagnosticTick("MARK")
		}
		return 0
	case 0x113:
		if a == 2 {
			diagnosticTick("")
			return 0
		}
		poll()
		return 0
	case 0x133, 0x138:
		g("SetTextColor", a, rgb(fg()))
		g("SetBkColor", a, rgb(bg()))
		return background
	case 0x2b:
		draw((*drawItem)(unsafe.Pointer(b)))
		return 1
	case 0x10:
		stopLog("Запись завершена")
		if e := restore(); e != nil {
			uncertain = true
			set(status, e.Error())
			u("MessageBoxW", h, w("Не удалось восстановить память. Закройте игру, затем закройте модификатор."), w("Восстановление"), 0x30)
			return 0
		}
		if session != nil {
			session.close()
		}
		u("DestroyWindow", h)
		return 0
	case 2:
		u("PostQuitMessage", 0)
		return 0
	}
	return u("DefWindowProcW", h, uintptr(m), a, b)
}
func font(n int, weight uintptr) uintptr {
	return g("CreateFontW", uintptr(-n), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, w("Segoe UI"))
}
func nativeMain() {
	runtime.LockOSThread()
	instance = k("GetModuleHandleW", 0)
	background = g("CreateSolidBrush", rgb(bg()))
	normal = font(15, 400)
	bold = font(16, 600)
	large = font(23, 600)
	cl := w("PCM26RaceModifier")
	icon := u("LoadIconW", instance, 1)
	if icon == 0 {
		icon = u("LoadIconW", 0, 32512)
	}
	c := wc{Size: uint32(unsafe.Sizeof(wc{})), Proc: syscall.NewCallback(window), Instance: instance, Cursor: u("LoadCursorW", 0, 32512), Brush: background, Class: cl, Icon: icon, Small: icon}
	if u("RegisterClassExW", uintptr(unsafe.Pointer(&c))) == 0 {
		return
	}
	hwnd = u("CreateWindowExW", 0, cl, w("SST Ξ NITOKIN — PCM 26 Race Modifier"), 0x00ca0000, 0x80000000, 0x80000000, 610, 850, 0, 0, instance, 0)
	if hwnd == 0 {
		return
	}
	label("SST Ξ NITOKIN", 22, 18, 350, 27, large)
	label("PCM 26 · RACE MODIFIER · v0.8 Distance Trace", 22, 50, 540, 23, normal)
	themeBtn = btn("Светлая тема", 420, 18, 150, 30, 22)
	stat = label("Ожидание игры…", 22, 86, 548, 23, bold)
	modeLabel = label("Режим: —", 22, 111, 548, 24, normal)
	btn("Обновить", 442, 139, 128, 30, 24)
	topBtn = btn("Поверх окон: нет", 22, 139, 192, 30, 23)
	label("Сесть на колесо · ранняя активация", 22, 187, 548, 27, large)
	label("Множитель дистанции · от ×1 до ×4, шаг 1/6", 22, 224, 548, 23, normal)
	choices[0] = btn("8 · ×1,33", 22, 254, 130, 36, 10)
	choices[1] = btn("10 · ×1,67", 161, 254, 130, 36, 11)
	choices[2] = btn("12 · ×2", 300, 254, 130, 36, 12)
	minusBtn = btn("−", 439, 254, 60, 36, 13)
	plusBtn = btn("+", 510, 254, 60, 36, 14)
	curLabel = label("", 22, 299, 548, 25, bold)
	distanceLabel = label("", 22, 329, 548, 25, normal)
	label("Штатный порог, км", 22, 363, 180, 22, normal)
	label("Желаемый порог, км", 210, 363, 180, 22, normal)
	baseEdit = edit(22, 388, 176, 30, 30)
	targetEdit = edit(210, 388, 176, 30, 31)
	calcBtn = btn("Рассчитать", 398, 388, 172, 30, 15)
	detail = label("Км — ориентир по измеренному порогу этого этапа.\nДля смены настройки сначала верните штатное.", 22, 429, 548, 44, normal)
	applyBtn = btn("Применить (на паузе)", 22, 480, 270, 38, 20)
	restoreBtn = btn("Вернуть штатное", 304, 480, 266, 38, 21)
	status = label("Только одиночная игра · запись только в память", 22, 531, 548, 48, normal)
	label("Диагностика приказов · все шоссейные режимы", 22, 590, 548, 26, bold)
	diagLabel = label("Текущий / будущий приказ / цель: —", 22, 622, 548, 25, normal)
	logBtn = btn("Начать запись CSV", 22, 654, 270, 36, 25)
	markBtn = btn("Метка события", 304, 654, 266, 36, 26)
	diagStatus = label("CSV: приказы, дистанции и пороги UI/сим. (сырые единицы).", 22, 699, 548, 70, normal)
	update()
	u("SetTimer", hwnd, 2, 200, 0)
	u("SetTimer", hwnd, 1, 1500, 0)
	u("ShowWindow", hwnd, 5)
	u("UpdateWindow", hwnd)
	var m msg
	for int32(u("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)) > 0 {
		if u("IsDialogMessageW", hwnd, uintptr(unsafe.Pointer(&m))) == 0 {
			u("TranslateMessage", uintptr(unsafe.Pointer(&m)))
			u("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
		}
	}
}

func stopLog(reason string) {
	if logFile == nil {
		return
	}
	logCSV.Flush()
	err := logCSV.Error()
	closeErr := logFile.Close()
	logFile = nil
	logCSV = nil
	logSession = nil
	if err != nil || closeErr != nil {
		reason = "Ошибка сохранения CSV"
	}
	set(logBtn, "Начать запись CSV")
	set(diagStatus, reason+" · "+strconv.Itoa(logCount)+" строк\n"+logPath)
	update()
}
func startLog() {
	if session == nil || !ready {
		return
	}
	c, e := session.race()
	if e != nil || c != current {
		return
	}
	rows, e := session.profile.readRaceSamples(session, session.base, c.client, c.mode == "Pro Cyclist")
	if e != nil {
		set(diagStatus, e.Error())
		return
	}
	home, e := os.UserHomeDir()
	if e != nil {
		set(diagStatus, e.Error())
		return
	}
	dir := filepath.Join(home, "Documents")
	if st, e := os.Stat(dir); e != nil || !st.IsDir() {
		dir = home
	}
	logPath = filepath.Join(dir, "PCM26_RaceTrace_"+time.Now().Format("20060102_150405.000")+".csv")
	f, e := os.OpenFile(logPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		set(diagStatus, e.Error())
		return
	}
	logFile = f
	logCSV = csv.NewWriter(f)
	logStart = time.Now()
	logCount = 0
	logOwner = c
	logSession = session
	logHaveID = c.mode == "Pro Cyclist"
	if logHaveID && len(rows) > 0 {
		logID = rows[0].ID
	}
	logLastSample = time.Time{}
	header := []string{"elapsed_ms", "event", "profile", "pid", "patch_value", "rider_id", "index", "current_internal", "future_internal", "target_raw", "flag_118_raw", "error", "simulation_multiplier", "ui_alt", "simulation_alt", "mode", "point_index", "point_count", "stage_type_raw", "stage_flag_raw", "client_branch"}
	for _, prefix := range []string{"probe_client_", "probe_server_"} {
		for _, col := range probeColumns {
			header = append(header, prefix+col)
		}
	}
	header = append(header, "direct_full_range")
	logCSV.Write(header)
	logCSV.Flush()
	if e := logCSV.Error(); e != nil {
		stopLog(e.Error())
		return
	}
	set(logBtn, "Остановить запись")
	set(diagStatus, "Запись активна. Проверьте команду с патчем и без него.\n"+logPath)
	update()
	diagnosticTick("START")
}
func diagnosticTick(event string) {
	if session == nil || !ready {
		if logFile != nil {
			stopLog("Контекст гонки изменился")
		}
		return
	}
	if logFile != nil && (session != logSession || current != logOwner || time.Since(logStart) > 15*time.Minute) {
		stopLog("Запись завершена: контекст или лимит времени")
		return
	}
	if logFile == nil && event == "" {
		return
	}
	c, e := session.race()
	if e != nil || c != current {
		if logFile != nil {
			stopLog("Контекст гонки изменился")
		}
		return
	}
	if logFile == nil {
		return
	}
	if event == "" && c.mode != "Pro Cyclist" && time.Since(logLastSample) < time.Second {
		return
	}
	logLastSample = time.Now()
	rows, e := session.profile.readRaceSamples(session, session.base, c.client, c.mode == "Pro Cyclist")
	if e == nil && logHaveID && len(rows) == 1 && rows[0].ID != logID {
		stopLog("Гонщик изменился")
		return
	}
	num := func(n int32) string { return strconv.FormatInt(int64(n), 10) }
	fields := make([]string, 22+2*len(probeColumns))
	fields[len(fields)-1] = strconv.FormatBool(activeFull)
	fields[0] = strconv.FormatInt(time.Since(logStart).Milliseconds(), 10)
	fields[1] = event
	fields[2] = session.profile.name
	fields[3] = strconv.FormatUint(uint64(session.pid), 10)
	fields[15] = c.mode
	if b, err := session.read(session.base+session.profile.guardRVA, len(session.profile.guard)); err == nil && session.profile.guardMatchesMixed(b, b[patchOffset], b[altUIOffset]) {
		fields[4] = strconv.Itoa(int(b[patchOffset]))
		fields[13] = strconv.Itoa(int(b[altUIOffset]))
	}
	if v, a, err := session.profile.simulation().observedAdaptive(session, session.base, activeCoefficients); err == nil {
		fields[12] = strconv.Itoa(int(v))
		fields[14] = strconv.Itoa(int(a))
	}
	if activeFull {
		fields[4] = ""
		fields[12] = ""
		fields[13] = ""
		fields[14] = ""
	}
	if e != nil {
		fields[11] = e.Error()
		set(diagLabel, "Диагностика: "+e.Error())
		logCSV.Write(fields)
		logCount++
	} else {
		session.profile.addTelemetry(session, session.base, c.client, c.mgr, rows)
		cn, _ := strconv.Atoi(fields[4])
		ca, _ := strconv.Atoi(fields[13])
		sn, _ := strconv.Atoi(fields[12])
		sa, _ := strconv.Atoi(fields[14])
		valid := 0
		probeClientCount, probeServerCount := 0, 0
		for _, s := range rows {
			row := append([]string(nil), fields...)
			row[5] = num(s.ID)
			row[6] = num(s.Index)
			row[11] = s.Error
			if s.Error == "" {
				valid++
				row[7] = num(s.Current)
				row[8] = num(s.Future)
				row[9] = num(s.TargetRaw)
				row[10] = num(s.Flag118)
				row[16] = num(s.PointIndex)
				row[17] = num(s.PointCount)
				row[18] = num(s.StageType)
				row[19] = num(s.StageFlag)
				row[20] = s.Branch
			}
			if s.ClientProbe.branch == "" && s.ClientProbe.err == "" {
				s.ClientProbe.err = "client not resolved"
			}
			if s.ServerProbe.branch == "" && s.ServerProbe.err == "" {
				s.ServerProbe.err = "server not resolved"
			}
			if s.ClientProbe.err == "" {
				probeClientCount++
			}
			if s.ServerProbe.err == "" {
				probeServerCount++
			}
			copy(row[21:], s.ClientProbe.csv(cn, ca))
			copy(row[21+len(probeColumns):], s.ServerProbe.csv(sn, sa))
			logCSV.Write(row)
			logCount++
		}
		if c.mode == "Pro Cyclist" && len(rows) == 1 {
			r := rows[0]
			set(diagLabel, fmt.Sprintf("Приказ: %d/%d · Цель: %d · Дист. UI/сим.: %d/%d", r.Current, r.Future, r.TargetRaw, probeClientCount, probeServerCount))
		} else {
			set(diagLabel, fmt.Sprintf("Гонщики: %d/%d · Дистанции UI/сим.: %d/%d", valid, len(rows), probeClientCount, probeServerCount))
		}
	}
	logCSV.Flush()
	if err := logCSV.Error(); err != nil {
		stopLog(err.Error())
	}
}
