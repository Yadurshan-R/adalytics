package market

import (
	"context"
	"math"
	"math/big"
	"testing"
	"time"

	"cardano-analytics/internal/danogo"
	"cardano-analytics/internal/koios"
)

// TestIdleDanogoPoolIsCounted: a Danogo ADA/SNEK pool with no swap for 40
// days is never in the transaction history, yet listing the pools now
// (credential_utxos) adds it, once, and the listing is asked again only
// after an hour.
func TestIdleDanogoPoolIsCounted(t *testing.T) {
	old := testNow.Add(-40 * 24 * time.Hour)
	out := danogoOutput(t, "idle", "1000", "506000000", "1000") // ₳500 in the reserve, 1,000 SNEK
	f := &fake{t: t, idle: []koios.UTxO{out.UTxO(koios.Tx{BlockHeight: 7, TxTimestamp: old.Unix()})}}
	tr := newTracker(t, f)
	ctx := context.Background()
	tr.readIdlePools(ctx)
	key := "Danogo:" + danogo.PoolCredential + "5e5e"
	cp := tr.cross[key]
	if cp == nil || len(cp.history) != 1 || cp.side[1] == nil {
		t.Fatalf("idle pool not added as SNEK's Danogo pool: %+v", tr.cross)
	}
	if got := scaled(cp.history[0].pool.ReserveA, 6); got != 500 {
		t.Errorf("ADA reserve ₳%v, want ₳500", got)
	}
	tr.readIdlePools(ctx) // within the hour: no request
	tr.now = func() time.Time { return testNow.Add(idleEvery) }
	tr.readIdlePools(ctx) // an hour later: asked again, the same UTxO not added twice
	asked := 0
	for _, c := range f.calls {
		if c == "/credential_utxos" {
			asked++
		}
	}
	if asked != 2 || len(tr.cross[key].history) != 1 {
		t.Errorf("asked %d times (want 2), %d states (want 1)", asked, len(tr.cross[key].history))
	}
}

// TestEmptySideIsNotDoubled: a concentrated-liquidity position out of its
// price range holds only one token. With both sides priced, the empty side
// is worth ₳0 and the pool its 200 SNEK at ₳0.5, not twice that.
func TestEmptySideIsNotDoubled(t *testing.T) {
	at := testNow.Unix()
	s := &tokenState{token: Token{Asset: snekAsset}, points: []Point{{Time: at - 60, Price: 0.5}}}
	cp := &crossPool{asset: [2]koios.Asset{{}, snekAsset}, side: [2]*tokenState{nil, s}}
	st := poolAt(0, 200, testNow.Add(-time.Hour))
	st.pool.Liquidity = big.NewInt(1)
	if v := poolValue(cp, &st, at); v[0] != 0 || math.Abs(v[1]-100) > 1e-9 {
		t.Errorf("sides %v, want [0 100]", v)
	}
}
