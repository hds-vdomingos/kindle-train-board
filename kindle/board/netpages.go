// Drawing the Network pages and following taps on them.
package main

import (
	"errors"
	"fmt"
	"image"
	"log"
	"strings"
	"time"

	"golang.org/x/exp/shiny/materialdesign/icons"
	"golang.org/x/image/font"
)

const (
	listPerTab  = 8 // devices on a page of the Devices tab
	listPerNode = 7
	pagerY      = 714 // where a list says which page it is on
)

var netTabs = [3]page{network, netMap, netDevices}

func (c canvas) box(r image.Rectangle) {
	c.fill(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y, 0)
	c.fill(r.Min.X+2, r.Min.Y+2, r.Max.X-2, r.Max.Y-2, 255)
}

func (c canvas) button(r image.Rectangle, s string) {
	c.fill(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y, 0)
	c.text((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2, s, 22, true, 255, 1)
}

func (c canvas) head(y int, s, right string) {
	c.text(24, y, s, 19, true, 85, 0)
	c.text(576, y, right, 17, false, 85, 2)
	c.fill(20, y+14, 580, y+16, 0)
}

// cut shortens s until it fits width.
func cut(s string, size float64, bold bool, width int) string {
	r := []rune(s)
	for len(r) > 1 && font.MeasureString(face(size, bold), s).Ceil() > width {
		r = r[:len(r)-1]
		s = string(r) + "…"
	}
	return s
}

func (c canvas) bars(x, y, dBm int) {
	n := 1
	for _, over := range []int{weakSignal - 1, -66, -56} {
		if dBm > over {
			n++
		}
	}
	for i := 0; i < 4; i++ {
		g := uint8(204)
		if i < n {
			g = 0
		}
		c.fill(x+i*9, y+8-(i+1)*5, x+i*9+6, y+8, g)
	}
}

// where the speed test button is, on the overview and the map
var overviewTest, mapTest = image.Rect(470, 206, 580, 254), image.Rect(170, 676, 430, 724)

func nodeRow(i int) image.Rectangle { return image.Rect(20, 346+i*66, 580, 406+i*66) }

// chain is true when three nodes hang one from the next, drawn top to bottom.
func (n *netInfo) chain() bool {
	return len(n.Nodes) == 3 && n.Nodes[1].Parent == n.Nodes[0].ID && n.Nodes[2].Parent == n.Nodes[1].ID
}

// mapNode is where node i sits on the map: the main one above, the rest in pairs.
// shortcut: four satellites fit, and longer chains than three are only named on
// their links; lay out a real tree if a mesh ever needs it.
func mapNode(i, count int, chain bool) image.Rectangle {
	if chain {
		return image.Rect(165, 258+i*140, 435, 368+i*140)
	}
	if i == 0 {
		return image.Rect(165, 262, 435, 412)
	}
	x := 15 + (i-1)%2*300
	if count == 2 {
		x = 165
	}
	h, y := 170, 476
	if count > 3 {
		h, y = 120, 476+(i-1)/2*132
	}
	return image.Rect(x, y, x+270, y+h)
}

func pages(n, per int) int { return max((n+per-1)/per, 1) }

// netTap follows a tap on a Network page. test asks for a speed test.
func netTap(s state, p page, x, y int) (next page, out state, test bool) {
	at := image.Pt(x, y)
	if y >= 740 {
		if p == netNodePage {
			return s.netBack, s, false
		}
		return home, s, false
	}
	if p != netNodePage && y >= 108 && y < 166 {
		s.netPage = 0
		return netTabs[min(max((x-20)/187, 0), 2)], s, false
	}
	if s.net == nil {
		return p, s, p == network && at.In(overviewTest) // no router: the test still works
	}
	open := func(i int) (page, state, bool) {
		s.netPick, s.netBack, s.netPage = s.net.Nodes[i].ID, p, 0
		return netNodePage, s, false
	}
	switch p {
	case network:
		if at.In(overviewTest) {
			return p, s, true
		}
		for i := range min(len(s.net.Nodes), 3) {
			if at.In(nodeRow(i)) {
				return open(i)
			}
		}
	case netMap:
		if len(s.net.Nodes) <= 3 && at.In(mapTest) {
			return p, s, true
		}
		for i := range min(len(s.net.Nodes), 5) {
			if at.In(mapNode(i, len(s.net.Nodes), s.net.chain())) {
				return open(i)
			}
		}
	}
	return p, s, false
}

// netSwipe turns the page of a device list: swipe up for the next, down for the
// one before. ok is false if the touch was not a swipe on a list.
func netSwipe(s state, p page, dx, dy int) (out state, ok bool) {
	if p != netDevices && p != netNodePage || s.net == nil || max(dy, -dy) < 80 || max(dy, -dy) < max(dx, -dx) {
		return s, false
	}
	count, per := len(s.net.Devices), listPerTab
	if p == netNodePage {
		list, _ := s.net.on(s.netPick)
		count, per = len(list), listPerNode
	}
	step := 1
	if dy > 0 {
		step = -1
	}
	s.netPage = min(max(s.netPage+step, 0), pages(count, per)-1)
	return s, true
}

func renderNetwork(p page, s state, at time.Time) *image.Gray {
	c := newCanvas(at, s.battery)
	c.backBar()
	n := s.net
	title := "Network"
	if p != netNodePage {
		tabs := [3]string{"Overview", "Map", "Devices"}
		if n != nil {
			tabs[2] = fmt.Sprintf("Devices %d", len(n.Devices))
		}
		for i, label := range tabs {
			r := image.Rect(20+i*187, 112, 206+i*187, 160)
			ink := uint8(0)
			if netTabs[i] == p {
				c.fill(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y, 0)
				ink = 255
			} else {
				c.box(r)
			}
			c.text(r.Min.X+93, 136, label, 22, true, ink, 1)
		}
	}
	if n == nil {
		c.text(24, 82, title, 36, true, 0, 0)
		msg := "Could not reach the router"
		switch {
		case errors.Is(s.netErr, errUpdating):
			msg = "Updating…"
		case errors.Is(s.netErr, errNoRouter):
			msg = "No router set up"
		}
		c.text(300, 400, msg, 30, true, 0, 1)
		if p == network && errors.Is(s.netErr, errNoRouter) {
			c.text(24, 230, cut(s.wifi, 30, true, 430), 30, true, 0, 0)
			c.button(overviewTest, "Test")
		}
		return c.img
	}
	switch p {
	case network:
		c.overview(s, at)
	case netMap:
		c.meshMap(s)
	case netDevices:
		c.text(24, 82, title, 36, true, 0, 0)
		c.head(188, "WEAKEST SIGNAL FIRST", "signal")
		c.deviceList(s, n.Devices, 222, listPerTab, 58, true)
	case netNodePage:
		c.node(s)
	}
	return c.img
}

// internet is one line on whether the line is up.
func internet(n *netInfo) string {
	switch {
	case !n.WANKnown:
		return "Internet: unknown"
	case n.Internet:
		return "● Internet OK"
	}
	return "× Internet down"
}

func when(t, now time.Time) string {
	t = t.In(uk)
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04")
	}
	return t.Format("2 Jan")
}

