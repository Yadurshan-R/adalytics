package main

import (
	"fmt"
	"sort"
	"strings"
)

// minswapVolume asks Minswap's API for every pool that holds the token and
// adds up their 24h volume by DEX, and by DEX and the pool's other side
// ("Danogo ADA", named like the app's volume_24h_by_pair), and their TVL
// (liquidity_currency, every pool whether it traded or not).
func minswapVolume(t token) (byType, byPair map[string]float64, total, tvl float64, err error) {
	var m poolMetrics
	body := map[string]any{"term": t.PolicyID, "limit": 100, "currency": "ada"}
	if err := call("POST", minswapAPI+"/v1/pools/metrics", body, &m); err != nil {
		return nil, nil, 0, 0, err
	}
	byType, byPair = map[string]float64{}, map[string]float64{}
	for _, p := range m.Pools {
		mine := func(a asset) bool { return a.Policy == t.PolicyID && a.Name == t.AssetName }
		if !(mine(p.A) || mine(p.B)) {
			continue
		}
		tvl += p.TVL
		if p.Volume <= 0 {
			continue
		}
		byType[p.Type] += p.Volume
		total += p.Volume
		other := p.B
		if mine(p.B) {
			other = p.A
		}
		if name, ok := dexNames[p.Type]; ok {
			byPair[name+" "+label(other)] += p.Volume
		}
	}
	return byType, byPair, total, tvl, nil
}

// label names the other side of a pool the way the app does: ADA, or the
// token's ticker.
func label(a asset) string {
	switch {
	case a.Policy == "":
		return "ADA"
	case a.Metadata.Ticker != "":
		return a.Metadata.Ticker
	}
	return a.Policy[:min(8, len(a.Policy))]
}

// printPairs shows one DEX's volume pair by pair, Minswap's and the app's,
// to find which pool is off when the DEX's total does not match.
func printPairs(dex string, minswap, app map[string]float64) {
	keys := map[string]bool{}
	for _, m := range []map[string]float64{minswap, app} {
		for k := range m {
			if strings.HasPrefix(k, dex+" ") {
				keys[k] = true
			}
		}
	}
	list := make([]string, 0, len(keys))
	for k := range keys {
		list = append(list, k)
	}
	sort.Slice(list, func(i, j int) bool { return minswap[list[i]] > minswap[list[j]] })
	for _, k := range list {
		fmt.Printf("      with %-14s Minswap ₳%-9s app ₳%-9s %s\n", strings.TrimPrefix(k, dex+" "), short(minswap[k]), short(app[k]), pct(app[k], minswap[k]))
	}
}

// printMethods shows how the app counted the Minswap V2 ADA pool's volume:
// orders split out by wallet, batches split by their orders' offers, or
// batches counted as the pool's net change (where a buy and a sell cancel).
// Much volume in "net" points at batches neither split could read.
// "skipped" is not in the app's volume: swaps in batches that also added or
// removed liquidity, which the app does not count yet.
func printMethods(t token) {
	for _, m := range []string{"wallet", "offers", "net"} {
		fmt.Printf("        ADA pool, by %-7s app ₳%-9s in %d batches\n", m, short(t.ByMethod[m]), t.Batches[m])
	}
	fmt.Printf("        ADA pool, NOT counted: ₳%s of swaps in %d batches that also added or removed liquidity\n",
		short(t.ByMethod["skipped"]), t.Batches["skipped"])
	fmt.Printf("        ADA pool, NOT counted: ₳%s swapped inside deposits and withdrawals (zaps) in %d batches\n",
		short(t.ByMethod["zapped"]), t.Batches["zapped"])
	fmt.Printf("        ADA pool, transactions never read: %d\n", len(t.MissingTxs))
	for _, h := range t.MissingTxs[:min(len(t.MissingTxs), 5)] {
		fmt.Printf("          https://cardanoscan.io/transaction/%s\n", h)
	}
}
