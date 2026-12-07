package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// The game scales a point-specific parameter; a user-measured stock threshold
// is required to estimate kilometres. Never claim an absolute game distance.
func parseKM(s string) (float64, error) {
	v, e := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", "."), 64)
	if e != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 300 {
		return 0, fmt.Errorf("Введите дистанцию от 0 до 300 км (больше нуля)")
	}
	return v, nil
}
func estimatedKM(baseline float64, n byte) float64 { return baseline * float64(n) / float64(stock) }
func coefficientForKM(baseline, target float64) (byte, error) {
	if math.IsNaN(baseline) || math.IsNaN(target) || math.IsInf(baseline, 0) || math.IsInf(target, 0) || baseline <= 0 || target <= 0 {
		return 0, fmt.Errorf("Некорректная дистанция")
	}
	if target < baseline || target > estimatedKM(baseline, maxValue) {
		return 0, fmt.Errorf("Доступно от %.1f до %.1f км по калибровке", baseline, estimatedKM(baseline, maxValue))
	}
	return byte(math.Round(target / baseline * float64(stock))), nil
}
