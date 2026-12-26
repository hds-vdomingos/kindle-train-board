package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"testing"
	"time"
)

func TestRows(t *testing.T) {
	var s []service
	for _, x := range [][2]string{{"12:00", "13:10"}, {"12:20", "13:12"}, {"13:30", "14:20"}} {
		var v service
		err := json.Unmarshal([]byte(`{"departureInfo":{"scheduled":"2026-07-01T`+x[0]+`:00+00:00"},
			"journeyDetails":{"to":{"crs":"RDG"},"arrivalInfo":{"scheduled":"2026-07-01T`+x[1]+`:00+00:00"}}}`), &v)
		if err != nil {
			t.Fatal(err)
		}
		s = append(s, v)
	}
	at := time.Date(2026, 7, 1, 12, 50, 0, 0, uk)
	r := rows(s, at, time.Hour)
	if len(r) != 2 || r[0].took != "52 min" || !r[0].fastest || r[1].took != "70 min" || r[1].dep != "13:00" {
		t.Fatalf("%+v", r)
	}
	if len(rows(s, time.Date(2026, 7, 1, 12, 31, 0, 0, uk), 2*time.Hour)) != 3 {
		t.Fatal("two hour window ignored")
	}
	render(append(r, r[0], r[0], r[0], r[0], r[0], r[0], r[0], r[0], r[0]), nil, at, "80", 2, 1)
	render(nil, nil, at, "", 1, 0)
}

func TestTapsAndPages(t *testing.T) {
	ev := func(typ, code byte, v int32) []byte {
		b := make([]byte, 16)
		b[8], b[10], b[11] = typ, code, 0
		if code == 0x4a {
			b[11] = 1 // BTN_TOUCH is 0x14a
		}
		binary.LittleEndian.PutUint32(b[12:], uint32(v))
		return b
	}
	var r reader
	r.feed(ev(3, 0x35, 450))
	r.feed(ev(3, 0x36, 200))
	if _, ok := r.feed(ev(1, 0x4a, 1)); ok {
		t.Fatal("touch down counted")
	}
	got, ok := r.feed(ev(3, 0x39, -1))
	if !ok || got.x != 450 || got.y != 200 {
		t.Fatal(got, ok)
	}
	if got, ok := r.feed(ev(1, 116, 0)); !ok || !got.power {
		t.Fatal("power button ignored")
	}
	for _, c := range []struct {
		from page
		x, y int
		to   page
	}{
		{home, 100, 200, trains}, {home, 450, 200, forecast}, {home, 100, 400, lights}, {home, 450, 400, heating},
		{home, 100, 600, plugs}, {home, 450, 600, network}, {home, 300, 770, settings}, {settings, 300, 180, settings}, {settings, 300, 770, home}, {lights, 100, 400, lights}, {heating, 300, 770, home},
		{trains, 10, 10, home}, {trains, 300, 120, notices}, {notices, 300, 400, trains}, {forecast, 300, 770, home},
	} {
		if to := action(c.from, c.x, c.y); to != c.to {
			t.Errorf("%+v: got %v", c, to)
		}
	}
}

func TestWeather(t *testing.T) {
	w, err := parseWeather([]byte(`{"current":{"temperature_2m":7.4,"weather_code":3},"daily":{"time":["2026-12-25"],
		"weather_code":[61],"temperature_2m_max":[8],"temperature_2m_min":[3],"precipitation_probability_max":[20],"sunset":["2026-12-25T15:58"]},
		"hourly":{"time":["2026-12-25T14:00","2026-12-25T15:00","2026-12-26T09:00"],"precipitation_probability":[60,80,90]}}`))
	if err != nil || describe(w.Current.Code) != "Cloudy" {
		t.Fatal(w, err)
	}
	if _, err := parseWeather([]byte(`{}`)); err == nil {
		t.Fatal("empty forecast accepted")
	}
	if got := rainSummary(w.today(), 0); got != "Rain likely 14:00–16:00" {
		t.Fatal(got) // tomorrow's hours must not leak into today
	}
	if got := rainSummary(w.today(), 16); got != "No rain expected for the rest of today" || clock(w.Daily.Sunset[0]) != "15:58" {
		t.Fatal(got)
	}
	renderForecast(state{wx: w}, time.Now())
	renderHome(state{}, time.Now())
}

func TestTuyaAndConfirm(t *testing.T) {
	key := []byte("0123456789abcdef")
	reply := packet(cmdQuery, append(make([]byte, 4), encrypt(key, []byte(`{"dps":{"1":true}}`))...))
	b, err := readFrame(bytes.NewReader(reply))
	if err != nil {
		t.Fatal(err)
	}
	if on, ok := switchState(key, b); !on || !ok {
		t.Fatal("state not read back")
	}
	if _, ok := switchState([]byte("fedcba9876543210"), b); ok {
		t.Fatal("wrong key accepted")
	}
	now := time.Now()
	lamp, heater := device{Name: "Lights Hall", ID: "l"}, device{Name: "Heater Hall", ID: "h"}
	s := state{on: map[string]bool{"l": false, "h": false}}
	if set, v, _ := press(s, lamp, now); !set || !v {
		t.Fatal("light should switch on in one tap")
	}
	if set, _, confirm := press(s, heater, now); set || !confirm {
		t.Fatal("heater switched on without confirming")
	}
	s.confirmID, s.confirmAt = "h", now
	if set, v, _ := press(s, heater, now.Add(time.Second)); !set || !v {
		t.Fatal("confirmed heater not switched")
	}
	if set, _, _ := press(s, heater, now.Add(time.Minute)); set {
		t.Fatal("stale confirmation accepted")
	}
	s.on["h"] = true
	if set, v, _ := press(s, heater, now); !set || v {
		t.Fatal("switching off should take one tap")
	}
	if set, _, confirm := press(state{}, lamp, now); set || confirm {
		t.Fatal("switched a device in an unknown state")
	}
}

func TestRetry(t *testing.T) {
	calls := 0
	v, err := retry(6, 0, func() (bool, error) {
		if calls++; calls < 3 {
			return false, io.EOF
		}
		return true, nil
	})
	if !v || err != nil || calls != 3 {
		t.Fatal(v, err, calls)
	}
	calls = 0
	if _, err := retry(2, 0, func() (bool, error) { calls++; return false, io.EOF }); err == nil || calls != 2 {
		t.Fatal(err, calls)
	}
}
