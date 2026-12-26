// Kindle home dashboard: trains, weather and Smart Life devices, drawn at
// 600x800 and shown with fbink. No server.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	_ "time/tzdata"

	_ "golang.org/x/crypto/x509roots/fallback" // the Kindle's CA list may be stale
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	fbink = "/mnt/us/libkh/bin/fbink"
	frame = "/tmp/board.png"
)

type times struct{ Scheduled, Estimated, Actual string }

type service struct {
	Destination    []struct{ LocationName, Via string }
	Operator       struct{ Name string }
	Platform       any
	Status         struct{ Status string }
	DepartureInfo  times
	JourneyDetails struct {
		To          struct{ Crs string }
		ArrivalInfo times
	}
}

type row struct {
	dep, dest, via, platform, status, took string
	fastest                                bool
}

var uk, _ = time.LoadLocation("Europe/London")

func first(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

// rows returns trains to dest leaving within the given time, fastest first.
func rows(services []service, now time.Time, within time.Duration) []row {
	type match struct {
		mins   int // MaxInt when unknown or cancelled
		leaves time.Time
		s      service
	}
	var ms []match
	for _, s := range services {
		d, j := s.DepartureInfo, s.JourneyDetails
		leaves, err := time.Parse(time.RFC3339, first(d.Estimated, d.Scheduled))
		if err != nil || j.To.Crs != cfg.ToCode || d.Actual != "" ||
			leaves.Before(now.Add(-time.Minute)) || leaves.After(now.Add(within)) {
			continue
		}
		m := match{math.MaxInt, leaves, s}
		arrives, err := time.Parse(time.RFC3339, first(j.ArrivalInfo.Estimated, j.ArrivalInfo.Scheduled))
		if err == nil && s.Status.Status != "Cancelled" {
			m.mins = int(math.Round(arrives.Sub(leaves).Minutes()))
		}
		ms = append(ms, m)
	}
	sort.SliceStable(ms, func(a, b int) bool {
		if ms[a].mins != ms[b].mins {
			return ms[a].mins < ms[b].mins
		}
		return ms[a].leaves.Before(ms[b].leaves)
	})
	var out []row
	for _, m := range ms {
		r := row{dep: m.leaves.In(uk).Format("15:04"), dest: "?", platform: "-", status: m.s.Status.Status, took: "-"}
		if len(m.s.Destination) > 0 {
			r.dest = first(m.s.Destination[0].LocationName, "?")
			r.via = strings.TrimPrefix(m.s.Destination[0].Via, "via ")
		}
		if m.s.Platform != nil && m.s.Platform != "" {
			r.platform = fmt.Sprint(m.s.Platform)
		}
		if m.mins != math.MaxInt {
			r.took = fmt.Sprintf("%d min", m.mins)
			r.fastest = m.mins == ms[0].mins
		}
		out = append(out, r)
	}
	return out
}

var nextData = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__"[^>]*>(.*?)</script>`)

type departures struct {
	services []service
	notices  []string
}

func fetch(c config) (departures, error) {
	req, _ := http.NewRequest("GET", c.trainsURL(), nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; personal e-ink dashboard)")
	res, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return departures{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return departures{}, errors.New(res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return departures{}, err
	}
	return parseBoard(body, c.Operator)
}

func parseBoard(body []byte, operator string) (departures, error) {
	m := nextData.FindSubmatch(body)
	if m == nil {
		return departures{}, errors.New("page layout changed: __NEXT_DATA__ not found")
	}
	var data struct {
		Props struct {
			PageProps struct {
				LiveTrainsState struct {
					Queries []struct {
						State struct {
							Data struct {
								Pages []struct {
									Services     []service
									NrccMessages []struct{ Message string }
								}
							}
						}
					}
				}
				LayoutData struct {
					Alerts struct {
						Queries []struct {
							State struct{ Data []alert }
						}
					}
				}
			}
		}
	}
	if err := json.Unmarshal(m[1], &data); err != nil {
		return departures{}, err
	}
	pp := data.Props.PageProps
	q := pp.LiveTrainsState.Queries
	if len(q) == 0 || len(q[0].State.Data.Pages) == 0 {
		return departures{}, errors.New("page layout changed: no departures block")
	}
	board := q[0].State.Data.Pages[0]
	var station []string
	for _, v := range board.NrccMessages {
		station = append(station, v.Message)
	}
	var alerts []alert
	for _, v := range pp.LayoutData.Alerts.Queries {
		alerts = append(alerts, v.State.Data...)
	}
	operators := []string{operator}
	for _, v := range board.Services {
		operators = append(operators, v.Operator.Name)
	}
	return departures{board.Services, noticesFrom(station, alerts, operators)}, nil
}

var faces = map[string]font.Face{}

func face(size float64, bold bool) font.Face {
	key := fmt.Sprint(size, bold)
	if faces[key] == nil {
		ttf := goregular.TTF
		if bold {
			ttf = gobold.TTF
		}
		f, err := opentype.Parse(ttf)
		if err != nil {
			panic(err)
		}
		faces[key], err = opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			panic(err)
		}
	}
	return faces[key]
}

type canvas struct {
	img *image.Gray
}

func (c canvas) fill(x0, y0, x1, y1 int, g uint8) {
	draw.Draw(c.img, image.Rect(x0, y0, x1, y1), image.NewUniform(color.Gray{g}), image.Point{}, draw.Src)
}

// fit draws bold text at x, shrinking it until it is no wider than width.
func (c canvas) fit(x, y int, s string, size float64, width int) {
	for size > 14 && font.MeasureString(face(size, true), s).Ceil() > width {
		size -= 2
	}
	c.text(x, y, s, size, true, 0, 0)
}

// text's align is 0 left, 1 centre, 2 right; y is the vertical middle.
func (c canvas) text(x, y int, s string, size float64, bold bool, g uint8, align int) {
	f := face(size, bold)
	d := font.Drawer{Dst: c.img, Src: image.NewUniform(color.Gray{g}), Face: f}
	w := d.MeasureString(s).Ceil()
	d.Dot = fixed.P(x-w*align/2, y+(f.Metrics().Ascent-f.Metrics().Descent).Round()/2)
	d.DrawString(s)
}

// newCanvas is a blank page with the status bar.
func newCanvas(at time.Time, battery string) canvas {
	c := canvas{image.NewGray(image.Rect(0, 0, 600, 800))}
	c.fill(0, 0, 600, 800, 255)
	c.fill(0, 0, 600, 40, 17)
	c.text(14, 20, at.Format("15:04"), 20, false, 255, 0)
	if _, err := strconv.Atoi(battery); err == nil {
		c.text(586, 20, "Battery "+battery+"%", 20, false, 255, 2)
	}
	return c
}

func render(board []row, fetchErr error, at time.Time, battery string, hours, notes int) *image.Gray {
	c := newCanvas(at, battery)
	img, fill, text := c.img, c.fill, c.text
	fill(0, 40, 600, 102, 238)
	c.fit(14, 71, cfg.Title, 29, 572)
	fill(0, 102, 600, 106, 0)
	span := "HOUR"
	if hours > 1 {
		span = fmt.Sprintf("%d HOURS", hours)
	}
	if notes > 0 { // tapping this bar opens the notices
		fill(0, 106, 600, 145, 0)
		text(300, 126, fmt.Sprintf("DISRUPTION NOTICES: %d · TAP TO READ", notes), 21, true, 255, 1)
	} else {
		text(14, 126, "NEXT "+span+" · FASTEST FIRST", 19, false, 85, 0)
	}
	fill(0, 145, 600, 147, 170)

	if errors.Is(fetchErr, errUpdating) {
		text(300, 400, "Updating…", 30, true, 0, 1)
		board = nil
	} else if fetchErr != nil {
		text(300, 400, "Could not fetch departures", 30, true, 0, 1)
		board = nil
	} else if len(board) == 0 {
		text(300, 400, "No trains in the next "+strings.ToLower(span), 30, true, 0, 1)
	}
	compact := len(board) > 6 // one line each, so ten fit
	for i, r := range board {
		if compact {
			if i == 10 {
				break
			}
			y := 152 + i*61
			var ink uint8
			if r.fastest {
				fill(14, y+2, 586, y+59, 0)
				ink = 255
			}
			fill(14, y+59, 586, y+60, 170)
			text(24, y+30, r.dep, 34, true, ink, 0)
			if r.status == "Cancelled" {
				fill(22, y+29, 122, y+33, ink)
			}
			text(150, y+30, r.took, 26, true, ink, 0)
			text(300, y+30, "Plat "+r.platform, 22, false, ink, 0)
			status := r.status
			if status == "OnTime" {
				status = "On time"
			}
			text(576, y+30, status, 22, status != "On time", ink, 2)
			continue
		}
		if i == 6 { // six cards fill the screen
			break
		}
		y := 156 + i*102
		fill(14, y, 586, y+93, 0) // border
		fill(16, y+2, 584, y+91, 255)
		var bg, ink uint8 = 238, 0
		mid := y + 46
		if r.fastest {
			bg, ink, mid = 0, 255, y+38
		}
		fill(16, y+2, 172, y+91, bg)
		text(93, mid, r.dep, 44, true, ink, 1)
		if r.fastest {
			text(93, y+74, "FASTEST", 18, true, 255, 1)
		}
		if r.status == "Cancelled" {
			fill(34, y+44, 153, y+48, ink)
		}
		text(190, y+30, r.took, 32, true, 0, 0)
		sub := r.dest
		if r.via != "" {
			sub = "via " + r.via
		}
		text(190, y+68, sub, 22, false, 68, 0)
		text(570, y+30, "Plat "+r.platform, 24, false, 0, 2)
		switch r.status {
		case "":
		case "OnTime":
			text(570, y+68, "On time", 22, false, 68, 2)
		default: // anything unusual is inverted so it stands out
			w := font.MeasureString(face(22, true), r.status).Ceil()
			fill(560-w, y+54, 572, y+84, 0)
			text(566, y+68, r.status, 22, true, 255, 2)
		}
	}
	fill(0, 771, 600, 773, 0)
	text(14, 787, "Updated: "+at.Format("15:04"), 17, false, 85, 0)
	live := "● live"
	if fetchErr != nil {
		live = "no data"
	}
	text(586, 787, live, 17, false, 85, 2)
	text(300, 787, "tap to go back", 17, false, 85, 1)
	return img
}

func save(img image.Image, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	return errors.Join(png.Encode(f, img), f.Close())
}

// show puts img on the screen. A flash redraws everything and leaves no
// ghosting; otherwise only the changed areas of the panel are refreshed.
func show(img image.Image, areas []image.Rectangle, flash bool) {
	if err := save(img, frame); err != nil {
		log.Print(err)
		return
	}
	draw := []string{"-q", "-g", "file=" + frame}
	if flash {
		run(fbink, append(draw, "-f")...)
		return
	}
	run(fbink, append(draw, "-b")...) // into memory only, then refresh what changed
	for _, r := range areas {
		run(fbink, "-q", "-s", fmt.Sprintf("top=%d,left=%d,width=%d,height=%d", r.Min.Y, r.Min.X, r.Dx(), r.Dy()))
	}
}

func battery() string {
	b, _ := exec.Command("lipc-get-prop", "com.lab126.powerd", "battLevel").Output()
	return strings.TrimSpace(string(b))
}

func main() {
	preview := flag.String("preview", "", "draw every page from live data into this folder and exit")
	devFile := flag.String("devices", "/mnt/us/tuya.json", "Smart Life devices: name, id, key, ip")
	cloudFile := flag.String("cloud", "/mnt/us/tuya-cloud.json", "optional Tuya cloud key, for devices not reachable locally")
	cfgFile := flag.String("config", "/mnt/us/config.json", "stations and weather location")
	flag.Parse()
	var cfgErr error
	if cfg, cfgErr = loadConfig(*cfgFile); cfgErr != nil {
		log.Print(cfgErr, " (showing the example location)")
	}
	var cloudErr error
	if remote, cloudErr = loadCloud(*cloudFile); cloudErr != nil {
		log.Print(cloudErr)
	}
	devs, devErr := loadDevices(*devFile)
	if devErr != nil {
		log.Print(devErr)
	}
	noCloud := filepath.Join(filepath.Dir(*cloudFile), "NO_CLOUD")
	_, statErr := os.Stat(noCloud)
	cloudOff.Store(statErr == nil)
	longTrains := filepath.Join(filepath.Dir(*cloudFile), "TRAINS_2H")
	hours := 1
	if _, err := os.Stat(longTrains); err == nil {
		hours = 2
	}
	// with a router set up, show what it says; otherwise only test the speed from here
	box, boxErr := loadRouter(filepath.Join(filepath.Dir(*cfgFile), "router.json"))
	if boxErr != nil && !errors.Is(boxErr, os.ErrNotExist) {
		log.Print(boxErr)
	}
	if *preview != "" {
		s := state{devices: devs, on: map[string]bool{}, cloudOff: cloudOff.Load(), hours: hours}
		for _, d := range devs { // read-only
			if v, err := query(d); err == nil {
				s.on[d.ID] = v
			} else {
				log.Print(d.Name, ": ", err)
			}
		}
		d, err := fetch(cfg)
		s.services, s.notices, s.trainErr = d.services, d.notices, err
		s.wx, s.wxErr = fetchWeather(cfg)
		s.netErr = errNoRouter
		if box != nil {
			if s.net, s.netErr = box.network(10 * time.Second); s.netErr != nil {
				log.Print(s.netErr)
			} else {
				s.netPick = s.net.Nodes[len(s.net.Nodes)-1].ID
				s.wifi, _ = box.speed(false, 3*time.Second)
			}
		}
		for name, p := range map[string]page{"network": network, "map": netMap, "netdevices": netDevices, "node": netNodePage, "home": home, "trains": trains, "weather": forecast, "lights": lights, "heating": heating, "plugs": plugs, "settings": settings, "notices": notices, "entry": entry} {
			if err := save(draw1(p, s, time.Now().In(uk)), filepath.Join(*preview, name+".png")); err != nil {
				log.Fatal(err)
			}
		}
		if err := errors.Join(s.trainErr, s.wxErr); err != nil {
			log.Fatal(err)
		}
		return
	}

	// fetching happens off the main loop so a slow network never delays a tap
	trainsIn := make(chan state)
	weatherIn := make(chan state)
	trainsNow, weatherNow := make(chan struct{}, 1), make(chan struct{}, 1)
	go poll(time.Minute, trainsNow, func(started time.Time) bool {
		d, err := fetch(settingsNow())
		trainsIn <- state{services: d.services, notices: d.notices, trainErr: err, fetched: started}
		return err == nil
	})
	go poll(15*time.Minute, weatherNow, func(started time.Time) bool {
		w, err := fetchWeather(settingsNow())
		weatherIn <- state{wx: w, wxErr: err, fetched: started}
		return err == nil
	})

	s := state{battery: battery(), devices: devs, on: map[string]bool{}, waiting: map[string]bool{}, cloudOff: cloudOff.Load(), hours: hours, netErr: errUpdating}
	if box == nil {
		s.netErr = errNoRouter
	}
	s.light = light()
	current := home
	var panel screen
	redraw := func() {
		img := draw1(current, s, time.Now().In(uk))
		if areas, flash := panel.plan(current, img.Pix, time.Now()); len(areas) > 0 {
			show(img, areas, flash)
		}
	}
	t0 := <-trainsIn
	s.services, s.notices, s.trainErr = t0.services, t0.notices, t0.trainErr
	first := <-weatherIn
	s.wx, s.wxErr = first.wx, first.wxErr
	if err := errors.Join(s.trainErr, s.wxErr); err != nil {
		log.Print(err)
	}
	redraw()

	woke := time.Time{}                     // results asked for before this are stale
	var trainsSince, weatherSince time.Time // likewise, for a changed place
	kick := func(c chan struct{}) {
		select {
		case c <- struct{}{}:
		default:
		}
	}
	// apply saves a new route or weather place and fetches it at once
	apply := func(c config) {
		route, place := c.From != cfg.From || c.To != cfg.To, c.Lat != cfg.Lat || c.Lon != cfg.Lon
		saveConfig(*cfgFile, c)
		if route {
			trainsSince = time.Now()
			s.services, s.notices, s.trainErr = nil, nil, errUpdating
			kick(trainsNow)
		}
		if place {
			weatherSince = time.Now()
			s.wx, s.wxErr = nil, errUpdating
			kick(weatherNow)
		}
	}
	speedIn := make(chan state)
	speedNow := make(chan struct{}, 1)
	netIn, netNow := make(chan state), make(chan struct{}, 1)
	if box != nil {
		go poll(5*time.Minute, netNow, func(started time.Time) bool {
			n, err := box.network(8 * time.Second)
			netIn <- state{net: n, netErr: err, fetched: started}
			return err == nil
		})
	}
	var speedForced atomic.Bool // a speed test button was tapped
	go poll(30*time.Minute, speedNow, func(started time.Time) bool {
		var label string
		var err error
		if box != nil {
			if label, err = box.speed(speedForced.Swap(false), 3*time.Second); err != nil {
				label = "Speed test failed"
			}
		} else {
			var v float64
			v, err = measureSpeed(speedURL)
			label = speedLabel(v, err)
		}
		if err != nil {
			log.Print(err)
		}
		speedIn <- state{wifi: label, fetched: started}
		return err == nil
	})
	stationFile := filepath.Join(filepath.Dir(*cfgFile), "stations.json")
	type reply struct {
		at  time.Time
		id  string
		on  bool
		err error
	}
	replies := make(chan reply)
	ask := func(d device) {
		s.waiting[d.ID] = true
		at := time.Now()
		go func() {
			// Wi-Fi takes a while to come back after sleep or boot
			v, err := retry(6, 5*time.Second, func() (bool, error) { return query(d) })
			replies <- reply{at, d.ID, v, err}
		}()
	}
	found := make(chan [2]string)
	go discover(func(id, ip string) { found <- [2]string{id, ip} })
	refresh := func() {
		for _, d := range s.devices {
			ask(d)
		}
	}
	refresh()
	expired := make(<-chan time.Time)

	taps := make(chan tap, 8)
	listen(taps)
	start, last := time.Now(), time.Time{}
	ticks := 0
	for {
		select {
		case n := <-speedIn:
			if n.fetched.Before(woke) {
				continue
			}
			s.wifi = n.wifi
			kick(netNow) // the history has a new entry
			redraw()
		case n := <-netIn:
			if n.fetched.Before(woke) {
				continue
			}
			if n.netErr != nil {
				log.Print(n.netErr)
			}
			s.net, s.netErr = n.net, n.netErr
			if current == home || current >= network {
				redraw()
			}
		case n := <-trainsIn:
			if n.fetched.Before(woke) || n.fetched.Before(trainsSince) {
				continue
			}
			if n.trainErr != nil {
				log.Print(n.trainErr)
			}
			s.services, s.notices, s.trainErr, s.battery = n.services, n.notices, n.trainErr, battery()
			// pick up changes made in the app: local devices every minute, all of them
			// every 10th, as the free Tuya cloud plan has a request quota
			ticks++
			for _, d := range s.devices {
				if d.IP != "" || ticks%10 == 0 {
					ask(d)
				}
			}
			redraw()
		case r := <-replies:
			if r.at.Before(woke) {
				continue
			}
			waited := s.waiting[r.id]
			delete(s.waiting, r.id)
			old, known := s.on[r.id]
			if r.err != nil {
				log.Print(r.id, ": ", r.err)
				delete(s.on, r.id)
			} else {
				s.on[r.id] = r.on
			}
			if (current == home || current >= lights) && (waited && !known || known == (r.err != nil) || old != s.on[r.id]) {
				redraw()
			}
		case f := <-found:
			for i, d := range s.devices {
				if d.ID == f[0] && d.IP != f[1] {
					log.Print(d.Name, " is at ", f[1])
					s.devices[i].IP = f[1]
					ask(s.devices[i])
				}
			}
		case <-expired:
			s.confirmID = ""
			redraw()
		case n := <-weatherIn:
			if n.fetched.Before(woke) || n.fetched.Before(weatherSince) {
				continue
			}
			if n.wxErr != nil {
				log.Print(n.wxErr)
			}
			s.wx, s.wxErr = n.wx, n.wxErr
			if current == home || current == forecast {
				redraw()
			}
		case t := <-taps:
			// skip the launching tap, and the second lift event of the same touch
			if time.Since(start) < 3*time.Second || current != entry && time.Since(last) < 400*time.Millisecond {
				continue
			}
			last = time.Now()
			if current != entry { // the log must not spell out a postcode
				log.Printf("tap %d,%d power=%v", t.x, t.y, t.power)
			}
			if t.power {
				sleep()
				panel = screen{}    // the screensaver was drawn over us
				for len(taps) > 0 { // the waking press is not another request to sleep
					<-taps
				}
				current, s.battery, last = home, battery(), time.Now()
				woke = last
				s.forget()
				if box == nil {
					s.netErr = errNoRouter
				}
				kick(netNow)
				s.light = light()
				clear(s.waiting)
				s.wifi = ""
				kick(speedNow)
				kick(trainsNow)
				kick(weatherNow)
				refresh()
				redraw()
				continue
			}
			if out, ok := netSwipe(s, current, t.dx, t.dy); ok {
				s, last = out, time.Now()
				redraw()
				continue
			}
			if current >= network {
				next, out, test := netTap(s, current, t.x, t.y)
				current, s = next, out
				if test && !strings.HasPrefix(s.wifi, "Testing") {
					speedForced.Store(true)
					s.wifi = "Testing speed…"
					kick(speedNow)
				}
				redraw()
				last = time.Now()
				continue
			}
			if current == settings && settingsRow(t.y) == lightRow {
				v := slide(t.x)
				s.light = v
				setLight(v)
				redraw()
				continue
			}
			if current == entry {
				typed, done, i := typeAt(s.typed, t.x, t.y)
				s.typed, s.message = typed, ""
				found := search(s.stations, s.typed)
				switch {
				case done == "cancel":
					current = settings
				case s.field == "postcode" && done == "ok":
					s.message = "Looking up…"
					redraw()
					// shortcut: taps wait while this runs (15s at most); move to a goroutine if that annoys
					place, lat, lon, err := lookupPostcode(s.typed)
					switch {
					case errors.Is(err, errNotFound):
						s.message = "Postcode not found"
					case err != nil:
						log.Print("postcode lookup failed") // the error would put the postcode in the log
						s.message = "Lookup failed: check Wi-Fi"
					default:
						c := cfg
						c.Place, c.Lat, c.Lon = place, lat, lon
						apply(c)
						current = settings
					}
				case s.field != "postcode" && (done == "ok" && len(found) > 0 || done == "pick" && i < len(found)):
					if done == "ok" {
						i = 0
					}
					if s.field == "from" {
						apply(cfg.withFrom(found[i]))
					} else {
						apply(cfg.withTo(found[i]))
					}
					current = settings
				}
				redraw()
				continue
			}
			if row := settingsRow(t.y); current == settings && row >= 2 && row < lightRow {
				s.field, s.typed, s.message = []string{"from", "to", "", "postcode"}[row-2], "", ""
				if row == 4 { // swap: the journey home
					code := strings.ToUpper(cfg.From)
					if len(code) != 3 { // a full station name from a hand-written file
						if s.stations == nil {
							s.stations, _ = loadStations(stationFile)
						}
						for _, v := range s.stations {
							if cfg.FromName == v.Name || stationName("", cfg.From) == v.Name {
								code = v.CRS
							}
						}
					}
					if len(code) == 3 {
						apply(cfg.swapped(code))
					}
					redraw()
					continue
				}
				current = entry
				if s.field != "postcode" && s.stations == nil {
					s.message = "Getting the station list…"
					redraw()
					list, err := loadStations(stationFile)
					s.stations, s.message = list, ""
					if err != nil {
						log.Print(err)
						s.message = "No station list: check Wi-Fi"
					}
				}
				redraw()
				continue
			}
			if current == settings && settingsRow(t.y) == 1 {
				s.hours = 3 - s.hours // 1 or 2: the departures page goes no further
				setFlag(longTrains, s.hours == 2)
				redraw()
				continue
			}
			if current == settings && remote != nil && settingsRow(t.y) == 0 {
				s.cloudOff = !s.cloudOff
				setCloud(noCloud, s.cloudOff)
				log.Printf("cloud off: %v", s.cloudOff)
				for _, d := range s.devices {
					if s.cloudOff && d.IP == "" {
						delete(s.on, d.ID)
					}
				}
				refresh()
				redraw()
				continue
			}
			if list, i := on(s.devices, current), rowAt(t.y); current >= lights && i >= 0 && i < len(list) {
				d := list[i]
				doSet, value, confirm := press(s, d, last)
				s.confirmID = ""
				switch {
				case doSet:
					log.Printf("switch %s to %v", d.Name, value)
					go func() {
						v, err := set(d, value)
						replies <- reply{time.Now(), d.ID, v, err}
					}()
				case confirm:
					s.confirmID, s.confirmAt, expired = d.ID, last, time.After(confirmFor)
					redraw()
				default:
					ask(d)
				}
				continue
			}
			if next := action(current, t.x, t.y); next != current {
				current, s.confirmID = next, ""
				if current == network {
					s.netPage = 0
					kick(netNow)
				}
				for _, d := range on(s.devices, current) { // fresh state for the page being opened
					ask(d)
				}
				redraw()
				last = time.Now()
			}
		}
	}
}
