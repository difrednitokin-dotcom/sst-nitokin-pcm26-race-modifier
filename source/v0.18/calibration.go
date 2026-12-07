package main

import (
	"fmt"
	"math"
)

// A race-wide distance patch may use verified peers at the player's current
// point, but must never borrow calibration from an unrelated point or branch.
func soloCalibration(player raceSample, roster []raceSample) ([]raceSample, string, error) {
	if pairedProbe(player) {
		return []raceSample{player}, "Калибровка по игроку", nil
	}
	c := player.ClientProbe
	if player.Error != "" || c.err != "" || c.conversion != 1 || c.scale <= 0 || c.count <= 0 || c.index < 0 || c.index >= c.count || (c.branch != "normal" && c.branch != "alternate") {
		return nil, "", fmt.Errorf("Pro Cyclist: точка игрока не подтверждена (UI: %s; сим.: %s)", c.err, player.ServerProbe.err)
	}
	var result []raceSample
	for _, r := range roster {
		if r.ID == player.ID || !pairedProbe(r) {
			continue
		}
		x := r.ClientProbe
		if x.index != c.index || x.count != c.count || x.branch != c.branch || x.typ != c.typ || x.flag != c.flag || math.Abs(float64(x.point-c.point)) > 1 || math.Abs(float64(x.scale-c.scale)) > .01 {
			continue
		}
		result = append(result, r)
	}
	if len(result) == 0 {
		return nil, "", fmt.Errorf("Pro Cyclist: нет проверенных пар на точке игрока (UI: %s; сим.: %s)", c.err, player.ServerProbe.err)
	}
	return result, fmt.Sprintf("Pro Cyclist: резерв по %d гонщикам той же точки", len(result)), nil
}

func (p *profile) readCalibrationSamples(m memory, base, client, mgr uintptr, solo bool) (rows []raceSample, detail string, err error) {
	rows, err = p.readRaceSamples(m, base, client, solo)
	if err != nil {
		return nil, "", err
	}
	p.addTelemetry(m, base, client, mgr, rows)
	if !solo {
		return rows, "", nil
	}
	if len(rows) != 1 {
		return nil, "", fmt.Errorf("Pro Cyclist: игрок не определён")
	}
	player := rows[0]
	if pairedProbe(player) {
		return soloCalibration(player, nil)
	}
	roster, e := p.readRoster(m, base, client)
	if e != nil {
		return nil, "", fmt.Errorf("Pro Cyclist: резервный список: %w", e)
	}
	p.addTelemetry(m, base, client, mgr, roster)
	// Re-read the player from the same snapshot if the roster resolves it.
	for _, r := range roster {
		if r.ID == player.ID && r.Index == player.Index && pairedProbe(r) {
			return soloCalibration(r, nil)
		}
	}
	return soloCalibration(player, roster)
}
