package main

import (
	"os"
	"strings"
	"testing"
)

func TestConfig(t *testing.T) {
	c, err := loadConfig("../config.example.json")
	if err != nil || c != cfg {
		t.Fatal("example file differs from the built-in example:", c, err)
	}
	if !strings.Contains(c.weatherURL(), "latitude=51.51&longitude=-0.13&") || !strings.HasSuffix(c.trainsURL(), "/london-paddington/reading/") {
		t.Fatal(c.weatherURL(), c.trainsURL())
	}
	bad := t.TempDir() + "/c.json"
	os.WriteFile(bad, []byte(`{"from":"../x","to":"reading","toCode":"RDG","title":"t","place":"p","lat":1}`), 0o600)
	if got, err := loadConfig(bad); err == nil || got != cfg {
		t.Fatal("bad station name accepted")
	}
}
