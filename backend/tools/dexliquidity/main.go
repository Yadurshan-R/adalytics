// Command dexliquidity shows how much of each token's ADA liquidity sits
// outside the Minswap V2 pool, and what a liquidity-weighted price over every
// DEX would be next to the app's current (Minswap V2 only) price.
//
// Run it from the backend folder while the backend is running:
//
//	go run ./tools/dexliquidity        # the app's top 10 tokens
//	go run ./tools/dexliquidity 20     # the top 20
//
// Minswap V2 comes from the app itself (/api/tokens has the reserves it read
// from the pool datum), because Koios is too slow to list that whole script.
// SundaeSwap V3 keeps its protocol fees in the pool's ADA, so they are taken
// out using the protocol_fees field of the pool datum.
//
// A pool whose price is more than 5% away from the Minswap V2 price is shown
// but left out of the totals: those are abandoned pools that no one keeps in
// line with the market, or pools whose UTxO value is not a plain reserve.
//
// For every DEX pool script below it asks Koios (credential_utxos) for all
// UTxOs at that script and keeps the ones that hold the token and at least
// 1,000 ADA (a token/ADA pool). The numbers are approximate: ADA and tokens
// are read from the UTxO value, and some DEXes keep a few ADA of fees or
// minimum ADA inside the pool. Results are also saved to dex_liquidity.csv.
package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"time"

	"cardano-analytics/internal/config"
)

const (
	minADA    = 1_000 // smaller UTxOs are not token/ADA pools worth counting
	pageSize  = 250   // UTxOs per request: bigger answers get cut off by Koios
	maxPages  = 160   // 40,000 UTxOs per script at most
	maxGapPct = 5.0   // pools further than this from Minswap V2 are left out
)

// dexScripts are the payment credentials (script hashes) of each DEX's pool
// contract. Sources: Charli3 Dendrite and Indigo Iris (open-source multi-DEX
// indexers), and Minswap's minswap-dex-v2 README for Minswap V2.
//
// A DEX with a pool token is read the way Charli3 Dendrite selects its pools:
// by the token every pool of that DEX holds (Koios asset_utxos), which is far
// lighter than listing every UTxO at the script.
var dexScripts = []struct {
	name      string
	creds     []string
	poolToken [2]string // policy ID and asset name every pool holds; read instead of creds
}{
	{"Minswap V1", nil, [2]string{"13aa2accf2e1561723aa26871e071fdf32c867cff7e7d50ad470d62f", "4d494e53574150"}},
	{sundaeV3, []string{"e0302560ced2fdcbfcb2602697df970cd0d6a38f94b32703f51c312b"}, [2]string{}},
	{"SundaeSwap V1", []string{"4020e7fc2de75a0729c3cc3af715b34d98381e0cdbcfa99c950bc3ac"}, [2]string{}},
	{"SundaeSwap V4", []string{"21c9b7b965646069f9becebf8b4c3cedaf84c19b109eaa5980a14a26"}, [2]string{}},
	{"WingRiders V2", []string{"af97793b8702f381976cec83e303e9ce17781458c73c4bb16fe02b83"}, [2]string{}},
	{"WingRiders V1", []string{"e6c90a5923713af5786963dee0fdffd830ca7e0c86a041d9e5833e91"}, [2]string{}},
	{"Splash", []string{
		"f002facfd69d51b63e7046c6d40349b0b17c8dd775ee415c66af3ccc",
		"9dee0659686c3ab807895c929e3284c11222affd710b09be690f924d",
		"680f52841c06f32cecdcdeff2c20ce6b70c2a5249b94d1a2b4eff294",
		"cb684a69e78907a9796b21fc150a758af5f2805e5ed5d5a8ce9f76f1",
	}, [2]string{}},
	{"Spectrum", []string{
		"e628bfd68c07a7a38fcd7d8df650812a9dfdbee54b1ed4c25c87ffbf",
		"6b9c456aa650cb808a9ab54326e039d5235ed69f069c9664a8fe5b69",
	}, [2]string{}},
	{"CSWAP", []string{"ed97e0a1394724bb7cb94f20acf627abc253694c92b88bf8fb4b7f6f"}, [2]string{}},
	{"MuesliSwap", []string{
		"7045237d1eb0199c84dffe58fe6df7dc5d255eb4d418e4146d5721f8",
		"e8baad9288dc9abdc099b46f2ac006b1a82c7df4996e067f00c04e8d",
		"db21c4e1c2cad0e5cc67adaf1b97ad0c195125b90508e0258964fc43",
	}, [2]string{}},
}

const sundaeV3 = "SundaeSwap V3"

type token struct {
	Rank         int     `json:"rank"`
	Ticker       string  `json:"ticker"`
	PolicyID     string  `json:"policy_id"`
	AssetName    string  `json:"asset_name"`
	Decimals     int     `json:"decimals"`
	PriceADA     float64 `json:"price_ada"`
	ReserveADA   float64 `json:"reserve_ada"`
	ReserveToken float64 `json:"reserve_token"`
}

