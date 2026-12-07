package market

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"

	"cardano-analytics/internal/koios"
)

// crossOutput is the real SNEK/MIN pool from testdata (asset A SNEK with 0
// decimals, asset B MIN with 6) with a chosen LP supply and reserves.
func crossOutput(t *testing.T, txHash, liquidity, reserveSNEK, reserveMIN string) koios.TxOutput {
	out := otherOutput(t, txHash)
	out.PaymentAddr.Bech32 = PoolAddress
	datum := *out.InlineDatum
	datum.Value.Fields = append([]koios.PlutusData(nil), datum.Value.Fields...)
	l, a, b := json.Number(liquidity), json.Number(reserveSNEK), json.Number(reserveMIN)
	datum.Value.Fields[3] = koios.PlutusData{Int: &l}
	datum.Value.Fields[4] = koios.PlutusData{Int: &a}
	datum.Value.Fields[5] = koios.PlutusData{Int: &b}
	out.InlineDatum = &datum
	return out
}

// TestCrossPoolSwapsCountInVolume checks that a swap in a token/token pool
// (SNEK/MIN) counts in SNEK's trades and volume, valued at SNEK's ADA price at
// that moment, and that adding liquidity there is not a trade.
func TestCrossPoolSwapsCountInVolume(t *testing.T) {
	f := &fake{t: t, tip: 14030000}
	f.txs = []fakeTx{
		{hash: "a1", height: 14029600, time: testNow.Add(-2 * time.Hour).Unix(), outs: []koios.TxOutput{swapAt(t, "a1", "1977518866875")}},
		{hash: "c1", height: 14029650, time: testNow.Add(-100 * time.Minute).Unix(), outs: []koios.TxOutput{crossOutput(t, "c1", "478542640", "1265219", "205293943067")}},
		// A wallet pays 1,640 MIN for 10,000 SNEK: SNEK out of the pool, MIN in.
		{hash: "c2", height: 14029700, time: testNow.Add(-90 * time.Minute).Unix(), ins: []koios.TxOutput{crossOutput(t, "c1", "478542640", "1265219", "205293943067")}, outs: []koios.TxOutput{crossOutput(t, "c2", "478542640", "1255219", "206933943067")}},
		// Liquidity added: both reserves and the LP supply go up. Not a trade.
		{hash: "c3", height: 14029750, time: testNow.Add(-80 * time.Minute).Unix(), ins: []koios.TxOutput{crossOutput(t, "c2", "478542640", "1255219", "206933943067")}, outs: []koios.TxOutput{crossOutput(t, "c3", "480000000", "1259000", "207550000000")}},
		{hash: "a2", height: 14029900, time: testNow.Add(-30 * time.Minute).Unix(), outs: []koios.TxOutput{swapAt(t, "a2", "2000000000000")}},
	}
	f.pools = []koios.UTxO{swapAt(t, "a2", "2000000000000").UTxO(koios.Tx{BlockHeight: 14029900, TxTimestamp: f.txs[4].time})}
	tr := newTracker(t, f)
	tr.refresh(context.Background())

	q := tr.Quotes()[0]
	price := 1977518.866875 / float64(snekAt("1977518866875").Int64()) // SNEK's ADA price when c2 happened (after a1)
	if want := 22481.133125 + 10000*price; math.Abs(q.Volume24hADA-want) > 1e-6 {
		t.Errorf("24h volume %v, want %v (the ADA pool's swap plus 10,000 SNEK at %v)", q.Volume24hADA, want, price)
	}
	if want := 2000000.0 / 744260765; math.Abs(q.PriceADA-want) > 1e-12 {
		t.Errorf("price %v, want %v: the price comes from the ADA pool only", q.PriceADA, want)
	}

	_, trades, err := tr.Trades("snek", 50)
	if err != nil {
		t.Fatal(err)
	}
	var via []Trade
	for _, tr := range trades {
		if tr.Via != "" {
			via = append(via, tr)
		}
	}
	if len(via) != 1 {
		t.Fatalf("%d token/token trades, want 1 (the liquidity deposit is not a trade): %+v", len(via), via)
	}
	if got := via[0]; got.Via != "MIN" || got.Side != "buy" || got.AmountToken != 10000 || got.TxHash != "c2" || got.Wallet != "" ||
		math.Abs(got.AmountADA-10000*price) > 1e-6 {
		t.Errorf("token/token trade %+v", got)
	}
}

func TestAssetLabel(t *testing.T) {
	for _, c := range []struct {
		asset koios.Asset
		want  string
	}{
		{koios.Asset{PolicyID: "29d222ce763455e3d7a09a665ce554f00ac89d2e99a1a83d267170c6", AssetName: "4d494e"}, "MIN"},
		{koios.Asset{PolicyID: "1f3aec8bfe7ea4fe14c5f121e2a92e301afe414147860d557cac7e34", AssetName: "5553444378"}, "USDCx"},
		{koios.Asset{PolicyID: "c48cbb3d5e57ed56e276bc45f99ab39abe94e6cd7ac39fb402da47ad", AssetName: "0014df105553444d"}, "USDM"},
		{koios.Asset{PolicyID: "abcdef0123456789", AssetName: "00ff"}, "abcdef01"},
	} {
		if got := assetLabel(c.asset, nil); got != c.want {
			t.Errorf("assetLabel(%s) = %q, want %q", c.asset.AssetName, got, c.want)
		}
	}
}
