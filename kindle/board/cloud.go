// Tuya cloud API, for devices the Kindle can't reach on its own network.
package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	errOffline  = errors.New("offline in the Smart Life cloud")
	errCloudOff = errors.New("cloud is switched off in Settings")

	cloudOff atomic.Bool // the Settings switch: no cloud requests at all while set
)

type cloud struct {
	Key    string `json:"apiKey"`
	Secret string `json:"apiSecret"`
	Host   string `json:"host"` // e.g. https://openapi.tuyaeu.com

	mu      sync.Mutex
	token   string
	expires time.Time
}

var remote *cloud // nil when no cloud key is installed: local control only

func loadCloud(path string) (*cloud, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c := &cloud{}
	if err := json.Unmarshal(b, c); err != nil {
		return nil, err
	}
	if c.Key == "" || c.Secret == "" || !strings.HasPrefix(c.Host, "https://") {
		return nil, errors.New(path + ": need apiKey, apiSecret and an https host")
	}
	return c, nil
}

// call sends one signed request and decodes "result" into out.
func (c *cloud) call(method, path, token string, body []byte, out any) error {
	t := fmt.Sprint(time.Now().UnixMilli())
	mac := hmac.New(sha256.New, []byte(c.Secret))
	fmt.Fprintf(mac, "%s%s%s%s\n%x\n\n%s", c.Key, token, t, method, sha256.Sum256(body), path)
	req, err := http.NewRequest(method, c.Host+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	for k, v := range map[string]string{"client_id": c.Key, "access_token": token, "t": t,
		"sign_method": "HMAC-SHA256", "sign": fmt.Sprintf("%X", mac.Sum(nil)), "Content-Type": "application/json"} {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var r struct {
		Success bool
		Code    int
		Msg     string
		Result  json.RawMessage
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&r); err != nil {
		return err
	}
	if !r.Success {
		if r.Code == 1010 { // token no longer valid
			c.mu.Lock()
			c.token = ""
			c.mu.Unlock()
		}
		return fmt.Errorf("tuya cloud %d: %s", r.Code, r.Msg)
	}
	return json.Unmarshal(r.Result, out)
}

func (c *cloud) auth() (string, error) {
	c.mu.Lock()
	token, expires := c.token, c.expires
	c.mu.Unlock()
	if token != "" && time.Now().Before(expires) {
		return token, nil
	}
	var r struct {
		Token  string `json:"access_token"`
		Expire int    `json:"expire_time"`
	}
	if err := c.call("GET", "/v1.0/token?grant_type=1", "", nil, &r); err != nil {
		return "", err
	}
	c.mu.Lock()
	c.token, c.expires = r.Token, time.Now().Add(time.Duration(r.Expire-60)*time.Second)
	c.mu.Unlock()
	return r.Token, nil
}

// state returns the name of the device's on/off switch and whether it is on.
func (c *cloud) state(d device) (code string, on bool, err error) {
	token, err := c.auth()
	if err != nil {
		return "", false, err
	}
	var r struct {
		Online bool
		Status []struct {
			Code  string
			Value any
		}
	}
	if err := c.call("GET", "/v1.0/devices/"+d.ID, token, nil, &r); err != nil {
		return "", false, err
	}
	if !r.Online { // its last status is stale
		return "", false, errOffline
	}
	for _, s := range r.Status {
		if v, ok := s.Value.(bool); ok && (s.Code == "switch_1" || s.Code == "switch" || s.Code == "switch_led") {
			return s.Code, v, nil
		}
	}
	return "", false, errors.New("no on/off switch")
}

func (c *cloud) set(d device, on bool) (bool, error) {
	code, _, err := c.state(d)
	if err != nil {
		return false, err
	}
	token, err := c.auth()
	if err != nil {
		return false, err
	}
	body, _ := json.Marshal(map[string]any{"commands": []any{map[string]any{"code": code, "value": on}}})
	var accepted bool
	if err := c.call("POST", "/v1.0/devices/"+d.ID+"/commands", token, body, &accepted); err != nil {
		return false, err
	}
	time.Sleep(time.Second) // the cloud's status lags the command
	_, v, err := c.state(d)
	return v, err
}

// setCloud flips the Settings switch and remembers it in the flag file.
func setCloud(flagFile string, off bool) {
	cloudOff.Store(off)
	setFlag(flagFile, off)
}

// setFlag remembers a yes/no setting as a file that exists or not.
func setFlag(flagFile string, set bool) {
	var err error
	if set {
		err = os.WriteFile(flagFile, nil, 0o600)
	} else if err = os.Remove(flagFile); errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		log.Print(err) // the switch still works until the next restart
	}
}

// cloudFor is nil when the cloud may not be used. A device with no local
// address then says why; otherwise the local error stands.
func cloudFor(d device, localErr error) (*cloud, error) {
	switch {
	case remote != nil && !cloudOff.Load():
		return remote, nil
	case remote != nil && d.IP == "":
		return nil, errCloudOff
	}
	return nil, localErr
}

// query and set try the home network first, then the cloud.
func query(d device) (bool, error) {
	err := errors.New("no local address")
	if d.IP != "" {
		var v bool
		if v, err = queryLocal(d); err == nil {
			return v, nil
		}
	}
	c, err := cloudFor(d, err)
	if c == nil {
		return false, err
	}
	_, v, err := c.state(d)
	return v, err
}

func set(d device, on bool) (bool, error) {
	err := errors.New("no local address")
	if d.IP != "" {
		var v bool
		if v, err = setLocal(d, on); err == nil {
			return v, nil
		}
	}
	c, err := cloudFor(d, err)
	if c == nil {
		return false, err
	}
	return c.set(d, on) // sends the wanted value, so repeating it is harmless
}
