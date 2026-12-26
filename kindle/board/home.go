package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/exp/shiny/materialdesign/icons"
)

type page int

const (
	home page = iota
	trains
	forecast
	lights
	heating
	plugs
	settings
	notices
	entry
	network // overview
	netMap
	netDevices
	netNodePage
)

var errNoRouter = errors.New("no router set up")

type state struct {
	services []service
	trainErr error
	wx       *weather
	wxErr    error
	battery  string
	wifi     string // internet speed label
	net      *netInfo
	netErr   error
	netPick  string // the node whose page is open
	netBack  page   // and where it was opened from
	netPage  int    // page of the device list
	light    int    // front light level, 0 is off

	fetched   time.Time       // when a poll result was asked for
	waiting   map[string]bool // devices asked and not yet answered
	devices   []device
	on        map[string]bool // by device id; missing means no reply
	confirmID string
	confirmAt time.Time
	cloudOff  bool
	hours     int      // how far ahead the train page looks
	notices   []string // disruption messages

	field, typed, message string // the keyboard page
	stations              []station
}

func (s state) within() time.Duration { return time.Duration(max(s.hours, 1)) * time.Hour }

// clock cuts "2026-12-25T15:58" to "15:58".
func clock(s string) string {
	_, t, _ := strings.Cut(s, "T")
	return t
}

// action is where a tap at (x, y) leads. There is deliberately no way out to the
// Kindle. Device pages only go back from the bottom bar, so a miss does nothing.
func action(p page, x, y int) page {
	switch {
	case p == notices:
		return trains
	case p == entry: // the keyboard handles its own taps
		return entry
	case p == trains && y >= 106 && y < 150:
		return notices
	case p >= lights: // the Network pages have netTap instead
		if y >= 730 {
			return home
		}
		return p
	case p == home && y >= 722:
		return settings
	case p != home || y < 135 || y >= 721:
		return home
	}
	i := (y-135)/198*2 + x/300
	return [6]page{trains, forecast, lights, heating, plugs, network}[min(i, 5)]
}

func renderHome(s state, at time.Time) *image.Gray {
	c := newCanvas(at, s.battery)
	c.text(24, 90, "Home", 40, true, 0, 0)
	c.text(576, 90, at.Format("Mon 2 Jan"), 24, false, 68, 2)
	next := "No trains soon"
	if errors.Is(s.trainErr, errUpdating) {
		next = "Updating…"
	} else if s.trainErr != nil {
		next = "No data"
	} else if r := rows(s.services, at, s.within()); len(r) > 0 {
		first := r[0].dep // rows are fastest first; the tile wants the soonest
		for _, v := range r {
			first = min(first, v.dep)
		}
		next = "Next " + first
	}
	sky := "No data"
	if errors.Is(s.wxErr, errUpdating) {
		sky = "Updating…"
	} else if s.wxErr == nil && s.wx != nil {
		sky = fmt.Sprintf("%.0f° %s", s.wx.Current.Temp, describe(s.wx.Current.Code))
	}
	pictures := homeIcons(s)
	for i, t := range [][2]string{{"Trains", next}, {"Weather", sky}, {"Lights", summary(s, lights)},
		{"Heating", summary(s, heating)}, {"Plugs", summary(s, plugs)}} {
		x, y := 20+i%2*285, 135+i/2*198
		c.box(image.Rect(x, y, x+275, y+186))
		if err := c.icon(pictures[i], x+137, y+58, 80); err != nil {
			log.Print(err) // the name still says what the tile is
		}
		c.text(x+137, y+121, t[0], 30, true, 0, 1)
		c.text(x+137, y+157, t[1], 21, false, 68, 1)
	}
	tile := image.Rect(305, 531, 580, 717)
	c.box(tile)
	c.networkTile(s, tile)
	c.fill(0, 730, 600, 732, 0)
	if err := c.icon(pictures[5], 238, 766, 34); err != nil {
		log.Print(err)
	}
	c.text(266, 766, "Settings", 28, true, 0, 0)
	return c.img
}