func (c canvas) overview(s state, at time.Time) {
	n := s.net
	c.text(24, 82, "Network", 36, true, 0, 0)
	c.text(576, 82, internet(n), 22, true, 0, 2)
	tested := ""
	if len(n.Tests) > 0 {
		tested = "tested " + when(n.Tests[0].Timestamp, at)
	}
	busy := strings.HasPrefix(s.wifi, "Testing")
	if busy {
		tested = s.wifi
	}
	c.head(188, "SPEED (Mbps)", tested)
	values := [3]string{"–", "–", "–"}
	if len(n.Tests) > 0 {
		v := n.Tests[0].SpeedTestResult
		values = [3]string{fmt.Sprintf("%.0f", v.DownloadBandwidth/1000), fmt.Sprintf("%.0f", v.UploadBandwidth/1000), fmt.Sprint(v.Latency)}
	}
	for i, label := range []string{"down", "up", "ms ping"} {
		c.text(100+i*150, 235, values[i], 46, true, 0, 1)
		c.text(100+i*150, 269, label, 17, false, 68, 1)
	}
	c.button(overviewTest, "Test")
	var before []string
	for i := 1; i < min(len(n.Tests), 3); i++ {
		v := n.Tests[i].SpeedTestResult
		before = append(before, fmt.Sprintf("%s ↓%.0f ↑%.0f", when(n.Tests[i].Timestamp, at), v.DownloadBandwidth/1000, v.UploadBandwidth/1000))
	}
	if len(before) > 0 {
		c.text(24, 297, "Before: "+strings.Join(before, "  ·  "), 18, false, 68, 0)
	}
	right := "tap for devices"
	if len(n.Nodes) > 3 {
		right = fmt.Sprintf("%d more on Map", len(n.Nodes)-3)
	}
	c.head(322, "NODES", right)
	for i, v := range n.Nodes[:min(len(n.Nodes), 3)] {
		r := nodeRow(i)
		c.box(r)
		c.status(v, 50, r.Min.Y+30, 28)
		c.text(78, r.Min.Y+19, cut(v.Name, 23, true, 300), 23, true, 0, 0)
		sub := v.Link
		if v.Main {
			sub = "main"
		}
		if !v.Online {
			sub = "offline"
		}
		c.text(78, r.Min.Y+43, strings.Trim(sub+" · "+v.IP, " ·"), 17, false, 68, 0)
		list, _ := n.on(v.ID)
		c.text(560, r.Min.Y+30, plural(len(list), "device")+"  ›", 22, false, 0, 2)
	}
	c.head(562, "ROUTER", "")
	updates := ""
	if n.AutoUpdate {
		updates = " · updates itself"
	}
	behind := ""
	if n.WANKnown {
		behind = "no, directly online"
	}
	if n.Behind != "" {
		behind = "another router (" + n.Behind + ")"
	}
	port := ""
	if n.WANPort != "" {
		port = "internet " + n.WANPort + " · " + fmt.Sprintf("%d LAN in use", n.LANPorts)
	}
	wifi := n.SSID
	if n.Bands != "" {
		wifi += " · " + n.Bands + " GHz"
	}
	up := ""
	if hours := int(n.Up.Hours()); n.Up > 0 {
		up = fmt.Sprintf("%s %d h", plural(hours/24, "day"), hours%24)
	}
	for i, v := range [][2]string{{"Up for", up}, {"Wi-Fi", wifi},
		{"Ports", port}, {"Behind", behind}, {"DNS", n.DNS}, {"Firmware", n.Nodes[0].Firmware + updates}} {
		y := 592 + i*25
		c.text(24, y, v[0], 19, false, 68, 0)
		if v[1] == "" {
			v[1] = "–" // the router did not say
		}
		c.text(576, y, cut(v[1], 19, false, 420), 19, false, 0, 2)
	}
}

