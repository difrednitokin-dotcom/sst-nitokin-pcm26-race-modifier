package main

import "testing"

func TestDistance(t *testing.T) {
	for _, tc := range []struct {
		b, d float64
		n    byte
	}{{12, 24, 12}, {12, 30, 15}, {10, 30, 18}, {12, 25, 13}, {12, 48, 24}, {12, 12, 6}} {
		n, e := coefficientForKM(tc.b, tc.d)
		if e != nil || n != tc.n {
			t.Fatalf("%+v: %d %v", tc, n, e)
		}
	}
	for _, d := range []float64{0, 9, 41} {
		if _, e := coefficientForKM(10, d); e == nil {
			t.Fatal(d)
		}
	}
	for _, s := range []string{"NaN", "Inf", "-1", "0", "301", "foo"} {
		if _, e := parseKM(s); e == nil {
			t.Fatal(s)
		}
	}
	if v, e := parseKM("12,5"); e != nil || v != 12.5 {
		t.Fatal(v, e)
	}
}
