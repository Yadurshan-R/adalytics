package sundae

import (
	"errors"
	"fmt"
	"time"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
	"cardano-analytics/internal/pooldatum"
)

// SundaeSwap V4 pools ("vaults") can hold any number of assets. Only pools
// of two assets are read here, which is how tokens are traded against each
// other. Pool datum (Charli3 Dendrite, sundae_v4.py SundaeV4PoolDatum):
//
//	0 assets [[asset, reserve], …]   1 total LP   2 circulating LP
//	3 preminted LP   4 identifier   5 actions   6 module state
//	7 minimum surplus   8 extension
//
// The datum declares the reserves; the UTxO also holds rewards and fees that
// are not part of them. The pool NFT's name is 000de140 + the identifier.

// V4Credential is the script hash of SundaeSwap V4 pools.
const V4Credential = "21c9b7b965646069f9becebf8b4c3cedaf84c19b109eaa5980a14a26"

// v4NFTPolicy is the policy of every V4 pool NFT (Dendrite's mainnet deployment).
const v4NFTPolicy = "d9d5985e0657933005d6eb953aeadad29aa8c36f17e493e2962584ec"

// ParseV4 turns one Koios UTxO of a SundaeSwap V4 pool of two assets into the
// same Pool shape as a Minswap pool: the declared reserves, Liquidity as the
// circulating LP and LPAsset as the pool NFT.
func ParseV4(u koios.UTxO) (minswap.Pool, error) {
	p := minswap.Pool{UTxO: u.Ref(), LastSwap: time.Unix(u.BlockTime, 0)}
	if u.InlineDatum == nil {
		return p, errors.New("pool has no inline datum")
	}
	f := u.InlineDatum.Value.Fields
	if len(f) < 5 || f[4].Bytes == nil {
		return p, fmt.Errorf("pool datum has %d fields, expected at least 5", len(f))
	}
	if len(f[0].List) != 2 {
		return p, fmt.Errorf("pool of %d assets; only pools of two are read", len(f[0].List))
	}
	var assets [2]koios.Asset
	for i, entry := range f[0].List {
		if len(entry.List) != 2 {
			return p, errors.New("unexpected reserve entry")
		}
		a, err := pooldatum.Asset(entry.List[0])
		if err != nil {
			return p, err
		}
		n, err := pooldatum.Int(entry.List[1])
		if err != nil {
			return p, err
		}
		assets[i] = a
		if i == 0 {
			p.ReserveA = n
		} else {
			p.ReserveB = n
		}
	}
	p.AssetA, p.AssetB = assets[0], assets[1]
	if p.AssetB.IsADA() { // ADA first, as in every other pool
		p.AssetA, p.AssetB, p.ReserveA, p.ReserveB = p.AssetB, p.AssetA, p.ReserveB, p.ReserveA
	}
	var err error
	if p.Liquidity, err = pooldatum.Int(f[2]); err != nil {
		return p, fmt.Errorf("circulating LP: %w", err)
	}
	p.LPAsset = koios.Asset{PolicyID: v4NFTPolicy, AssetName: nftLabel + *f[4].Bytes}
	if n, err := pooldatum.Held(u, p.LPAsset); err != nil || n.Sign() <= 0 {
		return p, errors.New("pool has no pool NFT")
	}
	p.DecimalsB = pooldatum.Decimals(u, p.AssetB)
	if p.ReserveA.Sign() <= 0 || p.ReserveB.Sign() <= 0 {
		return p, errors.New("pool reserve not above zero")
	}
	return p, nil
}
