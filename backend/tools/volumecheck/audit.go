package main

import (
	"fmt"
	"time"
)

// appURL is the app's address (APP_URL, else localhost and the PORT setting).
var appURL string

// audit is the app's /api/tokens/{id}/audit: how its Minswap V2 ADA pool
// volume over 24 hours was counted, trade by trade.
type audit struct {
	ByMethod   map[string]float64 `json:"volume_by_method"`
	Batches    map[string]int     `json:"batches_by_method"`
	MissingTxs []string           `json:"missing_txs"`
	Trades     []struct {
		Time   int64   `json:"time"` // unix seconds
		TxHash string  `json:"tx_hash"`
		Side   string  `json:"side"`
		ADA    float64 `json:"ada"`
		Method string  `json:"method"`
	} `json:"trades"`
	Untraded []struct {
		Time   int64  `json:"time"`
		TxHash string `json:"tx_hash"`
	} `json:"untraded"` // transactions on the pool that made no trade
}

// bucket is one point of Minswap's volume timeseries.
type bucket struct {
	Value float64 `json:"value"`
	Time  int64   `json:"timestamp"` // unix milliseconds
}

// printAudit shows, for a Minswap V2 ADA pool that is off, how the app
// counted its volume (by wallet, by the orders' offers, as a batch's net
// change, and what it left out), the transactions it never read, and then
// Minswap's volume for the pool window by window next to the app's trades
// in the same window, to find when the two part.
func printAudit(t token, adaPool string) {
	var a audit
	if err := call("GET", appURL+"/api/tokens/"+t.ID+"/audit", nil, &a); err != nil {
		fmt.Printf("        audit: %v\n", err)
		return
	}
	for _, m := range []string{"wallet", "offers", "net"} {
		fmt.Printf("        ADA pool, by %-7s app ₳%-9s in %d batches\n", m, short(a.ByMethod[m]), a.Batches[m])
	}
	fmt.Printf("        ADA pool, NOT counted: ₳%s of swaps in %d batches that also added or removed liquidity\n",
		short(a.ByMethod["skipped"]), a.Batches["skipped"])
	fmt.Printf("        ADA pool, NOT counted: ₳%s swapped inside deposits and withdrawals (zaps) in %d batches\n",
		short(a.ByMethod["zapped"]), a.Batches["zapped"])
	fmt.Printf("        ADA pool, transactions never read: %d\n", len(a.MissingTxs))
	for _, h := range a.MissingTxs[:min(len(a.MissingTxs), 5)] {
		fmt.Printf("          https://cardanoscan.io/transaction/%s\n", h)
	}
	if adaPool == "" {
		return
	}
	var series []bucket
	if err := call("GET", minswapAPI+"/v1/pools/"+adaPool+"/volume/timeseries?period=1d&currency=ada", nil, &series); err != nil {
		fmt.Printf("        Minswap's timeseries: %v\n", err)
		return
	}
	printWindows(series, a)
}

// printWindows lines up Minswap's buckets with the app's trades. Each bucket
// is taken to cover its timestamp up to the next one; only buckets within
// the last 24 hours are shown, since the app keeps 24 hours here.
func printWindows(series []bucket, a audit) {
	if len(series) < 2 {
		return
	}
	step := series[1].Time - series[0].Time
	from := time.Now().Add(-24*time.Hour).UnixMilli() - step
	fmt.Printf("        Minswap V2 ADA pool, %s windows (UTC), from Minswap's timeseries:\n", time.Duration(step)*time.Millisecond)
	for _, b := range series {
		if b.Time < from {
			continue
		}
		app := 0.0
		for _, tr := range a.Trades {
			if at := tr.Time * 1000; at >= b.Time && at < b.Time+step {
				app += tr.ADA
			}
		}
		fmt.Printf("          %s  Minswap ₳%-9s app ₳%-9s %s\n", time.UnixMilli(b.Time).UTC().Format("Jan 02 15:04"), short(b.Value), short(app), pct(app, b.Value))
		if b.Value > 0 && (app < b.Value*0.95 || app > b.Value*1.05) {
			printTrades(a, b.Time, b.Time+step) // what this window holds
		}
	}
}

// printTrades lists the app's trades in the pool between two unix
// millisecond times, then what each of their transactions holds (txs.go).
func printTrades(a audit, from, to int64) {
	var hashes []string
	seen := map[string]bool{}
	for _, tr := range a.Trades {
		if at := tr.Time * 1000; at < from || at >= to {
			continue
		}
		fmt.Printf("            app: %s %-4s ₳%-9s by %-6s %s\n", time.Unix(tr.Time, 0).UTC().Format("15:04"), tr.Side, short(tr.ADA), tr.Method, tr.TxHash)
		if !seen[tr.TxHash] {
			seen[tr.TxHash] = true
			hashes = append(hashes, tr.TxHash)
		}
	}
	for _, tx := range a.Untraded {
		if at := tx.Time * 1000; at >= from && at < to {
			fmt.Printf("            app: %s no trade                    %s\n", time.Unix(tx.Time, 0).UTC().Format("15:04"), tx.TxHash)
			hashes = append(hashes, tx.TxHash)
		}
	}
	describeTxs(hashes)
}
