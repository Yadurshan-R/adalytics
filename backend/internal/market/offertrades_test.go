package market

import (
	"encoding/json"
	"math/big"
	"testing"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// adaSnekPool is a Minswap V2 ADA/SNEK pool (SNEK has 0 decimals) whose
// last batch was transaction "b".
func adaSnekPool() minswap.Pool {
	return minswap.Pool{AssetB: snekAsset, LPAsset: koios.Asset{PolicyID: minswap.LPPolicy, AssetName: "aa"},
		UTxO: "b#0", LastSwap: testNow}
}

// TestUnsplitBatchCountsBothSides: a batch the wallets could not be told
// apart in, where buyers offered ₳1,000 and sellers 500,000 SNEK. The pool
// kept ₳100 and gave out 50,000 SNEK net, so the buyers got 550,000 SNEK and
// the sellers ₳900. That is ₳1,900 of volume, not the ₳100 net change.
func TestUnsplitBatchCountsBothSides(t *testing.T) {
	p := adaSnekPool()
	offers := []*big.Int{big.NewInt(1_000_000_000), big.NewInt(500_000)}
	got := tradesFrom(p, nil, offers, big.NewInt(100_000_000), big.NewInt(-50_000))
	if len(got) != 2 || got[0].Side != "buy" || got[0].AmountADA != 1000 || got[0].AmountToken != 550_000 ||
		got[1].Side != "sell" || got[1].AmountADA != 900 || got[1].AmountToken != 500_000 || got[1].Fill != 1 {
		t.Fatalf("trades %+v, want a ₳1,000 buy of 550,000 and a ₳900 sell of 500,000", got)
	}
	if got[0].method != "offers" || got[1].method != "offers" {
		t.Errorf("counted as %q and %q, want offers (volume_24h_by_method)", got[0].method, got[1].method)
	}
	// A pool change that does not fit the offers (it kept more SNEK than the
	// sellers offered) falls back to one trade of the net change.
	if got := tradesFrom(p, nil, offers, big.NewInt(-100_000_000), big.NewInt(600_000)); len(got) != 1 || got[0].AmountADA != 100 || got[0].method != "net" {
		t.Errorf("trades %+v, want the net change alone", got)
	}
}

// minswapOrderInput is a Minswap V2 order for pool p holding lovelace, with
// swap-exact-in step step.
func minswapOrderInput(t *testing.T, p minswap.Pool, lovelace, step string) koios.TxOutput {
	t.Helper()
	addr := `{"constructor":0,"fields":[{"constructor":0,"fields":[{"bytes":"ab"}]},{"constructor":1,"fields":[]}]}`
	raw := `{"tx_hash":"o","tx_index":0,"value":"` + lovelace + `","inline_datum":{"bytes":"","value":{"constructor":0,"fields":[
	  {"int":0},` + addr + `,{"int":0},` + addr + `,{"int":0},
	  {"constructor":0,"fields":[{"bytes":"` + p.LPAsset.PolicyID + `"},{"bytes":"` + p.LPAsset.AssetName + `"}]},` + step + `]}}}`
	var out koios.TxOutput
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestMinswapOrderOffersADA: a buy of SNEK for "all its ADA minus ₳5" in an
// order holding ₳1,005 offers ₳1,000 (the batcher fee comes on top); a
// specific ₳250 offers ₳250.
func TestMinswapOrderOffersADA(t *testing.T) {
	p := adaSnekPool()
	all := `{"constructor":0,"fields":[{"constructor":1,"fields":[]},{"constructor":1,"fields":[{"int":5000000}]},{"int":1},{"constructor":0,"fields":[]}]}`
	forPool, swap, side, amount := minswapOrder(minswapOrderInput(t, p, "1005000000", all), p)
	if !forPool || !swap || side != 0 || amount.Int64() != 1_000_000_000 {
		t.Errorf("all: forPool %v swap %v side %d amount %v, want ₳1,000 of side 0", forPool, swap, side, amount)
	}
	specific := `{"constructor":0,"fields":[{"constructor":1,"fields":[]},{"constructor":0,"fields":[{"int":250000000}]},{"int":1},{"constructor":0,"fields":[]}]}`
	if _, _, _, amount := minswapOrder(minswapOrderInput(t, p, "260000000", specific), p); amount.Int64() != 250_000_000 {
		t.Errorf("specific: amount %v, want ₳250", amount)
	}
}
