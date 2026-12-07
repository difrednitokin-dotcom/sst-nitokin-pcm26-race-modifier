package main

import (
	"fmt"
	"math"
	"sort"
)

const sliderMax = 60
const extendedMax = 255

type distanceSettings struct {
	Finish       int  `json:"finish"`
	Intermediate int  `json:"intermediate"`
	Full         bool `json:"full"`
}

func (s distanceSettings) valid() bool {
	return s.Finish >= 6 && s.Finish <= sliderMax && s.Intermediate >= 6 && s.Intermediate <= sliderMax
}
func (s distanceSettings) enabled() bool { return s.Full || s.Finish != 6 || s.Intermediate != 6 }
func pairedProbe(r raceSample) bool {
	c, s := r.ClientProbe, r.ServerProbe
	return r.Error == "" && c.err == "" && s.err == "" && c.index >= 0 && c.count > 0 && c.index < c.count && c.index == s.index && c.count == s.count && c.branch == s.branch && (c.branch == "normal" || c.branch == "alternate") && c.scale > 0 && s.scale > 0 && c.conversion == 1 && s.conversion == 10 && math.Abs(float64(c.point-s.point)) <= 1
}

// A single global immediate is shared by every rider in the same branch.
// Distinct point settings are safe only when they do not conflict in that branch.
func (p *profile) planDistance(settings distanceSettings, rows []raceSample) (coefficients, string, error) {
	out := stockCoefficients()
	if !settings.valid() {
		return out, "", fmt.Errorf("Недопустимая настройка")
	}
	if !settings.enabled() {
		return out, "Штатные значения", nil
	}
	count := 0
	for _, branch := range []string{"normal", "alternate"} {
		base := 6
		alt := branch == "alternate"
		if alt {
			base = 2
		}
		ui := 0
		ratios := []float64{}
		simNeed := 0.0
		for _, r := range rows {
			if !pairedProbe(r) || r.ClientProbe.branch != branch {
				continue
			}
			c, s := r.ClientProbe, r.ServerProbe
			n := settings.Intermediate
			if c.index == c.count-1 {
				n = settings.Finish
			}
			if alt {
				n = (n + 1) / 3
			}
			ratio := float64(c.scale) * 10 / float64(s.scale)
			if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio < .25 || ratio > 4 {
				return out, "", fmt.Errorf("Неподтверждённый масштаб дистанции")
			}
			if settings.Full {
				// Coordinates use the stage origin; cover the entire interval up to this point.
				// Never bypass non-distance conditions or use an unverified literal.
				need := math.Ceil(math.Max(float64(c.point), float64(c.point-c.position)) / float64(c.scale))
				if need > extendedMax {
					return out, "", fmt.Errorf("Вся дистанция превышает проверенный диапазон UI")
				}
				if need > float64(n) {
					n = int(need)
				}
			}
			if ui != 0 && ui != n && !settings.Full {
				return out, "", fmt.Errorf("Разные точки используют одну проверку; раздельная настройка временно невозможна")
			}
			if n > ui {
				ui = n
			}
			ratios = append(ratios, ratio)
			count++
		}
		if ui == 0 {
			continue
		}
		sort.Float64s(ratios)
		if !settings.Full && ratios[len(ratios)-1]-ratios[0] > .05*ratios[len(ratios)/2] {
			return out, "", fmt.Errorf("Различные масштабы в одной ветке; калибровка отложена")
		}
		simNeed = float64(ui) * ratios[len(ratios)-1]
		sn := byte(base)
		if ui != base || settings.Full {
			v, e := p.simulation().chooseLiteral(simNeed, 2, alt)
			if e != nil {
				return out, "", e
			}
			sn = v
		}
		if alt {
			out.UIAlt = byte(ui)
			out.SimAlt = sn
		} else {
			out.UI = byte(ui)
			out.Sim = sn
		}
	}
	if count == 0 {
		return out, "", fmt.Errorf("Нет сопоставимых данных дистанции")
	}
	return out, fmt.Sprintf("Калибровка: %d сопоставленных гонщиков", count), nil
}

// Raw UI coordinates are decametres (validated against the diagnostic trace).
// Return ranges to the actual point, not to the finish when it is an intermediate point.
func previewRange(rows []raceSample, final bool) (float64, float64) {
	lo, hi := math.Inf(1), 0.0
	for _, r := range rows {
		if !pairedProbe(r) {
			continue
		}
		c := r.ClientProbe
		if (c.index == c.count-1) != final {
			continue
		}
		n := 6.
		if c.branch == "alternate" {
			n = 2
		}
		x := float64(c.scale) * n / 100
		if x < lo {
			lo = x
		}
		if x > hi {
			hi = x
		}
	}
	if math.IsInf(lo, 0) {
		return 0, 0
	}
	return lo, hi
}
