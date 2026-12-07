// Command volumecheck compares each token's 24h volume in the app with
// Minswap's own market page, DEX by DEX, so you can see how close they are
// and which DEXes are still missing.
//
// Run it from the backend folder while the backend is running, once the
// first 24 hours are loaded ("First day" in the log):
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
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"time"

	"cardano-analytics/internal/config"
)

// dexNames maps Minswap's pool types to the DEX names the app uses. A type
// not listed here is a DEX the app does not read yet.
var dexNames = map[string]string{
	"MinswapV2": "Minswap V2", "Minswap": "Minswap V1", "MinswapStable": "Minswap Stable",
	"DanogoCLMMV1": "Danogo", "SundaeSwapV3": "SundaeSwap V3", "SundaeSwapStable": "SundaeSwap Stable",
	"SundaeSwapV4": "SundaeSwap V4", "WingRidersV2": "WingRiders V2", "WingRidersStableV2": "WingRiders Stable V2",
	"VyFinance": "VyFinance",
}

// token is one token in the app's /api/tokens: its 24h volume in total, by
// DEX and by DEX and pair.
type token struct {
	Rank         int                `json:"rank"`
	Ticker       string             `json:"ticker"`
	PolicyID     string             `json:"policy_id"`
	AssetName    string             `json:"asset_name"`
	Volume       float64            `json:"volume_24h_ada"`
	VolumeByDEX  map[string]float64 `json:"volume_24h_by_dex"`
	VolumeByPair map[string]float64 `json:"volume_24h_by_pair"` // "Danogo ADA": by DEX and other side
	TVL          float64            `json:"tvl_ada"`            // every pool of the token on every DEX
	TVLByDEX     map[string]float64 `json:"tvl_by_dex"`         // and split by DEX
	TVLByPair    map[string]float64 `json:"tvl_by_pair"`        // and by DEX and the pool's other side
}

// poolMetrics is Minswap's answer: every pool holding the token, with its
// DEX ("type"), its two assets and its 24h volume in ADA.
type poolMetrics struct {
	Pools []struct {
		Type   string  `json:"type"`
		Volume float64 `json:"volume_24h"`
		TVL    float64 `json:"liquidity_currency"` // the pool's value in ADA (both sides)
		A      asset   `json:"asset_a"`
		B      asset   `json:"asset_b"`
	} `json:"pool_metrics"`
}

// asset is one side of a pool in Minswap's answer.
type asset struct {
	Policy   string `json:"currency_symbol"`
	Name     string `json:"token_name"`
	Metadata struct {
		Ticker string `json:"ticker"`
	} `json:"metadata"`
}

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
		Tokens []token `json:"tokens"`
	}
	if err := call("GET", cmpOr(os.Getenv("APP_URL"), "http://localhost:"+cfg.Port)+"/api/tokens", nil, &list); err != nil {
		fail(fmt.Errorf("is the backend running? %w", err))
	}
	sort.Slice(list.Tokens, func(i, j int) bool { return list.Tokens[i].Rank < list.Tokens[j].Rank })
	if len(list.Tokens) > top {
		list.Tokens = list.Tokens[:top]
	}

	within := 0
	for _, t := range list.Tokens {
		byType, byPair, total, tvl, err := minswapVolume(t)
		if err != nil {
			fmt.Printf("== %s: Minswap API failed: %v\n\n", t.Ticker, err)
			continue
		}
		fmt.Printf("== %-8s app ₳%s, Minswap ₳%s: %s\n", t.Ticker, short(t.Volume), short(total), pct(t.Volume, total))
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
