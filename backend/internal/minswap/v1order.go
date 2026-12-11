package minswap

import (
	"math/big"

	"cardano-analytics/internal/koios"
)

// Minswap V1 and Minswap's stable pools take orders with one datum layout
// (Charli3 Dendrite, minswap.py MinswapOrderDatum):
//
//	0 sender   1 receiver   2 receiver's datum   3 step   4 batcher fee   5 deposit
//
// The order holds what it offers plus the batcher fee and the deposit (both
// lovelace; the deposit goes back with the payout). Steps, by constructor:
//
//	V1:     0 swap exact in [desired asset, minimum]   1 swap exact out   2 deposit   3 withdraw   4 zap in
//	stable: 0 swap exact in [input index, output index, minimum]   1 deposit   2 withdraw   4 withdraw one
//
// These orders usually carry their datum by hash (market/hashed.go fills it).

// V1OrderCredential is the payment credential of Minswap V1's order script
// (addr1wxn9efv2f6w82hagxqtn62ju4m293tqvw0uhmdl64ch8uwc0h43gt).
const V1OrderCredential = "a65ca58a4e9c755fa830173d2a5caed458ac0c73f97db7faae2e7e3b"

// V1Order is a Minswap V1 or stable order's datum: its step and the
// lovelace it holds for the batcher fee and the deposit.
type V1Order struct {
	Step     koios.PlutusData
	Reserved *big.Int
}

// ReadV1Order reads a Minswap V1 or stable order's datum; ok is false when
// it is missing or shaped otherwise.
func ReadV1Order(d *koios.InlineDatum) (V1Order, bool) {
	if d == nil || len(d.Value.Fields) != 6 || d.Value.Fields[3].Constructor == nil {
		return V1Order{}, false
	}
	fee, err1 := integer(d.Value.Fields[4])
	dep, err2 := integer(d.Value.Fields[5])
	if err1 != nil || err2 != nil {
		return V1Order{}, false
	}
	return V1Order{Step: d.Value.Fields[3], Reserved: new(big.Int).Add(fee, dep)}, true
}

// SwapIn is whether the order is a swap exact in (step constructor 0).
func (o V1Order) SwapIn() bool { return *o.Step.Constructor == 0 && len(o.Step.Fields) >= 2 }

// Desired is the asset a V1 swap exact in asks for.
func (o V1Order) Desired() (koios.Asset, bool) {
	if !o.SwapIn() {
		return koios.Asset{}, false
	}
	a, err := asset(o.Step.Fields[0])
	return a, err == nil
}

// InputIndex is which of a stable pool's assets (0 or 1) a stable swap
// exact in offers.
func (o V1Order) InputIndex() (int, bool) {
	if !o.SwapIn() {
		return 0, false
	}
	n, err := integer(o.Step.Fields[0])
	if err != nil || !n.IsInt64() || n.Int64() < 0 || n.Int64() > 1 {
		return 0, false
	}
	return int(n.Int64()), true
}

// IsOrderScript reports whether a payment credential is one of Minswap's
// order scripts (V2, V1 or a stable pool's).
func IsOrderScript(cred string) bool {
	if cred == OrderCredential || cred == V1OrderCredential {
		return true
	}
	for _, sp := range StablePools {
		if cred == sp.Order {
			return true
		}
	}
	return false
}
