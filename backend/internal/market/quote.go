package market

import "time"

// Quote is what the API returns for one token.
type Quote struct {
	Rank         int                `json:"rank"`
	ID           string             `json:"id"` // unique, used in page addresses and API paths
	Ticker       string             `json:"ticker"`
	Name         string             `json:"name"`
	PolicyID     string             `json:"policy_id"`
	AssetName    string             `json:"asset_name"`
	Status       string             `json:"status"` // "loading", "live" or "error"
	Error        string             `json:"error,omitempty"`
	PriceADA     float64            `json:"price_ada"`
	PriceUSD     float64            `json:"price_usd,omitempty"` // via the USDM pool; 0 if unknown
	Change24h    float64            `json:"change_24h"`
	Volume24hADA float64            `json:"volume_24h_ada"`
	VolumeByDEX  map[string]float64 `json:"volume_24h_by_dex,omitempty"`  // the 24h volume split by DEX ("Minswap V2", "Danogo")
	VolumeByPair map[string]float64 `json:"volume_24h_by_pair,omitempty"` // and by DEX and other side ("Danogo ADA"), for volumecheck
	TVLADA       float64            `json:"tvl_ada"`                      // total value locked: every pool of the token on every DEX (tvl.go)
	TVLChange24h *float64           `json:"tvl_change_24h,omitempty"`     // its change over 24 hours, in percent; nil until known
	TVLByDEX     map[string]float64 `json:"tvl_by_dex,omitempty"`         // the TVL split by DEX, for volumecheck
	TVLByPair    map[string]float64 `json:"tvl_by_pair,omitempty"`        // and by DEX and other side ("Danogo USDC")
	TotalSupply  float64            `json:"total_supply,omitempty"`       // whole tokens given out (issued)
	HasLogo      bool               `json:"has_logo"`
	ReserveADA   float64            `json:"reserve_ada"`
	ReserveToken float64            `json:"reserve_token"`
	Decimals     int                `json:"decimals"`
	LastSwap     *time.Time         `json:"last_swap,omitempty"`

	Periods []Period `json:"periods"` // 5m, 1h, 4h and 24h: change, volume, buys and sells

	// From the token registry and asset_info; empty if unknown.
	Fingerprint string     `json:"fingerprint,omitempty"`
	Created     *time.Time `json:"created,omitempty"`
	Description string     `json:"description,omitempty"`
	Website     string     `json:"website,omitempty"`
}
