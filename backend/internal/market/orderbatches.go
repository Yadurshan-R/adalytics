package market

import (
	"math/big"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
	"cardano-analytics/internal/sundae"
	"cardano-analytics/internal/wingriders"
)

// A batch (a SundaeSwap "scoop", a WingRiders agent's or a Minswap
// batcher's transaction) fills
// several orders against one pool in one transaction. The pool's change is
// only the net of them: a buy and a sell in the same batch cancel out. Each
// order says what it offers, so the batch splits into its two sides without
// guessing:
//
//	traders who offered A paid offered A, and got offered B − the pool's B change
//	traders who offered B paid offered B, and got offered A − the pool's A change
//
// (whatever the pool did not keep of one side went to the traders of the
// other). Each side becomes one trade: exact amounts, no wallet.

// orderReader reads one transaction input as a DEX's order: whether it is an
// order for pool p, whether it is a swap, which of p's assets it offers (0 A,
// 1 B) and how much.
type orderReader func(in koios.TxOutput, p minswap.Pool) (forPool, swap bool, side int, amount *big.Int)

// sundaeOrder reads a SundaeSwap order; its datum names its pool and its offer.
func sundaeOrder(in koios.TxOutput, p minswap.Pool) (bool, bool, int, *big.Int) {
	if !sundae.IsOrder(in) {
		return false, false, 0, nil
	}
	pool, asset, amount, swap, ok := sundae.Offer(in.InlineDatum)
	if !ok || pool != sundae.PoolIdent(p.LPAsset) {
		return false, false, 0, nil
	}
	return true, swap, sideOf(p, asset), amount
}

// wingridersOrder reads a WingRiders V2 order; it is for the pool of its two
// assets, which the batch also spends.
func wingridersOrder(in koios.TxOutput, p minswap.Pool) (bool, bool, int, *big.Int) {
	assets, offersA, amount, swap, ok := wingriders.Order(in)
	if !ok || assets != [2]koios.Asset{p.AssetA, p.AssetB} {
		return false, false, 0, nil
	}
	offered := assets[1]
	if offersA {
		offered = assets[0]
	}
	return true, swap, sideOf(p, offered), amount
}

// minswapOrder reads a Minswap V2 order; its datum names its pool and, for a
// swap exact in, the direction and either a specific amount or all it holds
// of the offered asset minus a deducted part. For ADA, "all it holds" is the
// order's whole lovelace: the batcher fee is taken on top of the swap amount,
// and the deducted part leaves room for it (Minswap's order_validation.ak).
func minswapOrder(in koios.TxOutput, p minswap.Pool) (bool, bool, int, *big.Int) {
	o, ok := minswap.ReadOrder(in.InlineDatum)
	if !ok || o.LPAsset != p.LPAsset {
		return false, false, 0, nil
	}
	aToB, specific, deducted, swap := minswap.SwapExactIn(in.InlineDatum)
	side, offered := 1, p.AssetB
	if aToB {
		side, offered = 0, p.AssetA
	}
	if !swap {
		return true, false, 0, nil
	}
	amount := specific
	if amount == nil {
		held := units(in, offered)
		if offered.IsADA() {
			held = lovelace(in)
		}
		amount = new(big.Int).Sub(held, deducted)
	}
	return true, amount.Sign() > 0, side, amount
}

// sideOf is 0 for the pool's asset A, 1 for B and -1 for anything else.
func sideOf(p minswap.Pool, a koios.Asset) int {
	switch a {
	case p.AssetA:
		return 0
	case p.AssetB:
		return 1
	}
	return -1
}

// batchOffers adds up what the batch's swap orders for pool p offered of
// asset A and of asset B. It returns nil when the transaction has no orders
// for p, or one of them is not a plain swap of the pool's two assets; the
// batch is then counted from the pool's change.
func batchOffers(tx koios.Tx, p minswap.Pool, read orderReader) []*big.Int {
	offers := []*big.Int{new(big.Int), new(big.Int)}
	found := false
	for _, in := range tx.Inputs {
		forPool, swap, side, amount := read(in, p)
		if !forPool {
			continue
		}
		if !swap || side < 0 {
			return nil
		}
		offers[side].Add(offers[side], amount)
		found = true
	}
	if !found {
		return nil
	}
	return offers
}

// offerLegs is the legs of state st when it is a batch with known offers
// (batchOffers) and the pool's change (diff) fits them: one leg per side of
// the batch that traded. It returns nil otherwise.
func offerLegs(cp *crossPool, st poolState, diff [2]*big.Int, hash string) [][]leg {
	if st.offers == nil {
		return nil
	}
	var got [2]*big.Int // what the traders who offered the other asset received of each asset
	for j := range got {
		got[j] = new(big.Int).Sub(st.offers[j], diff[j])
		if got[j].Sign() < 0 || (got[j].Sign() > 0) != (st.offers[1-j].Sign() > 0) {
			return nil // the change does not fit the offers
		}
	}
	out := make([][]leg, 2)
	for k, s := range cp.side {
		if s == nil {
			continue
		}
		for j := range 2 { // j: the asset this group of traders offered
			if st.offers[j].Sign() == 0 {
				continue
			}
			l := leg{time: st.pool.LastSwap, order: st.order, tx: hash, via: cp.labelOf(1 - k), dex: cp.dex}
			gave, took := st.offers[j], got[1-j] // took: what the group received of the other asset
			if k == j {
				l.token = -scaled(gave, s.token.Decimals)
				if cp.asset[1-k].IsADA() {
					l.ada = scaled(took, 6)
				}
			} else {
				l.token = scaled(took, s.token.Decimals)
				if cp.asset[1-k].IsADA() {
					l.ada = scaled(gave, 6)
				}
			}
			out[k] = append(out[k], l)
		}
	}
	return out
}
