package wingriders

import (
	"math/big"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/pooldatum"
)

// Orders wait at an order script until an agent fills several of them against
// a pool in one transaction. Order datum (Charli3 Dendrite, wingriders.py
// WingRidersV2OrderDatum):
//
//	0 oil (ADA deposit)   1 beneficiary   2 owner   3, 4 compensation datum
//	5 deadline   6, 7 asset A policy and name   8, 9 asset B policy and name
//	10 action   11, 12 scales
//
// A swap's action is constructor 0, Swap { direction (0 A→B, 1 B→A),
// minimum receive }. The datum has no amount: as Indigo Iris reads it, the
// order offers what it holds of the offered asset, and for ADA its lovelace
// minus the agent fee and the oil.

// OrderScripts are the order scripts (Indigo Iris, WingRidersV2Analyzer).
var OrderScripts = []string{
	"c134d839a64a5dfb9b155869ef3f34280751a622f69958baa8ffd29c",
	"23680ea6701b56f2c12ae79d8af94fd36f509b7b007029c7ce114840",
}

// agentFee is the ADA every order pays the agent that fills it.
const agentFee = 2_000_000

// Order reads one transaction input as a WingRiders V2 order: the pool's two
// assets, and for a swap whether it offers A, and how much. swap is false for
// other orders (adding or withdrawing liquidity); ok is false when the input
// is not an order.
func Order(in koios.TxOutput) (assets [2]koios.Asset, offersA bool, amount *big.Int, swap, ok bool) {
	script := false
	for _, s := range OrderScripts {
		script = script || in.PaymentAddr.Cred == s
	}
	if !script || in.InlineDatum == nil || len(in.InlineDatum.Value.Fields) < 11 {
		return assets, false, nil, false, false
	}
	f := in.InlineDatum.Value.Fields
	for _, i := range []int{6, 7, 8, 9} {
		if f[i].Bytes == nil {
			return assets, false, nil, false, false
		}
	}
	assets = [2]koios.Asset{{PolicyID: *f[6].Bytes, AssetName: *f[7].Bytes}, {PolicyID: *f[8].Bytes, AssetName: *f[9].Bytes}}
	action := f[10]
	if c := action.Constructor; c == nil || *c != 0 || len(action.Fields) != 2 || action.Fields[0].Constructor == nil {
		return assets, false, nil, false, true
	}
	offersA = *action.Fields[0].Constructor == 0
	offered := assets[1]
	if offersA {
		offered = assets[0]
	}
	held, err := pooldatum.Held(in.UTxO(koios.Tx{}), offered)
	if err != nil {
		return assets, offersA, nil, false, true
	}
	if offered.IsADA() {
		oil, err := pooldatum.Int(f[0])
		if err != nil {
			return assets, offersA, nil, false, true
		}
		held.Sub(held, new(big.Int).Add(oil, big.NewInt(agentFee)))
	}
	if held.Sign() <= 0 {
		return assets, offersA, nil, false, true
	}
	return assets, offersA, held, true, true
}
