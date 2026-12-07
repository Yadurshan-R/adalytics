package market

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"

	"cardano-analytics/internal/danogo"
	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
	"cardano-analytics/internal/sundae"
	"cardano-analytics/internal/wingriders"
)

// danogoOutput is a Danogo ADA/SNEK pool output with chosen LP supply and
// gross ADA and SNEK. Fees held in the pool: 2 ADA platform fee on the ADA
// side, plus the 3 ADA kept and 1 ADA of swap fees (danogo package).
func danogoOutput(t *testing.T, hash, lp, lovelace, snek string) koios.TxOutput {
	t.Helper()
	raw := `{"tx_hash":"` + hash + `","tx_index":0,"value":"` + lovelace + `",
	  "payment_addr":{"bech32":"addr1x8danogopool","cred":"` + danogo.PoolCredential + `"},
	  "asset_list":[
	    {"policy_id":"279c909f348e533da5808898f87f9a14bb2c3dfbbacccd631d927a3f","asset_name":"534e454b","decimals":0,"quantity":"` + snek + `"},
	    {"policy_id":"` + danogo.PoolCredential + `","asset_name":"5e5e","decimals":0,"quantity":"1"}],
	  "inline_datum":{"bytes":"","value":{"constructor":0,"fields":[
	    {"list":[{"bytes":""},{"bytes":""}]},
	    {"list":[{"bytes":"279c909f348e533da5808898f87f9a14bb2c3dfbbacccd631d927a3f"},{"bytes":"534e454b"}]},
	    {"int":30},{"int":2000000},{"int":0},{"int":1000000},
	    {"constructor":0,"fields":[{"int":1},{"int":2}]},{"constructor":0,"fields":[{"int":3},{"int":2}]},
	    {"int":0},{"int":0},{"int":` + lp + `},{"int":1100}]}}}`
	var out koios.TxOutput
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestDanogoSwapsCountInVolume checks that a swap in a Danogo ADA pool counts
// in SNEK's volume with the exact ADA that moved, labelled Danogo, and that
// adding liquidity there is not a trade.
func TestDanogoSwapsCountInVolume(t *testing.T) {
	f := &fake{t: t, tip: 14030000}
	f.txs = []fakeTx{
		{hash: "a1", height: 14029600, time: testNow.Add(-2 * time.Hour).Unix(), outs: []koios.TxOutput{swapAt(t, "a1", "1977518866875")}},
		{hash: "d1", height: 14029650, time: testNow.Add(-100 * time.Minute).Unix(), outs: []koios.TxOutput{danogoOutput(t, "d1", "5000", "100006000000", "35000000")}},
		// A wallet pays ₳1,500 for 500,000 SNEK.
		{hash: "d2", height: 14029700, time: testNow.Add(-90 * time.Minute).Unix(), ins: []koios.TxOutput{danogoOutput(t, "d1", "5000", "100006000000", "35000000")}, outs: []koios.TxOutput{danogoOutput(t, "d2", "5000", "101506000000", "34500000")}},
		// Liquidity added: the LP supply changes. Not a trade.
		{hash: "d3", height: 14029750, time: testNow.Add(-80 * time.Minute).Unix(), ins: []koios.TxOutput{danogoOutput(t, "d2", "5000", "101506000000", "34500000")}, outs: []koios.TxOutput{danogoOutput(t, "d3", "6000", "121806000000", "41400000")}},
		{hash: "a2", height: 14029900, time: testNow.Add(-30 * time.Minute).Unix(), outs: []koios.TxOutput{swapAt(t, "a2", "2000000000000")}},
	}
	f.pools = []koios.UTxO{swapAt(t, "a2", "2000000000000").UTxO(koios.Tx{BlockHeight: 14029900, TxTimestamp: f.txs[4].time})}
	tr := newTracker(t, f)
	tr.refresh(context.Background())

	q := tr.Quotes()[0]
	if want := 22481.133125 + 1500; math.Abs(q.Volume24hADA-want) > 1e-6 {
		t.Errorf("24h volume %v, want %v (the Minswap swap plus the ₳1,500 Danogo swap)", q.Volume24hADA, want)
	}
	if want := 2000000.0 / 744260765; math.Abs(q.PriceADA-want) > 1e-12 {
		t.Errorf("price %v, want %v: the price comes from the Minswap ADA pool", q.PriceADA, want)
	}
	_, trades, err := tr.Trades("snek", 50)
	if err != nil {
		t.Fatal(err)
	}
	var dano []Trade
	for _, tr := range trades {
		if tr.DEX != "" {
			dano = append(dano, tr)
		}
	}
	if len(dano) != 1 {
		t.Fatalf("%d Danogo trades, want 1 (adding liquidity is not a trade): %+v", len(dano), dano)
	}
	if got := dano[0]; got.DEX != "Danogo" || got.Via != "" || got.Side != "buy" || got.AmountADA != 1500 ||
		got.AmountToken != 500000 || math.Abs(got.PriceADA-0.003) > 1e-12 || got.TxHash != "d2" {
		t.Errorf("Danogo trade %+v", got)
	}
}

// TestMissedTransactionLosesOnlyItsOwnSwap: a buy (d2) is never listed, then
// a sell (d3) spends the pool d2 left. The sell is still counted in full
// (₳1,400), because it is measured from its own input to its own output.
// Measured from the last state read (d1), the buy and the sell would net to
// ₳100 and no swap at all.
func TestMissedTransactionLosesOnlyItsOwnSwap(t *testing.T) {
	f := &fake{t: t, tip: 14030000}
	f.txs = []fakeTx{
		{hash: "a1", height: 14029600, time: testNow.Add(-2 * time.Hour).Unix(), outs: []koios.TxOutput{swapAt(t, "a1", "1977518866875")}},
		{hash: "d1", height: 14029650, time: testNow.Add(-100 * time.Minute).Unix(), outs: []koios.TxOutput{danogoOutput(t, "d1", "5000", "100006000000", "35000000")}},
		{hash: "d3", height: 14029750, time: testNow.Add(-80 * time.Minute).Unix(),
			ins:  []koios.TxOutput{danogoOutput(t, "d2", "5000", "101506000000", "34500000")},
			outs: []koios.TxOutput{danogoOutput(t, "d3", "5000", "100106000000", "35000000")}},
		{hash: "a2", height: 14029900, time: testNow.Add(-30 * time.Minute).Unix(), outs: []koios.TxOutput{swapAt(t, "a2", "2000000000000")}},
	}
	f.pools = []koios.UTxO{swapAt(t, "a2", "2000000000000").UTxO(koios.Tx{BlockHeight: 14029900, TxTimestamp: f.txs[3].time})}
	tr := newTracker(t, f)
	tr.refresh(context.Background())
	if got := tr.Quotes()[0].VolumeByDEX["Danogo"]; got != 1400 {
		t.Errorf("Danogo volume %v, want 1400: the sell alone", got)
	}
}

// TestEveryPoolScriptIsRead: each pool script listed once, Minswap V2's
// first, and every other one with a parser and a DEX name.
func TestEveryPoolScriptIsRead(t *testing.T) {
	if PoolScripts[0] != minswap.PoolCredential || len(PoolScripts) != 1+len(otherScripts) {
		t.Fatalf("PoolScripts %v", PoolScripts)
	}
	seen := map[string]bool{}
	for _, cred := range PoolScripts[1:] {
		d := otherScripts[cred]
		if seen[cred] || d.parse == nil || d.dex == "" {
			t.Errorf("script %s: listed twice or no parser or DEX", cred)
		}
		seen[cred] = true
	}
	for _, cred := range []string{minswap.V1Credential, minswap.StablePools[0].Credential, wingriders.PoolCredential, sundae.V4Credential} {
		if !seen[cred] {
			t.Errorf("script %s is not read", cred)
		}
	}
}
