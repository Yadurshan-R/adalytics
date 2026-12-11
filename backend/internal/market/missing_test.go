package market

import (
	"testing"
	"time"

	"cardano-analytics/internal/minswap"
)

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
