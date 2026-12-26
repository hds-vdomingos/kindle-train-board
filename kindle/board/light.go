// The front light. The screen stays readable without it and uses less battery.
package main

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

const (
	lightMax = 24 // the Kindle's brightest
	// the slider's track, left to right
	trackX0, trackX1 = 190, 470
	lightRow         = 6 // its row on the Settings page
)

// Settings rows are a little shorter than device rows, so that seven fit.
const setTop, setStep, setHeight = 135, 85, 78

// settingsRow is the index of the Settings row at height y, or -1.
func settingsRow(y int) int {
	if y < setTop || (y-setTop)%setStep >= setHeight || (y-setTop)/setStep > lightRow {
		return -1
	}
	return (y - setTop) / setStep
}

// slide is the level for a touch at x. The whole row counts, so a drag that
// overshoots the track still reaches off or full.
func slide(x int) int {
	x = min(max(x, trackX0), trackX1)
	return (x - trackX0 + (trackX1-trackX0)/lightMax/2) * lightMax / (trackX1 - trackX0)
}

func (c canvas) slider(y, level int) {
	mid := y + setHeight/2
	c.text(44, mid, "Light", 28, true, 0, 0)
	knob := trackX0 + min(max(level, 0), lightMax)*(trackX1-trackX0)/lightMax
	c.fill(trackX0, mid-4, trackX1, mid+4, 187)
	c.fill(trackX0, mid-4, knob, mid+4, 0)
	c.fill(knob-9, mid-24, knob+9, mid+24, 0)
	value := "Off"
	if level > 0 {
		value = fmt.Sprint(level)
	}
	c.text(556, mid, value, 26, false, 0, 2)
}

func light() int {
	b, _ := exec.Command("lipc-get-prop", "com.lab126.powerd", "flIntensity").Output()
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return n
}

// setLight changes the level; the Kindle remembers it through sleep.
func setLight(level int) {
	set := func() { run("lipc-set-prop", "com.lab126.powerd", "flIntensity", strconv.Itoa(level)) }
	set()
	if level == 0 {
		set() // one write has been seen to stop at 1
	}
}
