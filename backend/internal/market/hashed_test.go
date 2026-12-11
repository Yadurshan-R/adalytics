package market

import (
	"testing"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// at is an output at an address with a payment credential.
func at(addr, cred, hash string, index int) koios.TxOutput {
	var o koios.TxOutput
	o.PaymentAddr.Bech32, o.PaymentAddr.Cred, o.TxHash, o.TxIndex = addr, cred, hash, index
	return o
}

// TestHashedDatumIsFilled: an order at Minswap's order script carries its
// datum by hash; the transaction's contract for that input has the datum,
// which then reads as the order's inline datum.
func TestHashedDatumIsFilled(t *testing.T) {
	order := at("addr_order", minswap.OrderCredential, "o", 2)
	order.DatumHash = "ab12"
	zero := 0
	var c koios.Contract
	c.SpendsInput = &struct {
		TxHash  string `json:"tx_hash"`
		TxIndex int    `json:"tx_index"`
	}{"o", 2}
	c.Input.Datum.Value = koios.PlutusData{Constructor: &zero}
	tx := koios.Tx{Inputs: []koios.TxOutput{order}, Contracts: []koios.Contract{c}}
	if !hasHashedOrder(tx) {
		t.Fatal("an order with its datum by hash was not noticed")
	}
	fillHashedDatums(&tx)
	if d := tx.Inputs[0].InlineDatum; d == nil || d.Value.Constructor == nil {
		t.Errorf("datum not filled: %+v", d)
	}
}

// TestCarriedLimitOrder: a limit order filled in part goes back to its own
// address with what is left; it counts as an order with that output as its
// payout. The batcher's own coins, in and out at one address, do not.
func TestCarriedLimitOrder(t *testing.T) {
	limit := at("addr_limit", minswap.OrderCredential, "l", 0)
	batcher := at("addr_batcher", "beef", "b", 0)
	tx := koios.Tx{
		Inputs:  []koios.TxOutput{limit, batcher},
		Outputs: []koios.TxOutput{at("addr_limit", minswap.OrderCredential, "", 0), at("addr_batcher", "beef", "", 1)},
	}
	orders, payouts, _ := ordersAndPayouts(tx)
	if len(orders) != 1 || orders[0].TxHash != "l" || len(payouts) != 1 || payouts[0].PaymentAddr.Bech32 != "addr_limit" {
		t.Errorf("orders %d, payouts %d: want the limit order and its carried output alone", len(orders), len(payouts))
	}
}
