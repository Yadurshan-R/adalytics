package main

import (
	"fmt"
	"sort"
)

// printTVL shows a token's TVL DEX by DEX, Minswap's (liquidity_currency of
// every pool holding the token) next to the app's (tvl_by_dex), to find the
// DEX whose pools are missing or off when the total does not match.
func printTVL(t token) {
	var m poolMetrics
	body := map[string]any{"term": t.PolicyID, "limit": 100, "currency": "ada"}
	if err := call("POST", minswapAPI+"/v1/pools/metrics", body, &m); err != nil {
		fmt.Printf("      TVL by DEX: Minswap API failed: %v\n", err)
		return
	}
	byDEX := map[string]float64{} // Minswap's TVL, under the app's DEX name (or Minswap's type if not read)
	for _, p := range m.Pools {
		mine := func(a asset) bool { return a.Policy == t.PolicyID && a.Name == t.AssetName }
		if !mine(p.A) && !mine(p.B) {
			continue
		}
		name, ok := dexNames[p.Type]
		if !ok {
			name = p.Type + " (not read)"
		}
		byDEX[name] += p.TVL
	}
	names := make([]string, 0, len(byDEX))
	for k := range byDEX {
		names = append(names, k)
	}
	for k := range t.TVLByDEX {
		if _, ok := byDEX[k]; !ok {
			names = append(names, k)
		}
	}
	sort.Slice(names, func(i, j int) bool { return byDEX[names[i]] > byDEX[names[j]] })
	for _, k := range names {
		fmt.Printf("      TVL %-22s Minswap ₳%-9s app ₳%-9s %s\n", k, short(byDEX[k]), short(t.TVLByDEX[k]), pct(t.TVLByDEX[k], byDEX[k]))
	}
}
