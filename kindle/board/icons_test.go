package main

import (
	"bytes"
	"image"
	"testing"

	"golang.org/x/exp/shiny/materialdesign/icons"
)

func TestIcons(t *testing.T) {
	c := canvas{image.NewGray(image.Rect(0, 0, 100, 100))}
	for _, data := range append(homeIcons(state{}), skyIcon(0), skyIcon(61), skyIcon(71), skyIcon(95), skyIcon(3)) {
		c.fill(0, 0, 100, 100, 255)
		if err := c.icon(data, 50, 50, 80); err != nil || bytes.IndexByte(c.img.Pix, 0) < 0 {
			t.Fatal("icon did not draw:", err)
		}
	}
	rainy := &weather{}
	rainy.Current.Code = 63
	if !bytes.Equal(homeIcons(state{wx: rainy})[1], icons.PlacesBeachAccess) {
		t.Fatal("weather tile ignores the weather")
	}
}