// homeIcons is one picture per home tile in tile order, then the Settings bar.
func homeIcons(s state) [][]byte {
	sky := icons.ImageWBCloudy
	if s.wxErr == nil && s.wx != nil {
		sky = skyIcon(s.wx.Current.Code)
	}
	return [][]byte{icons.MapsDirectionsRailway, sky, icons.ActionLightbulbOutline,
		icons.SocialWhatsHot, icons.NotificationPower, icons.ActionSettings}
}

func renderForecast(s state, at time.Time) *image.Gray {
	c := newCanvas(at, s.battery)
	c.text(24, 90, cfg.Place+" weather", 36, true, 0, 0)
	if errors.Is(s.wxErr, errUpdating) {
		c.text(300, 400, "Updating…", 30, true, 0, 1)
	} else if s.wxErr != nil || s.wx == nil {
		c.text(300, 400, "Could not fetch weather", 30, true, 0, 1)
	} else {
		w := s.wx
		night := w.Current.Day != nil && *w.Current.Day == 0
		c.glyph(skyGlyph(w.Current.Code, night), 85, 160, 96)
		c.text(165, 148, fmt.Sprintf("%.0f°", w.Current.Temp), 84, true, 0, 0)
		c.text(167, 208, describe(w.Current.Code), 24, false, 0, 0)
		if len(w.Daily.Sunrise) > 0 {
			c.glyph(glyphSunrise, 450, 125, 40)
			c.text(576, 125, clock(w.Daily.Sunrise[0]), 30, true, 0, 2)
		}
		c.glyph(glyphSunset, 450, 185, 40)
		c.text(576, 185, clock(w.Daily.Sunset[0]), 30, true, 0, 2)

		c.fill(20, 240, 580, 242, 0)
		c.text(24, 264, "RAIN · WIND · SUN", 20, true, 85, 0)
		c.text(576, 264, "bars: rain · line: wind · stripes: sun", 16, false, 85, 2)
		c.text(24, 292, rainSummary(w.today(), at.Hour()), 22, false, 0, 0)
		c.chart(w, at)

		// the next three days, side by side
		for i := 1; i < min(len(w.Daily.Time), 4); i++ {
			name := w.Daily.Time[i]
			if d, err := time.Parse("2006-01-02", name); err == nil {
				name = d.Format("Monday")
			}
			x := 20 + (i-1)*190
			c.fill(x, 566, x+180, 754, 0)
			c.fill(x+3, 569, x+177, 751, 255)
			c.text(x+90, 590, name, 22, true, 0, 1)
			c.glyph(skyGlyph(w.Daily.Code[i], false), x+90, 646, 60)
			c.text(x+90, 702, fmt.Sprintf("%.0f° / %.0f°", w.Daily.Max[i], w.Daily.Min[i]), 24, true, 0, 1)
			c.glyph(glyphDrop, x+62, 734, 22)
			c.text(x+78, 734, fmt.Sprintf("%d%%", w.Daily.Rain[i]), 20, false, 0, 0)
		}
	}
	c.text(300, 778, "tap to go back · weather: Open-Meteo", 17, false, 85, 1)
	return c.img
}

// nowX is where the time falls on the 24-bar rain chart: each hour's tick is
// under the middle of its bar.
func nowX(at time.Time) int { return 34 + at.Hour()*23 + at.Minute()*23/60 }

func draw1(p page, s state, at time.Time) *image.Gray {
	switch p {
	case network, netMap, netDevices, netNodePage:
		return renderNetwork(p, s, at)
	case trains:
		return render(rows(s.services, at, s.within()), s.trainErr, at, s.battery, s.hours, len(s.notices))
	case forecast:
		return renderForecast(s, at)
	case lights, heating, plugs:
		return renderDevices(p, s, at)
	case notices:
		return renderNotices(s, at)
	case entry:
		return renderEntry(s, at)
	case settings:
		return renderSettings(s, at)
	}
	return renderHome(s, at)
}

type tap struct {
	x, y   int // where the finger lifted
	dx, dy int // how far it moved while down
	power  bool
}

