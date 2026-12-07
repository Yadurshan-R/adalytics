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
	total, byDEX, byPair, change := s.tvlNow(now, noUSD)
	// Minswap V2: 2 × 1,000 + (50 + 50); Danogo: 300 + 600 × 0.5.
	if total != 2700 || byDEX["Minswap V2"] != 2100 || byDEX["Danogo"] != 600 {
		t.Errorf("TVL %v by DEX %v, want 2700 (Minswap V2 2100, Danogo 600)", total, byDEX)
	}
	if byPair["Minswap V2 ADA"] != 2000 || byPair["Danogo ADA"] != 600 || byPair["Minswap V2 ff"] != 100 {
		t.Errorf("TVL by pair %v", byPair)
	}
	// 24 hours ago: 2 × 900 = 1,800, so +50%.
	if change == nil || math.Abs(*change-50) > 1e-9 {
		t.Errorf("24h change %v, want +50%%", change)
	}
	// A pool whose first known transaction is recent counts 24 hours ago as
	// that transaction found it (₳200 and 400 tokens: 400), not as missing.
	before := poolAt(200_000000, 400, time.Time{}).pool
	s.cross[0].history[0].before = &before
	if _, _, _, change = s.tvlNow(now, noUSD); change == nil || math.Abs(*change-(2700.0/2200-1)*100) > 1e-9 {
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
	if _, _, _, change = s.tvlNow(now, usd); change == nil || math.Abs(*change-(2700.0/2200*1.1-1)*100) > 1e-9 {
		t.Errorf("24h change in dollars %v, want %v%%", change, (2700.0/2200*1.1-1)*100)
	}
	if empty, _, _ := (&tokenState{}).tvlAt(now.Unix()); empty != 0 {
		t.Error("a token without pools has a TVL")
	}
}

// TestPoolValueAtItsOwnRate: in a pool of SNEK (₳0.5, 0 decimals) and a
// token the app has no price for, its last swap took 10 SNEK in for 5 of the
// other token out, so one of those is worth 2 SNEK, ₳1. The pool (110 SNEK,
// 45 of it) is worth ₳55 + ₳45, not twice the SNEK side (₳110).
func TestPoolValueAtItsOwnRate(t *testing.T) {
	at := testNow.Unix()
	s := &tokenState{token: Token{Asset: snekAsset}, points: []Point{{Time: at - 3600, Price: 0.5}}}
	cp := &crossPool{asset: [2]koios.Asset{snekAsset, {PolicyID: "ff"}}, side: [2]*tokenState{s, nil}}
	before := poolAt(100, 50, testNow.Add(-2*time.Hour)).pool
	before.Liquidity = big.NewInt(7)
	after := poolAt(110, 45, testNow.Add(-time.Hour))
	after.pool.Liquidity, after.before = big.NewInt(7), &before
	cp.history = []poolState{after}
	if v := poolValue(cp, &cp.history[0], at); math.Abs(v[0]-55) > 1e-9 || math.Abs(v[1]-45) > 1e-9 {
		t.Errorf("sides %v, want [55 45]", v)
	}
}
