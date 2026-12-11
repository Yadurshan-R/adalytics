package main

// token is one token in the app's /api/tokens: its 24h volume in total, by
// DEX and by DEX and pair.
type token struct {
	Rank         int                `json:"rank"`
	ID           string             `json:"id"` // the app's id in API paths
	Ticker       string             `json:"ticker"`
	PolicyID     string             `json:"policy_id"`
	AssetName    string             `json:"asset_name"`
	PriceADA     float64            `json:"price_ada"`
	Change24h    float64            `json:"change_24h"` // percent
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
		LP     asset   `json:"lp_asset"` // the pool's id: policy and name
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
