package sundae

import (
	"math/big"
	"strings"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/pooldatum"
)

// Orders wait at an order script until a scooper fills them against a pool.
// Order datum (sundae-contracts, lib/types/order.ak):
//
//	0 pool identifier (Some ident)   1 owner   2 max protocol fee
//	3 destination   4 details   5 extension
//
// A swap's details are constructor 1, Swap { offer, min_received }, each a
// [policy, name, amount] list. The offer is exactly what goes into the pool.

// OrderScripts are the order scripts of the constant product and the stable
// pools (Charli3 Dendrite's order selectors).
var OrderScripts = []string{
	"fa6a58bbe2d0ff05534431c8e2f0ef2cbdc1602a8456e4b13c8f3077",
	"6ab62945d0d8d6288e243b3b6437ff9c099a38e088288f5a6b7c5e8b",
}

// IsOrder reports whether an input is waiting at an order script.
func IsOrder(o koios.TxOutput) bool {
	for _, s := range OrderScripts {
		if o.PaymentAddr.Cred == s {
			return true
		}
	}
	return false
}

// PoolIdent is a pool's identifier: its NFT name without the CIP-68 label.
func PoolIdent(nft koios.Asset) string { return strings.TrimPrefix(nft.AssetName, nftLabel) }

// Offer reads an order's datum: the pool it is for, and for a swap what it
// offers. swap is false for other orders (deposits, withdrawals, …); ok is
// false when the datum is not an order at all.
func Offer(d *koios.InlineDatum) (pool string, asset koios.Asset, amount *big.Int, swap, ok bool) {
	if d == nil || len(d.Value.Fields) != 6 {
		return "", asset, nil, false, false
	}
	f := d.Value.Fields
	if c := f[0].Constructor; c == nil || *c != 0 || len(f[0].Fields) != 1 || f[0].Fields[0].Bytes == nil {
		return "", asset, nil, false, false
	}
	pool = *f[0].Fields[0].Bytes
	details := f[4]
	if c := details.Constructor; c == nil || *c != 1 || len(details.Fields) != 2 {
		return pool, asset, nil, false, true
	}
	offer := details.Fields[0].List
	if len(offer) != 3 {
		return pool, asset, nil, false, true
	}
	var err error
	if asset, err = pooldatum.Asset(koios.PlutusData{List: offer[:2]}); err != nil {
		return pool, asset, nil, false, true
	}
	if amount, err = pooldatum.Int(offer[2]); err != nil || amount.Sign() <= 0 {
		return pool, asset, nil, false, true
	}
	return pool, asset, amount, true, true
}
