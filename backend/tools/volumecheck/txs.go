package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// koiosClient reads transactions for describeTxs, with the app's Koios settings.
var koiosClient *koios.Client

// steps names Minswap V2's order steps by constructor, in the order of
// OrderStep in Minswap's lib/amm_dex_v2/types.ak.
var steps = []string{"SwapExactIn", "StopLoss", "OCO", "SwapExactOut", "Deposit", "Withdraw",
	"ZapOut", "PartialSwap", "WithdrawImbalance", "SwapMultiRouting", "Donation"}

// describeTxs reads the transactions from Koios and prints, for each, the
// Minswap V2 pools it spent and the orders it filled with their steps: what
// a window that is off holds, to see what Minswap counts differently.
func describeTxs(hashes []string) {
	if koiosClient == nil || len(hashes) == 0 {
		return
	}
	txs, err := koiosClient.TxInfo(context.Background(), hashes[:min(len(hashes), 25)])
	if err != nil {
		fmt.Printf("            Koios tx_info: %v\n", err)
		return
	}
	for _, tx := range txs {
		var pools, orders []string
		byHash := 0 // inputs at the order script whose datum is attached by hash, not inline
		for _, in := range tx.Inputs {
			switch {
			case in.PaymentAddr.Cred == minswap.PoolCredential:
				if p, err := minswap.Parse(in.UTxO(tx)); err == nil {
					pools = append(pools, name(p.AssetB)+"/"+name(p.AssetA)+" "+poolChange(tx, p))
				}
			case in.PaymentAddr.Cred == minswap.OrderCredential && in.InlineDatum == nil:
				byHash++
			default:
				if _, ok := minswap.ReadOrder(in.InlineDatum); ok {
					orders = append(orders, stepOf(in.InlineDatum))
				}
			}
		}
		fmt.Printf("            %s  pools: %s  orders: %d (%s)", tx.TxHash, strings.Join(pools, ", "), len(orders), strings.Join(orders, ", "))
		if byHash > 0 {
			fmt.Printf(" + %d with the datum by hash only", byHash)
		}
		fmt.Println()
	}
}

// stepOf names an order's step (datum field 6), with the number of pools a
// routed swap goes through.
func stepOf(d *koios.InlineDatum) string {
	f := d.Value.Fields
	if len(f) < 7 || f[6].Constructor == nil || *f[6].Constructor >= len(steps) {
		return "unknown"
	}
	s := steps[*f[6].Constructor]
	if s == "SwapMultiRouting" && len(f[6].Fields) > 0 {
		s += fmt.Sprintf(" through %d pools", len(f[6].Fields[0].List))
	}
	return s
}

// name is an asset's readable name: ADA, its name when printable, else the
// start of its policy ID.
func name(a koios.Asset) string {
	if a.IsADA() {
		return "ADA"
	}
	if b, err := hex.DecodeString(a.AssetName); err == nil && len(b) > 0 && strings.IndexFunc(string(b), func(r rune) bool { return !unicode.IsPrint(r) }) < 0 {
		return string(b)
	}
	return a.PolicyID[:min(8, len(a.PolicyID))]
}

// poolChange is how the transaction moved pool p's reserves and LP supply:
// "ADA +1.2K, token -300, LP same", from the pool's output with p's LP asset.
func poolChange(tx koios.Tx, p minswap.Pool) string {
	for _, o := range tx.Outputs {
		q, err := minswap.Parse(o.UTxO(tx))
		if o.PaymentAddr.Cred != minswap.PoolCredential || err != nil || q.LPAsset != p.LPAsset {
			continue
		}
		lp := "LP same"
		if q.Liquidity.Cmp(p.Liquidity) != 0 {
			lp = "LP changed"
		}
		ada := float64(q.ReserveA.Int64()-p.ReserveA.Int64()) / 1e6
		tok := q.ReserveB.Int64() - p.ReserveB.Int64()
		return fmt.Sprintf("(ADA %+.0f, token %+d, %s)", ada, tok, lp)
	}
	return "(no output)"
}
