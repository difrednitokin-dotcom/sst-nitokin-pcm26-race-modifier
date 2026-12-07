package main

import (
	"fmt"
	"time"
)

var requested distanceSettings
var calibrationDetail string
var armed bool
var armedOwner context
var armedSession *proc
var planCandidate coefficients
var planStable int
var planError string
var planCheckedAt time.Time
var previewFinish, previewFinishHigh, previewIntermediate, previewIntermediateHigh float64

func readWebSamples() ([]raceSample, error) {
	if session == nil || !ready {
		return nil, fmt.Errorf("Нужна одиночная шоссейная гонка")
	}
	c, e := session.race()
	if e != nil || c != current {
		return nil, fmt.Errorf("Контекст гонки изменился")
	}
	rows, detail, e := session.profile.readCalibrationSamples(session, session.base, c.client, c.mgr, c.mode == "Pro Cyclist")
	calibrationDetail = detail
	if e != nil {
		calibrationDetail = e.Error()
		return nil, e
	}
	return rows, nil
}
func clearArmed() { armed = false; planStable = 0; planError = ""; armedSession = nil }
func updatePreviews(rows []raceSample) {
	previewFinish, previewFinishHigh = previewRange(rows, true)
	previewIntermediate, previewIntermediateHigh = previewRange(rows, false)
}

// This is a verified restore-and-reapply transaction, not an atomic instruction
// replacement. Manual updates should be done while paused. Automatic updates
// are experimental and only run on two successive matching calibration plans.
func transitionDistance(want coefficients, note string) error {
	if session == nil || !ready || uncertain {
		return fmt.Errorf("Запись недоступна")
	}
	if c, e := session.race(); e != nil || c != current {
		return fmt.Errorf("Контекст изменился")
	}
	if activeFull {
		if e := restore(); e != nil {
			uncertain = true
			return e
		}
	}
	if activeCoefficients == want && !uncertain {
		return nil
	}
	if e := session.profile.verifyCoefficients(session, session.base, activeCoefficients); e != nil {
		return e
	}
	// Validate every destination before touching the current patch.
	if e := session.profile.verifyDestination(session, session.base, want); e != nil {
		return e
	}
	if active != stock {
		if e := restore(); e != nil {
			uncertain = true
			return e
		}
	}
	if want == stockCoefficients() {
		update()
		return nil
	}
	if c, e := session.race(); e != nil || c != current {
		return fmt.Errorf("Контекст изменился перед записью")
	}
	h := k("OpenProcess", 0x100438, 0, uintptr(session.pid))
	if h == 0 {
		return fmt.Errorf("Нет разрешения на запись")
	}
	if !session.alive() {
		k("CloseHandle", h)
		return fmt.Errorf("Игра завершена")
	}
	old := session.h
	session.h = h
	k("CloseHandle", old)
	if c, e := session.race(); e != nil || c != current {
		return fmt.Errorf("Контекст изменился перед записью")
	}
	owner = current
	activeCoefficients = want
	// active is a non-stock marker even when only the alternate branch is changed.
	active = want.UI
	if active == stock {
		active = 7
	}
	uncertain = true
	if e := session.profile.applyCoefficients(session, session.base, want); e != nil {
		if er := restore(); er != nil {
			return fmt.Errorf("%v; восстановление: %v", e, er)
		}
		return e
	}
	uncertain = false
	diagnosticTick("RECALIBRATE")
	set(status, note)
	update()
	return nil
}
func applyWebSettings(s distanceSettings) error {
	if !s.valid() || !ready || session == nil || uncertain {
		return fmt.Errorf("Настройки недоступны")
	}
	if !s.enabled() {
		clearArmed()
		if e := restore(); e != nil {
			uncertain = true
			return e
		}
		requested = s
		selected = stock
		set(status, "Штатные значения восстановлены.")
		return nil
	}
	if s.Full {
		return applyFullSettings(s)
	}
	rows, e := readWebSamples()
	if e != nil {
		return e
	}
	updatePreviews(rows)
	want, note, e := session.profile.planDistance(s, rows)
	if e != nil {
		return e
	}
	if e = transitionDistance(want, note); e != nil {
		return e
	}
	requested = s
	armed = true
	armedSession = session
	armedOwner = current
	planStable = 0
	planError = ""
	planCheckedAt = time.Now()
	selected = byte(s.Finish)
	diagnosticTick("APPLY_SETTINGS")
	set(status, note+" · автокалибровка активна")
	return nil
}
func adaptiveTick(rows []raceSample) {
	updatePreviews(rows)
	if !armed {
		return
	}
	if session != armedSession || !ready || current != armedOwner || uncertain {
		clearArmed()
		return
	}
	if activeFull {
		return
	}
	if time.Since(planCheckedAt) < 2*time.Second {
		return
	}
	planCheckedAt = time.Now()
	want, note, e := session.profile.planDistance(requested, rows)
	if e != nil {
		msg := e.Error()
		if planError != msg {
			planError = msg
			planStable = 0
			return
		}
		planStable++
		if planStable >= 2 && active != stock {
			if er := restore(); er != nil {
				uncertain = true
				clearArmed()
				set(status, er.Error())
				return
			}
			diagnosticTick("RECALIBRATE_DEFERRED")
			update()
		}
		set(status, "Автокалибровка отложена: "+msg)
		return
	}
	if planError != "" || want != planCandidate {
		planCandidate = want
		planStable = 1
		planError = ""
		return
	}
	planStable++
	if planStable < 2 {
		return
	}
	if want != activeCoefficients {
		if e = transitionDistance(want, note+" · автоматически"); e != nil {
			clearArmed()
			set(status, "Автокалибровка остановлена: "+e.Error())
			update()
		}
	}
}

