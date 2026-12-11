package minswap

import (
	"errors"
	"fmt"
	"math/big"
	"time"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/pooldatum"
)

// Minswap's stable pools (Curve-style, for stablecoins) each have their own
// script. The pool's two assets are not in its datum, so they are listed
// here, from Charli3 Dendrite (minswap.py, the Minswap…StableState classes).
// Pool datum:
//
//	0 balances [A, B]   1 total liquidity   2 amplification   3 order hash
//
// The balances are the reserves; the UTxO also holds fees not yet taken out.

// StablePool is one Minswap stable pool: its script, its order script, its
// NFT (the pool's ID) and its two assets in the order of the datum's balances.
type StablePool struct {
	Credential string
	Order      string
	NFT        koios.Asset
	Assets     [2]koios.Asset
}

var (
	djed = koios.Asset{PolicyID: "8db269c3ec630e06ae29f74bc39edd1f87c819f1056206e879a1cd61", AssetName: "446a65644d6963726f555344"}
	iusd = koios.Asset{PolicyID: "f66d78b4a3cb3d37afa0ec36461e51ecbde00f26c8f0a68f94b69880", AssetName: "69555344"}
	usdc = koios.Asset{PolicyID: "25c5de5f5b286073c593edfd77b48abc7a48e5a4f3d4cd9d428ff935", AssetName: "55534443"}
	usdm = koios.Asset{PolicyID: "c48cbb3d5e57ed56e276bc45f99ab39abe94e6cd7ac39fb402da47ad", AssetName: "0014df105553444d"}
	usda = koios.Asset{PolicyID: "fe7c786ab321f41c654ef6c1af7b3250a613c24e4213e0425a7ae456", AssetName: "55534441"}
)

// StablePools are Minswap's stable pools.
var StablePools = []StablePool{
	{"3d6b603c4c4abe4273223b45a858e7f546b8c520048f43218e250c66", "4c4d65a0616f60adc2cba70f533705233b1d7e8cb3e9868cdca39d86", nft("5d4b6afd3344adcf37ccef5558bb87f522874578c32f17160512e398", "444a45442d695553442d534c50"), [2]koios.Asset{djed, iusd}},
	{"8edad0df48fe66f9785b327321abb50b23d4b37bc4250504632be59e", "62d3e3975c6ec02d4002640413368a2d46ea10548b1cd217a3e9b7cd", nft("d97fa91daaf63559a253970365fb219dc4364c028e5fe0606cdbfff9", "555344432d444a45442d534c50"), [2]koios.Asset{djed, usdc}},
	{"8cd62e5a2553c5d57be78ba0058451b925b4f1d111a2f6fd5c73a94b", "865085a4d810ed21f7677bdf3b1a93e1b75fd17f246d7f0243493cde", nft("07b0869ed7488657e24ac9b27b3f0fb4f76757f444197b2a38a15c3c", "444a45442d5553444d2d534c50"), [2]koios.Asset{djed, usdm}},
	{"68a7a481d2221939af26d24ab146b7695cdb5cfb2b73b319a5449227", "96c2d95fc73740ef18abb95af68be279f80bb711eb69a527f3b1d713", nft("96402c6f5e7a04f16b4d6f500ab039ff5eac5d0226d4f88bf5523ce8", "5553444d2d695553442d534c50"), [2]koios.Asset{usdm, iusd}},
	{"1cd639e0731532fb27252504801100c9cd0f31419c0c63c914301771", "f1d4865bce47591d67ec320e92eeb26b917389e65f8fb12bb9b38877", nft("a0d806e67be578911ca39260cff5eaa6eb06f9f4165ccd570282f505", "5553444d2d555344412d534c50"), [2]koios.Asset{usdm, usda}},
	{"aae7c6c0a2d37ef5aa4ed1fca519949fd9f6588318839dc5d7c7b27f", "2aa1ae236856def55f77e6bb1aa5b43801ec0097f9e0a69fa24fc0ed", nft("739150a2612da82e16adc2a3a1f88b256202d8415df0c5b7a2ff93fb", "555344432d695553442d302e312d534c50"), [2]koios.Asset{usdc, iusd}},
}

// nft is a pool NFT from its policy and name.
func nft(policy, name string) koios.Asset { return koios.Asset{PolicyID: policy, AssetName: name} }

// ParseStable turns one Koios UTxO of a Minswap stable pool into a Pool: the
// pool's two assets with the datum's balances as reserves, Liquidity as the
// total LP supply and LPAsset as the pool NFT. If the UTxO holds less of the
// listed first asset than its first balance, the balances are the other way
// round, so they are matched to the assets by what the UTxO holds.
func ParseStable(u koios.UTxO, sp StablePool) (Pool, error) {
	p := Pool{UTxO: u.Ref(), LastSwap: time.Unix(u.BlockTime, 0), LPAsset: sp.NFT, AssetA: sp.Assets[0], AssetB: sp.Assets[1]}
	if u.InlineDatum == nil {
		return p, errors.New("pool has no inline datum")
	}
	f := u.InlineDatum.Value.Fields
	if len(f) < 2 || len(f[0].List) != 2 {
		return p, fmt.Errorf("pool datum has %d fields, expected balances and total liquidity", len(f))
	}
	var bal [2]*big.Int
	for i := range bal {
		n, err := pooldatum.Int(f[0].List[i])
		if err != nil {
			return p, fmt.Errorf("balance %d: %w", i, err)
		}
		bal[i] = n
	}
	var err error
	if p.Liquidity, err = pooldatum.Int(f[1]); err != nil {
		return p, fmt.Errorf("total liquidity: %w", err)
	}
	if !holds(u, sp.NFT) {
		return p, errors.New("not the stable pool: no pool NFT")
	}
	heldA, err1 := pooldatum.Held(u, p.AssetA)
	heldB, err2 := pooldatum.Held(u, p.AssetB)
	if err1 != nil || err2 != nil {
		return p, errors.New("pool does not hold both assets")
	}
	if heldA.Cmp(bal[0]) < 0 || heldB.Cmp(bal[1]) < 0 {
		bal[0], bal[1] = bal[1], bal[0]
	}
	p.ReserveA, p.ReserveB = bal[0], bal[1]
	p.DecimalsB = pooldatum.Decimals(u, p.AssetB)
	return p, nil
}

// holds reports whether the UTxO holds some of an asset.
func holds(u koios.UTxO, a koios.Asset) bool {
	n, err := pooldatum.Held(u, a)
	return err == nil && n.Sign() > 0
}