type utxo struct {
	Value     string `json:"value"`
	AssetList []struct {
		PolicyID  string `json:"policy_id"`
		AssetName string `json:"asset_name"`
		Quantity  string `json:"quantity"`
	} `json:"asset_list"`
	InlineDatum *struct {
		Value struct {
			Fields []struct {
				Int *json.Number `json:"int"`
			} `json:"fields"`
		} `json:"value"`
	} `json:"inline_datum"`
}

// sundaeProtocolFees is field 7 (protocol_fees) of a SundaeSwap V3 pool datum,
// in lovelace: ADA the pool holds that is not part of its reserve.
func sundaeProtocolFees(u utxo) float64 {
	if u.InlineDatum == nil || len(u.InlineDatum.Value.Fields) < 8 || u.InlineDatum.Value.Fields[7].Int == nil {
		return 0
	}
	v, _ := u.InlineDatum.Value.Fields[7].Int.Float64()
	return v
}

type pool struct {
	dex      string
	ada, tok float64
}

var (
	cfg      config.Config
	requests int
	client   = &http.Client{Timeout: 5 * time.Minute}
)

func main() {
	var err error
	if cfg, err = config.Load(); err != nil {
		fail(err)
	}
	top := 10
	if len(os.Args) > 1 {
		if top, err = strconv.Atoi(os.Args[1]); err != nil {
			fail(fmt.Errorf("the argument is how many tokens to check, e.g. 20"))
		}
	}
	appURL := getenv("APP_URL", "http://localhost:"+cfg.Port)

	var list struct {
		Tokens []token `json:"tokens"`
	}
	if err := call("GET", appURL+"/api/tokens", nil, &list); err != nil {
		fail(fmt.Errorf("is the backend running? %w", err))
	}
	sort.Slice(list.Tokens, func(i, j int) bool { return list.Tokens[i].Rank < list.Tokens[j].Rank })
	if len(list.Tokens) > top {
		list.Tokens = list.Tokens[:top]
	}
	want := map[string]token{}
	pools := map[string][]pool{}
	for _, t := range list.Tokens {
		unit := t.PolicyID + t.AssetName
		want[unit] = t
		if t.ReserveADA > 0 && t.ReserveToken > 0 {
			pools[unit] = append(pools[unit], pool{"Minswap V2", t.ReserveADA, t.ReserveToken})
		}
	}
	fmt.Printf("read %-14s %6d pools (from the app)\n", "Minswap V2", len(pools))

	failed := map[string]bool{}
	for _, d := range dexScripts {
		n, capped := 0, false
		sources := d.creds
		if d.poolToken[0] != "" {
			sources = []string{"pool token"}
		}
		for _, cred := range sources {
			var utxos []utxo
			var cut bool
			var err error
			if d.poolToken[0] != "" {
				utxos, cut, err = page("asset_utxos", map[string]any{"_asset_list": [][2]string{d.poolToken}, "_extended": true}, false)
			} else {
				utxos, cut, err = poolUTxOs(cred, d.name == sundaeV3)
			}
			if err != nil {
				fmt.Printf("read %-14s FAILED, this DEX is missing from the results: %v\n", d.name, err)
				failed[d.name] = true
				continue
			}
			n += len(utxos)
			capped = capped || cut
			for _, u := range utxos {
				lovelace, _ := strconv.ParseFloat(u.Value, 64)
				if d.name == sundaeV3 {
					lovelace -= sundaeProtocolFees(u)
				}
				ada := lovelace / 1e6
				if ada < minADA {
					continue
				}
				for _, a := range u.AssetList {
					unit := a.PolicyID + a.AssetName
					t, ok := want[unit]
					if !ok {
						continue
					}
					q, _ := strconv.ParseFloat(a.Quantity, 64)
					if tok := q / math.Pow10(t.Decimals); tok > 0 {
						pools[unit] = append(pools[unit], pool{d.name, ada, tok})
					}
				}
			}
		}
		note := ""
		if capped {
			note = "  (stopped at the page limit)"
		}
		fmt.Printf("read %-14s %6d UTxOs%s\n", d.name, n, note)
	}

	var rows [][]string
	fmt.Println()
	for _, t := range list.Tokens {
		found := pools[t.PolicyID+t.AssetName]
		sort.Slice(found, func(i, j int) bool { return found[i].ada > found[j].ada })
		ref := t.PriceADA
		for _, p := range found {
			if p.dex == "Minswap V2" {
				ref = p.ada / p.tok // the biggest Minswap V2 pool (found is sorted by size)
				break
			}
		}
		total, inV2 := 0.0, 0.0
		for _, p := range found {
			if math.Abs(gap(p.ada/p.tok, ref)) <= maxGapPct {
				total += p.ada
				if p.dex == "Minswap V2" {
					inV2 += p.ada
				}
			}
		}
		fmt.Printf("== %s  (app price %.6g ADA)\n", t.Ticker, t.PriceADA)
		weighted := 0.0
		for _, p := range found {
			price := p.ada / p.tok
			g := gap(price, ref)
			if math.Abs(g) > maxGapPct {
				fmt.Printf("   %-14s %14s ADA           price %.6g   %+6.2f%%  left out: more than 5%% off\n",
					p.dex, commas(p.ada), price, g)
				rows = append(rows, []string{t.Ticker, p.dex + " (left out)", fmt.Sprintf("%.0f", p.ada), "0",
					fmt.Sprintf("%.8g", price), fmt.Sprintf("%.2f", g)})
				continue
			}
			weighted += p.ada * price
			fmt.Printf("   %-14s %14s ADA  %5.1f%%   price %.6g   %+6.2f%% vs Minswap V2\n",
				p.dex, commas(p.ada), p.ada/total*100, price, g)
			rows = append(rows, []string{t.Ticker, p.dex, fmt.Sprintf("%.0f", p.ada),
				fmt.Sprintf("%.1f", p.ada/total*100), fmt.Sprintf("%.8g", price), fmt.Sprintf("%.2f", g)})
		}
		if total > 0 {
			weighted /= total
			fmt.Printf("   liquidity-weighted price %.6g  (%+.2f%% vs Minswap V2), %.1f%% of the ADA liquidity is outside Minswap V2\n\n",
				weighted, gap(weighted, ref), 100-inV2/total*100)
			rows = append(rows, []string{t.Ticker, "WEIGHTED", fmt.Sprintf("%.0f", total), "100",
				fmt.Sprintf("%.8g", weighted), fmt.Sprintf("%.2f", gap(weighted, ref))})
		} else {
			fmt.Println("   no pool with 1,000 ADA or more found")
		}
	}
	if len(failed) > 0 {
		var names []string
		for n := range failed {
			names = append(names, n)
		}
		sort.Strings(names)
		fmt.Printf("WARNING: could not read %v, so the numbers above are incomplete. Run it again.\n", names)
	}

	f, err := os.Create("dex_liquidity.csv")
	if err == nil {
		w := csv.NewWriter(f)
		w.Write([]string{"token", "dex", "ada", "share_pct", "price_ada", "gap_vs_minswap_v2_pct"})
		w.WriteAll(rows)
		f.Close()
	}
	fmt.Printf("Koios requests used: %d. Saved to dex_liquidity.csv\n", requests)
}

