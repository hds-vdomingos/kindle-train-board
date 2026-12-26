package main

import (
	"strings"
	"testing"
	"time"
)

func TestChart(t *testing.T) {
	const daily = `"daily":{"time":["2026-03-17"],"weather_code":[1],"temperature_2m_max":[9],"temperature_2m_min":[3],
		"precipitation_probability_max":[20],"sunset":["2026-03-17T18:10"],"wind_speed_10m_max":[22]}`
	w, err := parseWeather([]byte(`{` + daily + `,"hourly":{"time":["2026-03-17T09:00","2026-03-18T09:00"],
		"precipitation_probability":[60,10],"wind_speed_10m":[14.4,30],"sunshine_duration":[120,0]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if sun, wind := w.day(w.Hourly.Sun), w.day(w.Hourly.Wind); sun[9] != 120 || wind[9] != 14.4 || wind[10] != -1 {
		t.Fatal(sun, wind)
	}
	renderForecast(state{wx: w}, time.Date(2026, 3, 17, 23, 59, 0, 0, uk))
	_, err = parseWeather([]byte(`{` + daily + `,"hourly":{"time":["2026-03-17T09:00"],
		"precipitation_probability":[60],"wind_speed_10m":[1,2]}}`))
	if err == nil {
		t.Fatal("mismatched wind series accepted")
	}
	if sunX(300, 295) != 323 || sunX(290, 295) != 267 || sunX(400, 295) != 400 {
		t.Fatal("sun icon under the marker")
	}
	if u := cfg.weatherURL(); !strings.Contains(u, "sunshine_duration") || !strings.Contains(u, "wind_speed_unit=mph") {
		t.Fatal(u)
	}
}
