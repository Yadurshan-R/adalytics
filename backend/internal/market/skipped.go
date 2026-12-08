package market

import (
	"math/big"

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
