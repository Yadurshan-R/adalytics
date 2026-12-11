package market

import (
	"cmp"
	"math"
	"sort"

	"cardano-analytics/internal/minswap"
)

// priced are the DEXes whose pools can give a token its price: constant
// product pools (price = reserve ratio) and Danogo's concentrated-liquidity
// pools (price from the band's virtual reserves, minswap.MarginalPrice).
// Stable pools and SundaeSwap V4 follow other curves and are left out.
var priced = map[string]bool{"Minswap V2": true, "Minswap V1": true, "SundaeSwap V3": true,
	"WingRiders V2": true, "VyFinance": true, "Danogo": true}

// PoolPrice is one of a token's ADA pools with what it prices the token at.
type PoolPrice struct {
	DEX    string  `json:"dex"`
	ADA    float64 `json:"ada"`     // the pool's ADA side
	Price  float64 `json:"price"`   // ADA per whole token, at the pool's marginal price
	AtEdge bool    `json:"at_edge"` // a Danogo band run to its edge: its price is the band's limit
	UTxO   string  `json:"utxo"`
}

// adaPrice is pool p's ADA side and its price for the token in ADA per whole
// token; ok is false for a pool that is not the token against ADA or has an
// empty side.
func (s *tokenState) adaPrice(p minswap.Pool) (ada, price float64, ok bool) {
	raw, ok := p.MarginalPrice() // B in A's smallest units
	switch {
	case !ok:
		return 0, 0, false
	case p.AssetA.IsADA() && p.AssetB == s.token.Asset:
		return scaled(p.ReserveA, 6), raw * math.Pow10(s.token.Decimals) / 1e6, true
	case p.AssetB.IsADA() && p.AssetA == s.token.Asset:
		return scaled(p.ReserveB, 6), math.Pow10(s.token.Decimals) / raw / 1e6, true
	}
	return 0, 0, false
}

// poolPrices lists the token's ADA pools on the priced DEXes, as their
// latest state left them, deepest first. Call with t.mu held.
func (s *tokenState) poolPrices() []PoolPrice {
	var out []PoolPrice
	add := func(dex string, p minswap.Pool) {
		if ada, price, ok := s.adaPrice(p); ok {
			out = append(out, PoolPrice{DEX: dex, ADA: ada, Price: price, AtEdge: p.AtBandEdge(), UTxO: p.UTxO})
		}
	}
	if n := len(s.history); n > 0 {
		add("Minswap V2", s.history[n-1].pool)
	}
	for _, cp := range s.cross {
		if dex := cmp.Or(cp.dex, "Minswap V2"); priced[dex] && len(cp.history) > 0 {
			add(dex, cp.history[len(cp.history)-1].pool)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ADA > out[j].ADA })
	return out
}

// pricePool is the pool the token's price follows when it is not its
// Minswap V2 ADA pool: the deepest ADA pool on the priced DEXes (by ADA
// side) whose price is the market's (not a band at its edge). Minswap's own
// price follows it: for USDCx, a SundaeSwap V3 pool three times deeper than
// its Minswap V2 one. nil when the Minswap V2 pool is the deepest. Call with
// t.mu held.
func (s *tokenState) pricePool() *crossPool {
	if len(s.history) == 0 {
		return nil
	}
	best, deepest := (*crossPool)(nil), scaled(s.history[len(s.history)-1].pool.ReserveA, 6)
	for _, cp := range s.cross {
		if !priced[cmp.Or(cp.dex, "Minswap V2")] || len(cp.history) == 0 {
			continue
		}
		p := cp.history[len(cp.history)-1].pool
		if ada, _, ok := s.adaPrice(p); ok && ada > deepest && !p.AtBandEdge() {
			best, deepest = cp, ada
		}
	}
	return best
}

// repricePoints makes the chart follow the price pool cp: each point's price
// is cp's at that time, and each of cp's own states adds a point (with no
// volume), so its swaps move the line. Wicks come from Minswap V2 trades, so
// they are dropped. Call with t.mu held.
func (s *tokenState) repricePoints(cp *crossPool) {
	for i := range s.points {
		if st := stateAt(cp.history, s.points[i].Time); st != nil {
			if _, price, ok := s.adaPrice(st.pool); ok {
				s.points[i].Price, s.points[i].Low, s.points[i].High = price, 0, 0
			}
		}
	}
	for _, st := range cp.history {
		if _, price, ok := s.adaPrice(st.pool); ok {
			s.points = append(s.points, Point{Time: st.pool.LastSwap.Unix(), Price: price})
		}
	}
	sort.SliceStable(s.points, func(i, j int) bool { return s.points[i].Time < s.points[j].Time })
}
