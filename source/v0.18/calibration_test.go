package main

import "testing"

func TestSoloCalibrationFallback(t *testing.T) {
	player := examplePoint(0, 2, "normal", 746, 14985)
	player.ID = 7
	peer := player
	peer.ID = 8
	for _, p := range profiles {
		if r, _, e := soloCalibration(player, []raceSample{peer}); e != nil || len(r) != 1 || r[0].ID != 7 {
			t.Fatal(r, e)
		}
		broken := player
		broken.ServerProbe = distanceProbe{err: "server slot not in active roster"}
		r, _, e := soloCalibration(broken, []raceSample{peer})
		if e != nil || len(r) != 1 || r[0].ID != 8 {
			t.Fatal(r, e)
		}
		if c, _, e := p.planDistance(distanceSettings{24, 24, false}, r); e != nil || c.UI != 24 || c.Sim < 49 {
			t.Fatal(c, e)
		}
		other := peer
		other.ClientProbe.index = 1
		other.ServerProbe.index = 1
		if _, _, e := soloCalibration(broken, []raceSample{other}); e == nil {
			t.Fatal("different point accepted")
		}
		other = peer
		other.ClientProbe.scale = 151
		if _, _, e := soloCalibration(broken, []raceSample{other}); e == nil {
			t.Fatal("different scale accepted")
		}
		broken.ClientProbe.err = "invalid client"
		if _, _, e := soloCalibration(broken, []raceSample{peer}); e == nil {
			t.Fatal("unverified player accepted")
		}
	}
}
