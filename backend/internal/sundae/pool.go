// Package sundae reads SundaeSwap V3 pools from Koios UTxOs: the constant
// product pools and the stable pools (Curve-style "stableswaps").
//
// Each pool is one UTxO at its pool script, holding the pool NFT: the
// script's own policy, named 000de140 (CIP-68's NFT label) + the pool's
// identifier. Orders wait at an order script and a scooper (batcher) fills
// several against a pool in one transaction (a "scoop").
//
// Constant product pool datum (sundae-contracts, lib/types/pool.ak):
//
//	0 identifier   1 assets ([[policy, name], [policy, name]])
//	2 circulating LP   3, 4 bid and ask fees   5 fee manager
//	6 market open   7 protocol fees (lovelace)
//
// Stable pool datum (as read by Charli3 Dendrite, sundae.py):
//
//	0 identifier   1 assets   2 circulating LP   3 LP fees   4 protocol fee rates
//	5 fee manager   6 market open   7 protocol fees ([ADA, asset A, asset B])
//	8 amplification   9 sum invariant   10 amplification manager
//
// The pool UTxO also holds the protocol fees collected and not yet taken out,
// which are not part of the reserve. They are taken off the same way as
// Dendrite does it, plus the ADA kept for the scooper on a stable pool with
// ADA, so a swap changes the reserves by exactly the amounts traded.
package sundae

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
	"cardano-analytics/internal/pooldatum"
)

// PoolCredential is the script hash of SundaeSwap V3's constant product
// pools, and the policy of their NFTs.
const PoolCredential = "e0302560ced2fdcbfcb2602697df970cd0d6a38f94b32703f51c312b"

// StableCredential is the script hash of SundaeSwap's stable pools, and the
// policy of their NFTs.
const StableCredential = "4de79a0c17180030bff4c36825cb6e99caa007bc632f789561a26d56"

// nftLabel starts the name of every pool NFT (CIP-68 label 222).
const nftLabel = "000de140"

// Parse turns one Koios UTxO of a SundaeSwap pool (constant product or
// stable, told apart by its script) into the same Pool shape as a Minswap
// pool: the two assets, the reserves without the protocol fees, Liquidity as
// the circulating LP tokens and LPAsset as the pool NFT, which identifies it.
func Parse(u koios.UTxO, credential string) (minswap.Pool, error) {
	p := minswap.Pool{UTxO: u.Ref(), LastSwap: time.Unix(u.BlockTime, 0)}
	if u.InlineDatum == nil {
		return p, errors.New("pool has no inline datum")
	}
	f := u.InlineDatum.Value.Fields
	if len(f) < 8 || len(f[1].List) != 2 {
		return p, fmt.Errorf("pool datum has %d fields, expected at least 8 with two assets", len(f))
	}
	var err error
	if p.AssetA, err = pooldatum.Asset(f[1].List[0]); err != nil {
		return p, fmt.Errorf("asset A: %w", err)
	}
	if p.AssetB, err = pooldatum.Asset(f[1].List[1]); err != nil {
		return p, fmt.Errorf("asset B: %w", err)
	}
	if p.Liquidity, err = pooldatum.Int(f[2]); err != nil {
		return p, fmt.Errorf("circulating LP: %w", err)
	}
	if p.ReserveA, err = pooldatum.Held(u, p.AssetA); err != nil {
		return p, err
	}
	if p.ReserveB, err = pooldatum.Held(u, p.AssetB); err != nil {
		return p, err
	}
	fees, err := protocolFees(f[7], credential == StableCredential)
	if err != nil {
		return p, err
	}
	// fees: [ADA, asset A, asset B] held for the protocol, not the reserve.
	if p.AssetA.IsADA() {
		p.ReserveA.Sub(p.ReserveA, fees[0])
	}
	p.ReserveA.Sub(p.ReserveA, fees[1])
	p.ReserveB.Sub(p.ReserveB, fees[2])
	for _, a := range u.AssetList {
		if a.PolicyID == credential && strings.HasPrefix(a.AssetName, nftLabel) {
			p.LPAsset = koios.Asset{PolicyID: a.PolicyID, AssetName: a.AssetName}
		}
	}
	p.DecimalsB = pooldatum.Decimals(u, p.AssetB)
	if p.LPAsset.PolicyID == "" {
		return p, errors.New("pool has no pool NFT")
	}
	if p.ReserveA.Sign() <= 0 || p.ReserveB.Sign() <= 0 {
		return p, errors.New("pool reserve not above zero after fees")
	}
	return p, nil
}

// protocolFees reads field 7 as [ADA, asset A, asset B]: one lovelace amount
// on a constant product pool, a list of three on a stable pool.
func protocolFees(d koios.PlutusData, stable bool) ([3]*big.Int, error) {
	out := [3]*big.Int{new(big.Int), new(big.Int), new(big.Int)}
	if !stable {
		n, err := pooldatum.Int(d)
		if err != nil {
			return out, fmt.Errorf("protocol fees: %w", err)
		}
		out[0] = n
		return out, nil
	}
	if len(d.List) != 3 {
		return out, fmt.Errorf("stable pool protocol fees: %d values, expected 3", len(d.List))
	}
	for i, x := range d.List {
		n, err := pooldatum.Int(x)
		if err != nil {
			return out, fmt.Errorf("stable pool protocol fees: %w", err)
		}
		out[i] = n
	}
	return out, nil
}
