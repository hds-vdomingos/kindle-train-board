// Nothing fetched before a sleep may be shown after it.
package main

import (
	"errors"
	"time"
)

var errUpdating = errors.New("updating")

// forget drops everything that was fetched; pages say "Updating" until it is replaced.
func (s *state) forget() {
	s.services, s.notices, s.trainErr = nil, nil, errUpdating
	s.wx, s.wxErr = nil, errUpdating
	clear(s.on)
	s.net, s.netErr = nil, errUpdating
	s.confirmID = ""
}

// poll sends get's result (and when it was started) again and again: every
// interval, sooner after a failure, at once when kicked.
func poll(interval time.Duration, kick <-chan struct{}, get func(started time.Time) (ok bool)) {
	for {
		wait := interval
		if !get(time.Now()) {
			wait = 10 * time.Second // Wi-Fi is often just still connecting
		}
		select {
		case <-kick:
		case <-time.After(wait):
		}
	}
}
