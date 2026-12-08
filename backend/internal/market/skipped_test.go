package market

import (
	"math"
	"math/big"
	"testing"
	"time"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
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

// TestLiquiditySwap: a zap-in of ₳100 alone into a pool of ₳1,000 and 2,000
// SNEK with 100,000 LP. Minswap's deposit formula swaps ₳48.88 of it and
// mints 4,873 LP; the estimate reads ₳48.89. A zap-out of 10% of the LP to
// SNEK only swaps the ₳100 withdrawn back in: the ADA reserve is unchanged.
// A balanced deposit swaps nothing.
func TestLiquiditySwap(t *testing.T) {
	pool := func(ada, snek, lp int64) minswap.Pool {
		return minswap.Pool{ReserveA: big.NewInt(ada), ReserveB: big.NewInt(snek), Liquidity: big.NewInt(lp)}
	}
	before := pool(1_000_000_000, 2000, 100_000)
	cases := []struct {
		name  string
		after minswap.Pool
		want  float64
	}{
		{"zap in", pool(1_100_000_000, 2000, 104_873), 48.88},
		{"zap out", pool(1_000_000_000, 1800, 90_000), 100},
		{"balanced deposit", pool(1_100_000_000, 2200, 110_000), 0},
	}
	for _, c := range cases {
		if got := liquiditySwap(c.after, &before); math.Abs(got-c.want) > 0.02 {
			t.Errorf("%s: ₳%.4f, want ₳%v", c.name, got, c.want)
		}
	}
	if got := liquiditySwap(before, &before); got != 0 {
		t.Errorf("a plain swap (LP unchanged): ₳%v, want 0", got)
	}
}

// TestMissingTxs: three states of a pool where the third spent "b#0", not
// the second's output "c#0": transaction "b", in between, was never read.
// States before the cut are not checked.
func TestMissingTxs(t *testing.T) {
	state := func(out, in string, hour int) poolState {
		st := poolState{pool: minswap.Pool{UTxO: out, LastSwap: testNow.Add(time.Duration(hour) * time.Hour)}}
		if in != "" {
			st.before = &minswap.Pool{UTxO: in}
		}
		return st
	}
	h := []poolState{state("a#0", "", -40), state("c#0", "z#0", -30), state("d#0", "b#0", -2), state("e#0", "d#0", -1)}
	if got := missingTxs(h, testNow.Add(-24*time.Hour).Unix()); len(got) != 1 || got[0] != "b" {
		t.Errorf("missing %v, want [b] (z is before the cut)", got)
	}
}
