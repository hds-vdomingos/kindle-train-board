// Home screen icons: Google's Material set, from the Go project's package.
package main

import (
	"image"
	"image/color"
	"image/draw"

	"golang.org/x/exp/shiny/iconvg"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

// icon draws one, size pixels square, black and centred on (x, y).
func (c canvas) icon(data []byte, x, y, size int) error {
	mask := image.NewAlpha(image.Rect(0, 0, size, size))
	var z iconvg.Rasterizer
	z.SetDstImage(mask, mask.Bounds(), draw.Src)
	if err := iconvg.Decode(&z, data, nil); err != nil {
		return err
	}
	at := image.Rect(x-size/2, y-size/2, x-size/2+size, y-size/2+size)
	draw.DrawMask(c.img, at, image.NewUniform(color.Black), image.Point{}, mask, image.Point{}, draw.Over)
	return nil
}

// skyIcon pictures a WMO weather code: sun, cloud, umbrella, snowflake or bolt.
func skyIcon(code int) []byte {
	switch describe(code) {
	case "Clear", "Partly cloudy":
		return icons.ImageWBSunny
	case "Rain", "Drizzle":
		return icons.PlacesBeachAccess
	case "Snow":
		return icons.PlacesACUnit
	case "Thunder":
		return icons.ImageFlashOn
	}
	return icons.ImageWBCloudy
}
