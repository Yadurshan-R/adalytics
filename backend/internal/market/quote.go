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
	Change1h     float64            `json:"change_1h"`
	Change24h    float64            `json:"change_24h"`
	Change7d     *float64           `json:"change_7d,omitempty"` // only once 7 days of history are loaded
	Volume24hADA float64            `json:"volume_24h_ada"`
	VolumeByDEX  map[string]float64 `json:"volume_24h_by_dex,omitempty"`  // the 24h volume split by DEX ("Minswap V2", "Danogo")
	VolumeByPair map[string]float64 `json:"volume_24h_by_pair,omitempty"` // and by DEX and other side ("Danogo ADA"), for volumecheck
	TVLADA       float64            `json:"tvl_ada"`                      // total value locked: every pool of the token on every DEX (tvl.go)
	TVLChange24h *float64           `json:"tvl_change_24h,omitempty"`     // its change over 24 hours, in percent; nil until known
	TVLByDEX     map[string]float64 `json:"tvl_by_dex,omitempty"`         // the TVL split by DEX, for volumecheck
	TVLByPair    map[string]float64 `json:"tvl_by_pair,omitempty"`        // and by DEX and other side ("Danogo USDC")
	// How the Minswap V2 ADA pool's 24h volume was counted: by "wallet" (each
	// order split out), by the orders' "offers" (both sides of a batch) or as
	// the pool's "net" change; and how many batches each. "skipped" is the
	// swaps in batches that also added or removed liquidity and "zapped" the
	// swaps inside deposits and withdrawals, neither counted (skipped.go).
	// For volumecheck.
	VolumeByMethod  map[string]float64 `json:"volume_24h_by_method,omitempty"`
	MissingTxs      []string           `json:"missing_txs_24h,omitempty"` // transactions on the ADA pool never read, for volumecheck
	BatchesByMethod map[string]int     `json:"batches_24h_by_method,omitempty"`
	TotalSupply     float64            `json:"total_supply,omitempty"` // whole tokens given out (issued)
	HasLogo         bool               `json:"has_logo"`
	Sparkline       []float64          `json:"sparkline"`              // prices over the last 24h (hourly), oldest first
	Sparkline7d     []float64          `json:"sparkline_7d,omitempty"` // prices over the last 7 days (every 2 hours), once loaded
	ReserveADA      float64            `json:"reserve_ada"`
	ReserveToken    float64            `json:"reserve_token"`
	Decimals        int                `json:"decimals"`
	PoolUTxO        string             `json:"pool_utxo,omitempty"`
	LastSwap        *time.Time         `json:"last_swap,omitempty"`
	UpdatedAt       *time.Time         `json:"updated_at,omitempty"`

	// The last 24 hours of trades (MinTradeADA and up).
	Trades24h     int      `json:"trades_24h"`
	Traders24h    int      `json:"traders_24h"` // different wallets that traded (wallets we could tell)
	Buys24h       int      `json:"buys_24h"`
	Sells24h      int      `json:"sells_24h"`
	BuyVol24hADA  float64  `json:"buy_volume_24h_ada"`
	SellVol24hADA float64  `json:"sell_volume_24h_ada"`
	Periods       []Period `json:"periods"` // 5m, 1h, 4h and 24h: change, volume, buys and sells

	// From the token registry and asset_info; empty if unknown.
	Fingerprint string     `json:"fingerprint,omitempty"`
	Created     *time.Time `json:"created,omitempty"`
	Description string     `json:"description,omitempty"`
	Website     string     `json:"website,omitempty"`
	PolicyState string     `json:"policy_state,omitempty"` // "locked", "open", "script" or "unknown" (policy.go)
}
