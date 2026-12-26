// Choosing stations and the weather location on the Kindle itself.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// The list of UK stations (ODbL), downloaded the first time it is needed.
const stationsURL = "https://raw.githubusercontent.com/davwheat/uk-railway-stations/main/stations.json"

type station struct {
	Name string `json:"stationName"`
	CRS  string `json:"crsCode"`
}

// cfgMu guards cfg against the fetching goroutines. Only the main loop writes it.
var cfgMu sync.Mutex

func settingsNow() config {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	return cfg
}

// saveConfig applies c and remembers it.
func saveConfig(path string, c config) {
	cfgMu.Lock()
	cfg = c
	cfgMu.Unlock()
	b, err := json.Marshal(c)
	if err == nil {
		err = os.WriteFile(path+".new", b, 0o600)
	}
	if err == nil {
		err = os.Rename(path+".new", path)
	}
	if err != nil {
		log.Print(err) // still in effect until the next restart
	}
}

// stationName is the name to show for one end of the route.
func stationName(name, slug string) string {
	if name != "" {
		return name
	}
	words := strings.Split(slug, "-")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

func (c config) title() config {
	c.Title = strings.ToUpper(stationName(c.FromName, c.From) + " → " + stationName(c.ToName, c.To))
	return c
}

func (c config) withFrom(s station) config {
	c.From, c.FromName, c.Operator = strings.ToLower(s.CRS), s.Name, ""
	return c.title()
}

func (c config) withTo(s station) config {
	c.To, c.ToCode, c.ToName, c.Operator = strings.ToLower(s.CRS), s.CRS, s.Name, ""
	return c.title()
}

// swapped is the journey home. from is the current origin's code.
func (c config) swapped(from string) config {
	a, b := station{stationName(c.FromName, c.From), from}, station{stationName(c.ToName, c.To), c.ToCode}
	return c.withFrom(b).withTo(a)
}

// search lists up to four stations: code first, then names starting with q, then containing it.
func search(list []station, q string) []station {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return nil
	}
	rank := func(s station) int {
		n := strings.ToLower(s.Name)
		switch {
		case strings.ToLower(s.CRS) == q:
			return 0
		case strings.HasPrefix(n, q):
			return 1
		case strings.Contains(n, q):
			return 2
		}
		return 3
	}
	var out []station
	for _, s := range list {
		if rank(s) < 3 {
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return rank(out[a]) < rank(out[b]) })
	return out[:min(len(out), 4)]
}

func get(u string) ([]byte, error) {
	res, err := (&http.Client{Timeout: 15 * time.Second}).Get(u)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return nil, errNotFound
	}
	if res.StatusCode != 200 {
		return nil, errors.New(res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 2<<20))
}

var errNotFound = errors.New("not found")

func parseStations(b []byte) ([]station, error) {
	var all []station
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, err
	}
	out := all[:0]
	for _, s := range all {
		if s.Name != "" && crs.MatchString(s.CRS) {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("empty station list")
	}
	return out, nil
}

// loadStations reads the saved list, downloading it if there is none.
func loadStations(cache string) ([]station, error) {
	if b, err := os.ReadFile(cache); err == nil {
		if list, err := parseStations(b); err == nil {
			return list, nil
		}
	}
	b, err := get(stationsURL)
	if err != nil {
		return nil, err
	}
	list, err := parseStations(b)
	if err == nil {
		if err := os.WriteFile(cache, b, 0o600); err != nil {
			log.Print(err)
		}
	}
	return list, err
}

// parsePlace reads a postcodes.io reply, for a full postcode or its first half.
func parsePlace(b []byte) (place string, lat, lon float64, err error) {
	var r struct {
		Result struct {
			Latitude, Longitude *float64
			District            any    `json:"admin_district"`
			Outcode             string `json:"outcode"`
		}
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return "", 0, 0, err
	}
	v := r.Result
	if v.Latitude == nil || v.Longitude == nil {
		return "", 0, 0, errNotFound
	}
	switch d := v.District.(type) {
	case string:
		place = d
	case []any:
		if len(d) > 0 {
			place, _ = d[0].(string)
		}
	}
	return first(place, v.Outcode, "Local"), *v.Latitude, *v.Longitude, nil
}

func lookupPostcode(pc string) (string, float64, float64, error) {
	pc = url.PathEscape(strings.ReplaceAll(pc, " ", ""))
	b, err := get("https://api.postcodes.io/postcodes/" + pc)
	if errors.Is(err, errNotFound) {
		b, err = get("https://api.postcodes.io/outcodes/" + pc)
	}
	if err != nil {
		return "", 0, 0, err
	}
	return parsePlace(b)
}

type key struct {
	at    image.Rectangle
	label string
}

// keys is the on-screen keyboard, for both drawing it and reading taps.
func keys() (out []key) {
	row := func(y, x, w int, labels ...string) {
		for _, l := range labels {
			out = append(out, key{image.Rect(x, y, x+w, y+62), l})
			x += w
		}
	}
	row(470, 0, 60, strings.Split("1234567890", "")...)
	row(532, 0, 60, strings.Split("QWERTYUIOP", "")...)
	row(594, 30, 60, strings.Split("ASDFGHJKL", "")...)
	row(656, 30, 60, strings.Split("ZXCVBNM", "")...)
	row(656, 450, 120, "DELETE")
	row(718, 0, 180, "CANCEL")
	row(718, 180, 240, "SPACE")
	row(718, 420, 180, "OK")
	return out
}

const resultTop, resultStep = 190, 66

// typeAt applies a tap to the text box. It reports a finished entry: "cancel",
// "ok", or "pick" with the index of a tapped search result.
func typeAt(typed string, x, y int) (text, done string, picked int) {
	if y >= resultTop && y < resultTop+4*resultStep {
		return typed, "pick", (y - resultTop) / resultStep
	}
	for _, k := range keys() {
		if !image.Pt(x, y).In(k.at) {
			continue
		}
		switch k.label {
		case "CANCEL":
			return typed, "cancel", 0
		case "OK":
			return typed, "ok", 0
		case "DELETE":
			if typed != "" {
				typed = typed[:len(typed)-1]
			}
		case "SPACE":
			k.label = " "
			fallthrough
		default:
			if len(typed) < 30 {
				typed += k.label
			}
		}
		break
	}
	return typed, "", 0
}

var prompts = map[string]string{"from": "From station", "to": "To station", "postcode": "Weather postcode"}

func renderEntry(s state, at time.Time) *image.Gray {
	c := newCanvas(at, s.battery)
	c.text(24, 80, prompts[s.field], 34, true, 0, 0)
	c.fill(20, 112, 580, 172, 0)
	c.fill(23, 115, 577, 169, 255)
	c.text(38, 142, s.typed+"_", 30, false, 0, 0)
	if s.message != "" {
		c.text(24, resultTop+30, s.message, 24, false, 0, 0)
	} else if s.field != "postcode" {
		for i, v := range search(s.stations, s.typed) {
			y := resultTop + i*resultStep
			c.fill(20, y, 580, y+60, 0)
			c.fill(22, y+2, 578, y+58, 255)
			c.fit(36, y+30, fmt.Sprintf("%s  (%s)", v.Name, v.CRS), 26, 528)
		}
	}
	for _, k := range keys() {
		r := k.at
		c.fill(r.Min.X+2, r.Min.Y+2, r.Max.X-2, r.Max.Y-2, 0)
		c.fill(r.Min.X+4, r.Min.Y+4, r.Max.X-4, r.Max.Y-4, 255)
		c.text((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2, k.label, 24, true, 0, 1)
	}
	return c.img
}
