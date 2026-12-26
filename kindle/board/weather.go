package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type weather struct {
	Current struct {
		Temp float64 `json:"temperature_2m"`
		Code int     `json:"weather_code"`
		Day  *int    `json:"is_day"`
	}
	Hourly struct {
		Time []string
		Rain []int     `json:"precipitation_probability"`
		Wind []float64 `json:"wind_speed_10m"`
		Sun  []float64 `json:"sunshine_duration"` // seconds in each hour
		Code []float64 `json:"weather_code"`
		Day  []float64 `json:"is_day"`
	}
	Daily struct {
		Time    []string
		Code    []int     `json:"weather_code"`
		Max     []float64 `json:"temperature_2m_max"`
		Min     []float64 `json:"temperature_2m_min"`
		Rain    []int     `json:"precipitation_probability_max"`
		Sunset  []string
		Sunrise []string
		Wind    []float64 `json:"wind_speed_10m_max"`
	}
}

func parseWeather(b []byte) (*weather, error) {
	w := &weather{}
	if err := json.Unmarshal(b, w); err != nil {
		return nil, err
	}
	d := w.Daily
	if n := len(d.Time); n == 0 || len(d.Code) != n || len(d.Max) != n || len(d.Min) != n || len(d.Rain) != n || len(d.Sunset) != n || len(w.Hourly.Time) != len(w.Hourly.Rain) {
		return nil, errors.New("weather: incomplete forecast")
	}
	// wind and sun may be missing, but never misaligned
	for _, s := range [][2]int{{len(w.Hourly.Wind), len(w.Hourly.Time)}, {len(w.Hourly.Sun), len(w.Hourly.Time)}, {len(d.Wind), len(d.Time)},
		{len(w.Hourly.Code), len(w.Hourly.Time)}, {len(w.Hourly.Day), len(w.Hourly.Time)}, {len(d.Sunrise), len(d.Time)}} {
		if s[0] != 0 && s[0] != s[1] {
			return nil, errors.New("weather: incomplete forecast")
		}
	}
	return w, nil
}

func fetchWeather(c config) (*weather, error) {
	res, err := (&http.Client{Timeout: 15 * time.Second}).Get(c.weatherURL())
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New(res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return parseWeather(b)
}

// likely is the chance of rain, in percent, from which an hour counts as rainy.
const likely = 50

// today returns the chance of rain for each hour of the first forecast day; -1 if unknown.
func (w *weather) today() (h [24]int) {
	for i := range h {
		h[i] = -1
	}
	for i, s := range w.Hourly.Time {
		if t, err := time.Parse("2006-01-02T15:04", s); err == nil && s[:10] == w.Daily.Time[0] {
			h[t.Hour()] = w.Hourly.Rain[i]
		}
	}
	return h
}

// rainSummary lists the rainy spells from hour `from` to midnight.
func rainSummary(h [24]int, from int) string {
	var spells []string
	start := -1
	for i := from; i <= 24; i++ {
		wet := i < 24 && h[i] >= likely
		if wet && start < 0 {
			start = i
		} else if !wet && start >= 0 {
			spells = append(spells, fmt.Sprintf("%02d:00–%02d:00", start, i%24))
			start = -1
		}
	}
	if spells == nil {
		return "No rain expected for the rest of today"
	}
	if len(spells) > 3 {
		spells = append(spells[:3], "more")
	}
	return "Rain likely " + strings.Join(spells, ", ")
}

// describe turns a WMO weather code into words.
func describe(c int) string {
	switch {
	case c == 0:
		return "Clear"
	case c <= 2:
		return "Partly cloudy"
	case c == 3:
		return "Cloudy"
	case c <= 48:
		return "Fog"
	case c <= 57:
		return "Drizzle"
	case c <= 67, c >= 80 && c <= 82:
		return "Rain"
	case c <= 77, c == 85, c == 86:
		return "Snow"
	}
	return "Thunder"
}
