package market

import (
	"sort"
	"strings"

	"cardano-analytics/internal/danogo"
	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
	"cardano-analytics/internal/sundae"
	"cardano-analytics/internal/wingriders"
)

// Other DEXes. A token's price comes from its Minswap V2 ADA pool, but its
// volume and trades also count its pools on other DEXes, the way Minswap's
// own market page adds them up. Each DEX has its own package that reads its
// pool UTxOs into the same Pool shape as a Minswap pool (reserves, LP supply,
// the pool's ID), so their swaps go through the same path as token/token
// pools (crosspools.go). Adding a DEX: its package and its pool script in
// otherScripts.

// dexScript is how one pool script is read: the DEX it belongs to, the
// parser for its pool UTxOs and, for a DEX that fills orders in batches, the
// reader of its orders, to split each batch into buys and sells (orderbatches.go).
type dexScript struct {
	dex    string
	parse  func(koios.UTxO) (minswap.Pool, error)
	orders orderReader
}

// otherScripts are the pool scripts of the DEXes read besides Minswap V2,
// with Charli3 Dendrite's pool layouts (see each package).
var otherScripts = func() map[string]dexScript {
	m := map[string]dexScript{
		danogo.PoolCredential:       {dex: "Danogo", parse: danogo.Parse},
		minswap.V1Credential:        {dex: "Minswap V1", parse: minswap.ParseV1, orders: minswapV1Order},
		wingriders.PoolCredential:   {dex: "WingRiders V2", parse: wingriders.Parse, orders: wingridersOrder},
		wingriders.StableCredential: {dex: "WingRiders Stable V2", parse: wingriders.Parse, orders: wingridersOrder},
		sundae.V4Credential:         {dex: "SundaeSwap V4", parse: sundae.ParseV4},
		sundae.PoolCredential: {dex: "SundaeSwap V3", orders: sundaeOrder,
			parse: func(u koios.UTxO) (minswap.Pool, error) { return sundae.Parse(u, sundae.PoolCredential) }},
		sundae.StableCredential: {dex: "SundaeSwap Stable", orders: sundaeOrder,
			parse: func(u koios.UTxO) (minswap.Pool, error) { return sundae.Parse(u, sundae.StableCredential) }},
	}
	for _, sp := range minswap.StablePools {
		m[sp.Credential] = dexScript{dex: "Minswap Stable", orders: minswapStableOrder(sp),
			parse: func(u koios.UTxO) (minswap.Pool, error) { return minswap.ParseStable(u, sp) }}
	}
	return m
}()

// PoolScripts are the pool scripts (payment credentials) whose transactions
// are read: Minswap V2's first, then every other DEX's, sorted. Listing by
// script (credential_txs) finds every pool whatever its address: Danogo, for
// one, gives each pool with ADA its own address. One request covers them all.
var PoolScripts = func() []string {
	list := make([]string, 0, len(otherScripts))
	for cred := range otherScripts {
		list = append(list, cred)
	}
	sort.Strings(list)
	return append([]string{minswap.PoolCredential}, list...)
}()

// otherPool reads an output of another DEX's pool, read as dexFor says. It reports the key of the
// pool in t.cross ("DEX:pool ID"), its state, and whether it is a pool of a
// DEX we read that holds a tracked token.
func otherPool(tx koios.Tx, o koios.TxOutput, tracked map[koios.Asset]bool, dexFor func(string) (dexScript, bool)) (string, poolState, bool) {
	d, ok := dexFor(o.PaymentAddr.Cred)
	if !ok {
		return "", poolState{}, false
	}
	p, err := d.parse(o.UTxO(tx))
	if err != nil || !(tracked[p.AssetA] || tracked[p.AssetB]) {
		return "", poolState{}, false
	}
	st := stateOf(tx, o, p, d.parse)
	if d.orders != nil {
		st.offers = batchOffers(tx, p, d.orders)
	}
	return d.dex + ":" + p.LPAsset.PolicyID + p.LPAsset.AssetName, st, true
}

// stateOf is a pool's state as transaction tx left it in output o, with the
// state the same transaction found it in (its input), read with parse.
func stateOf(tx koios.Tx, o koios.TxOutput, p minswap.Pool, parse func(koios.UTxO) (minswap.Pool, error)) poolState {
	return poolState{pool: p, before: spentPool(tx, o.PaymentAddr.Cred, p.LPAsset, parse),
		height: tx.BlockHeight, order: chainOrder(tx.BlockHeight, tx.TxBlockIndex)}
}

// spentPool is the pool as transaction tx spent it: the input at the same
// script holding the same pool ID (LP asset or NFT). nil when the transaction
// spent no such input (the pool was created) or it cannot be read.
func spentPool(tx koios.Tx, cred string, id koios.Asset, parse func(koios.UTxO) (minswap.Pool, error)) *minswap.Pool {
	for _, in := range tx.Inputs {
		if in.PaymentAddr.Cred != cred || units(in, id).Sign() <= 0 {
			continue
		}
		if p, err := parse(in.UTxO(tx)); err == nil {
			return &p
		}
	}
	return nil
}

// dexOf is the DEX of a pool key in t.cross: "Danogo" for "Danogo:…",
// "SundaeSwap V3" for "SundaeSwap V3:…", and "" for Minswap V2 (keyed by its
// LP asset name alone).
func dexOf(key string) string {
	dex, _, ok := strings.Cut(key, ":")
	if !ok {
		return ""
	}
	return dex
}
