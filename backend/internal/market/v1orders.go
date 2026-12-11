package market

import (
	"math/big"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// Readers for the orders of Minswap V1 and Minswap's stable pools (their
// datum: minswap/v1order.go), so their batches split into buys and sells
// like the other DEXes' (orderbatches.go). Each batch fills one pool.

// minswapV1Order reads a Minswap V1 order. Its datum names only the asset
// it wants; it is for pool p when it wants one of p's assets and holds the
// other. It offers all it holds of that asset, less, for ADA, the batcher
// fee and the deposit.
func minswapV1Order(in koios.TxOutput, p minswap.Pool) (bool, bool, int, *big.Int) {
	if in.PaymentAddr.Cred != minswap.V1OrderCredential {
		return false, false, 0, nil
	}
	o, ok := minswap.ReadV1Order(in.InlineDatum)
	if !ok {
		return false, false, 0, nil
	}
	want, ok := o.Desired()
	if !ok {
		return true, false, 0, nil // not a swap exact in: the batch counts from the pool's change
	}
	side := 1 - sideOf(p, want)
	if side > 1 {
		return false, false, 0, nil // wants neither of p's assets
	}
	offered := [2]koios.Asset{p.AssetA, p.AssetB}[side]
	amount := units(in, offered)
	if offered.IsADA() {
		amount = new(big.Int).Sub(lovelace(in), o.Reserved)
	}
	if amount.Sign() <= 0 {
		return false, false, 0, nil
	}
	return true, true, side, amount
}

// minswapStableOrder reads the orders of one Minswap stable pool: each has
// its own order script, and the order names the index of the asset it offers.
func minswapStableOrder(sp minswap.StablePool) orderReader {
	return func(in koios.TxOutput, p minswap.Pool) (bool, bool, int, *big.Int) {
		if in.PaymentAddr.Cred != sp.Order {
			return false, false, 0, nil
		}
		o, ok := minswap.ReadV1Order(in.InlineDatum)
		if !ok {
			return false, false, 0, nil
		}
		i, ok := o.InputIndex()
		if !ok {
			return true, false, 0, nil
		}
		amount := units(in, sp.Assets[i])
		return true, amount.Sign() > 0, sideOf(p, sp.Assets[i]), amount
	}
}
