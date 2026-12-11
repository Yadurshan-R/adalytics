package market

import (
	"context"
	"math"
	"math/big"
	"testing"
	"time"

	"cardano-analytics/internal/danogo"
	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// TestIdleDanogoPoolIsCounted: a Danogo ADA/SNEK pool with no swap for 40
// days is never in the transaction history, yet listing the pools now
// (credential_utxos) adds it, once, and the listing is asked again only
// after an hour.
func TestIdleDanogoPoolIsCounted(t *testing.T) {
	old := testNow.Add(-40 * 24 * time.Hour)
	out := danogoOutput(t, "idle", "1000", "506000000", "1000") // ₳500 in the reserve, 1,000 SNEK
	u := out.UTxO(koios.Tx{BlockHeight: 7, TxTimestamp: old.Unix()})
	u.PaymentCred = danogo.PoolCredential // as Koios's credential_utxos gives it
	stray := u
	stray.PaymentCred, stray.TxHash = "not-a-pool-script", "stray" // an output at another script is not read
	f := &fake{t: t, idle: []koios.UTxO{u, stray}}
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
	if want := 2 * len(idleScripts); asked != want || len(tr.cross[key].history) != 1 { // one request per DEX script, twice
		t.Errorf("asked %d times (want %d), %d states (want 1)", asked, want, len(tr.cross[key].history))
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

// TestTransactionReplacesIdleListing: the idle listing adds a Danogo pool as
// it is now; then the rest of the day is read and the transaction that left
// it so arrives (a ₳100 buy). Its state, which knows the pool it spent,
// replaces the listing, so the swap counts.
func TestTransactionReplacesIdleListing(t *testing.T) {
	tr := newTracker(t, &fake{t: t})
	pool := func(ada, snek int64) minswap.Pool {
		return minswap.Pool{AssetB: snekAsset, LPAsset: koios.Asset{PolicyID: danogo.PoolCredential, AssetName: "5e5e"},
			UTxO: "x#0", ReserveA: big.NewInt(ada), ReserveB: big.NewInt(snek), Liquidity: big.NewInt(7), LastSwap: testNow.Add(-5 * time.Hour)}
	}
	key := "Danogo:" + danogo.PoolCredential + "5e5e"
	after, before := pool(1_100_000_000, 1820), pool(1_000_000_000, 2000)
	tr.mu.Lock()
	defer tr.mu.Unlock()
	tr.mergeCross(map[string][]poolState{key: {{pool: after, order: chainOrder(9, 0), current: true}}})
	tr.mergeCross(map[string][]poolState{key: {{pool: after, before: &before, order: chainOrder(9, 3)}}})
	cp := tr.cross[key]
	if len(cp.history) != 1 || cp.history[0].current || cp.history[0].before == nil {
		t.Fatalf("history %+v: want the transaction's state alone", cp.history)
	}
	if legs := cp.legs[1]; len(legs) != 1 || legs[0].token != 180 {
		t.Errorf("SNEK legs %+v, want one buy of 180", legs)
	}
}

// TestOneFailingListingKeepsTheOthers: Koios refuses the Minswap V1 listing;
// the Danogo pool is still added, and the listing is asked again five
// minutes later rather than in an hour.
func TestOneFailingListingKeepsTheOthers(t *testing.T) {
	out := danogoOutput(t, "idle", "1000", "506000000", "1000")
	u := out.UTxO(koios.Tx{BlockHeight: 7, TxTimestamp: testNow.Add(-48 * time.Hour).Unix()})
	u.PaymentCred = danogo.PoolCredential
	tr := newTracker(t, &fake{t: t, idle: []koios.UTxO{u}, badCred: minswap.V1Credential})
	tr.readIdlePools(context.Background())
	if tr.cross["Danogo:"+danogo.PoolCredential+"5e5e"] == nil {
		t.Error("the Danogo pool was lost with the failing Minswap V1 listing")
	}
	if want := testNow.Add(idleRetry); !tr.idleNext.Equal(want) {
		t.Errorf("next listing at %v, want %v (the retry)", tr.idleNext, want)
	}
}

// TestListingWithoutPaymentCred: Koios answers the Danogo listing with
// payment_cred empty; the pool is still read as Danogo's, because the DEX
// comes from the script asked for.
func TestListingWithoutPaymentCred(t *testing.T) {
	out := danogoOutput(t, "idle", "1000", "506000000", "1000")
	u := out.UTxO(koios.Tx{BlockHeight: 7, TxTimestamp: testNow.Add(-48 * time.Hour).Unix()})
	u.PaymentCred = danogo.PoolCredential // where the fake keeps it; its answer leaves it out
	tr := newTracker(t, &fake{t: t, idle: []koios.UTxO{u}, noCred: true})
	tr.readIdlePools(context.Background())
	if tr.cross["Danogo:"+danogo.PoolCredential+"5e5e"] == nil {
		t.Error("the Danogo pool was dropped when payment_cred was empty")
	}
}

// TestIdleMinswapTokenPool: listing Minswap V2's script adds a token/token
// pool (SNEK/MIN) as Minswap V2's own, keyed by its LP name like pools.go,
// and skips its ADA pools, which reserves.go reads.
func TestIdleMinswapTokenPool(t *testing.T) {
	tokPool := otherOutput(t, "tok").UTxO(koios.Tx{BlockHeight: 7})
	adaPool := poolOutput(t, "ada", "1000000").UTxO(koios.Tx{BlockHeight: 7})
	tr := newTracker(t, &fake{t: t, idle: []koios.UTxO{tokPool, adaPool}})
	tr.readIdlePools(context.Background())
	p, _ := minswap.Parse(tokPool)
	if cp := tr.cross[p.LPAsset.AssetName]; cp == nil || cp.dex != "" || len(cp.history) != 1 {
		t.Fatalf("SNEK/MIN pool not added as Minswap V2's: %+v", tr.cross)
	}
	a, _ := minswap.Parse(adaPool)
	if tr.cross[a.LPAsset.AssetName] != nil || len(tr.cross) != 1 {
		t.Errorf("the ADA pool was listed too: %d pools", len(tr.cross))
	}
}
