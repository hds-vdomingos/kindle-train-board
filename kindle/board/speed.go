// Download speed as the Kindle experiences it, shown on the Network tile.
package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Cloudflare's public speed-test file. 2 MB every half hour is about 100 MB a day.
const speedURL = "https://speed.cloudflare.com/__down?bytes=2000000"

// measureSpeed times a download and returns megabits per second.
func measureSpeed(url string) (float64, error) {
	res, err := (&http.Client{Timeout: 30 * time.Second}).Get(url)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return 0, errors.New("speed test: " + res.Status)
	}
	start := time.Now() // the first byte is in: don't count connecting
	n, err := io.Copy(io.Discard, io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, errors.New("speed test: empty file")
	}
	return float64(n) * 8 / 1e6 / max(time.Since(start).Seconds(), 0.001), nil
}

func speedLabel(mbps float64, err error) string {
	switch {
	case err != nil:
		return "Speed test failed"
	case mbps < 10:
		return fmt.Sprintf("Internet %.1f Mbps", mbps)
	}
	return fmt.Sprintf("Internet %.0f Mbps", mbps)
}
