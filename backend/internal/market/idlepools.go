package market

import (
	"context"
	"sort"
	"time"

	"cardano-analytics/internal/koios"
)

// idleScripts are the pool scripts whose pools are also listed as they are
// now, not only found through their transactions: every DEX read besides
// Minswap V2 (whose ADA pools are read as they are now already, reserves.go).
// A pool that has not traded since the history read began never shows in
// it, yet its funds are locked and Minswap's TVL counts them: a Danogo
// position whose price band is away from the market, a quiet stable pool
// (iUSD/USDM), a small ADA pool. DefiLlama values Cardano DEX TVL the same
// way, from the pools as they are now (Koios credential_utxos, one script at a time).
var idleScripts = func() []string {
	list := make([]string, 0, len(otherScripts))
	for cred := range otherScripts {
		list = append(list, cred)
	}
	sort.Strings(list)
	return list
}()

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
	// One listing per script: a request covering every script makes Koios
	// sort thousands of outputs for each page and can pass its time limit,
	// losing every DEX's listing at once. A script that fails waits for the
	// next try without holding up the others.
	tracked, states, failed, listed := t.trackedAssets(), map[string][]poolState{}, 0, 0
	for _, cred := range idleScripts {
		utxos, err := t.client.CredentialUTxOs(ctx, []string{cred})
		if err != nil {
			failed++
			t.log.Printf("Idle pools of %s: %v (trying again in %s)", otherScripts[cred].dex, err, idleRetry)
			continue
		}
		listed += len(utxos)
		for key, sts := range idleStates(utxos, otherScripts[cred], tracked) {
			states[key] = append(states[key], sts...)
		}
	}
	t.log.Printf("Listed %d pool outputs at %d DEX scripts as they are now: %d pools hold a followed token", listed, len(idleScripts)-failed, len(states))
	t.mu.Lock()
	t.mergeCross(states)
	t.mu.Unlock()
	t.idleNext = t.now().Add(idleEvery)
	if failed > 0 {
		t.idleNext = t.now().Add(idleRetry)
	}
}

// idleStates reads each UTxO, listed at one of DEX d's scripts, as a pool of
// d and keeps those holding a tracked token, keyed as otherPool keys them
// ("DEX:pool ID"). The DEX comes from the script asked for, not from the
// reply (Koios may leave payment_cred empty). Each is a state with no input
// to compare with, so it is never taken for a swap; marked current, so the
// same output read later from its transaction takes its place (mergeCross).
func idleStates(utxos []koios.UTxO, d dexScript, tracked map[koios.Asset]bool) map[string][]poolState {
	out := map[string][]poolState{}
	if d.parse == nil {
		return out
	}
	for _, u := range utxos {
		p, err := d.parse(u)
		if err != nil || !(tracked[p.AssetA] || tracked[p.AssetB]) {
			continue
		}
		key := d.dex + ":" + p.LPAsset.PolicyID + p.LPAsset.AssetName
		out[key] = append(out[key], poolState{pool: p, height: u.BlockHeight, order: chainOrder(u.BlockHeight, 0), current: true})
	}
	return out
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
