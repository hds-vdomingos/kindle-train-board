// The speed test built into a Linksys router: the real line speed, not the Kindle's.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"
)

// A test fills the line for half a minute, so it is run only when the router's
// last result is older than this, or when asked for.
const routerMaxAge = 6 * time.Hour

type router struct {
	Address  string `json:"address"`
	Password string `json:"password"`
	// optional: what to call a mesh node here, by the name the router gives it
	Names map[string]string `json:"names"`
}

type speedResult struct {
	ResultID        int
	Timestamp       time.Time
	SpeedTestResult struct {
		ExitCode                           string
		DownloadBandwidth, UploadBandwidth float64 // kilobits per second
		Latency                            int     // milliseconds
	}
}

func loadRouter(path string) (*router, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	r := &router{}
	if err := json.Unmarshal(b, r); err != nil {
		return nil, errors.New(path + ": not valid JSON") // the text holds the password
	}
	host, _, err := net.SplitHostPort(r.Address)
	if err != nil {
		host = r.Address
	}
	// the password must not leave the home network
	if ip := net.ParseIP(host); ip == nil || !ip.IsPrivate() && !ip.IsLoopback() || r.Password == "" {
		return nil, errors.New(path + ": need a private IP address and a password")
	}
	return r, nil
}

// call makes one JNAP request, the protocol of the router's own web page.
func (r *router) call(action string, body any, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("POST", "http://"+r.Address+"/JNAP/", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("X-JNAP-Action", "http://linksys.com/jnap/"+action)
	req.Header.Set("X-JNAP-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("admin:"+r.Password)))
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var reply struct {
		Result string
		Output json.RawMessage
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&reply); err != nil {
		return err
	}
	if reply.Result != "OK" {
		return errors.New("router: " + reply.Result)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(reply.Output, out)
}

// done is false while a test is running: the router lists it as "Unavailable".
func (s speedResult) done() bool {
	return s.SpeedTestResult.ExitCode != "" && s.SpeedTestResult.ExitCode != "Unavailable"
}

// latest is the newest finished speed test; a zero ResultID if there is none.
func (r *router) latest() (speedResult, error) {
	var out struct{ HealthCheckResults []speedResult }
	err := r.call("healthcheck/GetHealthCheckResults",
		map[string]any{"healthCheckModule": "SpeedTest", "includeModuleResults": true, "lastNumberOfResults": 1}, &out)
	if err != nil || len(out.HealthCheckResults) == 0 {
		return speedResult{}, err
	}
	return out.HealthCheckResults[0], nil
}

// speed returns the line's speed as a short label, running a new test if
// the last one is old or force is set. wait is how often to look for the result.
func (r *router) speed(force bool, wait time.Duration) (string, error) {
	last, err := r.latest()
	if err != nil {
		return "", err
	}
	if force || last.SpeedTestResult.ExitCode != "Success" || time.Since(last.Timestamp) > routerMaxAge {
		// refused if a test is already running; either way a new result follows
		refused := r.call("healthcheck/RunHealthCheck", map[string]string{"runHealthCheckModule": "SpeedTest"}, nil)
		old := last.ResultID
		if !last.done() {
			old = 0 // that one is the test to wait for
		}
		for tries := 0; last.ResultID == old || !last.done(); tries++ {
			if tries == 30 {
				return "", errors.Join(errors.New("router: speed test gave no result"), refused)
			}
			time.Sleep(wait)
			if last, err = r.latest(); err != nil {
				return "", err
			}
		}
	}
	v := last.SpeedTestResult
	if v.ExitCode != "Success" {
		return "", errors.New("router speed test: " + v.ExitCode)
	}
	return fmt.Sprintf("↓%.0f ↑%.0f Mbps", v.DownloadBandwidth/1000, v.UploadBandwidth/1000), nil
}
