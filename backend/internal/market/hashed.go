package market

import (
	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// An order may carry its datum by hash rather than inline (CIP-32 made
// inline datums possible, not required), and Minswap V2's pool validator
// accepts either (must_find_script_datum). tx_info shows only the hash, so
// such an order cannot be read: its batch falls back to the pool's net
// change, and a buy and a sell in it cancel out. The datum's value is in
// the transaction's script data (plutus_contracts: each spending script's
// input and its datum), which addBatchOrders reads for these batches too.

// hasHashedOrder reports whether a transaction spends an order at one of
// Minswap's order scripts (V2, V1, stable) whose datum is attached by hash.
func hasHashedOrder(tx koios.Tx) bool {
	for _, in := range tx.Inputs {
		if minswap.IsOrderScript(in.PaymentAddr.Cred) && in.InlineDatum == nil && in.DatumHash != "" {
			return true
		}
	}
	return false
}

// fillHashedDatums gives each input whose datum is attached by hash the
// datum its spending script was given, from the transaction's contracts,
// so it reads like an inline datum.
func fillHashedDatums(tx *koios.Tx) {
	for i, in := range tx.Inputs {
		if in.InlineDatum != nil || in.DatumHash == "" {
			continue
		}
		for _, c := range tx.Contracts {
			s := c.SpendsInput
			if s != nil && s.TxHash == in.TxHash && s.TxIndex == in.TxIndex && c.Input.Datum.Value.Constructor != nil {
				tx.Inputs[i].InlineDatum = &koios.InlineDatum{Value: c.Input.Datum.Value}
				break
			}
		}
	}
}
