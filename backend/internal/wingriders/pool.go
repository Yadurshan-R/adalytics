// Package wingriders reads WingRiders V2 pools (constant product and stable)
// from Koios UTxOs.
//
// Each pool is one UTxO at its pool script holding the pool's validity token
// and the LP tokens not yet given out. Its datum (as Charli3 Dendrite reads
// it, wingriders.py WingRidersV2PoolDatum):
//
//	0 request script   1, 2 asset A policy and name   3, 4 asset B policy and name
//	5–9 fees   10 agent fee   11 last interaction
//	12, 13 treasury A, B   14, 15 project treasury A, B   16, 17 reserve treasury A, B
//	18, 19 beneficiaries   20 pool specifics
//
// The treasuries are fees the UTxO holds that are not part of the reserve,
// and a pool with ADA keeps 3 ADA aside as well; both are taken off.
package wingriders

import (
	"errors"
	"fmt"
	"math/big"
	"time"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
	"cardano-analytics/internal/pooldatum"
)

// PoolCredential and StableCredential are the script hashes of WingRiders
// V2's constant product and stable pools.
const (
	PoolCredential   = "af97793b8702f381976cec83e303e9ce17781458c73c4bb16fe02b83"
	StableCredential = "946ae228430f2fc64aa8b3acb910ee27e9b3e47aa8f925fac27834a1"
)

// lpPolicy is the policy of every V2 pool's LP tokens and of its validity
// token, which is named "L" (4c).
const (
	lpPolicy = "6fdc63a1d71dc2c65502b79baae7fb543185702b12c3c5fb639ed737"
	validity = "4c"
)

// adaKept is the lovelace a pool with ADA always keeps aside.
const adaKept = 3_000_000

// Parse turns one Koios UTxO of a WingRiders V2 pool into the same Pool
// shape as a Minswap pool: the two assets, the reserves without the
// treasuries, Liquidity as the LP tokens the pool still holds (it changes on
// deposits and withdrawals, not on swaps) and LPAsset as the pool's LP token,
// which identifies it.
func Parse(u koios.UTxO) (minswap.Pool, error) {
	p := minswap.Pool{UTxO: u.Ref(), LastSwap: time.Unix(u.BlockTime, 0)}
	if u.InlineDatum == nil {
		return p, errors.New("pool has no inline datum")
	}
	f := u.InlineDatum.Value.Fields
	if len(f) < 18 {
		return p, fmt.Errorf("pool datum has %d fields, expected at least 18", len(f))
	}
	for _, i := range []int{1, 2, 3, 4} {
		if f[i].Bytes == nil {
			return p, fmt.Errorf("datum field %d is not bytes", i)
		}
	}
	p.AssetA = koios.Asset{PolicyID: *f[1].Bytes, AssetName: *f[2].Bytes}
	p.AssetB = koios.Asset{PolicyID: *f[3].Bytes, AssetName: *f[4].Bytes}
	var fees [6]*big.Int // treasury, project treasury and reserve treasury: A, B each
	for i := range fees {
		n, err := pooldatum.Int(f[12+i])
		if err != nil {
			return p, fmt.Errorf("treasury field %d: %w", 12+i, err)
		}
		fees[i] = n
	}
	valid := false
	for _, a := range u.AssetList {
		if a.PolicyID != lpPolicy {
			continue
		}
		if a.AssetName == validity {
			valid = true
			continue
		}
		p.LPAsset = koios.Asset{PolicyID: a.PolicyID, AssetName: a.AssetName}
		n, err := pooldatum.Number(a.Quantity)
		if err != nil {
			return p, err
		}
		p.Liquidity = n
	}
	if !valid || p.LPAsset.PolicyID == "" {
		return p, errors.New("not a WingRiders V2 pool: no validity token or LP tokens")
	}
	var err error
	if p.ReserveA, err = pooldatum.Held(u, p.AssetA); err != nil {
		return p, err
	}
	if p.ReserveB, err = pooldatum.Held(u, p.AssetB); err != nil {
		return p, err
	}
	p.ReserveA.Sub(p.ReserveA, new(big.Int).Add(fees[0], new(big.Int).Add(fees[2], fees[4])))
	p.ReserveB.Sub(p.ReserveB, new(big.Int).Add(fees[1], new(big.Int).Add(fees[3], fees[5])))
	if p.AssetA.IsADA() {
		p.ReserveA.Sub(p.ReserveA, big.NewInt(adaKept))
	}
	p.DecimalsB = pooldatum.Decimals(u, p.AssetB)
	if p.ReserveA.Sign() <= 0 || p.ReserveB.Sign() <= 0 {
		return p, errors.New("pool reserve not above zero after fees")
	}
	return p, nil
}
