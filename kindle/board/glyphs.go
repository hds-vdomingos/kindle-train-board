// Weather symbols: Erik Flowers' Weather Icons font (SIL OFL 1.1, see
// weathericons-OFL.txt), https://github.com/erikflowers/weather-icons
package main

import (
	_ "embed"
	"image"
	"image/color"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed weathericons.ttf
var weatherFont []byte

const glyphSunrise, glyphSunset, glyphDrop = '\uf051', '\uf052', '\uf078'

// skyGlyph is the symbol for a WMO weather code, with a moon at night.
func skyGlyph(code int, night bool) rune {
	switch {
	case code == 0 && night:
		return '\uf02e'
	case code == 0:
		return '\uf00d'
	case code <= 2 && night:
		return '\uf086'
	case code <= 2:
		return '\uf002'
	case code == 3:
		return '\uf013'
	case code <= 48:
		return '\uf014' // fog
	case code <= 57:
		return '\uf01c' // drizzle
	case code <= 67:
		return '\uf019' // rain
	case code >= 80 && code <= 82:
		return '\uf01a' // showers
	case code <= 86:
		return '\uf01b' // snow
	}
	return '\uf01e' // thunder
}

var weatherFaces = map[float64]font.Face{}

// glyph draws one weather symbol centred on (x, y).
func (c canvas) glyph(r rune, x, y int, size float64) {
	f := weatherFaces[size]
	if f == nil {
		parsed, err := opentype.Parse(weatherFont)
		if err != nil {
			panic(err) // compiled in: a broken font is a broken build
		}
		if f, err = opentype.NewFace(parsed, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull}); err != nil {
			panic(err)
		}
		weatherFaces[size] = f
	}
	b, _, _ := f.GlyphBounds(r)
	d := font.Drawer{Dst: c.img, Src: image.NewUniform(color.Black), Face: f,
		Dot: fixed.Point26_6{X: fixed.I(x) - (b.Min.X+b.Max.X)/2, Y: fixed.I(y) - (b.Min.Y+b.Max.Y)/2}}
	d.DrawString(string(r))
}
