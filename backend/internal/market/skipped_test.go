package market

import (
	"math"
	"math/big"
	"testing"

	"cardano-analytics/internal/koios"
)

// TestSkippedSwaps: a batch with a ₳1,000 buy, a 400 SNEK sell (₳0.5 each
// at the pool's price before) and a deposit, which raised the LP supply.
// Its swaps, ₳1,200, are what the app leaves out; with the LP supply
// unchanged nothing is skipped.
func TestSkippedSwaps(t *testing.T) {
	before := adaSnekPool()
	before.ReserveA, before.ReserveB, before.Liquidity = big.NewInt(10_000_000_000), big.NewInt(20_000), big.NewInt(100)
	after := before
	after.Liquidity = big.NewInt(110)
	buy := `{"constructor":0,"fields":[{"constructor":1,"fields":[]},{"constructor":0,"fields":[{"int":1000000000}]},{"int":1},{"constructor":0,"fields":[]}]}`
	sell := `{"constructor":0,"fields":[{"constructor":0,"fields":[]},{"constructor":0,"fields":[{"int":400}]},{"int":1},{"constructor":0,"fields":[]}]}`
	deposit := `{"constructor":1,"fields":[]}` // another step: not a swap
	tx := koios.Tx{Inputs: []koios.TxOutput{
		minswapOrderInput(t, after, "1005000000", buy),
		minswapOrderInput(t, after, "5000000", sell),
		minswapOrderInput(t, after, "50000000", deposit),
	}}
	if got := skippedSwaps(tx, after, &before); math.Abs(got-1200) > 1e-9 {
		t.Errorf("skipped ₳%v, want ₳1,200", got)
	}
	if got := skippedSwaps(tx, before, &before); got != 0 {
		t.Errorf("LP supply unchanged: skipped ₳%v, want 0", got)
	}
}
