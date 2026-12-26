package main

import (
	"testing"
	"time"
)

func press1(t *testing.T, typed, label string) (string, string) {
	for _, k := range keys() {
		if k.label == label {
			text, done, _ := typeAt(typed, (k.at.Min.X+k.at.Max.X)/2, (k.at.Min.Y+k.at.Max.Y)/2)
			return text, done
		}
	}
	t.Fatal("no key", label)
	return "", ""
}

func TestSetup(t *testing.T) {
	typed := ""
	for _, l := range []string{"S", "W", "1", "SPACE", "A", "B", "DELETE"} {
		typed, _ = press1(t, typed, l)
	}
	if typed != "SW1 A" {
		t.Fatalf("%q", typed)
	}
	if _, done := press1(t, typed, "OK"); done != "ok" {
		t.Fatal(done)
	}
	if _, done, i := typeAt("x", 300, resultTop+resultStep+5); done != "pick" || i != 1 {
		t.Fatal(done, i)
	}
	list, err := parseStations([]byte(`[{"stationName":"Kings Ambridge","crsCode":"KAM"},{"stationName":"Ambridge","crsCode":"AMB"},
		{"stationName":"Borchester","crsCode":"BOR"},{"stationName":"bad","crsCode":"../"}]`))
	if err != nil || len(list) != 3 {
		t.Fatal(list, err)
	}
	if got := search(list, "amb"); len(got) != 2 || got[0].CRS != "AMB" {
		t.Fatal(got)
	}
	c := cfg.withFrom(list[1]).withTo(list[2])
	if c.From != "amb" || c.ToCode != "BOR" || c.Title != "AMBRIDGE → BORCHESTER" || c.Operator != "" {
		t.Fatalf("%+v", c)
	}
	if back := c.swapped("AMB"); back.From != "bor" || back.ToCode != "AMB" || back.Title != "BORCHESTER → AMBRIDGE" {
		t.Fatalf("%+v", back)
	}
	path := t.TempDir() + "/config.json"
	old := cfg
	defer func() { cfg = old }()
	saveConfig(path, c)
	if got, err := loadConfig(path); err != nil || got != c {
		t.Fatal(got, err)
	}
	place, lat, lon, err := parsePlace([]byte(`{"result":{"latitude":51.5,"longitude":-0.1,"admin_district":["Westminster"],"outcode":"SW1A"}}`))
	if err != nil || place != "Westminster" || lat != 51.5 || lon != -0.1 {
		t.Fatal(place, lat, lon, err)
	}
	if _, _, _, err := parsePlace([]byte(`{"result":{"latitude":null,"longitude":null}}`)); err == nil {
		t.Fatal("postcode without a position accepted")
	}
	var r reader // one lift sends two "finger up" events: count one tap
	ev := func(typ, code uint16, v int32) []byte {
		b := make([]byte, 16)
		b[8], b[10], b[11] = byte(typ), byte(code), byte(code>>8)
		b[12], b[13], b[14], b[15] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
		return b
	}
	n := 0
	for _, e := range [][]byte{ev(3, 0x39, 7), ev(1, 0x14a, 1), ev(3, 0x39, -1), ev(1, 0x14a, 0), ev(3, 0x39, 8), ev(3, 0x39, -1)} {
		if _, ok := r.feed(e); ok {
			n++
		}
	}
	if n != 2 {
		t.Fatal("taps counted:", n)
	}
	renderEntry(state{field: "from", typed: "amb", stations: list}, time.Now())
	renderSettings(state{}, time.Now())
}
