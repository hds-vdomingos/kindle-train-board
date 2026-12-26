package main

import (
	"bytes"
	"image"
	"strings"
	"testing"
)

func TestGlyphs(t *testing.T) {
	c := canvas{image.NewGray(image.Rect(0, 0, 100, 100))}
	runes := []rune{glyphSunrise, glyphSunset, glyphDrop}
	for _, code := range []int{0, 1, 3, 45, 53, 63, 73, 81, 85, 95} {
		runes = append(runes, skyGlyph(code, false), skyGlyph(code, true))
	}
	for _, r := range runes {
		c.fill(0, 0, 100, 100, 255)
		c.glyph(r, 50, 50, 48)
		if bytes.IndexByte(c.img.Pix, 0) < 0 {
			t.Fatalf("%U draws nothing", r)
		}
	}
	if skyGlyph(0, true) == skyGlyph(0, false) || skyGlyph(81, false) == skyGlyph(63, false) || skyGlyph(85, false) != skyGlyph(73, false) {
		t.Fatal("wrong symbol")
	}
	for _, want := range []string{"sunrise", "is_day", "hourly=precipitation_probability,wind_speed_10m,sunshine_duration,weather_code,is_day"} {
		if !strings.Contains(cfg.weatherURL(), want) {
			t.Fatal("not requested:", want)
		}
	}
}
