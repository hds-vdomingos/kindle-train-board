package main

import (
	"image"
	"testing"
	"time"
)

func TestChanged(t *testing.T) {
	a, b := make([]byte, 600*800), make([]byte, 600*800)
	if changed(a, b) != nil {
		t.Fatal("identical images differ")
	}
	b[20*600+50], b[30*600+90], b[500*600+300] = 1, 1, 1 // two clock digits and a chart pixel
	got := changed(a, b)
	if len(got) != 2 || got[0] != image.Rect(50, 20, 91, 31) || got[1] != image.Rect(300, 500, 301, 501) {
		t.Fatal(got)
	}
	for y := 100; y < 800; y += 100 {
		b[y*600] = 1
	}
	if got = changed(a, b); len(got) != 1 || got[0] != image.Rect(0, 20, 301, 701) {
		t.Fatal("many areas should merge:", got)
	}
}

func TestScreenPlan(t *testing.T) {
	var s screen
	now := time.Now()
	pix := func(v byte) []byte {
		p := make([]byte, 600*800)
		p[0] = v
		return p
	}
	check := func(p page, v byte, at time.Time, draw, flash bool) {
		t.Helper()
		if a, f := s.plan(p, pix(v), at); (len(a) > 0) != draw || f != flash {
			t.Fatal(p, v, "got", a, f)
		}
	}
	check(home, 1, now, true, true)   // first draw
	check(home, 1, now, false, false) // nothing changed
	check(home, 2, now, true, false)  // the clock ticked
	check(trains, 3, now, true, false)
	for i := 0; i < flashTurns-2; i++ {
		check([]page{home, trains}[i%2], byte(4+i), now, true, false)
	}
	check(forecast, 20, now, true, true) // ghosting cleared after enough page changes
	check(forecast, 21, now.Add(flashEvery), true, true)
}
