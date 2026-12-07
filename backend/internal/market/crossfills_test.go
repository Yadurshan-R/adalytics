package market

import (
	"testing"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// snekUSDA is a Minswap pool of two tokens, SNEK and USDA (stable), built
// with the fills_test.go helpers.
var snekUSDA = minswap.Pool{AssetA: snekAsset, AssetB: stable, LPAsset: snekLP}

// TestCrossFillsOneOrder: a wallet sells 1,000 SNEK for 499 USDA in a
// SNEK/USDA pool. Its fill is −1,000 SNEK and +499 USDA, with its wallet.
func TestCrossFillsOneOrder(t *testing.T) {
	tx := koios.Tx{
		Inputs: []koios.TxOutput{
			plus(utxo("pool", "2000000", "1000000"), stable, "500000"),
			order("", "4000000", "1000"),
			utxo("batcher", "50000000", ""),
		},
		Outputs: []koios.TxOutput{
			plus(utxo("pool", "2000000", "1001000"), stable, "499501"),
			plus(utxo("stake1alice", "2000000", ""), stable, "499"),
			utxo("batcher", "51900000", ""),
		},
	}
	fills := crossFillsFrom(tx, snekUSDA)
	if len(fills) != 1 {
		t.Fatalf("%d fills, want 1", len(fills))
	}
	if f := fills[0]; f.wallet != "stake1alice" || f.got[0].String() != "-1000" || f.got[1].String() != "499" {
		t.Errorf("fill %s %s SNEK %s USDA", f.wallet, f.got[0], f.got[1])
	}
}

// TestCrossFillsNotSplit: two orders without datums cannot be paired for
// certain, and orders that do not add up to the pool's change are not a plain
// batch. Both are left to be counted from the pool's change.
func TestCrossFillsNotSplit(t *testing.T) {
	two := koios.Tx{
		Inputs: []koios.TxOutput{
			plus(utxo("pool", "2000000", "1000000"), stable, "500000"),
			order("", "4000000", "1000"),
			plus(order("", "4000000", ""), stable, "251"),
			utxo("batcher", "50000000", ""),
		},
		Outputs: []koios.TxOutput{
			plus(utxo("pool", "2000000", "1000500"), stable, "499752"),
			plus(utxo("stake1alice", "2000000", ""), stable, "499"),
			utxo("stake1bob", "2000000", "500"),
			utxo("batcher", "53800000", ""),
		},
	}
	if f := crossFillsFrom(two, snekUSDA); f != nil {
		t.Errorf("two orders without datums were split: %+v", f)
	}
	off := koios.Tx{
		Inputs: []koios.TxOutput{
			plus(utxo("pool", "2000000", "1000000"), stable, "500000"),
			order("", "4000000", "1000"),
			utxo("batcher", "50000000", ""),
		},
		Outputs: []koios.TxOutput{
			plus(utxo("pool", "2000000", "1001000"), stable, "499000"), // the pool lost 1,000 USDA, the order got 499
			plus(utxo("stake1alice", "2000000", ""), stable, "499"),
			utxo("batcher", "51900000", ""),
		},
	}
	if f := crossFillsFrom(off, snekUSDA); f != nil {
		t.Errorf("a batch that does not add up was split: %+v", f)
	}
}
