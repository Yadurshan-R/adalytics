package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

var client = &http.Client{Timeout: time.Minute}

// minswapAPI is Minswap's public API (MINSWAP_API can point it elsewhere for tests).
var minswapAPI = cmpOr(os.Getenv("MINSWAP_API"), "https://api-mainnet-prod.minswap.org")

// cmpOr is a, or b when a is empty.
func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// call sends a request with an optional JSON body and decodes the JSON answer into out.
func call(method, url string, body, out any) error {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req, _ := http.NewRequest(method, url, bytes.NewReader(data))
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// pct is the app's number as a share of Minswap's, e.g. "97%".
func pct(app, minswap float64) string {
	if minswap == 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f%%", app/minswap*100)
}

// short writes ADA like the site: 3.75M, 619.7K, 812.
func short(v float64) string {
	switch {
	case v >= 1e6:
		return fmt.Sprintf("%.2fM", v/1e6)
	case v >= 1e3:
		return fmt.Sprintf("%.1fK", v/1e3)
	}
	return fmt.Sprintf("%.0f", v)
}

// fail prints the error and stops the tool.
func fail(err error) {
	fmt.Fprintln(os.Stderr, "volumecheck:", err)
	os.Exit(1)
}
