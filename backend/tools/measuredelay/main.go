// Command measuredelay measures how long Adalytics takes to pick up a trade
// from the blockchain.
//
// Run it from the backend folder while the backend is running:
//
//	go run ./tools/measuredelay        # 30 minutes
//	go run ./tools/measuredelay 60     # 60 minutes (Ctrl+C stops early and still prints the summary)
//
// Every 2 s it asks the app (/api/tokens) for each token's last swap time,
// which is the block time of that swap. When it changes, the app has just
// picked up a new trade, so
//
//	app delay = now - block time of the swap
//
// Every 20 s it also asks Koios for its tip (newest block it has indexed):
//
//	Koios delay = now - block time of Koios's newest block
//
// Blocks come about every 20 s, so the Koios delay is 0-20 s even when Koios
// is perfectly up to date. The website adds 0-60 s on top of the app delay
// (it refreshes every 60 s). Every sample is saved to delay.csv.
package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"time"

	"cardano-analytics/internal/config"
)

// quote is the part of a token in /api/tokens this tool reads: when its
// newest swap happened and when the app picked it up.
type quote struct {
	ID       string     `json:"id"`
	Ticker   string     `json:"ticker"`
	LastSwap *time.Time `json:"last_swap"`
}

var client = &http.Client{Timeout: 20 * time.Second}

// main polls the app and Koios side by side and reports, for each new swap,
// how long it took to show up in the app after its block.
func main() {
	cfg, err := config.Load()
	if err != nil {
		fail(err)
	}
	minutes := 30.0
	if len(os.Args) > 1 {
		if minutes, err = strconv.ParseFloat(os.Args[1], 64); err != nil {
			fail(fmt.Errorf("the argument is how many minutes to measure, e.g. 60"))
		}
	}
	appURL := getenv("APP_URL", "http://localhost:"+cfg.Port)

	last := map[string]time.Time{}
	tokens, err := quotes(appURL)
	if err != nil {
		fail(fmt.Errorf("is the backend running? %w", err))
	}
	for _, q := range tokens {
		if q.LastSwap != nil {
			last[q.ID] = *q.LastSwap
		}
	}
	fmt.Printf("Watching %d tokens for %g minutes. Times are your local time.\n\n", len(last), minutes)
	fmt.Printf("%-8s  %-10s  %-16s  %s\n", "seen at", "token", "swap in block at", "app delay")

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	end := time.Now().Add(time.Duration(minutes * float64(time.Minute)))
	var appDelays, koiosDelays []float64
	rows := [][]string{{"kind", "seen_at", "token", "block_time", "delay_s"}}
	nextTip := time.Time{}

loop:
	for time.Now().Before(end) {
		if now := time.Now(); !now.Before(nextTip) {
			nextTip = now.Add(20 * time.Second)
			if block, err := koiosTip(cfg); err != nil {
				fmt.Printf("  (Koios tip failed: %v)\n", err)
			} else {
				d := now.Sub(block).Seconds()
				koiosDelays = append(koiosDelays, d)
				rows = append(rows, []string{"koios_tip", clock(now), "", clock(block), fmt.Sprintf("%.0f", d)})
			}
		}
		tokens, err := quotes(appURL)
		if err != nil {
			fmt.Printf("  (app not answering: %v)\n", err)
		}
		seen := time.Now()
		for _, q := range tokens {
			if q.LastSwap == nil || last[q.ID].Equal(*q.LastSwap) {
				continue
			}
			_, known := last[q.ID]
			last[q.ID] = *q.LastSwap
			if !known {
				continue
			}
			d := seen.Sub(*q.LastSwap).Seconds()
			appDelays = append(appDelays, d)
			rows = append(rows, []string{"app_trade", clock(seen), q.Ticker, clock(*q.LastSwap), fmt.Sprintf("%.0f", d)})
			fmt.Printf("%-8s  %-10.10s  %-16s  %.0fs\n", clock(seen), q.Ticker, clock(*q.LastSwap), d)
		}
		select {
		case <-stop:
			fmt.Println("\nStopped early.")
			break loop
		case <-time.After(2 * time.Second):
		}
	}

	if f, err := os.Create("delay.csv"); err == nil {
		w := csv.NewWriter(f)
		w.WriteAll(rows)
		f.Close()
	}
	fmt.Println()
	fmt.Println(summary("App delay (block -> app has the trade)", appDelays))
	fmt.Println(summary("Koios delay (newest block -> Koios has it)", koiosDelays))
	fmt.Println("Website: adds 0 to 60 s more (it refreshes every 60 s).")
	fmt.Println("Saved every sample to delay.csv")
}

// quotes reads the app's token list.
func quotes(appURL string) ([]quote, error) {
	var out struct {
		Tokens []quote `json:"tokens"`
	}
	return out.Tokens, get(appURL+"/api/tokens", "", &out)
}

// koiosTip is the time of the newest block Koios knows about.
func koiosTip(cfg config.Config) (time.Time, error) {
	var tip []struct {
		BlockTime int64 `json:"block_time"`
	}
	if err := get(cfg.KoiosBaseURL+"/tip", cfg.KoiosToken, &tip); err != nil {
		return time.Time{}, err
	}
	if len(tip) == 0 {
		return time.Time{}, fmt.Errorf("empty tip")
	}
	return time.Unix(tip[0].BlockTime, 0), nil
}

// get fetches url (with the Koios token, if given) and decodes the JSON into out.
func get(url, token string, out any) error {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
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

// summary writes the median, the fastest and the slowest of the delays in v.
func summary(name string, v []float64) string {
	if len(v) == 0 {
		return name + ": no samples"
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	median := s[len(s)/2]
	if len(s)%2 == 0 {
		median = (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	return fmt.Sprintf("%s: %d samples, min %.0fs, median %.0fs, max %.0fs", name, len(s), s[0], median, s[len(s)-1])
}
