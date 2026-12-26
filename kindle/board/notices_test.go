package main

import (
	"strings"
	"testing"
	"time"
)

func TestBoardAndNotices(t *testing.T) {
	page := `<script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{
		"liveTrainsState":{"queries":[{"state":{"data":{"pages":[{"services":[],
			"nrccMessages":[{"message":"Lift &amp; <a href=\"x\">stairs</a> closed","severity":"Minor"}]}]}}}]},
		"layoutData":{"alerts":{"queries":[{"state":{"data":[
			{"affectedTocs":["CrossCountry"],"summary":"not ours"},
			{"affectedTocs":["great western railway"],"summary":"our delays"}]}}]}}}}}</script>`
	b, err := parseBoard([]byte(page), "Great Western Railway")
	if err != nil || strings.Join(b.notices, "|") != "Lift & stairs closed|our delays" {
		t.Fatalf("%q %v", b.notices, err)
	}
	if _, err := parseBoard([]byte("<html>"), ""); err == nil {
		t.Fatal("changed layout accepted")
	}
	long := strings.Repeat("disruption ", 60)
	if got := wrap(long, face(24, false), 552); len(got) < 2 || strings.Join(got, " ") != strings.TrimSpace(long) {
		t.Fatal(got)
	}
	renderNotices(state{notices: []string{long, long, long, long, long, long}}, time.Now())
}
