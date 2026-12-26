package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSpeed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/no" {
			w.WriteHeader(429)
			return
		}
		io.WriteString(w, "0123456789")
	}))
	defer srv.Close()
	if v, err := measureSpeed(srv.URL); err != nil || v <= 0 {
		t.Fatal(v, err)
	}
	if _, err := measureSpeed(srv.URL + "/no"); err == nil {
		t.Fatal("refusal counted as a speed")
	}
	if speedLabel(4.26, nil) != "Internet 4.3 Mbps" || speedLabel(41.7, nil) != "Internet 42 Mbps" || speedLabel(0, io.EOF) != "Speed test failed" {
		t.Fatal(speedLabel(4.26, nil), speedLabel(41.7, nil))
	}
}
