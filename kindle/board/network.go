// The Network pages: what a Linksys mesh reports about itself and its devices.
// Everything here only reads.
package main

import (
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
)

type netDevice struct {
	Name, IP, MAC, Node string // Node is the id of the mesh node it is on
	Band                string // "" for a cable
	Signal, Mbps        int    // dBm and link speed; 0 is unknown
}

type netNode struct {
	ID, Name, IP, Firmware, Link string
	Main, Online                 bool

	Parent     string // the id of the node it is fed by
	routerName string // the order to list in, whatever we call it here
}

type netInfo struct {
	Nodes   []netNode   // the main one first
	Devices []netDevice // connected now, weakest signal first
	Gone    []netDevice // seen on a node's Wi-Fi, not connected now

	// false means the router did not answer, not that the answer was "no"
	WANKnown, SignalsKnown bool
	Internet, AutoUpdate   bool
	Behind, DNS, SSID      string
	Bands, WANPort         string
	LANPorts               int
	Up                     time.Duration
	Tests                  []speedResult // successful ones, newest first
}

type jnapDevice struct {
	DeviceID, NodeType, FriendlyName string
	Model                            struct{ Manufacturer string }
	Unit                             struct{ FirmwareVersion string }
	Properties                       []struct{ Name, Value string }
	KnownInterfaces                  []struct{ MacAddress, InterfaceType, Band string }
	Connections                      []struct{ MacAddress, IPAddress, ParentDeviceID string }
}

func (d jnapDevice) property(name string) string {
	for _, p := range d.Properties {
		if p.Name == name {
			return p.Value
		}
	}
	return ""
}

// linkLabel describes how a node reaches the mesh.
func linkLabel(kind, mbps string) string {
	if kind != "Wired" {
		return "Wi-Fi link"
	}
	switch v, _ := strconv.ParseFloat(mbps, 64); {
	case v >= 1000:
		return fmt.Sprintf("%g Gbps cable", math.Round(v/100)/10)
	case v > 0:
		return fmt.Sprintf("%g Mbps cable", v)
	}
	return "cable"
}

