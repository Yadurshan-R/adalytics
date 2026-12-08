package market

import (
	"math"
	"math/big"
	"strings"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// A pool's LP supply changes when liquidity is added or removed, and the app
// counts no trade in such a transaction (rebuild). But a Minswap V2 batch can
// hold every kind of order for its pool at once: swaps, deposits,
// withdrawals and zaps (Minswap's amm-v2-specs.md, "Batching 1 Pool"). So
// the swaps of a batch that also changed the liquidity are not counted.
//
// skippedSwaps measures them, to show in volumecheck how much volume this
// costs before changing how it is counted: the ADA the batch's swap orders
// offered, with tokens offered valued at the pool's price before the batch.
// 0 when the LP supply did not change (the batch was counted) or there is no
// input pool to compare with.
func skippedSwaps(tx koios.Tx, p minswap.Pool, before *minswap.Pool) float64 {
	if before == nil || p.Liquidity == nil || before.Liquidity == nil || p.Liquidity.Cmp(before.Liquidity) == 0 {
		return 0
	}
	ada, tok := new(big.Int), new(big.Int) // offered by buy orders, and by sell orders
	for _, in := range tx.Inputs {
		forPool, swap, side, amount := minswapOrder(in, p)
		if !forPool || !swap {
			continue // another pool's order, or a deposit, withdrawal or zap
		}
		if side == 0 {
			ada.Add(ada, amount)
		} else {
			tok.Add(tok, amount)
		}
	}
	if before.ReserveB.Sign() == 0 {
		return scaled(ada, 6)
	}
	tokADA := new(big.Int).Quo(new(big.Int).Mul(tok, before.ReserveA), before.ReserveB) // lovelace at the pool's price
	return scaled(ada, 6) + scaled(tokADA, 6)
}

// liquiditySwap estimates the swap hidden inside a batch that added or
// removed liquidity, in ADA. Minswap V2 lets a deposit bring any amounts of
// the two assets, swapping the excess so the rest goes in at the pool's
// ratio, and a zap-out or imbalanced withdrawal swaps part of what comes out
// (amm-v2-docs/formula.md, Deposit, Zap Out, Withdraw Imbalance); each pays
// the swap fee. Without a swap the ADA reserve moves in proportion to the LP
// supply (r = ΔL / L); whatever it moved beyond that is the swap:
//
//	deposit:  swap = (ΔADA − r × ADA) / (1 + r)   (swapped before LP is minted)
//	withdraw: swap =  ΔADA − r × ADA              (swapped after LP is burnt)
//
// For a swap of the token side, the ADA it bought moves the same way, so the
// estimate holds in either direction. 0 when the LP supply did not change.
func liquiditySwap(p minswap.Pool, before *minswap.Pool) float64 {
	if before == nil || p.Liquidity == nil || before.Liquidity == nil || before.Liquidity.Sign() == 0 || p.Liquidity.Cmp(before.Liquidity) == 0 {
		return 0
	}
	l0, l1 := scaled(before.Liquidity, 0), scaled(p.Liquidity, 0)
	r := (l1 - l0) / l0
	x0, x1 := scaled(before.ReserveA, 6), scaled(p.ReserveA, 6)
	swap := math.Abs((x1 - x0) - r*x0)
	if r > 0 {
		swap /= 1 + r
	}
	return swap
}

// missingTxs lists the transactions on a token's Minswap V2 ADA pool since
// unix time cut that were never read. Each transaction spends the pool
// output the one before it left, so when a state's input (before) is not the
// previous state's output, a transaction in between is missing: the one that
// created that input, whose hash the input names. Its swaps are not counted.
func missingTxs(history []poolState, cut int64) []string {
	var out []string
	for i := 1; i < len(history); i++ {
		st, prev := history[i], history[i-1]
		if st.before == nil || st.pool.LastSwap.Unix() < cut || st.before.UTxO == prev.pool.UTxO {
			continue
		}
		hash, _, _ := strings.Cut(st.before.UTxO, "#")
		out = append(out, hash)
	}
	return out
}
