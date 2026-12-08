package market

import (
	"testing"
	"time"

	"cardano-analytics/internal/minswap"
)

// TestAudit: of four trades, an ADA pool buy and the two sides of a batch
// split by offers are in the audit (₳100 by wallet, ₳300 by offers in one
// batch), but not a trade in another pool, nor one older than 24 hours. A
// batch with ₳50 of swaps left out because it changed the liquidity counts
// as skipped, and its transaction, which made no trade, as untraded.
func TestAudit(t *testing.T) {
	cut := testNow.Add(-24 * time.Hour)
	at := testNow.Add(-time.Hour)
	s := &tokenState{trades: []Trade{
		{Time: cut.Add(-time.Hour), AmountADA: 999, method: "wallet"},
		{Time: at, AmountADA: 100, TxHash: "a", Side: "buy", method: "wallet"},
		{Time: at, AmountADA: 200, TxHash: "b", Side: "buy", method: "offers"},
		{Time: at, AmountADA: 100, TxHash: "b", Side: "sell", Fill: 1, method: "offers"},
		{Time: at, AmountADA: 70, DEX: "Danogo"},
	}, history: []poolState{{pool: minswap.Pool{UTxO: "c#0", LastSwap: at}, skipped: 50}, {pool: minswap.Pool{UTxO: "a#0", LastSwap: at}}}}
	a := s.audit(cut)
	if a.VolumeByMethod["wallet"] != 100 || a.VolumeByMethod["offers"] != 300 || a.BatchesByMethod["offers"] != 1 || len(a.Trades) != 3 {
		t.Errorf("audit %+v, want ₳100 by wallet, ₳300 by offers in 1 batch, 3 trades", a)
	}
	if len(a.Untraded) != 1 || a.Untraded[0].TxHash != "c" {
		t.Errorf("untraded %+v, want transaction c alone (a made a trade)", a.Untraded)
	}
	if a.VolumeByMethod["skipped"] != 50 || a.BatchesByMethod["skipped"] != 1 {
		t.Errorf("skipped ₳%v in %d batches, want ₳50 in 1", a.VolumeByMethod["skipped"], a.BatchesByMethod["skipped"])
	}
}
