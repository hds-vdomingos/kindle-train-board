// Disruption notices from the departures page, and the page that lists them.
package main

import (
	"errors"
	"fmt"
	"html"
	"image"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/image/font"
)

type alert struct {
	AffectedTocs []string
	Summary      string
}

var tags = regexp.MustCompile(`<[^>]*>`)

func plain(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(s, " "))), " ")
}

// noticesFrom is the station's own warnings, then network alerts naming our
// operator or the whole railway.
func noticesFrom(station []string, alerts []alert, operators []string) (out []string) {
	for _, a := range alerts {
		if slices.ContainsFunc(a.AffectedTocs, func(t string) bool {
			return t == "National Rail" || slices.ContainsFunc(operators, func(o string) bool { return strings.EqualFold(t, o) })
		}) {
			station = append(station, a.Summary)
		}
	}
	for _, m := range station {
		if m = plain(m); m != "" && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

// wrap breaks s into lines no wider than width pixels.
func wrap(s string, f font.Face, width int) (lines []string) {
	line := ""
	for _, w := range strings.Fields(s) {
		if line != "" && font.MeasureString(f, line+" "+w).Ceil() > width {
			lines, line = append(lines, line), w
		} else {
			line = strings.TrimSpace(line + " " + w)
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

func renderNotices(s state, at time.Time) *image.Gray {
	c := newCanvas(at, s.battery)
	c.text(24, 90, "Disruptions", 40, true, 0, 0)
	if errors.Is(s.trainErr, errUpdating) {
		c.text(300, 400, "Updating…", 30, true, 0, 1)
	} else if s.trainErr != nil {
		c.text(300, 400, "Could not fetch notices", 30, true, 0, 1)
	} else if len(s.notices) == 0 {
		c.text(300, 400, "No disruption notices", 30, true, 0, 1)
	}
	y := 140
	for i, n := range s.notices {
		lines := wrap(n, face(24, false), 552)
		if y+len(lines)*32 > 725 && i > 0 {
			c.text(24, y+16, fmt.Sprintf("+ %d more on nationalrail.co.uk", len(s.notices)-i), 22, true, 0, 0)
			break
		}
		c.fill(20, y, 580, y+2, 0)
		for j, l := range lines {
			if y+j*32 > 690 {
				break
			}
			c.text(24, y+26+j*32, l, 24, false, 0, 0)
		}
		y += len(lines)*32 + 24
	}
	c.text(300, 771, "tap to go back", 17, false, 85, 1)
	return c.img
}