func (c canvas) status(v netNode, x, y, size int) {
	icon := icons.ActionCheckCircle
	if !v.Online {
		icon = icons.AlertError
	}
	c.icon(icon, x, y, size)
}

func (c canvas) meshMap(s state) {
	n := s.net
	c.text(24, 82, "Network", 36, true, 0, 0)
	c.box(image.Rect(170, 172, 430, 236))
	c.text(300, 192, internet(n), 23, true, 0, 1)
	if len(n.Tests) > 0 {
		v := n.Tests[0].SpeedTestResult
		c.text(300, 219, fmt.Sprintf("↓%.0f  ↑%.0f · %d ms", v.DownloadBandwidth/1000, v.UploadBandwidth/1000, v.Latency), 18, false, 0, 1)
	}
	c.fill(298, 236, 302, 262, 0)
	count := min(len(n.Nodes), 5)
	chain := n.chain()
	if count > 1 && !chain {
		c.fill(298, 412, 302, 440, 0)
		if count > 2 {
			c.fill(148, 438, 452, 442, 0)
		}
	}
	for i, v := range n.Nodes[:count] {
		r := mapNode(i, count, chain)
		mid := (r.Min.X + r.Max.X) / 2
		if chain && i > 0 {
			c.fill(298, r.Min.Y-30, 302, r.Min.Y, 0)
			c.text(314, r.Min.Y-15, v.Link, 17, false, 68, 0)
		}
		if !chain && (i == 1 || i == 2) {
			c.fill(mid-2, 440, mid+2, r.Min.Y, 0)
			label := v.Link
			if count == 2 {
				c.text(mid+14, 456, label, 17, false, 68, 0)
			} else {
				c.text(mid, 424, label, 17, false, 68, 1)
			}
		}
		c.box(r)
		list, weak := n.on(v.ID)
		note := ""
		if n.SignalsKnown {
			note = "all signals good"
		}
		switch {
		case !v.Online:
			note = "offline"
		case weak > 0:
			note = plural(weak, "weak signal")
		case v.Main:
			note = "main"
		}
		if r.Dy() >= 150 {
			c.icon(icons.HardwareRouter, mid, r.Min.Y+26, 36)
		}
		y := r.Max.Y - 90
		c.text(mid, y, cut(v.Name, 23, true, 250), 23, true, 0, 1)
		c.text(mid, y+33, plural(len(list), "device")+" ›", 20, false, 0, 1)
		c.text(mid, y+62, note, 17, false, 68, 1)
	}
	if len(n.Nodes) <= 3 {
		label := "Test speed"
		if strings.HasPrefix(s.wifi, "Testing") {
			label = s.wifi
		}
		c.button(mapTest, label)
	}
}