// reader turns a stream of 32-bit Linux input_events into one tap per lift.
type reader struct {
	x, y int
	down bool // a lift sends two "up" events; only the first counts

	fromX, fromY int // where the finger landed, once the first report is in
	landed       bool
}

func (r *reader) feed(ev []byte) (t tap, ok bool) {
	typ, code := binary.LittleEndian.Uint16(ev[8:]), binary.LittleEndian.Uint16(ev[10:])
	v := int32(binary.LittleEndian.Uint32(ev[12:]))
	switch {
	case typ == 3 && code == 0x35: // ABS_MT_POSITION_X
		r.x = int(v)
	case typ == 3 && code == 0x36: // ABS_MT_POSITION_Y
		r.y = int(v)
	case typ == 1 && code == 116 && v == 0: // power button up
		return tap{power: true}, true
	case typ == 1 && code == 0x14a && v == 1, typ == 3 && code == 0x39 && v >= 0: // finger down
		if !r.down {
			r.down, r.landed = true, false
		}
	case typ == 0 && code == 0: // end of a report: x and y are both current
		if r.down && !r.landed {
			r.fromX, r.fromY, r.landed = r.x, r.y, true
		}
	case typ == 1 && code == 0x14a && v == 0, typ == 3 && code == 0x39 && v == -1: // finger up
		if r.down {
			r.down = false
			t = tap{x: r.x, y: r.y}
			if r.landed {
				t.dx, t.dy = r.x-r.fromX, r.y-r.fromY
			}
			return t, true
		}
	}
	return tap{}, false
}

// maxAxis asks the touchscreen for an axis's range (EVIOCGABS); fallback if it has none.
func maxAxis(f *os.File, axis uintptr, fallback int) int {
	var info [6]int32 // value, min, max, fuzz, flat, resolution
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), 0x80184540+axis, uintptr(unsafe.Pointer(&info)))
	if e != 0 || info[2] <= 0 {
		return fallback
	}
	return int(info[2]) + 1
}

// listen grabs every input device, so taps never reach the paused interface.
func listen(taps chan<- tap) {
	paths, _ := filepath.Glob("/dev/input/event*")
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			log.Print(err)
			continue
		}
		w, h := maxAxis(f, 0x35, 0), maxAxis(f, 0x36, 0)
		if w > 0 { // only the touchscreen is grabbed: the power button must still reach the Kindle
			if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), 0x40044590, 1); e != 0 { // EVIOCGRAB
				log.Print("grab ", p, ": ", e)
			}
		} else {
			w, h = 600, 800
		}
		log.Printf("%s: %dx%d", p, w, h)
		go func() {
			var r reader
			ev := make([]byte, 16)
			for {
				if _, err := io.ReadFull(f, ev); err != nil {
					log.Print(err)
					return
				}
				if t, ok := r.feed(ev); ok {
					t.x, t.y = t.x*600/w, t.y*800/h
					t.dx, t.dy = t.dx*600/w, t.dy*800/h
					taps <- t
				}
			}
		}()
	}
}

func powerdState() string {
	b, _ := exec.Command("lipc-get-prop", "com.lab126.powerd", "state").Output()
	return strings.TrimSpace(string(b))
}

func run(name string, args ...string) {
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		log.Printf("%s %v: %s %v", name, args, out, err)
	}
}

// sleep hands the screen back to the Kindle so it can sleep, and returns once it
// is awake again. A paused interface ignores the power button.
func sleep() {
	ui := strings.Fields(os.Getenv("UI")) // the processes trainboard.sh paused
	run("killall", append([]string{"-CONT"}, ui...)...)
	run("lipc-set-prop", "com.lab126.powerd", "preventScreenSaver", "0")
	time.Sleep(3 * time.Second)
	if powerdState() == "active" { // the press was lost while paused: repeat it
		run("powerd_test", "-p")
		time.Sleep(3 * time.Second)
	}
	for powerdState() != "active" {
		time.Sleep(2 * time.Second)
	}
	time.Sleep(3 * time.Second) // let the screensaver go away
	run("lipc-set-prop", "com.lab126.powerd", "preventScreenSaver", "1")
	run("killall", append([]string{"-STOP"}, ui...)...)
}
