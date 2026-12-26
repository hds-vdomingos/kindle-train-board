package main

import (
	"testing"
	"time"
)

func TestNowX(t *testing.T) {
	at := func(h, m int) int { return nowX(time.Date(2026, 1, 1, h, m, 0, 0, uk)) }
	// 11:00 sits on the "11" tick (24 + 11*23 + 10), and the end of the day stays on screen
	if at(11, 0) != 287 || at(10, 59) >= at(11, 0) || at(23, 59) > 590 {
		t.Fatal(at(11, 0), at(10, 59), at(23, 59))
	}
}
