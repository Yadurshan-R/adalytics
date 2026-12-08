package market

import (
	"context"
	"time"

	"cardano-analytics/internal/danogo"
	"cardano-analytics/internal/koios"
)

// idleScripts are the pool scripts whose pools are also listed as they are
// now, not only found through their transactions. Danogo pools are
// concentrated-liquidity positions: one whose price range is away from the
// market price has no swaps for weeks, so the transaction history never
// shows it, yet its funds are locked and Minswap's TVL counts them. The other
// DEXes' pools trade all the time and are already found.
var idleScripts = []string{danogo.PoolCredential}

// idleEvery is how often the idle pools are listed again (new positions);
// idleRetry is how soon after a failure.
const (
	idleEvery = time.Hour
	idleRetry = 5 * time.Minute
)

// readIdlePools lists every pool now at idleScripts and adds those holding a
// tracked token to the token/token pools (crosspools.go), each as its
// current state, so the TVL counts it. A pool already read from a
// transaction is the same UTxO and is not added twice. Runs at most once an
// hour, from refresh.
func (t *Tracker) readIdlePools(ctx context.Context) {
	if t.now().Before(t.idleNext) {
		return
	}
	tracked := t.trackedAssets()
	states := map[string][]poolState{}
	for _, cred := range idleScripts { // one listing per script, so each UTxO's DEX is known
		utxos, err := t.client.CredentialUTxOs(ctx, []string{cred})
		if err != nil {
			t.log.Printf("Idle pools: %v (trying again in %s)", err, idleRetry)
			t.idleNext = t.now().Add(idleRetry)
			return
		}
		idleStates(states, utxos, otherScripts[cred], tracked)
	}
	t.mu.Lock()
	t.mergeCross(states)
	t.mu.Unlock()
	t.idleNext = t.now().Add(idleEvery)
}

// idleStates reads each UTxO as a pool of DEX d and adds those holding a
// tracked token to out, keyed as otherPool keys them ("DEX:pool ID"). Each is
// a state with no input to compare with, so it is never taken for a swap;
// marked current, so the same output read later from its transaction takes
// its place (mergeCross).
func idleStates(out map[string][]poolState, utxos []koios.UTxO, d dexScript, tracked map[koios.Asset]bool) {
	if d.parse == nil {
		return
	}
	for _, u := range utxos {
		p, err := d.parse(u)
		if err != nil || !(tracked[p.AssetA] || tracked[p.AssetB]) {
			continue
		}
		key := d.dex + ":" + p.LPAsset.PolicyID + p.LPAsset.AssetName
		out[key] = append(out[key], poolState{pool: p, height: u.BlockHeight, order: chainOrder(u.BlockHeight, 0), current: true})
	}
}

// replaceIdle swaps a pool state listed as the pool is now (current) for the
// same output read from its transaction. It reports whether one was replaced.
func replaceIdle(cp *crossPool, st poolState) bool {
	for i := range cp.history {
		if cp.history[i].pool.UTxO == st.pool.UTxO && cp.history[i].current {
			cp.history[i] = st
			return true
		}
	}
	return false
}
