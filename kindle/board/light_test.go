package main

import "testing"

func TestLight(t *testing.T) {
	for x, want := range map[int]int{20: 0, trackX0: 0, (trackX0 + trackX1) / 2: 12, trackX1: 24, 580: 24} {
		if v := slide(x); v != want {
			t.Fatal(x, v)
		}
	}
	if settingsRow(setTop+lightRow*setStep+40) != lightRow || settingsRow(100) != -1 || settingsRow(771) != -1 ||
		settingsRow(setTop+5*setStep+10) != 5 {
		t.Fatal("rows")
	}
}
