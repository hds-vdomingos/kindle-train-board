package main

import (
	"testing"
	"time"
)

func TestForgetAndPoll(t *testing.T) {
	s := state{services: []service{{}}, notices: []string{"old"}, wx: &weather{}, on: map[string]bool{"a": true},
		devices: []device{{Name: "Lights", ID: "a"}}, waiting: map[string]bool{"a": true}}
	s.forget()
	if s.services != nil || s.notices != nil || s.wx != nil || len(s.on) != 0 {
		t.Fatalf("stale data kept: %+v", s)
	}
	if got := summary(s, lights); got != "Updating…" {
		t.Fatal(got)
	}
	for _, p := range []page{home, trains, forecast, lights, notices} {
		draw1(p, s, time.Now())
	}
	kick, calls := make(chan struct{}), make(chan bool)
	go poll(time.Hour, kick, func(time.Time) bool { calls <- true; return true })
	<-calls
	kick <- struct{}{}
	select {
	case <-calls:
	case <-time.After(time.Second):
		t.Fatal("kick did not fetch at once")
	}
}
