package market

import (
	"context"
	"net/http"
	"slices"
	"sort"
	"sync"
	"time"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
	"cardano-analytics/internal/vyfi"
)

// VyFinance gives every pool its own script, listed only by its API. As in
// Charli3 Dendrite, the list is asked for at the start and again every hour.
// It holds many small or empty pools (193 with a tracked token in Dec 2026),
// so, as for Minswap pools (MinPoolADA), only pools holding a tracked token
// and at least ₳10,000 are kept: their current UTxOs are looked up by pool NFT
// (asset_utxos). At most vyfiMaxPools are kept, the deepest first, so their
// scripts fit in the one credential_txs request (poolScripts) under Koios's
// size limit. If the API or Koios does not answer, the last list is kept and
// it is asked again in five minutes.

// vyfiEvery and vyfiRetry are how often the list is asked for, and how soon
// again after the API did not answer.
const (
	vyfiEvery = time.Hour
	vyfiRetry = 5 * time.Minute
)

// vyfiMaxPools is the most VyFinance pools read: with PoolScripts, about 3.6
// KB of credentials, under Koios's 5 KB request limit (koios.MaxBodyBytes).
const vyfiMaxPools = 40

// vyfiBook is the VyFinance pools read, by pool script.
type vyfiBook struct {
	mu    sync.Mutex
	pools map[string]vyfi.Pool
	next  time.Time                                  // when to ask the API again
	list  func(context.Context) ([]vyfi.Pool, error) // the API; tests replace it
}

// vyfiPools is the VyFinance pools holding a tracked token, by pool script,
// asked for again when due.
func (t *Tracker) vyfiPools(ctx context.Context) map[string]vyfi.Pool {
	b := &t.vyfi
	b.mu.Lock()
	defer b.mu.Unlock()
	if t.now().Before(b.next) {
		return b.pools
	}
	if b.list == nil {
		client := &http.Client{Timeout: 45 * time.Second} // the API sends every pool at once and can be slow
		b.list = func(ctx context.Context) ([]vyfi.Pool, error) { return vyfi.Fetch(ctx, client) }
	}
	pools, listed, err := t.deepVyFiPools(ctx)
	if err != nil {
		t.log.Printf("VyFinance pools: %v (trying again in %s)", err, vyfiRetry)
		b.next = t.now().Add(vyfiRetry)
		return b.pools
	}
	if len(pools) != len(b.pools) {
		t.log.Printf("Reading %d VyFinance pools (of %d with a tracked token; ₳%s or more)", len(pools), listed, group(MinPoolADA))
	}
	b.pools, b.next = pools, t.now().Add(vyfiEvery)
	return pools
}

// deepVyFiPools asks the API for VyFinance's pools and keeps those holding a
// tracked token and at least MinPoolADA, the deepest first, at most
// vyfiMaxPools. listed is how many held a tracked token.
func (t *Tracker) deepVyFiPools(ctx context.Context) (map[string]vyfi.Pool, int, error) {
	all, err := t.vyfi.list(ctx)
	if err != nil {
		return nil, 0, err
	}
	tracked := t.trackedAssets()
	byNFT := map[string]vyfi.Pool{}
	var nfts []koios.Asset
	for _, p := range all {
		if tracked[p.Assets[0]] || tracked[p.Assets[1]] {
			byNFT[p.NFTPolicy] = p
			nfts = append(nfts, koios.Asset{PolicyID: p.NFTPolicy})
		}
	}
	utxos, err := t.client.PoolUTxOs(ctx, "", nfts, nil)
	if err != nil {
		return nil, 0, err
	}
	type deep struct {
		def vyfi.Pool
		ada float64
	}
	var keep []deep
	for _, u := range utxos {
		for _, a := range u.AssetList {
			def, ok := byNFT[a.PolicyID]
			if !ok {
				continue
			}
			if p, err := vyfi.Parse(u, def); err == nil && p.AssetA.IsADA() && p.ReserveADA() >= MinPoolADA {
				keep = append(keep, deep{def, p.ReserveADA()})
			}
		}
	}
	sort.Slice(keep, func(i, j int) bool { return keep[i].ada > keep[j].ada })
	pools := map[string]vyfi.Pool{}
	for _, k := range keep[:min(len(keep), vyfiMaxPools)] {
		pools[k.def.Credential] = k.def
	}
	return pools, len(nfts), nil
}

// poolScripts is every pool script whose transactions are read: PoolScripts
// and the VyFinance pools' scripts.
func (t *Tracker) poolScripts(ctx context.Context) []string {
	pools := t.vyfiPools(ctx)
	if len(pools) == 0 {
		return PoolScripts
	}
	extra := make([]string, 0, len(pools))
	for cred := range pools {
		extra = append(extra, cred)
	}
	sort.Strings(extra)
	return append(slices.Clone(PoolScripts), extra...)
}

// dexFor is how the pool script cred is read: a DEX in otherScripts, or a
// VyFinance pool. Call after poolScripts (it does not ask the API).
func (t *Tracker) dexFor(cred string) (dexScript, bool) {
	if d, ok := otherScripts[cred]; ok {
		return d, true
	}
	t.vyfi.mu.Lock()
	def, ok := t.vyfi.pools[cred]
	t.vyfi.mu.Unlock()
	if !ok {
		return dexScript{}, false
	}
	return dexScript{dex: "VyFinance", parse: func(u koios.UTxO) (minswap.Pool, error) { return vyfi.Parse(u, def) }}, true
}
