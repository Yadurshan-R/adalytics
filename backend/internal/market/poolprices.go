package market

import (
	"cmp"
	"math"
	"sort"

	"cardano-analytics/internal/minswap"
)

// priced are the DEXes whose pools give a token a price: constant product
// pools (price = reserve ratio) and Danogo's concentrated-liquidity pools
// (price from the band's virtual reserves, minswap.MarginalPrice). Stable
// pools and SundaeSwap V4 follow other curves and are left out.
var priced = map[string]bool{"Minswap V2": true, "Minswap V1": true, "SundaeSwap V3": true,
	"WingRiders V2": true, "VyFinance": true, "Danogo": true}

// PoolPrice is one of a token's ADA pools with what it prices the token at.
type PoolPrice struct {
	DEX   string  `json:"dex"`
	ADA   float64 `json:"ada"`   // the pool's ADA side
	Price float64 `json:"price"` // ADA per whole token, at the pool's marginal price
	UTxO  string  `json:"utxo"`
}

// poolPrices lists the token's ADA pools on the priced DEXes, as their
// latest state left them, deepest first. Call with t.mu held.
func (s *tokenState) poolPrices() []PoolPrice {
	var out []PoolPrice
	add := func(dex string, p minswap.Pool) {
		ada, tok := p.ReserveA, p.ReserveB // which side is ADA
		inverse := false
		switch {
		case p.AssetA.IsADA() && p.AssetB == s.token.Asset:
		case p.AssetB.IsADA() && p.AssetA == s.token.Asset:
			ada, tok, inverse = p.ReserveB, p.ReserveA, true
		default:
			return
		}
		raw, ok := p.MarginalPrice() // B in A's smallest units
		if !ok || tok.Sign() <= 0 {
			return
		}
		if inverse {
			raw = 1 / raw
		}
		out = append(out, PoolPrice{DEX: dex, ADA: scaled(ada, 6), UTxO: p.UTxO,
			Price: raw * math.Pow10(s.token.Decimals) / 1e6})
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
