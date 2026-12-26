package main

import (
	"errors"
	"fmt"
	"image"
	"time"

	"golang.org/x/image/font"
)

const (
	rowTop, rowStep, rowHeight = 135, 98, 90
	confirmFor                 = 5 * time.Second
)

var titles = map[page]string{lights: "Lights", heating: "Heating", plugs: "Plugs"}

func on(devs []device, p page) (list []device) {
	for _, d := range devs {
		if kind(d) == p {
			list = append(list, d)
		}
	}
	return list
}

// retry calls f until it succeeds or has been tried n times.
func retry(n int, wait time.Duration, f func() (bool, error)) (v bool, err error) {
	for i := 0; i < n; i++ {
		if v, err = f(); err == nil || errors.Is(err, errOffline) || errors.Is(err, errCloudOff) {
			break
		}
		time.Sleep(wait)
	}
	return v, err
}

// summary is the line under a home tile.
func summary(s state, p page) string {
	list := on(s.devices, p)
	if len(list) == 0 {
		return "none set up"
	}
	lit, known := 0, 0
	for _, d := range list {
		if v, ok := s.on[d.ID]; ok {
			known++
			if v {
				lit++
			}
		}
	}
	if known == 0 {
		for _, d := range list {
			if s.waiting[d.ID] {
				return "Updating…"
			}
		}
		if s.cloudOff {
			return "Cloud off"
		}
		return "No data"
	}
	return fmt.Sprintf("%d of %d on", lit, known)
}

// press decides what a tap on a device does. Turning on anything that isn't a
// light needs a second tap: a stray touch must not start a heater or toaster.
func press(s state, d device, now time.Time) (doSet, value, confirm bool) {
	v, known := s.on[d.ID]
	switch {
	case !known:
		return false, false, false // unknown state: refresh, don't guess
	case v:
		return true, false, false
	case kind(d) == lights || s.confirmID == d.ID && now.Sub(s.confirmAt) < confirmFor:
		return true, true, false
	}
	return false, false, true
}

// rowAt is the index of the device row at height y, or -1.
func rowAt(y int) int {
	if y < rowTop || (y-rowTop)%rowStep >= rowHeight || (y-rowTop)/rowStep > 5 {
		return -1
	}
	return (y - rowTop) / rowStep
}

func renderDevices(p page, s state, at time.Time) *image.Gray {
	c := newCanvas(at, s.battery)
	c.text(24, 90, titles[p], 40, true, 0, 0)
	list := on(s.devices, p)
	if len(list) == 0 {
		c.text(300, 400, "No devices set up", 30, true, 0, 1)
	}
	for i, d := range list {
		if i == 6 {
			break
		}
		y := rowTop + i*rowStep
		c.fill(20, y, 580, y+rowHeight, 0)
		c.fill(23, y+3, 577, y+rowHeight-3, 255)
		c.text(44, y+45, d.Name, 28, true, 0, 0)
		v, known := s.on[d.ID]
		switch {
		case s.confirmID == d.ID && at.Sub(s.confirmAt) < confirmFor:
			c.fill(23, y+3, 577, y+rowHeight-3, 0)
			c.text(44, y+45, d.Name, 24, true, 255, 0)
			c.text(556, y+45, "Tap again: ON", 26, true, 255, 2)
		case !known && s.cloudOff && d.IP == "":
			c.text(556, y+45, "cloud off", 22, false, 119, 2)
		case !known && s.waiting[d.ID]:
			c.text(556, y+45, "updating…", 22, false, 119, 2)
		case !known:
			c.text(556, y+45, "no reply", 22, false, 119, 2)
		default:
			c.toggle(y, v)
		}
	}
	c.backBar()
	return c.img
}

// toggle is the ON/OFF badge of the row starting at y.
func (c canvas) toggle(y int, on bool) {
	c.fill(452, y+18, 560, y+72, 0)
	if on {
		c.text(506, y+45, "ON", 28, true, 255, 1)
		return
	}
	c.fill(455, y+21, 557, y+69, 255)
	c.text(506, y+45, "OFF", 28, true, 0, 1)
}

func (c canvas) backBar() {
	c.fill(0, 740, 600, 742, 0)
	c.text(300, 771, "Back", 24, true, 0, 1)
}

func renderSettings(s state, at time.Time) *image.Gray {
	c := newCanvas(at, s.battery)
	c.text(24, 90, "Settings", 40, true, 0, 0)
	box := func(i int) int {
		y := setTop + i*setStep
		c.fill(20, y, 580, y+setHeight, 0)
		c.fill(23, y+3, 577, y+setHeight-3, 255)
		return y
	}
	y := box(0)
	c.text(44, y+39, "Cloud (other location)", 28, true, 0, 0)
	switch {
	case remote == nil:
		c.text(556, y+39, "no key", 22, false, 119, 2)
	default:
		c.toggle(y-6, !s.cloudOff) // the badge is made for the taller device rows
	}
	span := "1 hour"
	if s.hours > 1 {
		span = "2 hours"
	}
	for i, v := range [][2]string{{"Trains look ahead", span}, {"From", stationName(cfg.FromName, cfg.From)},
		{"To", stationName(cfg.ToName, cfg.To)}, {"Swap From and To", ""}, {"Weather", cfg.Place}} {
		y := box(i + 1)
		c.text(44, y+39, v[0], 28, true, 0, 0)
		if v[1] != "" {
			room := 512 - font.MeasureString(face(28, true), v[0]).Ceil() - 24
			size := 26.0
			for size > 14 && font.MeasureString(face(size, false), v[1]).Ceil() > room {
				size -= 2
			}
			c.text(556, y+39, v[1], size, false, 0, 2)
		}
	}
	c.slider(box(lightRow), s.light)
	c.backBar()
	return c.img
}
