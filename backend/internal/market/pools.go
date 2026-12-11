package market

import (
	"context"
	"math/big"
	"sort"
	"sync"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// txInfoBatch is how many transactions one tx_info request reads. DEX batch
// transactions are large (every order's inputs and datums): 50 came to about
// 500 KB and Koios often cut the connection before the end.
const txInfoBatch = 25

// readPools reads transactions with tx_info (txInfoBatch per request, several requests
// at a time: KOIOS_PARALLEL) and returns, for each token, the pool state after each of its
// transactions, oldest first.
func (t *Tracker) readPools(ctx context.Context, txs []koios.ListedTx, progress func(done, total int)) (map[*tokenState][]poolState, error) {
	byLP := map[string]*tokenState{}
	for _, s := range t.states {
		byLP[s.lp.AssetName] = s
	}

	batches := make([][]koios.Tx, (len(txs)+txInfoBatch-1)/txInfoBatch)
	var mu sync.Mutex
	done := 0
	err := koios.Parallel(ctx, len(batches), t.client.Workers(), func(i int) error {
		start, end := i*txInfoBatch, min(i*txInfoBatch+txInfoBatch, len(txs))
		hashes := make([]string, 0, end-start)
		for _, tx := range txs[start:end] {
			hashes = append(hashes, tx.TxHash)
		}
		batch, err := t.client.TxInfo(ctx, hashes)
		if err != nil {
			return err
		}
		mu.Lock()
		batches[i] = batch
		done += end - start
		if progress != nil {
			progress(done, len(txs))
		}
		mu.Unlock()
		return nil
	})
	if err != nil {
		return nil, err
	}
	var all []koios.Tx
	for _, b := range batches {
		all = append(all, b...)
	}
	t.addBatchOrders(ctx, all) // only for batches where one wallet placed several orders

	tracked := t.trackedAssets()
	found := map[*tokenState][]poolState{}
	cross := map[string][]poolState{} // token/token pools with a tracked token (crosspools.go)
	for _, tx := range all {
		for _, o := range tx.Outputs {
			if key, st, ok := otherPool(tx, o, tracked, t.dexFor); ok { // another DEX (dexes.go)
				cross[key] = append(cross[key], st)
				continue
			}
			if o.PaymentAddr.Cred != minswap.PoolCredential {
				continue
			}
			p, err := minswap.Parse(o.UTxO(tx))
			if err != nil {
				continue
			}
			if !p.AssetA.IsADA() && (tracked[p.AssetA] || tracked[p.AssetB]) {
				st := stateOf(tx, o, p, minswap.Parse)
				st.cfills = crossFillsFrom(tx, p)
				if _, _, pools := ordersAndPayouts(tx); pools == 1 { // not a routed swap through several pools
					st.offers = batchOffers(tx, p, minswapOrder)
				}
				cross[p.LPAsset.AssetName] = append(cross[p.LPAsset.AssetName], st)
				continue
			}
			s, ok := byLP[p.LPAsset.AssetName]
			if !ok || !p.IsADAPair(s.token.Asset) {
				continue
			}
			st := poolState{
				pool: s.token.withDecimals(p), height: tx.BlockHeight, order: chainOrder(tx.BlockHeight, tx.TxBlockIndex),
				before: spentPool(tx, o.PaymentAddr.Cred, p.LPAsset, minswap.Parse), // for the TVL 24 hours ago (tvl.go)
				fills:  fillsFrom(tx, s.token.Asset, p.LPAsset),
			}
			if _, _, pools := ordersAndPayouts(tx); st.fills == nil && pools == 1 { // not split by wallet: by its orders' offers
				st.offers = batchOffers(tx, p, minswapOrder)
			}
			found[s] = append(found[s], st)
		}
	}
	for _, states := range found {
		sort.SliceStable(states, func(i, j int) bool { return states[i].order < states[j].order })
	}
	t.addCrossStates(cross)
	return found, nil
}

// merge adds pool states to a token's history (skipping ones it already has),
// keeps the history in chain order and rebuilds prices, volume and trades.
// It returns how many states were new. Call with t.mu held.
func (t *Tracker) merge(s *tokenState, states []poolState) int {
	if s.refs == nil {
		s.refs = map[string]bool{}
	}
	added := 0
	for _, st := range states {
		if s.refs[st.pool.UTxO] {
			// The pool as found at startup has no fills and no place in its
			// block; the transaction that made it has both, so it replaces it.
			if !st.current && replaceCurrent(s, st) {
				added++
			}
			continue
		}
		s.refs[st.pool.UTxO] = true
		s.history = append(s.history, st)
		added++
	}
	if added == 0 {
		return 0
	}
	sort.SliceStable(s.history, func(i, j int) bool { return s.history[i].order < s.history[j].order })
	t.rebuild(s)
	return added
}

// rebuild works out a token's price points, volume and trades from its pool
// history, drops history older than the kept span (keeping the last state
// before it, so the price at the start is known) and updates the quote from the
// newest pool state. Call with t.mu held.
func (t *Tracker) rebuild(s *tokenState) {
	now := t.now()
	cut := now.Add(-t.span).Unix()
	drop := 0
	for drop+1 < len(s.history) && s.history[drop+1].pool.LastSwap.Unix() <= cut {
		delete(s.refs, s.history[drop].pool.UTxO)
		drop++
	}
	if drop > 0 {
		s.history = append([]poolState(nil), s.history[drop:]...)
	}

	s.points, s.trades = s.points[:0], s.trades[:0]
	var prev *minswap.Pool
	for i := range s.history {
		p := &s.history[i].pool
		var trades []Trade
		// A swap moves ADA in or out without changing the LP supply; adding or
		// removing liquidity changes the LP supply and is not a trade.
		if prev != nil && p.Liquidity.Cmp(prev.Liquidity) == 0 {
			diffA := new(big.Int).Sub(p.ReserveA, prev.ReserveA)
			diffB := new(big.Int).Sub(p.ReserveB, prev.ReserveB)
			trades = tradesFrom(*p, s.history[i].fills, s.history[i].offers, diffA, diffB)
		} else if prev == nil && p.LastSwap.Unix() > cut {
			// The oldest state loaded (only the newest hour, just after a start)
			// has no state before it to compare with, but its own transaction
			// already says who traded what (fills), so its trades count too.
			trades = tradesFrom(*p, s.history[i].fills, nil, new(big.Int), new(big.Int))
		}
		s.trades = append(s.trades, trades...)
		s.points = append(s.points, pointOf(p, trades, len(s.history[i].fills) > 0)) // volume of every order, wicks (points.go)
		prev = p
	}
	pp := s.pricePool() // a deeper pool the price follows, if any (poolprices.go)
	if pp != nil {
		s.repricePoints(pp)
	}
	s.addCross(cut) // swaps in token/token pools, valued at the prices above (crosspools.go)

	last := s.history[len(s.history)-1]
	p := last.pool
	lastSwap := p.LastSwap
	s.lastHeight = last.height
	s.poolRef = p.UTxO
	s.quote.Status, s.quote.Error = "live", ""
	s.quote.PriceADA = p.PriceADA()
	if pp != nil {
		if _, price, ok := s.adaPrice(pp.history[len(pp.history)-1].pool); ok {
			s.quote.PriceADA = price
		}
	}
	s.quote.ReserveADA = p.ReserveADA()
	s.quote.ReserveToken = p.ReserveToken()
	s.quote.Decimals = p.DecimalsB
	s.quote.LastSwap = &lastSwap
}
