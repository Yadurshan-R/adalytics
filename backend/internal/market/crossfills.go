package market

import (
	"math/big"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// A batch in a Minswap V2 pool of two tokens (NIGHT/USDCx) holds several
// orders, like a batch in an ADA pool (fills.go). Counting only the pool's
// change would net a buy and a sell in the same batch against each other, so
// the batch is split per order here too: each order's volume counts, and its
// trade gets the wallet its payout goes to.

// crossFill is one order's part of a batch in a pool of two tokens: the
// wallet, and how much of each of the pool's two assets it got (positive) or
// gave (negative).
type crossFill struct {
	wallet string
	got    [2]*big.Int // asset A, asset B
}

// crossFillsFrom splits a batch in a token/token pool per order. Orders and
// payouts are found and paired as for ADA pools (pairs.go). Every token the
// pool gave or took must come from or go to an order, and each order must
// give one asset and get the other. It returns nil when that does not hold, or
// for a routed swap or several orders that cannot be paired for certain; the
// swap is then counted from the pool's change, as one trade without a wallet.
func crossFillsFrom(tx koios.Tx, p minswap.Pool) []crossFill {
	poolIn, poolOut := findPool(tx.Inputs, p.LPAsset), findPool(tx.Outputs, p.LPAsset)
	if poolIn < 0 || poolOut < 0 {
		return nil
	}
	orders, payouts, pools := ordersAndPayouts(tx)
	if len(orders) == 0 || len(orders) != len(payouts) || pools > 1 {
		return nil
	}
	orders, payouts, sure := pairOrders(tx, orders, payouts, p.LPAsset)
	if orders == nil || (!sure && len(orders) > 1) {
		return nil
	}
	assets := [2]koios.Asset{p.AssetA, p.AssetB}
	sum := [2]*big.Int{new(big.Int), new(big.Int)}
	var fills []crossFill
	for i := range orders {
		f := crossFill{wallet: walletOf(payouts[i])}
		for k, a := range assets {
			f.got[k] = sub(units(payouts[i], a), units(orders[i], a))
			sum[k].Add(sum[k], f.got[k])
		}
		if f.got[0].Sign() == 0 && f.got[1].Sign() == 0 { // killed by the batcher: no trade
			continue
		}
		if f.got[0].Sign() == f.got[1].Sign() { // a swap gives one asset and gets the other
			return nil
		}
		fills = append(fills, f)
	}
	for k, a := range assets {
		pool := sub(units(tx.Outputs[poolOut], a), units(tx.Inputs[poolIn], a))
		if new(big.Int).Add(sum[k], pool).Sign() != 0 {
			return nil
		}
	}
	return fills
}

// splitLegs is the legs of state i of a token/token pool, one per order, when
// its batch was split and the orders add up to the pool's change in the
// transaction (diff). Otherwise it returns nil and the change counts as one leg.
func splitLegs(cp *crossPool, i int, diff [2]*big.Int, hash string) [][]leg {
	st := cp.history[i]
	if st.cfills == nil {
		return nil
	}
	sum := [2]*big.Int{new(big.Int), new(big.Int)}
	for _, f := range st.cfills {
		sum[0].Add(sum[0], f.got[0])
		sum[1].Add(sum[1], f.got[1])
	}
	for k := range sum {
		if new(big.Int).Add(sum[k], diff[k]).Sign() != 0 { // the orders are not the whole change
			return nil
		}
	}
	out := make([][]leg, 2)
	for k, s := range cp.side {
		if s == nil {
			continue
		}
		for _, f := range st.cfills {
			if f.got[k].Sign() == 0 {
				continue
			}
			out[k] = append(out[k], leg{time: st.pool.LastSwap, order: st.order, tx: hash,
				token: scaled(f.got[k], s.token.Decimals), via: cp.labelOf(1 - k), dex: cp.dex, wallet: f.wallet})
		}
	}
	return out
}
