// Where you are: read from a file on the Kindle, so none of it lives in the code.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
)

type config struct {
	From     string  `json:"from"`     // station as it appears in the nationalrail.co.uk address
	To       string  `json:"to"`       // destination, same form
	ToCode   string  `json:"toCode"`   // destination's three-letter code
	Title    string  `json:"title"`    // heading of the trains page
	Operator string  `json:"operator"` // whose network alerts to show
	Place    string  `json:"place"`    // heading of the weather page
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	FromName string  `json:"fromName,omitempty"`
	ToName   string  `json:"toName,omitempty"`
}

// cfg starts as an example, so the program runs before it is set up.
var cfg = config{From: "london-paddington", To: "reading", ToCode: "RDG", Title: "PADDINGTON → READING",
	Operator: "Great Western Railway", Place: "London", Lat: 51.51, Lon: -0.13}

var (
	slug = regexp.MustCompile(`^[a-z0-9-]+$`)
	crs  = regexp.MustCompile(`^[A-Z]{3}$`)
)

func loadConfig(path string) (config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	var c config
	if err := json.Unmarshal(b, &c); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	if !slug.MatchString(c.From) || !slug.MatchString(c.To) || !crs.MatchString(c.ToCode) ||
		c.Title == "" || c.Place == "" || c.Lat == 0 && c.Lon == 0 {
		return cfg, errors.New(path + ": need from, to, toCode, title, place, lat and lon")
	}
	return c, nil
}

func (c config) trainsURL() string {
	return "https://www.nationalrail.co.uk/live-trains/departures/" + c.From + "/" + c.To + "/"
}

func (c config) weatherURL() string {
	return fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%.2f&longitude=%.2f&timezone=Europe%%2FLondon&forecast_days=4"+
		"&current=temperature_2m,weather_code,is_day&daily=weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max,sunset,sunrise,wind_speed_10m_max"+
		"&hourly=precipitation_probability,wind_speed_10m,sunshine_duration,weather_code,is_day&wind_speed_unit=mph", c.Lat, c.Lon)
}
