package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRouterSpeed(t *testing.T) {
	runs, id, age, running := 0, 1, time.Hour, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-JNAP-Authorization") != "Basic YWRtaW46cHc=" { // admin:pw
			io.WriteString(w, `{"result":"_ErrorUnauthorized"}`)
			return
		}
		if strings.HasSuffix(r.Header.Get("X-JNAP-Action"), "RunHealthCheck") {
			runs, id, age, running = runs+1, id+1, 0, 2
			io.WriteString(w, `{"result":"OK","output":{}}`)
			return
		}
		exit := "Success"
		if running > 0 { // a test in progress, as the real router reports it
			running, exit = running-1, "Unavailable"
		}
		fmt.Fprintf(w, `{"result":"OK","output":{"healthCheckResults":[{"resultID":%d,"timestamp":%q,
			"speedTestResult":{"exitCode":%q,"downloadBandwidth":829823,"uploadBandwidth":897936}}]}}`,
			id, time.Now().Add(-age).Format(time.RFC3339), exit)
	}))
	defer srv.Close()
	r := &router{Address: strings.TrimPrefix(srv.URL, "http://"), Password: "pw"}
	if got, err := r.speed(false, 0); got != "↓830 ↑898 Mbps" || err != nil || runs != 0 {
		t.Fatal(got, err, runs) // a recent result is reused
	}
	if got, err := r.speed(true, 0); got != "↓830 ↑898 Mbps" || err != nil || runs != 1 {
		t.Fatal("asked-for test not run", err, runs)
	}
	age = routerMaxAge + time.Hour
	if _, err := r.speed(false, 0); err != nil || runs != 2 {
		t.Fatal("old result not renewed", err, runs)
	}
	if _, err := (&router{Address: r.Address, Password: "wrong"}).speed(false, 0); err == nil {
		t.Fatal("bad password accepted")
	}
	path := t.TempDir() + "/r.json"
	os.WriteFile(path, []byte(`{"address":"8.8.8.8","password":"pw"}`), 0o600)
	if _, err := loadRouter(path); err == nil {
		t.Fatal("password would leave the home network")
	}
}