// deviceList draws one page of devices from y, and which page if there are more.
func (c canvas) deviceList(s state, list []netDevice, y, per, step int, showNode bool) {
	last := pages(len(list), per) - 1
	shown := min(s.netPage, last)
	for i, d := range list[shown*per : min((shown+1)*per, len(list))] {
		y := y + i*step
		c.text(24, y, cut(d.label(s.devices), 23, true, 420), 23, true, 0, 0)
		var sub []string
		if showNode {
			for _, v := range s.net.Nodes {
				if v.ID == d.Node {
					sub = append(sub, v.Name)
				}
			}
		}
		if d.Band == "" {
			sub = append(sub, "cable")
		} else {
			sub = append(sub, d.Band)
		}
		c.text(24, y+25, strings.Join(append(sub, lastIP(d.IP)), " · "), 16, false, 68, 0)
		if d.Signal < 0 {
			c.bars(540, y+4, d.Signal)
			c.text(576, y+25, strength(d.Signal), 16, d.Signal < weakSignal, 68, 2)
		}
		c.fill(20, y+42, 580, y+43, 187)
	}
	if last > 0 {
		hint := "swipe up for more"
		switch shown {
		case last:
			hint = "swipe down to go back"
		case 0:
		default:
			hint = "swipe up or down"
		}
		c.text(300, pagerY, fmt.Sprintf("%d of %d · %s", shown+1, last+1, hint), 20, false, 68, 1)
	}
}

func (c canvas) node(s state) {
	var v netNode
	for _, x := range s.net.Nodes {
		if x.ID == s.netPick {
			v = x
		}
	}
	c.text(24, 82, cut(v.Name, 34, true, 400), 34, true, 0, 0)
	state := "● online"
	if !v.Online {
		state = "× offline"
	}
	c.text(576, 82, state, 22, true, 0, 2)
	link := v.Link
	if v.Main {
		link = "main node"
	}
	c.text(24, 120, strings.Trim(link+" · "+v.IP+" · firmware "+v.Firmware, " ·"), 19, false, 68, 0)
	list, _ := s.net.on(v.ID)
	c.head(156, strings.ToUpper(plural(len(list), "device")), "signal")
	c.deviceList(s, list, 192, listPerNode, 62, false)
	var gone []string
	for _, d := range s.net.Gone {
		if d.Node == v.ID {
			gone = append(gone, d.label(s.devices))
		}
	}
	if len(gone) > 0 {
		c.text(24, 650, "OFFLINE, SEEN BEFORE", 17, true, 85, 0)
		c.text(24, 674, cut(strings.Join(gone, ", "), 18, false, 552), 18, false, 68, 0)
	}
}

// networkTile is the home screen's summary: how much of the mesh is up, then the line's speed.
func (c canvas) networkTile(s state, r image.Rectangle) {
	mid := r.Min.X + r.Dx()/2
	if err := c.icon(icons.HardwareRouter, mid, r.Min.Y+55, 80); err != nil {
		log.Print(err)
	}
	c.text(mid, r.Min.Y+116, "Network", 30, true, 0, 1)
	note := "No data"
	switch {
	case s.net != nil:
		up := 0
		for _, v := range s.net.Nodes {
			if v.Online {
				up++
			}
		}
		note = fmt.Sprintf("%d of %s · %s", up, plural(len(s.net.Nodes), "node"), plural(len(s.net.Devices), "device"))
	case errors.Is(s.netErr, errNoRouter):
		note = ""
	case errors.Is(s.netErr, errUpdating):
		note = "Updating…"
	}
	c.text(mid, r.Min.Y+147, note, 18, false, 68, 1)
	c.text(mid, r.Min.Y+170, cut(s.wifi, 21, true, r.Dx()-16), 21, true, 0, 1)
}
