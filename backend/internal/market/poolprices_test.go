package market

import (
	"math"
	"math/big"
	"testing"
	"time"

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

// TestPricePool: SNEK's Minswap V2 pool holds ₳1,000 (₳0.5). A SundaeSwap V3
// pool holds ₳3,000 and went from ₳0.55 (2 hours ago) to ₳0.6 (1 hour ago);
// a deeper Danogo band has run to its edge and is not the market. The price
// follows SundaeSwap V3: a Minswap point 90 minutes ago reads ₳0.55 without
// wicks, and SundaeSwap's two swaps add points.
func TestPricePool(t *testing.T) {
	ada := koios.Asset{}
	pool := func(ra, rb int64, at time.Time) minswap.Pool {
		return minswap.Pool{AssetA: ada, AssetB: snekAsset, ReserveA: big.NewInt(ra), ReserveB: big.NewInt(rb), LastSwap: at}
	}
	one, two := big.NewInt(1), big.NewInt(2)
	edge := pool(9_000_000_000, 1, testNow)
	edge.Band = &minswap.Band{LowerNum: one, LowerDen: one, UpperNum: two, UpperDen: one}
	sundae := &crossPool{dex: "SundaeSwap V3", history: []poolState{
		{pool: pool(2_750_000_000, 5000, testNow.Add(-2*time.Hour))},
		{pool: pool(3_000_000_000, 5000, testNow.Add(-time.Hour))},
	}}
	s := &tokenState{token: Token{Asset: snekAsset},
		history: []poolState{{pool: pool(1_000_000_000, 2000, testNow.Add(-3*time.Hour))}},
		cross:   []*crossPool{{dex: "Danogo", history: []poolState{{pool: edge}}}, sundae},
		points:  []Point{{Time: testNow.Add(-90 * time.Minute).Unix(), Price: 0.5, Low: 0.49, High: 0.51, VolumeADA: 10}}}
	if got := s.pricePool(); got != sundae {
		t.Fatalf("price pool %+v, want the SundaeSwap V3 pool", got)
	}
	s.repricePoints(sundae)
	if len(s.points) != 3 || math.Abs(s.points[1].Price-0.55) > 1e-12 || s.points[1].Low != 0 || s.points[1].VolumeADA != 10 ||
		math.Abs(s.points[2].Price-0.6) > 1e-12 {
		t.Errorf("points %+v, want ₳0.55 (2h ago), ₳0.55 with the volume and no wicks (90m), ₳0.6 (1h)", s.points)
	}
}
