package market

import (
	"math/big"
	"testing"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// TestFillsNotSplit checks transactions that cannot be split for certain give
// no fills, so the swap is shown as one trade without a wallet.
func TestFillsNotSplit(t *testing.T) {
	pool := utxo("pool", "1000000000000", "5000000000") // ₳0.2 per token
	cases := map[string]koios.Tx{
		"no inputs (old data)": {Outputs: []koios.TxOutput{pool}},
		"tokens missing": {
			Inputs:  []koios.TxOutput{order("", "102000000", ""), pool},
			Outputs: []koios.TxOutput{utxo("stake1a", "2000000", "100"), utxo("pool", "1000098000000", "4999999000")},
		},
		"fee too big": {
			Inputs:  []koios.TxOutput{order("", "500000000", ""), pool},
			Outputs: []koios.TxOutput{utxo("stake1a", "2000000", "490"), utxo("pool", "1000098000000", "4999999510")},
		},
		"an order without a payout": {
			Inputs:  []koios.TxOutput{order("", "102000000", ""), order("", "54000000", ""), pool},
			Outputs: []koios.TxOutput{utxo("stake1a", "2000000", "490"), utxo("pool", "1000098000000", "4999999510")},
		},
		"two orders through two pools": {
			Inputs:  []koios.TxOutput{order("", "102000000", ""), order("", "54000000", ""), utxo("other pool", "1000000", ""), pool},
			Outputs: []koios.TxOutput{utxo("stake1a", "2000000", "490"), utxo("stake1b", "2000000", "250"), utxo("other pool", "1000000", ""), utxo("pool", "1000148000000", "4999999260")},
		},
		// Two buys (₳98 and ₳998) with the payouts the wrong way round: each
		// pair would trade far from the pool's price.
		"payouts swapped": {
			Inputs: []koios.TxOutput{order("", "102000000", ""), order("", "1002000000", ""), pool},
			Outputs: []koios.TxOutput{utxo("stake1a", "2000000", "4990"), utxo("stake1b", "2000000", "490"),
				utxo("pool", "1001096000000", "4999994520")},
		},
	}
	for name, tx := range cases {
		if f := fillsFrom(tx, snekAsset, snekLP); f != nil {
			t.Errorf("%s: got %d fills, want none", name, len(f))
		}
	}
}

// TestTradesFromFills checks fills become trades with wallets, and a swap
// without fills still becomes one trade from the pool's change.
func TestTradesFromFills(t *testing.T) {
	p := minswap.Pool{UTxO: "abc#0", DecimalsB: 0, LastSwap: testNow}
	fills := []fill{{"stake1a", big.NewInt(98_000_000), big.NewInt(25_000)}, {"stake1b", big.NewInt(-150_000_000), big.NewInt(-40_000)}}
	got := tradesFrom(p, fills, nil, big.NewInt(-52_000_000), big.NewInt(15_000))
	if len(got) != 2 || got[0].Wallet != "stake1a" || got[0].Side != "buy" || got[0].AmountADA != 98 ||
		got[1].Wallet != "stake1b" || got[1].Side != "sell" || got[1].AmountToken != 40_000 || got[1].TxHash != "abc" {
		t.Errorf("trades from fills: %+v", got)
	}
	// One wallet with two orders in one batch: same transaction and wallet,
	// told apart by Fill (the website uses it to keep its rows apart).
	twice := []fill{{"stake1a", big.NewInt(2_000_000_000), big.NewInt(8_000)}, {"stake1a", big.NewInt(2_000_000_000), big.NewInt(8_000)}}
	got = tradesFrom(p, twice, nil, big.NewInt(4_000_000_000), big.NewInt(-16_000))
	if len(got) != 2 || got[0].TxHash != got[1].TxHash || got[0].Fill != 0 || got[1].Fill != 1 {
		t.Errorf("two orders of one wallet: %+v", got)
	}
	// No fills: the pool got ₳98 and gave 25,000 tokens, a buy with no wallet.
	got = tradesFrom(p, nil, nil, big.NewInt(98_000_000), big.NewInt(-25_000))
	if len(got) != 1 || got[0].Side != "buy" || got[0].Wallet != "" || got[0].AmountADA != 98 {
		t.Errorf("trade from the pool's change: %+v", got)
	}
}
