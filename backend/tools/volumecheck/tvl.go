package main

import (
	"fmt"
	"sort"
)

// minRow is the smallest pool shown in the TVL breakdown (₳): smaller ones,
// often empty, only add noise.
const minRow = 100

// printTVL shows a token's TVL DEX by DEX, Minswap's (liquidity_currency of
// every pool holding the token) next to the app's (tvl_by_dex), and under a
// DEX that is more than 5% off, the same pool by pool (DEX and the pool's
// other side, as tvl_by_pair names them), to find the pools that are off.
func printTVL(t token) {
	var m poolMetrics
	body := map[string]any{"term": t.PolicyID, "limit": 100, "currency": "ada"}
	if err := call("POST", minswapAPI+"/v1/pools/metrics", body, &m); err != nil {
		fmt.Printf("      TVL by DEX: Minswap API failed: %v\n", err)
		return
	}
	byDEX, byPair := map[string]float64{}, map[string]float64{} // Minswap's, under the app's names
	for _, p := range m.Pools {
		mine := func(a asset) bool { return a.Policy == t.PolicyID && a.Name == t.AssetName }
		other := p.B
		switch {
		case mine(p.B):
			other = p.A
		case !mine(p.A):
			continue
		}
		name, ok := dexNames[p.Type]
		if !ok {
			name = p.Type + " (not read)"
		}
		byDEX[name] += p.TVL
		byPair[name+" "+sideName(other)] += p.TVL
	}
	for _, dex := range keys(byDEX, t.TVLByDEX) {
		app := t.TVLByDEX[dex]
		fmt.Printf("      TVL %-22s Minswap ₳%-9s app ₳%-9s %s\n", dex, short(byDEX[dex]), short(app), pct(app, byDEX[dex]))
		if off := app / byDEX[dex]; off > 0.95 && off < 1.05 {
			continue
		}
		for _, k := range keys(byPair, t.TVLByPair) {
			if len(k) > len(dex) && k[:len(dex)+1] == dex+" " && max(byPair[k], t.TVLByPair[k]) >= minRow {
				fmt.Printf("        %-26s Minswap ₳%-9s app ₳%-9s %s\n", k[len(dex)+1:], short(byPair[k]), short(t.TVLByPair[k]), pct(t.TVLByPair[k], byPair[k]))
			}
		}
	}
}

// sideName names a pool side the way the app's tvl_by_pair does: "ADA", the
// ticker, or else the start of the policy ID.
func sideName(a asset) string {
	switch {
	case a.Policy == "":
		return "ADA"
	case a.Metadata.Ticker != "":
		return a.Metadata.Ticker
	}
	return a.Policy[:min(8, len(a.Policy))]
}

// keys lists the keys of both maps once each, largest in Minswap's first.
func keys(minswap, app map[string]float64) []string {
	out := make([]string, 0, len(minswap)+len(app))
	for k := range minswap {
		out = append(out, k)
	}
	for k := range app {
		if _, ok := minswap[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return minswap[out[i]]+app[out[i]]/1e3 > minswap[out[j]]+app[out[j]]/1e3
	})
	return out
}
