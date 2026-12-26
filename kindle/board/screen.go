// Deciding how to refresh the e-ink panel, to flash as little as possible.
package main

import (
	"bytes"
	"image"
	"time"
)

const (
	flashTurns = 8                // a full flash every so many page changes
	flashEvery = 30 * time.Minute // and at least this often, to clear ghosting
)

// screen remembers what is on the panel. The zero value means "unknown".
type screen struct {
	page    page
	pix     []byte
	turns   int
	flashed time.Time
}

// changed is the rectangles where two 600-wide images differ: one per band of
// nearby rows, or a single one around everything if there are many.
func changed(old, pix []byte) (out []image.Rectangle) {
	const w, near, most = 600, 16, 4
	for y := 0; y < len(pix)/w; y++ {
		a, b := old[y*w:(y+1)*w], pix[y*w:(y+1)*w]
		if bytes.Equal(a, b) {
			continue
		}
		x0, x1 := 0, w
		for a[x0] == b[x0] {
			x0++
		}
		for a[x1-1] == b[x1-1] {
			x1--
		}
		r := image.Rect(x0, y, x1, y+1)
		if n := len(out); n > 0 && y-out[n-1].Max.Y <= near {
			out[n-1] = out[n-1].Union(r)
		} else {
			out = append(out, r)
		}
	}
	if len(out) > most {
		for _, r := range out[1:] {
			out[0] = out[0].Union(r)
		}
		out = out[:1]
	}
	return out
}

// plan says which parts of the panel to refresh (none if nothing changed), and
// whether to flash the whole of it instead.
func (s *screen) plan(p page, pix []byte, now time.Time) (areas []image.Rectangle, flash bool) {
	whole := image.Rect(0, 0, 600, 800)
	switch {
	case s.pix == nil:
		flash = true
	case p != s.page:
		s.turns++
		flash = s.turns >= flashTurns
		areas = changed(s.pix, pix)
	default:
		if areas = changed(s.pix, pix); areas == nil {
			return nil, false
		}
	}
	// typing never flashes
	if p != entry && now.Sub(s.flashed) >= flashEvery {
		flash = true
	}
	s.page, s.pix = p, pix
	if flash {
		s.turns, s.flashed = 0, now
		areas = []image.Rectangle{whole}
	}
	return areas, flash
}
