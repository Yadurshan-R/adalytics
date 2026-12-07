package market

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/sundae"
)

// sundaeOutput is a SundaeSwap V3 ADA/SNEK pool output with chosen LP
// supply, gross lovelace, SNEK and protocol fees (lovelace held for the
// protocol, not part of the reserve).
func sundaeOutput(t *testing.T, hash, lp, lovelace, snek, fees string) koios.TxOutput {
	t.Helper()
	raw := `{"tx_hash":"` + hash + `","tx_index":0,"value":"` + lovelace + `",
	  "payment_addr":{"bech32":"addr1w8sundaepool","cred":"` + sundae.PoolCredential + `"},
	  "asset_list":[
	    {"policy_id":"279c909f348e533da5808898f87f9a14bb2c3dfbbacccd631d927a3f","asset_name":"534e454b","decimals":0,"quantity":"` + snek + `"},
	    {"policy_id":"` + sundae.PoolCredential + `","asset_name":"000de1405e","decimals":0,"quantity":"1"}],
	  "inline_datum":{"bytes":"","value":{"constructor":0,"fields":[
	    {"bytes":"5e"},
	    {"list":[{"list":[{"bytes":""},{"bytes":""}]},{"list":[{"bytes":"279c909f348e533da5808898f87f9a14bb2c3dfbbacccd631d927a3f"},{"bytes":"534e454b"}]}]},
	    {"int":` + lp + `},{"int":30},{"int":30},{"constructor":1,"fields":[]},{"int":0},{"int":` + fees + `}]}}}`
	var out koios.TxOutput
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestSundaeSwapsCountInVolume checks that a scoop in a SundaeSwap V3 ADA
// pool counts in SNEK's volume with the exact ADA that moved, labelled
// SundaeSwap V3: the scooper's fee, which goes to protocol_fees, is not
// volume.
func TestSundaeSwapsCountInVolume(t *testing.T) {
	f := &fake{t: t, tip: 14030000}
	f.txs = []fakeTx{
		{hash: "a1", height: 14029600, time: testNow.Add(-2 * time.Hour).Unix(), outs: []koios.TxOutput{swapAt(t, "a1", "1977518866875")}},
		{hash: "s1", height: 14029650, time: testNow.Add(-100 * time.Minute).Unix(), outs: []koios.TxOutput{sundaeOutput(t, "s1", "9000", "50002000000", "17000000", "2000000")}},
		// A scoop: a wallet pays ₳1,000 for 300,000 SNEK; ₳1 of fee goes to the protocol.
		{hash: "s2", height: 14029700, time: testNow.Add(-90 * time.Minute).Unix(), ins: []koios.TxOutput{sundaeOutput(t, "s1", "9000", "50002000000", "17000000", "2000000")}, outs: []koios.TxOutput{sundaeOutput(t, "s2", "9000", "51003000000", "16700000", "3000000")}},
		{hash: "a2", height: 14029900, time: testNow.Add(-30 * time.Minute).Unix(), outs: []koios.TxOutput{swapAt(t, "a2", "2000000000000")}},
	}
	f.pools = []koios.UTxO{swapAt(t, "a2", "2000000000000").UTxO(koios.Tx{BlockHeight: 14029900, TxTimestamp: f.txs[3].time})}
	tr := newTracker(t, f)
	tr.refresh(context.Background())

	q := tr.Quotes()[0]
	if got := q.VolumeByDEX["SundaeSwap V3"]; got != 1000 {
		t.Errorf("SundaeSwap V3 volume %v, want 1000 (the scooper's fee is not volume)", got)
	}
	if got := q.VolumeByPair["SundaeSwap V3 ADA"]; got != 1000 {
		t.Errorf("volume by pair %v, want 1000 under \"SundaeSwap V3 ADA\"", q.VolumeByPair)
	}
	if want := 22481.133125 + 1000; math.Abs(q.Volume24hADA-want) > 1e-6 {
		t.Errorf("24h volume %v, want %v", q.Volume24hADA, want)
	}
}

// sundaeOrderInput is a swap order for the "5e" pool offering amount of one
// asset (policy "" for ADA), waiting at the order script.
func sundaeOrderInput(t *testing.T, hash, policy, name, amount string) koios.TxOutput {
	t.Helper()
	raw := `{"tx_hash":"` + hash + `","tx_index":0,"value":"5000000",
	  "payment_addr":{"bech32":"addr1z8sundaeorder","cred":"` + sundae.OrderScripts[0] + `"},"asset_list":[],
	  "inline_datum":{"bytes":"","value":{"constructor":0,"fields":[
	    {"constructor":0,"fields":[{"bytes":"5e"}]},{"constructor":0,"fields":[{"bytes":"aa"}]},{"int":1000000},
	    {"constructor":0,"fields":[{"constructor":0,"fields":[]},{"constructor":0,"fields":[]}]},
	    {"constructor":1,"fields":[{"list":[{"bytes":"` + policy + `"},{"bytes":"` + name + `"},{"int":` + amount + `}]},{"list":[{"bytes":""},{"bytes":""},{"int":1}]}]},
	    {"constructor":0,"fields":[]}]}}}`
	var out koios.TxOutput
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestScoopSplitsIntoBuysAndSells: one scoop fills a buy (₳1,000 offered,
// 300,000 SNEK received) and a sell (500,000 SNEK offered, ₳1,600 received).
// The pool only shows the net (₳600 out, 200,000 SNEK in); the offers in the
// order datums give both sides exactly: ₳2,600 of volume in two trades.
func TestScoopSplitsIntoBuysAndSells(t *testing.T) {
	f := &fake{t: t, tip: 14030000}
	before := sundaeOutput(t, "s1", "9000", "50002000000", "17000000", "2000000")
	f.txs = []fakeTx{
		{hash: "a1", height: 14029600, time: testNow.Add(-2 * time.Hour).Unix(), outs: []koios.TxOutput{swapAt(t, "a1", "1977518866875")}},
		{hash: "s2", height: 14029700, time: testNow.Add(-90 * time.Minute).Unix(),
			ins: []koios.TxOutput{before, sundaeOrderInput(t, "o1", "", "", "1000000000"),
				sundaeOrderInput(t, "o2", "279c909f348e533da5808898f87f9a14bb2c3dfbbacccd631d927a3f", "534e454b", "500000")},
			outs: []koios.TxOutput{sundaeOutput(t, "s2", "9000", "49404000000", "17200000", "4000000")}},
		{hash: "a2", height: 14029900, time: testNow.Add(-30 * time.Minute).Unix(), outs: []koios.TxOutput{swapAt(t, "a2", "2000000000000")}},
	}
	f.pools = []koios.UTxO{swapAt(t, "a2", "2000000000000").UTxO(koios.Tx{BlockHeight: 14029900, TxTimestamp: f.txs[2].time})}
	tr := newTracker(t, f)
	tr.refresh(context.Background())
	if got := tr.Quotes()[0].VolumeByDEX["SundaeSwap V3"]; got != 2600 {
		t.Errorf("SundaeSwap V3 volume %v, want 2600 (both sides of the scoop)", got)
	}
	_, trades, _ := tr.Trades("snek", 50)
	var sides []string
	for _, tr := range trades {
		if tr.DEX == "SundaeSwap V3" {
			sides = append(sides, fmt.Sprintf("%s %.0f SNEK ₳%.0f", tr.Side, tr.AmountToken, tr.AmountADA))
		}
	}
	if got := strings.Join(sides, ", "); got != "sell 500000 SNEK ₳1600, buy 300000 SNEK ₳1000" && got != "buy 300000 SNEK ₳1000, sell 500000 SNEK ₳1600" {
		t.Errorf("scoop trades: %s", got)
	}
}
