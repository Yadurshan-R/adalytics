package market

import (
	"math"
	"math/big"
	"testing"
	"time"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// noUSD is a dollar price that is not known: the TVL change is then in ADA.
func noUSD(int64) float64 { return 0 }

// poolAt is a pool state with reserves a and b (smallest units) at time at.
func poolAt(a, b int64, at time.Time) poolState {
	return poolState{pool: minswap.Pool{ReserveA: big.NewInt(a), ReserveB: big.NewInt(b), LastSwap: at}}
}

// TestTVL: a token at ₳0.5 (0 decimals) with its Minswap V2 ADA pool
// (₳1,000 a side), a Danogo ADA pool (₳300 and 600 tokens) and a Minswap pool
// against a token the app does not follow (100 tokens, the other side taken as
// equal). 24 hours ago only the Minswap V2 pool existed, with ₳900 a side.
func TestTVL(t *testing.T) {
	now := testNow
	day := now.Add(-25 * time.Hour)
	s := &tokenState{token: Token{Asset: snekAsset}, points: []Point{{Time: day.Unix(), Price: 0.5}}}
	s.history = []poolState{poolAt(900_000000, 1800, day), poolAt(1000_000000, 2000, now.Add(-time.Hour))}
	s.cross = []*crossPool{
		{dex: "Danogo", asset: [2]koios.Asset{{}, snekAsset}, side: [2]*tokenState{nil, s},
			history: []poolState{poolAt(300_000000, 600, now.Add(-2*time.Hour))}},
		{asset: [2]koios.Asset{snekAsset, {PolicyID: "ff"}}, side: [2]*tokenState{s, nil},
			history: []poolState{poolAt(100, 5, now.Add(-3*time.Hour))}},
	}
	total, byDEX, change := s.tvlNow(now, noUSD)
	// Minswap V2: 2 × 1,000 + (50 + 50); Danogo: 300 + 600 × 0.5.
	if total != 2700 || byDEX["Minswap V2"] != 2100 || byDEX["Danogo"] != 600 {
		t.Errorf("TVL %v by DEX %v, want 2700 (Minswap V2 2100, Danogo 600)", total, byDEX)
	}
	// 24 hours ago: 2 × 900 = 1,800, so +50%.
	if change == nil || math.Abs(*change-50) > 1e-9 {
		t.Errorf("24h change %v, want +50%%", change)
	}
	// A pool whose first known transaction is recent counts 24 hours ago as
	// that transaction found it (₳200 and 400 tokens: 400), not as missing.
	before := poolAt(200_000000, 400, time.Time{}).pool
	s.cross[0].history[0].before = &before
	if _, _, change = s.tvlNow(now, noUSD); change == nil || math.Abs(*change-(2700.0/2200-1)*100) > 1e-9 {
		t.Errorf("24h change %v, want %v%%", change, (2700.0/2200-1)*100)
	}
	// In dollars: ADA went from $0.40 to $0.44 (+10%), so the TVL rose
	// 2700/2200 × 1.1 in dollars.
	usd := func(at int64) float64 {
		if at < now.Add(-12*time.Hour).Unix() {
			return 0.40
		}
		return 0.44
	}
	if _, _, change = s.tvlNow(now, usd); change == nil || math.Abs(*change-(2700.0/2200*1.1-1)*100) > 1e-9 {
		t.Errorf("24h change in dollars %v, want %v%%", change, (2700.0/2200*1.1-1)*100)
	}
	if empty, _ := (&tokenState{}).tvlAt(now.Unix()); empty != 0 {
		t.Error("a token without pools has a TVL")
	}
}
