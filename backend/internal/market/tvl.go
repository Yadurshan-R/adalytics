package market

import (
	"cmp"
	"time"
)

// Total value locked (TVL), the way Minswap's market page shows it: every
// pool the token is in, on every DEX read (its Minswap V2 ADA pool and every
// pool in s.cross: pools of two tokens and other DEXes' pools), each pool
// counted whole, both sides valued in ADA. ADA counts as itself and a token
// at its price; when one side is a token the app does not follow, that side
// is taken as equal to the other, as in a balanced pool. A pool not seen in
// the kept history (no transaction for 30 days) is not counted.

// tvlNow is the token's TVL now in ADA, split by DEX and by pair, and its change over 24
// hours in percent (nil when there was none 24 hours ago). The change is
// measured in US dollars, as on Minswap's market page (its TVL changes match
// ours in ADA plus ADA's own move against the dollar): usdAt gives the dollars
// per ADA at a time, or 0 if not known, and then the change is in ADA.
// Call with t.mu held.
func (s *tokenState) tvlNow(now time.Time, usdAt func(int64) float64) (float64, map[string]float64, map[string]float64, *float64) {
	total, byDEX, byPair := s.tvlAt(now.Unix())
	if total == 0 {
		return 0, nil, nil, nil
	}
	then := now.Add(-24 * time.Hour).Unix()
	before, _, _ := s.tvlAt(then)
	if before == 0 {
		return total, byDEX, byPair, nil
	}
	ratio := total / before
	if usdNow, usdThen := usdAt(now.Unix()), usdAt(then); usdNow > 0 && usdThen > 0 {
		ratio *= usdNow / usdThen
	}
	pct := (ratio - 1) * 100
	return total, byDEX, byPair, &pct
}

// usdAt is the dollars per ADA at unix time at, from the USDM pool's price
// then (as usdPerADA is now); 0 if not known. Call with t.mu held.
func (t *Tracker) usdAt(at int64) float64 {
	for _, s := range t.states {
		if s.token.Asset == USDM {
			if p := priceAt(s.points, at); p > 0 {
				return 1 / p
			}
		}
	}
	return 0
}

// tvlAt is the token's TVL at unix time at, split by DEX and by DEX and the
// pool's other side ("Danogo USDC"): each pool as its last state at or before
// at left it, at the prices then (poolValue). Call with t.mu held.
func (s *tokenState) tvlAt(at int64) (float64, map[string]float64, map[string]float64) {
	byDEX, byPair := map[string]float64{}, map[string]float64{}
	if st := stateAt(s.history, at); st != nil { // the Minswap V2 ADA pool: twice its ADA side
		byDEX["Minswap V2"] += 2 * st.pool.ReserveADA()
		byPair["Minswap V2 ADA"] += 2 * st.pool.ReserveADA()
	}
	for _, cp := range s.cross {
		st := stateAt(cp.history, at)
		if st == nil {
			continue
		}
		v := poolValue(cp, st, at)
		dex := cmp.Or(cp.dex, "Minswap V2")
		other := 1 // the other side from this token's
		if cp.side[1] == s {
			other = 0
		}
		byDEX[dex] += v[0] + v[1]
		byPair[dex+" "+cp.sideName(other)] += v[0] + v[1]
	}
	total := 0.0
	for _, v := range byDEX {
		total += v
	}
	return total, byDEX, byPair
}

// stateAt is the pool as it was at unix time at, from a history in chain
// order: its last state at or before at. When every state is later, the pool
// did not trade between at and its first state, so it was as that first
// transaction found it (its input, before). nil if that is not known either.
func stateAt(history []poolState, at int64) *poolState {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].pool.LastSwap.Unix() <= at {
			return &history[i]
		}
	}
	if len(history) > 0 && history[0].before != nil {
		return &poolState{pool: *history[0].before}
	}
	return nil
}
