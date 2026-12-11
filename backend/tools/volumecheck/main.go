// Command volumecheck compares each token's 24h volume in the app with
// Minswap's own market page, DEX by DEX, so you can see how close they are
// and which DEXes are still missing.
//
// Run it from the backend folder while the backend is running, once the
// first 24 hours are loaded (it says so and stops if they are not yet):
//
//	go run ./tools/volumecheck        # the app's top 10 tokens
//	go run ./tools/volumecheck 20     # the top 20
//
// Minswap's market page adds up a token's pools on every DEX. Its public
// API (POST /v1/pools/metrics, docs.minswap.org/developer/minswap-apis)
// lists those pools with each one's 24h volume in ADA and its DEX ("type").
// The app reports its own 24h volume per DEX in /api/tokens
// (volume_24h_by_dex). The two are taken a few seconds apart, so small
// differences on fast-moving tokens are normal.
package main

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"time"

	"cardano-analytics/internal/config"
	"cardano-analytics/internal/koios"
)

// dexNames maps Minswap's pool types to the DEX names the app uses. A type
// not listed here is a DEX the app does not read yet.
var dexNames = map[string]string{
	"MinswapV2": "Minswap V2", "Minswap": "Minswap V1", "MinswapStable": "Minswap Stable",
	"DanogoCLMMV1": "Danogo", "SundaeSwapV3": "SundaeSwap V3", "SundaeSwapStable": "SundaeSwap Stable",
	"SundaeSwapV4": "SundaeSwap V4", "WingRidersV2": "WingRiders V2", "WingRidersStableV2": "WingRiders Stable V2",
	"VyFinance": "VyFinance",
}

// main compares each of the app's top tokens with Minswap and prints the
// difference DEX by DEX.
func main() {
	cfg, err := config.Load()
	if err != nil {
		fail(err)
	}
	top := 10
	if len(os.Args) > 1 {
		if top, err = strconv.Atoi(os.Args[1]); err != nil {
			fail(fmt.Errorf("the argument is how many tokens to check, e.g. 20"))
		}
	}
	var list struct {
		Tokens  []token `json:"tokens"`
		History struct {
			LoadedHours float64 `json:"loaded_hours"`
		} `json:"history"`
	}
	appURL = cmpOr(os.Getenv("APP_URL"), "http://localhost:"+cfg.Port)
	koiosClient = koios.New(cfg.KoiosBaseURL, cfg.KoiosToken) // to read the transactions of a window that is off (txs.go)
	if err := call("GET", appURL+"/api/tokens", nil, &list); err != nil {
		fail(fmt.Errorf("is the backend running? %w", err))
	}
	if h := list.History.LoadedHours; h < 24 { // the oldest hours are missing: the volume would read low
		fail(fmt.Errorf("the backend has loaded %.1f of the 24 hours so far; run this again once the site's 24 hours bar is gone", h))
	}
	sort.Slice(list.Tokens, func(i, j int) bool { return list.Tokens[i].Rank < list.Tokens[j].Rank })
	if len(list.Tokens) > top {
		list.Tokens = list.Tokens[:top]
	}

	within := 0
	for _, t := range list.Tokens {
		byType, byPair, total, tvl, adaPool, err := minswapVolume(t)
		if err != nil {
			fmt.Printf("== %s: Minswap API failed: %v\n\n", t.Ticker, err)
			continue
		}
		fmt.Printf("== %-8s app ₳%s, Minswap ₳%s: %s\n", t.Ticker, short(t.Volume), short(total), pct(t.Volume, total))
		printPrice(t) // price.go
		fmt.Printf("   %-20s Minswap ₳%-9s app ₳%-9s %s\n", "TVL", short(tvl), short(t.TVL), pct(t.TVL, tvl))
		if t.TVL < tvl*0.95 || t.TVL > tvl*1.05 {
			printTVL(t) // which DEX is off (tvl.go)
		}
		types := make([]string, 0, len(byType))
		for k := range byType {
			types = append(types, k)
		}
		sort.Slice(types, func(i, j int) bool { return byType[types[i]] > byType[types[j]] })
		for _, k := range types {
			if name, ok := dexNames[k]; ok {
				app := t.VolumeByDEX[name]
				fmt.Printf("   %-20s Minswap ₳%-9s app ₳%-9s %s\n", k, short(byType[k]), short(app), pct(app, byType[k]))
				if app < byType[k]*0.95 || app > byType[k]*1.05 {
					printPairs(name, byPair, t.VolumeByPair)
					if name == "Minswap V2" {
						printAudit(t, adaPool) // audit.go
					}
				}
			} else {
				fmt.Printf("   %-20s Minswap ₳%-9s not read yet (%.1f%% of the total)\n", k, short(byType[k]), byType[k]/total*100)
			}
		}
		if total > 0 && t.Volume >= total*0.95 && t.Volume <= total*1.05 {
			within++
		}
		fmt.Println()
		time.Sleep(300 * time.Millisecond) // be gentle with Minswap's API
	}
	fmt.Printf("%d of %d tokens are within 5%% of Minswap's 24h volume.\n", within, len(list.Tokens))
}