func verifyActive() error {
	if activeFull {
		return session.profile.checkFull(session, session.base, false, true)
	}
	return session.profile.verifyCoefficients(session, session.base, activeCoefficients)
}
func applyFullSettings(s distanceSettings) error {
	if session == nil || !ready || uncertain {
		return fmt.Errorf("Запись недоступна")
	}
	c, e := session.race()
	if e != nil || c != current {
		return fmt.Errorf("Контекст гонки изменился")
	}
	// Require a verified player in solo career, but no positive distance scale.
	if c.mode == "Pro Cyclist" {
		if _, e = session.profile.readOrder(session, session.base, c.client); e != nil {
			return e
		}
	}
	if activeFull {
		if e = verifyActive(); e != nil {
			return e
		}
	} else {
		if active != stock {
			if e = restore(); e != nil {
				uncertain = true
				return e
			}
		}
		if e = session.profile.verifyPair(session, session.base, stock); e != nil {
			return e
		}
		if e = session.profile.checkFull(session, session.base, true, false); e != nil {
			return e
		}
		h := k("OpenProcess", 0x100438, 0, uintptr(session.pid))
		if h == 0 {
			return fmt.Errorf("Нет разрешения на запись")
		}
		old := session.h
		session.h = h
		k("CloseHandle", old)
		if cc, er := session.race(); er != nil || cc != current {
			return fmt.Errorf("Контекст изменился перед записью")
		}
		owner = current
		active = 7
		activeFull = true
		uncertain = true
		if e = session.profile.changeFull(session, session.base, true); e != nil {
			if er := restore(); er != nil {
				return fmt.Errorf("%v; восстановление: %v", e, er)
			}
			return e
		}
		uncertain = false
	}
	requested = s
	armed = true
	armedSession = session
	armedOwner = current
	selected = byte(s.Finish)
	diagnosticTick("FULL_RANGE_DIRECT")
	set(status, "Вся дистанция: допуск без проверки типа точки активен")
	update()
	return nil
}
