package market

import (
	"math"
	"math/big"
	"testing"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// TestPoolPrices: SNEK (0 decimals) in its Minswap V2 pool of ₳1,000 and
// 2,000 SNEK (₳0.5) and a Minswap V1 pool of ₳3,000 and 5,000 SNEK, written
// SNEK first (₳0.6), listed deepest first; a Minswap Stable pool is not a
// price source and is left out.
func TestPoolPrices(t *testing.T) {
	pool := func(a, b koios.Asset, ra, rb int64) minswap.Pool {
		return minswap.Pool{AssetA: a, AssetB: b, ReserveA: big.NewInt(ra), ReserveB: big.NewInt(rb)}
	}
	ada := koios.Asset{}
	s := &tokenState{token: Token{Asset: snekAsset},
		history: []poolState{{pool: pool(ada, snekAsset, 1_000_000_000, 2000)}},
		cross: []*crossPool{
			{dex: "Minswap V1", history: []poolState{{pool: pool(snekAsset, ada, 5000, 3_000_000_000)}}},
			{dex: "Minswap Stable", history: []poolState{{pool: pool(ada, snekAsset, 9_000_000_000, 1)}}},
		}}
	got := s.poolPrices()
	if len(got) != 2 || got[0].DEX != "Minswap V1" || got[0].ADA != 3000 || math.Abs(got[0].Price-0.6) > 1e-12 ||
		got[1].DEX != "Minswap V2" || math.Abs(got[1].Price-0.5) > 1e-12 {
		t.Errorf("pools %+v, want Minswap V1 ₳3,000 at ₳0.6, then Minswap V2 at ₳0.5", got)
	}
}
