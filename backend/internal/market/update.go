package market

import (
	"context"

	"cardano-analytics/internal/koios"
)

// update checks the chain tip and, with utxo_info (50 pools per request), which
// pools were spent (a swap happened) since the previous check. Only then it
// lists the pools' transactions since that check (credential_txs, every pool
// script at once: PoolScripts) and takes the new pool states. Once
// token/token pools or other DEXes are followed (crosspools.go), it lists them
// every check, as a swap there spends none of the Minswap ADA pools.
func (t *Tracker) update(ctx context.Context) {
	t.mu.RLock()
	known := t.tracked()
	refs := make([]string, len(known))
	for i, s := range known {
		refs[i] = s.poolRef
	}
	t.mu.RUnlock()
	if len(known) == 0 {
		return
	}

	tip, err := t.client.Tip(ctx)
	if err != nil {
		t.failAll(err)
		return
	}
	var utxos []koios.UTxO
	for start := 0; start < len(refs); start += 50 {
		batch, err := t.client.UTxOInfo(ctx, refs[start:min(start+50, len(refs))])
		if err != nil {
			t.failAll(err)
			return
		}
		utxos = append(utxos, batch...)
	}
	unspent := map[string]bool{}
	for _, u := range utxos {
		if !u.IsSpent {
			unspent[u.Ref()] = true
		}
	}

	// A pool spent now was spent after the previous check, so its swap is in a
	// block from lastCheck on (minus a few blocks of safety margin).
	since := t.lastCheck - 3
	t.lastCheck = tip.BlockHeight
	fromHeight, spent := 0, 0
	t.mu.Lock()
	cross := len(t.cross) > 0
	for i, s := range known {
		if unspent[refs[i]] {
			continue
		}
		spent++
		if s.readFrom == 0 {
			s.readFrom = max(since, s.lastHeight+1)
		}
		if fromHeight == 0 || s.readFrom < fromHeight {
			fromHeight = s.readFrom
		}
	}
	t.mu.Unlock()

	if cross && (fromHeight == 0 || since < fromHeight) {
		fromHeight = since // token/token pools: everything since the previous check
	}
	found := map[*tokenState][]poolState{}
	if spent > 0 || cross {
		txs, err := t.client.CredentialTxs(ctx, t.poolScripts(ctx), fromHeight, nil)
		if err != nil {
			t.failAll(err)
			return
		}
		if found, err = t.readPools(ctx, txs, nil); err != nil {
			t.failAll(err)
			return
		}
	}

	changed := 0
	for _, s := range known {
		t.mu.Lock()
		var fresh []poolState
		for _, st := range found[s] {
			if st.height > s.lastHeight {
				fresh = append(fresh, st)
			}
		}
		if len(fresh) == 0 {
			// No swap, or Koios has not indexed the swap's block yet (then the
			// pool stays "spent" and is read again next minute).
			now := t.now()
			s.quote.UpdatedAt, s.quote.Error = &now, ""
			t.mu.Unlock()
			continue
		}
		changed++
		prev := s.quote.PriceADA
		t.merge(s, fresh)
		s.readFrom = 0
		q := s.quote
		t.mu.Unlock()
		t.log.Printf("  %-8s %-16s %-9s %d swap%s",
			q.Ticker, FormatADA(q.PriceADA), change(prev, q.PriceADA), len(fresh), plural(len(fresh)))
	}
	t.log.Printf("Checked %d pools: %d had new swaps", len(known), changed)
}
