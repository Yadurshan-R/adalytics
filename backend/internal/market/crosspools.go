package market

import (
	"math"
	"math/big"
	"sort"
	"strings"
	"time"

	"cardano-analytics/internal/koios"
)

// Token/token pools are Minswap V2 pools that pair two tokens, neither of
// them ADA (NIGHT/USDCx, SNEK/NIGHT…). They live at the same pool address as
// the ADA pools, so the transactions already read for the ADA pools hold
// them too. Their swaps count in each tracked token's trades and volume,
// valued in ADA at that token's own price at the time (from its ADA pool).
// This is how Iris values pools without ADA (each side at the price of its
// deepest ADA pool), and how DEX volume feeds such as DefiLlama's count
// volume: every swap once, valued in ADA. The token's price still comes from
// its ADA pool only.

// crossPool is one token/token pool and its history.
type crossPool struct {
	lp      string         // the pool's key: LP asset name (Minswap V2), or "DEX:pool ID" (dexes.go)
	dex     string         // "" for Minswap V2, else the DEX's name
	asset   [2]koios.Asset // asset A and asset B
	side    [2]*tokenState // tracked token on each side (asset A, asset B); nil if not tracked
	label   [2]string      // ticker or name of each side, shown as the other side of a trade
	history []poolState    // every pool state in the kept history, oldest first
	refs    map[string]bool
	legs    [2][]leg // each side's part of every swap, oldest first (built from history)
}

// leg is one side of one swap in a token/token pool.
type leg struct {
	time   time.Time
	order  int64
	tx     string
	token  float64 // whole tokens the trader got (a buy) or gave (a sell, negative)
	via    string  // the other token of the pool ("" when it is ADA)
	ada    float64 // the ADA that moved, when the other side is ADA; 0 otherwise
	wallet string  // the trader, when the batch was split per order (crossfills.go)
	dex    string  // "" for Minswap V2, else the DEX's name
}

// mergeCross adds token/token pool states (keyed by the pool's LP asset name)
// and rebuilds the trades and volume of every tracked token in those pools.
// Call with t.mu held.
func (t *Tracker) mergeCross(states map[string][]poolState) {
	if t.cross == nil {
		t.cross = map[string]*crossPool{}
	}
	byAsset := map[koios.Asset]*tokenState{}
	for _, s := range t.states {
		byAsset[s.token.Asset] = s
	}
	cut := t.now().Add(-t.span).Unix()
	changed := map[*tokenState]bool{}
	for lp, sts := range states {
		if len(sts) == 0 {
			continue
		}
		cp := t.cross[lp]
		if cp == nil {
			p := sts[0].pool
			cp = &crossPool{lp: lp, dex: dexOf(lp), asset: [2]koios.Asset{p.AssetA, p.AssetB}, refs: map[string]bool{}}
			for i, a := range cp.asset {
				cp.side[i] = byAsset[a]
				cp.label[i] = assetLabel(a, cp.side[i])
				if cp.side[i] != nil {
					cp.side[i].cross = append(cp.side[i].cross, cp)
				}
			}
			t.cross[lp] = cp
		}
		added := 0
		for _, st := range sts {
			if cp.refs[st.pool.UTxO] {
				// Listed as it is now, then read from its transaction: keep the
				// transaction's state, so its swap counts (idlepools.go).
				if !st.current && replaceIdle(cp, st) {
					added++
				}
				continue
			}
			cp.refs[st.pool.UTxO] = true
			cp.history = append(cp.history, st)
			added++
		}
		if added == 0 {
			continue
		}
		sort.SliceStable(cp.history, func(i, j int) bool { return cp.history[i].order < cp.history[j].order })
		drop := 0
		for drop+1 < len(cp.history) && cp.history[drop+1].pool.LastSwap.Unix() <= cut {
			delete(cp.refs, cp.history[drop].pool.UTxO)
			drop++
		}
		if drop > 0 {
			cp.history = append([]poolState(nil), cp.history[drop:]...)
		}
		cp.legs = crossLegs(cp)
		for _, s := range cp.side {
			if s != nil {
				changed[s] = true
			}
		}
	}
	for s := range changed {
		if len(s.history) > 0 { // a token without its ADA pool yet is rebuilt when that arrives
			t.rebuild(s)
		}
	}
}

// labelOf names side i of a pool: the token's ticker as the site shows it
// (from the token registry once loaded, details.go), else the label taken
// from its asset name when the pool was first seen. Call with t.mu held.
func (cp *crossPool) labelOf(i int) string {
	if s := cp.side[i]; s != nil && s.quote.Ticker != "" {
		return s.quote.Ticker
	}
	return cp.label[i]
}

// crossLegs finds the swaps in a pool's history (a token/token pool or
// another DEX's pool). Each state is compared with the pool the same
// transaction spent, the way DefiLlama's Danogo adapter does it, so a
// transaction that was not read loses only its own swap and never merges two.
// A swap keeps the LP supply (adding or removing liquidity changes it) and
// moves one reserve up and the other down.
func crossLegs(cp *crossPool) [2][]leg {
	var out [2][]leg
	for i, st := range cp.history {
		if st.before == nil { // the pool was created here, or its input could not be read
			continue
		}
		prev, cur := *st.before, st.pool
		if cur.Liquidity.Cmp(prev.Liquidity) != 0 {
			continue
		}
		diff := [2]*big.Int{new(big.Int).Sub(cur.ReserveA, prev.ReserveA), new(big.Int).Sub(cur.ReserveB, prev.ReserveB)}
		if diff[0].Sign() == 0 || diff[0].Sign() == diff[1].Sign() {
			continue
		}
		hash, _, _ := strings.Cut(cur.UTxO, "#")
		split := splitLegs(cp, i, diff, hash) // a Minswap batch: one leg per order and wallet (crossfills.go)
		if split == nil {
			split = offerLegs(cp, st, diff, hash) // any batch with known offers: one leg per side (orderbatches.go)
		}
		if split != nil {
			for k := range out {
				out[k] = append(out[k], split[k]...)
			}
			continue
		}
		for k, s := range cp.side {
			if s == nil {
				continue
			}
			// The pool gives tokens when the trader buys them: tokens out of
			// the pool are a negative diff and a positive leg.
			l := leg{time: cur.LastSwap, order: cp.history[i].order, tx: hash,
				token: -scaled(diff[k], s.token.Decimals), via: cp.labelOf(1 - k), dex: cp.dex}
			if cp.asset[1-k].IsADA() { // an ADA pool on another DEX: the ADA is exact
				l.ada = math.Abs(scaled(diff[1-k], 6))
			}
			out[k] = append(out[k], l)
		}
	}
	return out
}

// trackedAssets is the set of tokens the Tracker follows, for spotting their
// token/token pools in readPools.
func (t *Tracker) trackedAssets() map[koios.Asset]bool {
	out := map[koios.Asset]bool{}
	for _, s := range t.states {
		out[s.token.Asset] = true
	}
	return out
}

// addCrossStates merges the token/token pool states readPools found. It takes t.mu.
func (t *Tracker) addCrossStates(cross map[string][]poolState) {
	if len(cross) > 0 {
		t.mu.Lock()
		t.mergeCross(cross)
		t.mu.Unlock()
	}
}
