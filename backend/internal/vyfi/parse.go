package vyfi

import (
	"errors"
	"math/big"
	"time"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
	"cardano-analytics/internal/pooldatum"
)

// adaKept is the lovelace a pool with ADA keeps aside (Dendrite vyfi.py).
const adaKept = 2_000_000

// Parse turns one Koios UTxO of a VyFinance pool into the same Pool shape as
// a Minswap pool. The reserves are what the UTxO holds minus 2 ADA kept aside
// on a pool with ADA and, when Koios gives the datum ([fees A, fees B, LP
// tokens], Dendrite's VyFiPoolDatum), the fees collected; Liquidity is then
// the LP tokens. Without the datum the LP supply is not known (0): adding or
// removing liquidity moves both reserves the same way, so it is still never
// taken for a swap. LPAsset is the pool NFT, its ID.
func Parse(u koios.UTxO, def Pool) (minswap.Pool, error) {
	p := minswap.Pool{UTxO: u.Ref(), LastSwap: time.Unix(u.BlockTime, 0), AssetA: def.Assets[0], AssetB: def.Assets[1], Liquidity: new(big.Int)}
	if p.AssetB.IsADA() { // ADA first, as in every other pool
		p.AssetA, p.AssetB = p.AssetB, p.AssetA
		def.FeesSwapped = !def.FeesSwapped
	}
	for _, a := range u.AssetList {
		if a.PolicyID == def.NFTPolicy {
			p.LPAsset = koios.Asset{PolicyID: a.PolicyID, AssetName: a.AssetName}
		}
	}
	if p.LPAsset.PolicyID == "" {
		return p, errors.New("not a VyFinance pool: no pool NFT")
	}
	var err error
	if p.ReserveA, err = pooldatum.Held(u, p.AssetA); err != nil {
		return p, err
	}
	if p.ReserveB, err = pooldatum.Held(u, p.AssetB); err != nil {
		return p, err
	}
	if p.AssetA.IsADA() {
		p.ReserveA.Sub(p.ReserveA, big.NewInt(adaKept))
	}
	if d := u.InlineDatum; d != nil && len(d.Value.Fields) == 3 {
		fees := [2]*big.Int{}
		for i := range fees {
			if fees[i], err = pooldatum.Int(d.Value.Fields[i]); err != nil {
				return p, err
			}
		}
		if def.FeesSwapped {
			fees[0], fees[1] = fees[1], fees[0]
		}
		p.ReserveA.Sub(p.ReserveA, fees[0])
		p.ReserveB.Sub(p.ReserveB, fees[1])
		if p.Liquidity, err = pooldatum.Int(d.Value.Fields[2]); err != nil {
			return p, err
		}
	}
	p.DecimalsB = pooldatum.Decimals(u, p.AssetB)
	if p.ReserveA.Sign() <= 0 || p.ReserveB.Sign() <= 0 {
		return p, errors.New("pool reserve not above zero after fees")
	}
	return p, nil
}
