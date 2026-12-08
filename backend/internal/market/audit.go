package market

import (
	"fmt"
	"strings"
	"time"
)

// Audit is how a token's Minswap V2 ADA pool volume over the last 24 hours
// was counted, trade by trade, so it can be checked against Minswap's own
// numbers (backend/tools/volumecheck). It is not shown on the site.
type Audit struct {
	Ticker string `json:"ticker"`
	// The volume and batches counted by "wallet" (each order split out), by
	// the orders' "offers" (both sides of a batch) or as the pool's "net"
	// change; and, not counted, the swaps of batches that also added or
	// removed liquidity ("skipped") and those inside deposits and
	// withdrawals ("zapped") (skipped.go).
	VolumeByMethod  map[string]float64 `json:"volume_by_method"`
	BatchesByMethod map[string]int     `json:"batches_by_method"`
	MissingTxs      []string           `json:"missing_txs"` // transactions on the pool never read (missingTxs)
	Trades          []AuditTrade       `json:"trades"`      // every trade counted, oldest first
}

// AuditTrade is one trade counted in the ADA pool.
type AuditTrade struct {
	Time   int64   `json:"time"` // unix seconds
	TxHash string  `json:"tx_hash"`
	Side   string  `json:"side"`
	ADA    float64 `json:"ada"`
	Method string  `json:"method"` // wallet, offers or net
}

// Audit returns the token's ADA pool audit for the last 24 hours.
func (t *Tracker) Audit(id string) (Audit, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	for _, s := range t.states {
		if strings.EqualFold(s.slug, id) {
			return s.audit(t.now().Add(-24 * time.Hour)), nil
		}
	}
	return Audit{}, fmt.Errorf("unknown token %q", id)
}

// audit adds up the ADA pool's trades and measures since cut. Call with t.mu held.
func (s *tokenState) audit(cut time.Time) Audit {
	a := Audit{Ticker: s.quote.Ticker, VolumeByMethod: map[string]float64{}, BatchesByMethod: map[string]int{},
		Trades: []AuditTrade{}}
	for _, tr := range s.trades {
		if tr.method == "" || tr.Time.Before(cut) { // another pool's trade, or older
			continue
		}
		a.VolumeByMethod[tr.method] += tr.AmountADA
		if tr.Fill == 0 {
			a.BatchesByMethod[tr.method]++
		}
		a.Trades = append(a.Trades, AuditTrade{Time: tr.Time.Unix(), TxHash: tr.TxHash, Side: tr.Side, ADA: tr.AmountADA, Method: tr.method})
	}
	for _, st := range s.history {
		if st.pool.LastSwap.Before(cut) {
			continue
		}
		for method, v := range map[string]float64{"skipped": st.skipped, "zapped": st.zapped} {
			if v > 0 {
				a.VolumeByMethod[method] += v
				a.BatchesByMethod[method]++
			}
		}
	}
	a.MissingTxs = missingTxs(s.history, cut.Unix())
	return a
}