// poolUTxOs pages through every UTxO at one payment credential.
func poolUTxOs(cred string, datum bool) ([]utxo, bool, error) {
	return page("credential_utxos", map[string]any{"_payment_credentials": []string{cred}, "_extended": true}, datum)
}

// page reads every page of a Koios UTxO list endpoint.
func page(endpoint string, body map[string]any, datum bool) ([]utxo, bool, error) {
	var all []utxo
	for page := 0; page < maxPages; page++ {
		var rows []utxo
		// select keeps only the two fields used here: datums and scripts make the answer too big
		fields := "value,asset_list"
		if datum {
			fields += ",inline_datum"
		}
		url := fmt.Sprintf("%s/%s?select=%s&offset=%d&limit=%d",
			cfg.KoiosBaseURL, endpoint, fields, page*pageSize, pageSize)
		if err := call("POST", url, body, &rows); err != nil {
			return all, false, err
		}
		all = append(all, rows...)
		if len(rows) < pageSize {
			return all, false, nil
		}
		time.Sleep(150 * time.Millisecond) // stay well under 100 requests per 10 s
	}
	return all, true, nil
}

// call sends one request, retrying after 2, 5, 15 and 30 s when Koios is busy
// or the connection drops.
func call(method, url string, body, out any) error {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	koios := len(url) >= len(cfg.KoiosBaseURL) && url[:len(cfg.KoiosBaseURL)] == cfg.KoiosBaseURL
	for _, wait := range []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second, 0} {
		req, _ := http.NewRequest(method, url, bytes.NewReader(data))
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/json")
		if koios {
			requests++
			req.Header.Set("Authorization", "Bearer "+cfg.KoiosToken)
		}
		resp, err := client.Do(req)
		if err == nil && resp.StatusCode == http.StatusOK {
			defer resp.Body.Close()
			return json.NewDecoder(resp.Body).Decode(out)
		}
		if err == nil {
			resp.Body.Close()
			err = fmt.Errorf("HTTP %d", resp.StatusCode)
			if resp.StatusCode != 429 && resp.StatusCode < 500 {
				return err
			}
		}
		if wait == 0 {
			return err
		}
		time.Sleep(wait)
	}
	return nil
}

func gap(price, ref float64) float64 {
	if ref == 0 {
		return 0
	}
	return (price/ref - 1) * 100
}

func commas(v float64) string {
	s := strconv.FormatFloat(math.Round(v), 'f', 0, 64)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "dexliquidity:", err)
	os.Exit(1)
}
