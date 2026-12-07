// Package pooldatum has the small readers every DEX package shares: a token
// written in a pool datum, an integer field, and how much of a token a pool
// UTxO holds.
package pooldatum

import (
	"errors"
	"fmt"
	"math/big"

	"cardano-analytics/internal/koios"
)

// Asset reads a token from a datum: a [policy, name] pair, written as a bare
// list (Koios shows "list", as Danogo and SundaeSwap store it) or as a
// constructor's fields. ADA is an empty policy and name.
func Asset(d koios.PlutusData) (koios.Asset, error) {
	parts := d.List
	if len(parts) == 0 {
		parts = d.Fields
	}
	if len(parts) != 2 || parts[0].Bytes == nil || parts[1].Bytes == nil {
		return koios.Asset{}, errors.New("unexpected asset shape")
	}
	return koios.Asset{PolicyID: *parts[0].Bytes, AssetName: *parts[1].Bytes}, nil
}

// Int reads an integer field of a datum.
func Int(d koios.PlutusData) (*big.Int, error) {
	if d.Int == nil {
		return nil, errors.New("datum field is not an integer")
	}
	return Number(d.Int.String())
}

// Held is how much of an asset the pool UTxO holds, in the smallest unit
// (lovelace for ADA).
func Held(u koios.UTxO, a koios.Asset) (*big.Int, error) {
	if a.IsADA() {
		return Number(u.Value)
	}
	for _, x := range u.AssetList {
		if x.PolicyID == a.PolicyID && x.AssetName == a.AssetName {
			return Number(x.Quantity)
		}
	}
	return nil, fmt.Errorf("pool holds no %s", a.AssetName)
}

// Decimals is the token's decimals as Koios gave them with the UTxO (0 if not).
func Decimals(u koios.UTxO, a koios.Asset) int {
	for _, x := range u.AssetList {
		if x.PolicyID == a.PolicyID && x.AssetName == a.AssetName {
			return x.Decimals
		}
	}
	return 0
}

// Number reads a whole number written as text.
func Number(s string) (*big.Int, error) {
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		return nil, fmt.Errorf("bad number %q", s)
	}
	return n, nil
}
