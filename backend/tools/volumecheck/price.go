package main

import "fmt"

// assetMetrics is Minswap's /v1/assets/{id}/metrics: its price for a token
// in ADA and the change over 24 hours, in percent.
type assetMetrics struct {
	Price     float64 `json:"price"`
	Change24h float64 `json:"price_change_24h"`
}

// printPrice shows the token's price and 24h change next to Minswap's. When
// the price is more than 0.5% off, it lists the token's ADA pools with the
// price each gives (from the app's audit, deepest first), to see which pool
// Minswap's price follows.
func printPrice(t token) {
	var m assetMetrics
	if err := call("GET", minswapAPI+"/v1/assets/"+t.PolicyID+t.AssetName+"/metrics", nil, &m); err != nil {
		fmt.Printf("   Price: Minswap API failed: %v\n", err)
		return
	}
	fmt.Printf("   %-20s Minswap ₳%-9.5g app ₳%-9.5g %s   24h change: Minswap %+.2f%%, app %+.2f%%\n",
		"Price", m.Price, t.PriceADA, pct(t.PriceADA, m.Price), m.Change24h, t.Change24h)
	if m.Price <= 0 || (t.PriceADA > m.Price*0.995 && t.PriceADA < m.Price*1.005) {
		return
	}
	var a struct {
		Pools []struct {
			DEX    string  `json:"dex"`
			ADA    float64 `json:"ada"`
			Price  float64 `json:"price"`
			AtEdge bool    `json:"at_edge"`
		} `json:"pools"`
	}
	if err := call("GET", appURL+"/api/tokens/"+t.ID+"/audit", nil, &a); err != nil {
		fmt.Printf("      pools: %v\n", err)
		return
	}
	for _, p := range a.Pools[:min(len(a.Pools), 8)] {
		edge := ""
		if p.AtEdge {
			edge = "  (band at its edge: not the market price)"
		}
		fmt.Printf("      %-22s ADA side ₳%-9s price ₳%-9.5g %s of Minswap's%s\n", p.DEX, short(p.ADA), p.Price, pct(p.Price, m.Price), edge)
	}
}
