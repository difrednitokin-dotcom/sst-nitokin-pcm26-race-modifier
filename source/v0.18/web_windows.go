package main

import (
	stdcontext "context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed webdist
var webFiles embed.FS
var webMode bool
var uiText = map[uintptr]string{}
var webMu sync.Mutex
var webOrders []webOrder
var webEvents []map[string]any
var autoConnect = true
var lastContact time.Time
var windowToken string
var webHwnd uintptr
var lastPoll time.Time
var closed bool

type webOrder struct {
	ID        int32   `json:"id"`
	Index     int32   `json:"index"`
	Current   int32   `json:"current"`
	Future    int32   `json:"future"`
	Target    int32   `json:"target"`
	Branch    string  `json:"branch"`
	Error     string  `json:"error"`
	ClientGap float32 `json:"clientGap"`
	ServerGap float32 `json:"serverGap"`
	ClientOK  bool    `json:"clientOK"`
	ServerOK  bool    `json:"serverOK"`
}

func eventWeb(label string) {
	webEvents = append([]map[string]any{{"id": fmt.Sprintf("%d", time.Now().UnixNano()), "timestamp": time.Now().Format("15:04:05"), "eventMarker": label, "multiplier": float64(active) / 6}}, webEvents...)
	if len(webEvents) > 100 {
		webEvents = webEvents[:100]
	}
}
func getWebState() map[string]any {
	s := map[string]any{"closed": closed, "connected": session != nil, "ready": ready, "uncertain": uncertain, "active": active, "selected": selected, "mode": uiText[modeLabel], "status": uiText[status], "connection": uiText[stat], "checks": uiText[curLabel], "diagnostic": uiText[diagLabel], "recordStatus": uiText[diagStatus], "recording": logFile != nil, "logCount": logCount, "logPath": logPath, "orders": webOrders, "events": webEvents, "top": top, "auto": autoConnect}
	s["armed"] = armed
	s["directFull"] = activeFull
	s["calibrationDetail"] = calibrationDetail
	s["settings"] = requested
	s["previewFinish"] = previewFinish
	s["previewFinishHigh"] = previewFinishHigh
	s["previewIntermediate"] = previewIntermediate
	s["previewIntermediateHigh"] = previewIntermediateHigh
	s["coefficients"] = activeCoefficients
	if session != nil {
		s["pid"] = session.pid
		s["profile"] = session.profile.name
		s["dll"] = filepath.Base(session.path)
	}
	return s
}
func scanWebOrders() {
	webOrders = nil
	if !ready || session == nil {
		clearArmed()
		updatePreviews(nil)
		calibrationDetail = ""
		return
	}
	c, e := session.race()
	if e != nil || c != current {
		return
	}
	rows, e := session.profile.readRaceSamples(session, session.base, c.client, c.mode == "Pro Cyclist")
	if e != nil {
		set(diagLabel, e.Error())
		adaptiveTick(nil)
		return
	}
	session.profile.addTelemetry(session, session.base, c.client, c.mgr, rows)
	if c.mode == "Pro Cyclist" {
		calibration, detail, er := session.profile.readCalibrationSamples(session, session.base, c.client, c.mgr, true)
		calibrationDetail = detail
		if er != nil {
			calibrationDetail = er.Error()
			if activeFull {
				calibrationDetail = "Вся дистанция: калибровка не требуется · " + calibrationDetail
			}
			adaptiveTick(nil)
		} else {
			adaptiveTick(calibration)
		}
	} else {
		calibrationDetail = ""
		adaptiveTick(rows)
	}
	for _, r := range rows {
		webOrders = append(webOrders, webOrder{r.ID, r.Index, r.Current, r.Future, r.TargetRaw, r.Branch, r.Error, r.ClientProbe.finishGap, r.ServerProbe.finishGap, r.ClientProbe.finishOK, r.ServerProbe.finishOK})
	}
}

func cleanupWeb() error {
	clearArmed()
	if e := restore(); e != nil {
		uncertain = true
		set(status, "Не удалось восстановить: "+e.Error())
		return e
	}
	stopLog("Запись завершена")
	if session != nil {
		session.close()
		session = nil
	}
	ready = false
	webOrders = nil
	return nil
}
func runWeb(h uintptr, started chan<- string) {
	webMode = true
	webHwnd = h

	// Virtual control IDs keep the original engine's status reporting, without Win32 controls.
	stat = 1
	modeLabel = 2
	curLabel = 3
	status = 4
	diagLabel = 5
	diagStatus = 6
	logBtn = 7
	set(stat, "Ожидание игры")
	set(status, "Поиск PCM 26…")
	var secret [24]byte
	if _, e := rand.Read(secret[:]); e != nil {
		return
	}
	token := hex.EncodeToString(secret[:])
	windowToken = "PCM26-" + token[:10]
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return
	}
	defer listener.Close()
	origin := "http://" + listener.Addr().String()
	prefix := "/" + token + "/"
	url := origin + prefix
	dist, _ := fs.Sub(webFiles, "webdist")
	mux := http.NewServeMux()
	mux.Handle(prefix, http.StripPrefix(prefix, http.FileServer(http.FS(dist))))
	mux.HandleFunc(prefix+"api/state", func(w http.ResponseWriter, r *http.Request) {
		webMu.Lock()
		defer webMu.Unlock()
		lastContact = time.Now()
		w.Header().Set("Content-Type", "application/json")
		s := getWebState()
		s["windowToken"] = windowToken
		json.NewEncoder(w).Encode(s)
	})
	mux.HandleFunc(prefix+"api/action", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Origin") != origin {
			http.Error(w, "Forbidden", 403)
			return
		}
		webMu.Lock()
		defer webMu.Unlock()
		lastContact = time.Now()
		if closed {
			http.Error(w, "Closed", 410)
			return
		}
		var req struct {
			Action   string
			Value    int
			Label    string
			Settings distanceSettings
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			http.Error(w, "Bad request", 400)
			return
		}
		switch req.Action {
		case "connect":
			if session != nil {
				if e := cleanupWeb(); e == nil {
					autoConnect = false
					set(status, "Отключено")
					set(stat, "Отключено")
					set(modeLabel, "—")
				}
			} else {
				autoConnect = true
				poll()
			}
		case "refresh":
			autoConnect = true
			poll()
		case "apply":
			if e := applyWebSettings(req.Settings); e != nil {
				set(status, "Калибровка: "+e.Error())
			} else {
				eventWeb(uiText[status])
			}
			update()
		case "reset":
			clearArmed()
			if e := restore(); e != nil {
				uncertain = true
				set(status, e.Error())
			} else {
				selected = stock
				requested = distanceSettings{6, 6, false}
				set(status, "Штатные проверки восстановлены.")
				diagnosticTick("RESTORE")
				eventWeb(uiText[status])
			}
			update()
		case "record":
			if logFile != nil {
				stopLog("Запись завершена")
				eventWeb(uiText[diagStatus])
			} else if ready {
				startLog()
				if logFile != nil {
					eventWeb("Старт CSV")
				}
			} else {
				set(status, "Для CSV нужна одиночная шоссейная гонка")
			}
		case "mark":
			if logFile != nil {
				label := strings.TrimSpace(req.Label)
				if len([]rune(label)) > 120 {
					label = string([]rune(label)[:120])
				}
				if label != "" {
					diagnosticTick("MARK: " + label)
					eventWeb(label)
				}
			} else {
				set(status, "Сначала начните запись CSV")
			}
		case "clear":
			webEvents = nil
		case "top", "minimize":
			if webHwnd == 0 || u("IsWindow", webHwnd) == 0 {
				set(status, "Окно ещё не обнаружено")
				break
			}
			if req.Action == "minimize" {
				u("ShowWindow", webHwnd, 6)
			} else {
				v := ^uintptr(0)
				if top {
					v = ^uintptr(1)
				}
				if u("SetWindowPos", webHwnd, v, 0, 0, 0, 0, 3) != 0 {
					top = !top
				}
			}
		case "close":
			if cleanupWeb() == nil {
				closed = true
			} else {
				set(status, "Закройте игру перед выходом из модификатора.")
			}
		default:
			http.Error(w, "Unknown action", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(getWebState())
	})
	mux.HandleFunc(prefix+"api/csv", func(w http.ResponseWriter, r *http.Request) {
		webMu.Lock()
		defer webMu.Unlock()
		if logPath == "" {
			http.NotFound(w, r)
			return
		}
		if logCSV != nil {
			logCSV.Flush()
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(logPath)))
		http.ServeFile(w, r, logPath)
	})
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != listener.Addr().String() {
			http.Error(w, "Forbidden", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		mux.ServeHTTP(w, r)
	}), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	lastContact = time.Now()
	go server.Serve(listener)
	started <- url

	webMu.Lock()
	lastContact = time.Now()
	lastPoll = time.Time{}
	webMu.Unlock()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for range tick.C {
		webMu.Lock()
		if closed {
			webMu.Unlock()
			// Let the successful close response finish before ending the server.
			break
		}
		if (webHwnd != 0 && u("IsWindow", webHwnd) == 0) || time.Since(lastContact) > 120*time.Second {
			if cleanupWeb() == nil {
				webMu.Unlock()
				break
			}
			autoConnect = false
		}
		if time.Since(lastPoll) > time.Second {
			if autoConnect {
				poll()
			}
			scanWebOrders()
			lastPoll = time.Now()
		}
		diagnosticTick("")
		webMu.Unlock()
	}
	// A normal close must not cut off the response to the host.
	ctx, cancel := stdcontext.WithTimeout(stdcontext.Background(), 3*time.Second)
	defer cancel()
	server.Shutdown(ctx)
}
