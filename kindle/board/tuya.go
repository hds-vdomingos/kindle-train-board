// Tuya local protocol 3.3 (what Smart Life plugs speak on the home network).
package main

import (
	"bytes"
	"crypto/aes"
	"crypto/md5"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"log"
	"net"
	"os"
	"sort"
	"strings"
	"time"
)

type device struct {
	Name string `json:"name"`
	ID   string `json:"id"`
	Key  string `json:"key"`
	IP   string `json:"ip"`
}

const (
	cmdControl = 7
	cmdQuery   = 10
)

var header33 = append([]byte("3.3"), make([]byte, 12)...)

func loadDevices(path string) ([]device, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var d []device
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	for _, v := range d {
		if v.ID == "" || len(v.Key) != 16 {
			return nil, fmt.Errorf("device %q: missing id or 16-character key", v.Name)
		}
	}
	// devices reachable on the home network come first
	sort.SliceStable(d, func(a, b int) bool { return d[a].IP != "" && d[b].IP == "" })
	return d, nil
}

// kind decides which page a device is on.
func kind(d device) page {
	switch n := strings.ToLower(d.Name); {
	case strings.Contains(n, "light"):
		return lights
	case strings.Contains(n, "heater"):
		return heating
	}
	return plugs
}

func ecb(key, in []byte, decrypt bool) []byte {
	c, err := aes.NewCipher(key)
	if err != nil || len(in)%16 != 0 {
		return nil
	}
	out := make([]byte, len(in))
	for i := 0; i < len(in); i += 16 {
		if decrypt {
			c.Decrypt(out[i:], in[i:])
		} else {
			c.Encrypt(out[i:], in[i:])
		}
	}
	return out
}

func encrypt(key, p []byte) []byte {
	n := 16 - len(p)%16
	return ecb(key, append(p, bytes.Repeat([]byte{byte(n)}, n)...), false)
}

func decrypt(key, p []byte) []byte {
	out := ecb(key, p, true)
	if len(out) == 0 || int(out[len(out)-1]) > 16 || int(out[len(out)-1]) > len(out) {
		return nil
	}
	return out[:len(out)-int(out[len(out)-1])]
}

func packet(cmd uint32, payload []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, 0x55AA)
	b = binary.BigEndian.AppendUint32(b, 1)
	b = binary.BigEndian.AppendUint32(b, cmd)
	b = binary.BigEndian.AppendUint32(b, uint32(len(payload)+8))
	b = append(b, payload...)
	b = binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b))
	return binary.BigEndian.AppendUint32(b, 0xAA55)
}

// readFrame returns a reply's data, without return code, checksum or suffix.
func readFrame(r io.Reader) ([]byte, error) {
	h := make([]byte, 16)
	if _, err := io.ReadFull(r, h); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(h[12:])
	if binary.BigEndian.Uint32(h) != 0x55AA || n < 8 || n > 4096 {
		return nil, errors.New("not a Tuya reply")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}
	b = b[:n-8]
	if len(b) >= 4 && binary.BigEndian.Uint32(b)&0xFFFFFF00 == 0 {
		b = b[4:]
	}
	return b, nil
}

// switchState reads datapoint 1 (the relay) out of a reply.
func switchState(key, b []byte) (bool, bool) {
	if bytes.HasPrefix(b, []byte("3.3")) && len(b) >= 15 {
		b = b[15:]
	}
	var v struct{ Dps map[string]any }
	if json.Unmarshal(decrypt(key, b), &v) != nil {
		return false, false
	}
	on, ok := v.Dps["1"].(bool)
	return on, ok
}

func dial(d device) (net.Conn, error) {
	c, err := net.DialTimeout("tcp", net.JoinHostPort(d.IP, "6668"), 4*time.Second)
	if err == nil {
		c.SetDeadline(time.Now().Add(6 * time.Second))
	}
	return c, err
}

func queryLocal(d device) (bool, error) {
	c, err := dial(d)
	if err != nil {
		return false, err
	}
	defer c.Close()
	p, _ := json.Marshal(map[string]string{"gwId": d.ID, "devId": d.ID, "uid": d.ID, "t": fmt.Sprint(time.Now().Unix())})
	if _, err := c.Write(packet(cmdQuery, encrypt([]byte(d.Key), p))); err != nil {
		return false, err
	}
	for {
		b, err := readFrame(c)
		if err != nil {
			return false, err
		}
		if on, ok := switchState([]byte(d.Key), b); ok {
			return on, nil
		}
	}
}

// setLocal switches the relay, then asks again so the screen shows what really happened.
func setLocal(d device, on bool) (bool, error) {
	c, err := dial(d)
	if err != nil {
		return false, err
	}
	p, _ := json.Marshal(map[string]any{"devId": d.ID, "uid": d.ID, "t": fmt.Sprint(time.Now().Unix()), "dps": map[string]bool{"1": on}})
	_, err = c.Write(packet(cmdControl, append(append([]byte{}, header33...), encrypt([]byte(d.Key), p)...)))
	if err == nil {
		_, err = readFrame(c)
	}
	c.Close()
	if err != nil {
		return false, err
	}
	time.Sleep(300 * time.Millisecond)
	return queryLocal(d)
}

// discover reports the address of every Tuya device that announces itself, so a
// changed or newly plugged-in device is found without editing tuya.json.
func discover(found func(id, ip string)) {
	conn, err := net.ListenPacket("udp4", ":6667")
	if err != nil {
		log.Print(err)
		return
	}
	k := md5.Sum([]byte("yGAdlopoPVLDABfn")) // Tuya's public broadcast key
	b := make([]byte, 2048)
	for {
		n, _, err := conn.ReadFrom(b)
		if err != nil {
			log.Print(err)
			return
		}
		data, err := readFrame(bytes.NewReader(b[:n]))
		if err != nil {
			continue
		}
		var v struct{ GwID, IP string }
		if json.Unmarshal(decrypt(k[:], data), &v) == nil && net.ParseIP(v.IP) != nil {
			found(v.GwID, v.IP)
		}
	}
}
