package market

import "math"

// poolValue is what each side of pool cp was worth in ADA at unix time at,
// as state st left it. ADA counts as itself and a followed token at its
// price then. A token the app has no price for (USDC, USDT… have no listed
// Minswap ADA pool) is valued at the pool's own exchange rate, from its last
// swap at or before at: if 1,000 USDCx last bought 1,000 USDC there, a USDC
// is worth a USDCx. This holds for every kind of pool (constant product,
// stable, concentrated liquidity), where "both sides are worth the same" holds
// only for constant product pools; that is the last resort, for a pool with
// no swap to go by. Call with t.mu held.
func poolValue(cp *crossPool, st *poolState, at int64) [2]float64 {
	var unit [2]float64 // ADA per smallest unit of each side; 0 if not known
	for i := range unit {
		switch {
		case cp.asset[i].IsADA():
			unit[i] = 1e-6
		case cp.side[i] != nil:
			unit[i] = priceAt(cp.side[i].points, at) / math.Pow10(cp.side[i].token.Decimals)
		}
	}
	if (unit[0] == 0) != (unit[1] == 0) {
		if r := lastRate(cp, at); r > 0 { // units of B per unit of A
			if unit[0] == 0 {
				unit[0] = unit[1] * r
			} else {
				unit[1] = unit[0] / r
			}
		}
	}
	v := [2]float64{scaled(st.pool.ReserveA, 0) * unit[0], scaled(st.pool.ReserveB, 0) * unit[1]}
	switch { // no price and no swap: as in a constant product pool
	case unit[0] == 0:
		v[0] = v[1]
	case unit[1] == 0:
		v[1] = v[0]
	} // a side priced but empty stays 0: a position out of its price range holds one token only
	return v
}

// lastRate is the pool's exchange rate at its last swap at or before unix
// time at: smallest units of asset B per smallest unit of asset A, from what
// went in and out in that transaction (crossLegs' rule: same LP supply, one
// reserve up and the other down). 0 if there was none.
func lastRate(cp *crossPool, at int64) float64 {
	for i := len(cp.history) - 1; i >= 0; i-- {
		st := cp.history[i]
		if st.before == nil || st.pool.LastSwap.Unix() > at || st.pool.Liquidity.Cmp(st.before.Liquidity) != 0 {
			continue
		}
		da := scaled(st.pool.ReserveA, 0) - scaled(st.before.ReserveA, 0)
		db := scaled(st.pool.ReserveB, 0) - scaled(st.before.ReserveB, 0)
		if da != 0 && db != 0 && (da > 0) != (db > 0) {
			return math.Abs(db / da)
		}
	}
	return 0
}

// sideName names side i of the pool for the TVL breakdown: "ADA", the
// token's ticker or registry name, or else the start of its policy ID.
func (cp *crossPool) sideName(i int) string {
	if cp.asset[i].IsADA() {
		return "ADA"
	}
	if l := cp.labelOf(i); l != "" {
		return l
	}
	id := cp.asset[i].PolicyID
	return id[:min(8, len(id))]
}
