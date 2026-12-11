// Package danogo reads Danogo (Dano Finance) concentrated-liquidity pools
// from Koios UTxOs.
//
// Each pool is one UTxO at the pool script, holding a pool NFT minted by that
// same script (its asset name is the pool's ID). Swaps go straight to the
// pool, one swap per transaction, with no batcher, so the change in a pool's
// reserves from one transaction to the next is exactly one trade.
//
// The inline datum (Dano's clmm-sdk, datum.ts transformPoolDatum):
//
//	0 token X ([policy, name])   1 token Y   2 LP fee rate
//	3 platform fee X   4 platform fee Y   5 total swap fee
//	6, 7 sqrt lower and upper price   8, 9 min X and Y change
//	10 circulating LP tokens   11 last withdraw epoch
//
// The pool UTxO also holds platform fees not yet withdrawn, and on the ADA
// side 3 ADA plus the collected swap fee, which are not part of the reserve.
// Read the same way as Charli3 Dendrite's dano.py, ported from Dano's SDK.
package danogo

import (
	"errors"
	"fmt"
	"math/big"
	"time"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
	"cardano-analytics/internal/pooldatum"
)

// PoolCredential is the payment credential (script hash) of every Danogo
// pool. It is also the policy of each pool's NFT.
const PoolCredential = "d8b69fc53637bcfadbc4469083f706bc293f4d9d2296646c5ca167bb"

// adaKept is the lovelace an ADA pool always keeps that is not reserve
// (utils.ts in Dano's SDK: 3_000_000n + totalSwapFee).
const adaKept = 3_000_000

// Parse turns one Koios UTxO of a Danogo pool into the same Pool shape as a
// Minswap pool: asset A is token X, asset B token Y, the reserves are the
// active reserves (fees taken out), Liquidity is the circulating LP tokens
// and LPAsset is the pool NFT, which identifies the pool.
func Parse(u koios.UTxO) (minswap.Pool, error) {
	p := minswap.Pool{UTxO: fmt.Sprintf("%s#%d", u.TxHash, u.TxIndex), LastSwap: time.Unix(u.BlockTime, 0)}
	if u.InlineDatum == nil {
		return p, errors.New("pool has no inline datum")
	}
	f := u.InlineDatum.Value.Fields
	if len(f) < 11 {
		return p, fmt.Errorf("pool datum has %d fields, expected at least 11", len(f))
	}
	var err error
	if p.AssetA, err = pooldatum.Asset(f[0]); err != nil {
		return p, fmt.Errorf("token X: %w", err)
	}
	if p.AssetB, err = pooldatum.Asset(f[1]); err != nil {
		return p, fmt.Errorf("token Y: %w", err)
	}
	var n [4]*big.Int // platform fee X, platform fee Y, total swap fee, circulating LP
	for i, k := range []int{3, 4, 5, 10} {
		if n[i], err = pooldatum.Int(f[k]); err != nil {
			return p, fmt.Errorf("datum field %d: %w", k, err)
		}
	}
	p.Liquidity = n[3]
	if p.Band, err = band(f[6], f[7]); err != nil {
		return p, err
	}
	if p.ReserveA, err = pooldatum.Held(u, p.AssetA); err != nil {
		return p, err
	}
	if p.ReserveB, err = pooldatum.Held(u, p.AssetB); err != nil {
		return p, err
	}
	p.ReserveA.Sub(p.ReserveA, n[0])
	if p.AssetA.IsADA() {
		p.ReserveA.Sub(p.ReserveA, new(big.Int).Add(big.NewInt(adaKept), n[2]))
	}
	p.ReserveB.Sub(p.ReserveB, n[1])
	for _, a := range u.AssetList {
		if a.PolicyID == PoolCredential {
			p.LPAsset = koios.Asset{PolicyID: a.PolicyID, AssetName: a.AssetName}
		}
		if a.PolicyID == p.AssetB.PolicyID && a.AssetName == p.AssetB.AssetName {
			p.DecimalsB = a.Decimals
		}
	}
	if p.LPAsset.PolicyID == "" {
		return p, errors.New("pool has no pool NFT")
	}
	if p.ReserveA.Sign() < 0 || p.ReserveB.Sign() < 0 {
		return p, errors.New("pool reserve below zero after fees")
	}
	return p, nil
}

// band reads the pool's price range from its datum: √(lowest price) and
// √(highest price), each a Ratio (numerator, denominator) — Dendrite's
// DanoPoolDatum.sqrt_lower_price and sqrt_upper_price.
func band(lower, upper koios.PlutusData) (*minswap.Band, error) {
	var n [4]*big.Int
	for i, r := range []koios.PlutusData{lower, upper} {
		if len(r.Fields) < 2 {
			return nil, fmt.Errorf("price bound has %d fields, expected 2", len(r.Fields))
		}
		var err error
		if n[2*i], err = pooldatum.Int(r.Fields[0]); err != nil {
			return nil, err
		}
		if n[2*i+1], err = pooldatum.Int(r.Fields[1]); err != nil {
			return nil, err
		}
		if n[2*i+1].Sign() <= 0 {
			return nil, errors.New("price bound with a zero denominator")
		}
	}
	return &minswap.Band{LowerNum: n[0], LowerDen: n[1], UpperNum: n[2], UpperDen: n[3]}, nil
}
