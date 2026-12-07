// Package vyfi reads VyFinance pools. Every VyFinance pool has its own
// script, so there is no fixed list of them: like Indigo Iris and Charli3
// Dendrite, the pools are taken from VyFinance's own API, which gives each
// pool's address, its two tokens and its NFT.
package vyfi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"cardano-analytics/internal/koios"
)

// API lists every VyFinance pool (Iris VyFiAnalyzer, Dendrite vyfi.py).
const API = "https://api.vyfi.io/lp?networkId=1&v2=true"

// Pool is one VyFinance pool as the API describes it.
type Pool struct {
	Credential  string         // the pool script: the payment part of its address
	NFTPolicy   string         // the policy of the NFT the pool UTxO holds, its ID
	Assets      [2]koios.Asset // the two tokens, in the API's order (unitsPair)
	FeesSwapped bool           // the datum's fees are for the tokens the other way round
}

// listed is one entry of the API's answer; json is itself JSON, as text.
type listed struct {
	UnitsPair string `json:"unitsPair"`
	Address   string `json:"poolValidatorUtxoAddress"`
	JSON      string `json:"json"`
	IsLive    bool   `json:"isLive"`
}

// details is the part of an entry's json read here.
type details struct {
	MainNFT struct {
		CurrencySymbol string `json:"currencySymbol"`
	} `json:"mainNFT"`
	AAsset struct {
		CurrencySymbol string `json:"currencySymbol"`
	} `json:"aAsset"`
}

// Fetch asks VyFinance's API for its pools and keeps the live ones it can read.
func Fetch(ctx context.Context, client *http.Client) ([]Pool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, API, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("VyFinance API: HTTP %d", resp.StatusCode)
	}
	var list []listed
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, fmt.Errorf("VyFinance API: %w", err)
	}
	var out []Pool
	for _, l := range list {
		if p, ok := read(l); ok && l.IsLive {
			out = append(out, p)
		}
	}
	return out, nil
}

// read turns one API entry into a Pool. ok is false when a part is missing.
func read(l listed) (Pool, bool) {
	var d details
	units := strings.Split(l.UnitsPair, "/")
	if len(units) != 2 || json.Unmarshal([]byte(l.JSON), &d) != nil || d.MainNFT.CurrencySymbol == "" {
		return Pool{}, false
	}
	cred, err := paymentCredential(l.Address)
	if err != nil {
		return Pool{}, false
	}
	p := Pool{Credential: cred, NFTPolicy: d.MainNFT.CurrencySymbol, Assets: [2]koios.Asset{unit(units[0]), unit(units[1])}}
	// The datum's fees follow VyFinance's own a/b order, which may differ from unitsPair's.
	p.FeesSwapped = d.AAsset.CurrencySymbol != p.Assets[0].PolicyID && d.AAsset.CurrencySymbol == p.Assets[1].PolicyID
	return p, true
}

// unit reads a token written as "lovelace" or policy ID + hex name.
func unit(s string) koios.Asset {
	s = strings.ReplaceAll(s, ".", "")
	if s == "lovelace" || len(s) < 56 {
		return koios.Asset{}
	}
	return koios.Asset{PolicyID: s[:56], AssetName: s[56:]}
}