// network asks the router for everything the pages show. It first has the nodes
// re-read their Wi-Fi signals, which takes wait. Only the device list is
// essential: anything else that fails is left blank.
func (r *router) network(wait time.Duration) (*netInfo, error) {
	ask := func(action string, body, out any) error {
		if body == nil {
			body = struct{}{}
		}
		err := r.call(action, body, out)
		if err != nil {
			log.Print(action, ": ", err)
		}
		return err
	}
	if ask("nodes/networkconnections/RefreshNodesWirelessNetworkConnections", nil, nil) == nil {
		time.Sleep(wait)
	}
	var list struct{ Devices []jnapDevice }
	if err := r.call("devicelist/GetDevices3", map[string]int{"sinceRevision": 0}, &list); err != nil {
		return nil, err
	}
	var radio struct {
		NodeWirelessConnections []struct {
			DeviceID    string
			Connections []struct {
				MacAddress     string
				NegotiatedMbps int
				Wireless       struct {
					Band           string
					SignalDecibels int
				}
			}
		}
	}
	signalsErr := ask("nodes/networkconnections/GetNodesWirelessNetworkConnections", nil, &radio)
	var back struct {
		BackhaulDevices []struct{ DeviceUUID, ConnectionType, SpeedMbps string }
	}
	ask("nodes/diagnostics/GetBackhaulInfo", nil, &back)

	n := &netInfo{SignalsKnown: signalsErr == nil}
	links := map[string]string{}
	for _, b := range back.BackhaulDevices {
		links[b.DeviceUUID] = linkLabel(b.ConnectionType, b.SpeedMbps)
	}
	type air struct {
		node, band   string
		signal, mbps int
	}
	heard := map[string]air{}
	for _, node := range radio.NodeWirelessConnections {
		for _, v := range node.Connections {
			a := air{node.DeviceID, v.Wireless.Band, min(v.Wireless.SignalDecibels, 0), v.NegotiatedMbps}
			heard[v.MacAddress] = a
		}
	}
	names := map[string]string{} // by MAC, for devices that have since left
	online := map[string]bool{}
	for _, d := range list.Devices {
		name := d.property("userDeviceName")
		if name == "" {
			name = d.FriendlyName
		}
		if name == "" {
			name = d.Model.Manufacturer
		}
		for _, k := range d.KnownInterfaces {
			names[k.MacAddress] = name
		}
		if d.NodeType != "" {
			node := netNode{ID: d.DeviceID, Name: d.property("userDeviceLocation"), Firmware: d.Unit.FirmwareVersion,
				Main: d.NodeType == "Master", Online: len(d.Connections) > 0, Link: links[d.DeviceID]}
			if node.Name == "" {
				node.Name = name
			}
			node.routerName = node.Name
			if here := r.Names[node.Name]; here != "" {
				node.Name = here
			}
			if node.Online {
				// this list knows of chains; the backhaul report calls every parent the main node
				node.IP, node.Parent = d.Connections[0].IPAddress, d.Connections[0].ParentDeviceID
			}
			n.Nodes = append(n.Nodes, node)
			continue
		}
		if len(d.Connections) == 0 {
			continue
		}
		c := d.Connections[0]
		v := netDevice{Name: name, IP: c.IPAddress, MAC: c.MacAddress, Node: c.ParentDeviceID}
		for _, k := range d.KnownInterfaces {
			if k.MacAddress == c.MacAddress && k.InterfaceType == "Wireless" {
				v.Band = k.Band
				if v.Band == "" {
					v.Band = "Wi-Fi"
				}
			}
		}
		if a, ok := heard[c.MacAddress]; ok {
			v.Band, v.Signal, v.Mbps = a.band, a.signal, a.mbps
			if v.Node == "" {
				v.Node = a.node
			}
		}
		online[c.MacAddress] = true
		n.Devices = append(n.Devices, v)
	}
	byID := map[string]netNode{}
	for _, v := range n.Nodes {
		byID[v.ID] = v
	}
	for i := range n.Nodes {
		v := &n.Nodes[i]
		if p, ok := byID[v.Parent]; ok && !p.Main {
			v.Link = strings.TrimSpace(v.Link + " via " + p.Name)
		}
	}
	// the main node first, then by number: an offline node keeps its place
	slices.SortStableFunc(n.Nodes, func(a, b netNode) int {
		if a.Main != b.Main {
			if a.Main {
				return -1
			}
			return 1
		}
		return strings.Compare(a.routerName, b.routerName)
	})
	for mac, a := range heard {
		if !online[mac] {
			n.Gone = append(n.Gone, netDevice{Name: names[mac], MAC: mac, Node: a.node})
		}
	}
	slices.SortFunc(n.Gone, func(a, b netDevice) int { return strings.Compare(a.Name+a.MAC, b.Name+b.MAC) })
	// weakest first; unknown and cabled ones last
	rank := func(d netDevice) int {
		switch {
		case d.Band == "":
			return 2
		case d.Signal == 0:
			return 1
		}
		return d.Signal - 1000
	}
	slices.SortFunc(n.Devices, func(a, b netDevice) int {
		if x := rank(a) - rank(b); x != 0 {
			return x
		}
		return strings.Compare(a.Name+a.MAC, b.Name+b.MAC)
	})

	var wan struct {
		WANStatus     string
		WANConnection struct{ Gateway string }
	}
	if ask("router/GetWANStatus3", nil, &wan) == nil {
		n.WANKnown, n.Internet = true, wan.WANStatus == "Connected"
		if ip := net.ParseIP(wan.WANConnection.Gateway); ip != nil && ip.IsPrivate() {
			n.Behind = wan.WANConnection.Gateway
		}
	}
	var lan struct{ DHCPSettings struct{ DNSServer1 string } }
	if ask("router/GetLANSettings", nil, &lan) == nil {
		n.DNS = lan.DHCPSettings.DNSServer1
	}
	var radios struct {
		Radios []struct {
			Band     string
			Settings struct {
				IsEnabled bool
				SSID      string
			} // the reply also holds the Wi-Fi password, which is not read
		}
	}
	if ask("wirelessap/GetRadioInfo3", nil, &radios) == nil {
		var bands []string
		for _, v := range radios.Radios {
			if v.Settings.IsEnabled {
				n.SSID, bands = v.Settings.SSID, append(bands, strings.TrimSpace(strings.TrimSuffix(v.Band, "GHz")))
			}
		}
		n.Bands = strings.Join(bands, " + ")
	}
	var ports struct {
		WANPortConnection  string
		LANPortConnections []string
	}
	if ask("router/GetEthernetPortConnections", nil, &ports) == nil {
		n.WANPort = ports.WANPortConnection
		for _, p := range ports.LANPortConnections {
			if p != "None" {
				n.LANPorts++
			}
		}
	}
	var stats struct{ UptimeSeconds int }
	if ask("diagnostics/GetSystemStats", nil, &stats) == nil {
		n.Up = time.Duration(stats.UptimeSeconds) * time.Second
	}
	var update struct{ UpdatePolicy string }
	if ask("firmwareupdate/GetFirmwareUpdateSettings", nil, &update) == nil {
		n.AutoUpdate = update.UpdatePolicy == "AutomaticallyCheckAndInstall"
	}
	var tests struct{ HealthCheckResults []speedResult }
	if ask("healthcheck/GetHealthCheckResults", map[string]any{"healthCheckModule": "SpeedTest",
		"includeModuleResults": true, "lastNumberOfResults": 5}, &tests) == nil {
		for _, t := range tests.HealthCheckResults {
			if t.SpeedTestResult.ExitCode == "Success" {
				n.Tests = append(n.Tests, t)
			}
		}
	}
	if len(n.Nodes) == 0 {
		return nil, errors.New("router: no mesh nodes listed")
	}
	return n, nil
}

// label is a device's name; one the router cannot name may be a Smart Life one.
func (d netDevice) label(known []device) string {
	if d.Name != "" {
		return d.Name
	}
	for _, k := range known {
		if d.IP != "" && k.IP == d.IP {
			return k.Name
		}
	}
	return "Unnamed " + d.MAC[max(len(d.MAC)-5, 0):]
}

const weakSignal = -70 // dBm; below this a device is likely to drop out

// strength says what a signal is good for. Distance cannot be told from it:
// walls matter as much.
func strength(dBm int) string {
	switch {
	case dBm > -56:
		return "Excellent"
	case dBm > -66:
		return "Good"
	case dBm >= weakSignal:
		return "Fair"
	}
	return "Weak, may drop out"
}

// on counts a node's devices and the weak ones among them.
func (n *netInfo) on(node string) (list []netDevice, weak int) {
	for _, d := range n.Devices {
		if d.Node == node {
			list = append(list, d)
			if d.Signal < weakSignal && d.Signal != 0 {
				weak++
			}
		}
	}
	return list, weak
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// lastIP is the end of an address, which is all that differs at home.
func lastIP(ip string) string { return ip[max(strings.LastIndexByte(ip, '.'), 0):] }
