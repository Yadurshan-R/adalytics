package minswap

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
	"time"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/pooldatum"
)

// Minswap V1, the first Minswap DEX, still trades some tokens. Each pool is a
// UTxO at the V1 pool script holding the factory token, a pool NFT (its ID)
// and its reserves. V1 is a Plutus V1 contract: its outputs carry only a datum
// hash, so Koios does not return the datum. The pool is read from what it
// holds instead, the way Indigo Iris takes its reserves: one token besides the
// factory token, the NFT and any LP tokens is a pool with ADA (the lovelace is the ADA
// reserve), two tokens a pool of two tokens, in Minswap's order (sorted by
// policy and name). Without the datum the LP supply is not known; adding or
// removing liquidity moves both reserves the same way, so it is still never
// taken for a swap (crosspools.go).

// V1Credential is the script hash of Minswap V1 pools.
const V1Credential = "e1317b152faac13426e6a83e06ff88a4d62cce3c1634ab0a5ec13309"

// V1PoolNFTPolicy is the policy of every V1 pool's NFT; its name is the pool's ID.
const V1PoolNFTPolicy = "0be55d262b29f564998ff81efe21bdc0022621c12f15af08d0f2ddb1"

// v1LPPolicy is the policy of V1 LP tokens (Charli3 Dendrite's lp_policy).
// A pool can hold some of its own; they are not one of its traded assets.
const v1LPPolicy = "e4214b7cce62ac6fbba385d164df48e157eae5863521b4b67ca71d86"

// v1Factory is the token every V1 pool holds.
var v1Factory = koios.Asset{PolicyID: "13aa2accf2e1561723aa26871e071fdf32c867cff7e7d50ad470d62f", AssetName: "4d494e53574150"}

// ParseV1 turns one Koios UTxO of a Minswap V1 pool into a Pool: the
// assets and reserves it holds, LPAsset as the pool NFT and Liquidity 0 (not
// known without the datum).
func ParseV1(u koios.UTxO) (Pool, error) {
	p := Pool{UTxO: u.Ref(), LastSwap: time.Unix(u.BlockTime, 0), Liquidity: new(big.Int)}
	factory := false
	var tokens []koios.Asset
	for _, a := range u.AssetList {
		switch {
		case a.PolicyID == V1PoolNFTPolicy:
			p.LPAsset = koios.Asset{PolicyID: a.PolicyID, AssetName: a.AssetName}
		case a.PolicyID == v1Factory.PolicyID && a.AssetName == v1Factory.AssetName:
			factory = true
		case a.PolicyID == v1LPPolicy:
			// LP tokens the pool holds: not a traded asset
		default:
			tokens = append(tokens, koios.Asset{PolicyID: a.PolicyID, AssetName: a.AssetName})
		}
	}
	if !factory || p.LPAsset.PolicyID == "" {
		return p, errors.New("not a Minswap V1 pool: no factory token or pool NFT")
	}
	sort.Slice(tokens, func(i, j int) bool {
		return tokens[i].PolicyID+tokens[i].AssetName < tokens[j].PolicyID+tokens[j].AssetName
	})
	switch len(tokens) {
	case 1:
		p.AssetB = tokens[0] // AssetA is ADA
	case 2:
		p.AssetA, p.AssetB = tokens[0], tokens[1]
	default:
		return p, fmt.Errorf("pool holds %d tokens, expected 1 or 2", len(tokens))
	}
	return p, heldReserves(&p, u)
}

// heldReserves sets a pool's reserves to what its UTxO holds of each asset,
// and the decimals of asset B.
func heldReserves(p *Pool, u koios.UTxO) error {
	var err error
	if p.ReserveA, err = pooldatum.Held(u, p.AssetA); err != nil {
		return err
	}
	if p.ReserveB, err = pooldatum.Held(u, p.AssetB); err != nil {
		return err
	}
	p.DecimalsB = pooldatum.Decimals(u, p.AssetB)
	return nil
}
