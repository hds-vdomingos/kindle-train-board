package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestCloud(t *testing.T) {
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		result := `{"access_token":"tok","expire_time":7200}`
		switch {
		case r.Header.Get("sign") == "" || r.Header.Get("client_id") != "k":
			t.Error("unsigned request")
		case r.Method == "POST":
			b, _ := io.ReadAll(r.Body)
			sent, result = string(b), "true"
		case r.URL.Path == "/v1.0/devices/off":
			result = `{"online":false,"status":[{"code":"switch","value":true}]}`
		case strings.HasPrefix(r.URL.Path, "/v1.0/devices/"):
			result = `{"online":true,"status":[{"code":"temp_set","value":220},{"code":"switch","value":false}]}`
		}
		io.WriteString(w, `{"success":true,"result":`+result+`}`)
	}))
	defer srv.Close()
	remote = &cloud{Key: "k", Secret: "s", Host: srv.URL}
	defer func() { remote = nil }()

	if on, err := query(device{ID: "a"}); on || err != nil {
		t.Fatal(on, err)
	}
	if _, err := query(device{ID: "off"}); !errors.Is(err, errOffline) {
		t.Fatal("offline device reported a state:", err)
	}
	if _, err := set(device{ID: "a"}, true); err != nil || sent != `{"commands":[{"code":"switch","value":true}]}` {
		t.Fatal(sent, err)
	}

	flagFile := t.TempDir() + "/NO_CLOUD"
	setCloud(flagFile, true)
	defer cloudOff.Store(false)
	sent = ""
	if _, err := set(device{ID: "a"}, true); !errors.Is(err, errCloudOff) || sent != "" {
		t.Fatal("cloud used while switched off:", sent, err)
	}
	if _, err := os.Stat(flagFile); err != nil {
		t.Fatal("setting not remembered", err)
	}
	setCloud(flagFile, false)
	if _, err := os.Stat(flagFile); err == nil {
		t.Fatal("flag not removed")
	}
}
