package main

import (
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"
	"time"
)

func TestNetwork(t *testing.T) {
	replies := map[string]string{
		"GetDevices3": `{"devices":[
			{"deviceID":"b","nodeType":"Slave","properties":[{"name":"userDeviceLocation","value":"Loft"}],"connections":[{"ipAddress":"10.0.0.2","parentDeviceID":"a"}]},
			{"deviceID":"c","nodeType":"Slave","friendlyName":"Shed","connections":[{"ipAddress":"10.0.0.9","parentDeviceID":"b"}]},
			{"deviceID":"a","nodeType":"Master","friendlyName":"Hall","connections":[{"ipAddress":"10.0.0.1"}]},
			{"deviceID":"tv","friendlyName":"TV","knownInterfaces":[{"macAddress":"M1","interfaceType":"Wired"}],"connections":[{"macAddress":"M1","ipAddress":"10.0.0.3","parentDeviceID":"a"}]},
			{"deviceID":"p","knownInterfaces":[{"macAddress":"AA:BB:01","interfaceType":"Wireless","band":"2.4GHz"}],"connections":[{"macAddress":"AA:BB:01","ipAddress":"10.0.0.4","parentDeviceID":"b"}]},
			{"deviceID":"old","friendlyName":"Tablet","knownInterfaces":[{"macAddress":"M3"}]}]}`,
		"GetNodesWirelessNetworkConnections": `{"nodeWirelessConnections":[{"deviceID":"b","connections":[
			{"macAddress":"AA:BB:01","negotiatedMbps":1,"wireless":{"band":"2.4GHz","signalDecibels":-76}},
			{"macAddress":"M3","wireless":{"band":"5GHz","signalDecibels":-50}}]}]}`,
		"GetWANStatus3": `{"wanStatus":"Connected","wanConnection":{"gateway":"192.168.1.1"}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if out, ok := replies[path.Base(r.Header.Get("X-JNAP-Action"))]; ok {
			io.WriteString(w, `{"result":"OK","output":`+out+`}`)
			return
		}
		io.WriteString(w, `{"result":"_ErrorUnknownAction"}`) // the rest is optional
	}))
	defer srv.Close()
	n, err := (&router{Address: strings.TrimPrefix(srv.URL, "http://"), Password: "pw", Names: map[string]string{"Loft": "Attic"}}).network(0)
	if err != nil {
		t.Fatal(err)
	}
	if n.Nodes[0].Name != "Hall" || n.Nodes[1].Name != "Attic" || !n.Internet || n.Behind != "192.168.1.1" {
		t.Fatalf("%+v", n)
	}
	// fed through the attic
	if n.Nodes[2].Name != "Shed" || n.Nodes[2].Link != "via Attic" || !n.chain() {
		t.Fatalf("%+v", n.Nodes)
	}
	// an offline node has no parent, but keeps its place in the list
	replies["GetDevices3"] = strings.Replace(replies["GetDevices3"], `,"connections":[{"ipAddress":"10.0.0.9","parentDeviceID":"b"}]`, "", 1)
	off, err := (&router{Address: strings.TrimPrefix(srv.URL, "http://"), Password: "pw"}).network(0)
	if err != nil || off.Nodes[2].Name != "Shed" || off.Nodes[2].Online {
		t.Fatalf("%v %+v", err, off)
	}
	// refused questions are unknown, not bad news
	delete(replies, "GetWANStatus3")
	delete(replies, "GetNodesWirelessNetworkConnections")
	if off, err = (&router{Address: strings.TrimPrefix(srv.URL, "http://"), Password: "pw"}).network(0); err != nil ||
		off.WANKnown || off.SignalsKnown || internet(off) != "Internet: unknown" {
		t.Fatalf("%v %+v", err, off)
	}
	for in, want := range map[[2]string]string{{"Wired", "1024"}: "1 Gbps cable", {"Wired", "2500"}: "2.5 Gbps cable",
		{"Wired", "100"}: "100 Mbps cable", {"Wired", ""}: "cable", {"Wireless", "300"}: "Wi-Fi link"} {
		if got := linkLabel(in[0], in[1]); got != want {
			t.Fatal(in, got)
		}
	}
	for dBm, want := range map[int]string{-50: "Excellent", -60: "Good", -70: "Fair", -71: "Weak, may drop out"} {
		if got := strength(dBm); got != want {
			t.Fatal(dBm, got)
		}
	}
	list, weak := n.on("b")
	if len(list) != 1 || weak != 1 || n.Devices[0].Signal != -76 || len(n.Gone) != 1 || n.Gone[0].Name != "Tablet" {
		t.Fatalf("%+v %+v", n.Devices, n.Gone)
	}
	known := []device{{Name: "Fan", IP: "10.0.0.4"}}
	if list[0].label(known) != "Fan" || list[0].label(nil) != "Unnamed BB:01" {
		t.Fatal(list[0].label(known), list[0].label(nil))
	}

	// taps: tabs, a node and back, the test button, paging stays in range
	s := state{net: n, devices: known}
	p, s, _ := netTap(s, network, 300, 136)
	if p != netMap {
		t.Fatal("tab", p)
	}
	p, s, _ = netTap(s, p, 300, 300)
	if p != netNodePage || s.netPick != "a" {
		t.Fatal("node", p, s.netPick)
	}
	if p, _, _ = netTap(s, p, 300, 770); p != netMap {
		t.Fatal("back", p)
	}
	if p, _, _ = netTap(s, netMap, 300, 770); p != home {
		t.Fatal("home", p)
	}
	if _, _, test := netTap(s, network, 520, 230); !test {
		t.Fatal("test button")
	}
	s.netPage = 0
	for range 9 {
		n.Devices = append(n.Devices, netDevice{MAC: "x"})
	}
	if out, ok := netSwipe(s, netDevices, 5, -200); !ok || out.netPage != 1 {
		t.Fatal("swipe up", ok, out.netPage)
	}
	if out, ok := netSwipe(s, netDevices, 0, 200); !ok || out.netPage != 0 {
		t.Fatal("swipe down at the top", ok, out.netPage)
	}
	for _, v := range [][2]int{{0, 20}, {300, 100}} { // a tap, and a sideways drag
		if _, ok := netSwipe(s, netDevices, v[0], v[1]); ok {
			t.Fatal("not a swipe", v)
		}
	}
	// the reader measures from where the finger landed
	var r reader
	ev := func(typ, code uint16, v int32) (tap, bool) {
		b := make([]byte, 16)
		binary.LittleEndian.PutUint16(b[8:], typ)
		binary.LittleEndian.PutUint16(b[10:], code)
		binary.LittleEndian.PutUint32(b[12:], uint32(v))
		return r.feed(b)
	}
	ev(3, 0x39, 1)
	ev(3, 0x35, 300)
	ev(3, 0x36, 600)
	ev(0, 0, 0)
	ev(3, 0x36, 200)
	ev(0, 0, 0)
	if got, ok := ev(3, 0x39, -1); !ok || got != (tap{x: 300, y: 200, dy: -400}) {
		t.Fatal(got, ok)
	}
	for _, p := range []page{network, netMap, netDevices, netNodePage} {
		draw1(p, s, time.Now())
		draw1(p, state{netErr: errUpdating}, time.Now())
	}
	draw1(home, s, time.Now())
}
