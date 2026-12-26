// Today's chart: rain bars, a wind line, and a stripe behind every hour with sun.
package main

import (
	"fmt"
	"math"
	"time"
)

const chartBase, chartHeight = 530, 170

// day picks out today's hours of an hourly series; -1 where unknown.
func (w *weather) day(series []float64) (h [24]float64) {
	for i := range h {
		h[i] = -1
	}
	for i, s := range w.Hourly.Time {
		if t, err := time.Parse("2006-01-02T15:04", s); err == nil && s[:10] == w.Daily.Time[0] && i < len(series) {
			h[t.Hour()] = series[i]
		}
	}
	return h
}

func (c canvas) line(x0, y0, x1, y1, width int, g uint8) {
	n := max(x1-x0, x0-x1, y1-y0, y0-y1, 1)
	for i := 0; i <= n; i++ {
		x, y := x0+(x1-x0)*i/n, y0+(y1-y0)*i/n
		c.fill(x-width/2, y-width/2, x-width/2+width, y-width/2+width, g)
	}
}

func (c canvas) sun(x, y int) {
	for dy := -6; dy <= 6; dy++ {
		dx := int(math.Sqrt(float64(36 - dy*dy)))
		c.fill(x-dx, y+dy, x+dx+1, y+dy+1, 0)
	}
	for i := range 8 {
		sin, cos := math.Sincos(float64(i) * math.Pi / 4)
		c.line(x+int(9*cos), y+int(9*sin), x+int(13*cos), y+int(13*sin), 2, 0)
	}
}

// sunX moves a sun icon aside if the time marker would run through it.
func sunX(x, marker int) int {
	switch d := x - marker; {
	case d >= 0 && d < 28:
		return marker + 28
	case d < 0 && d > -28:
		return marker - 28
	}
	return x
}

func (c canvas) chart(w *weather, at time.Time) {
	const top = chartBase - chartHeight
	// the sky every three hours, above the hour it belongs to
	codes, daylight := w.day(w.Hourly.Code), w.day(w.Hourly.Day)
	for h := 1; h < 24; h += 3 {
		if codes[h] >= 0 {
			c.glyph(skyGlyph(int(codes[h]), daylight[h] == 0), 34+h*23, top-36, 30)
		}
	}
	// sun first, so that everything else is drawn over it
	sun := w.day(w.Hourly.Sun)
	for i := 0; i < 24; i++ {
		if sun[i] <= 0 {
			continue
		}
		end := i
		for end < 23 && sun[end+1] > 0 {
			end++
		}
		x0, x1 := 24+i*23, 24+(end+1)*23
		for x := x0; x < x1; x++ {
			for y := top; y < chartBase; y++ {
				if (x+y)%8 < 2 {
					c.fill(x, y, x+1, y+1, 153)
				}
			}
		}
		icon := sunX((x0+x1)/2, nowX(at))
		c.fill(icon-16, top-12, icon+17, top+18, 255)
		c.sun(icon, top+3)
		i = end
	}

	for i, p := range w.today() {
		x := 24 + i*23
		var g uint8 = 136
		if i < at.Hour() {
			g = 187
		} else if p >= likely {
			g = 51
		}
		c.fill(x+1, chartBase-max(p, 0)*chartHeight/100, x+20, chartBase, g)
	}
	c.fill(24, chartBase, 576, chartBase+2, 0)

	// wind has its own scale, so only its peak is labelled
	wind := w.day(w.Hourly.Wind)
	peak := 0
	for i, v := range wind {
		if v > wind[peak] {
			peak = i
		}
	}
	scale := max(35, wind[peak]*1.2)
	point := func(i int) (int, int) { return 34 + i*23, chartBase - int(wind[i]*chartHeight/scale) }
	for _, pass := range []struct {
		width int
		g     uint8
	}{{10, 255}, {4, 0}} {
		for i := 1; i < 24; i++ {
			if wind[i-1] >= 0 && wind[i] >= 0 {
				x0, y0 := point(i - 1)
				x1, y1 := point(i)
				c.line(x0, y0, x1, y1, pass.width, pass.g)
			}
		}
	}

	x := nowX(at)
	c.fill(x-4, top-2, x+5, chartBase, 255) // white edges keep it visible over black bars
	c.fill(x-1, top-2, x+2, chartBase+8, 0)
	for i := range 9 { // arrowhead
		c.fill(x-9+i, top-11+i, x+10-i, top-10+i, 0)
	}

	if wind[peak] >= 0 {
		px, py := point(peak)
		px = min(max(px, 70), 530)
		c.fill(px-42, py-31, px+43, py-9, 255)
		c.text(px, py-20, fmt.Sprintf("%.0f mph", wind[peak]), 19, true, 0, 1)
	}

	for i := 0; i < 24; i++ { // a tick for every hour, a number for every second one
		x := 34 + i*23
		c.fill(x-1, chartBase, x+1, chartBase+7, 0)
		if i%2 == 0 {
			c.text(x, chartBase+19, fmt.Sprintf("%02d", i), 17, true, 0, 1)
		}
	}
}
