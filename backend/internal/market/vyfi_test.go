package market

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/vyfi"
)

// vyfiUTxO is a VyFinance ADA/SNEK pool holding lovelace, with NFT policy nft.
func vyfiUTxO(nft, lovelace string) koios.UTxO {
	return koios.UTxO{TxHash: "v" + nft, Value: lovelace, AssetList: []koios.AssetAmount{
		{PolicyID: snekAsset.PolicyID, AssetName: snekAsset.AssetName, Quantity: "1000000000"},
		{PolicyID: nft, Quantity: "1"}}}
}

// TestVyFinancePoolsAreListed: of the pools VyFinance lists, only one holding
// a tracked token and ₳10,000 or more is read (not a ₳500 pool, not one of
// untracked tokens); the API is asked again only after an hour.
func TestVyFinancePoolsAreListed(t *testing.T) {
	f := &fake{t: t, pools: []koios.UTxO{vyfiUTxO("n1", "20002000000"), vyfiUTxO("n3", "502000000")}}
	tr := newTracker(t, f)
	asked := 0
	tr.vyfi.list = func(context.Context) ([]vyfi.Pool, error) {
		asked++
		return []vyfi.Pool{
			{Credential: "c1", NFTPolicy: "n1", Assets: [2]koios.Asset{{}, snekAsset}},
			{Credential: "c2", NFTPolicy: "n2", Assets: [2]koios.Asset{{}, {PolicyID: "ff", AssetName: "00"}}},
			{Credential: "c3", NFTPolicy: "n3", Assets: [2]koios.Asset{{}, snekAsset}},
		}, nil
	}
	ctx := context.Background()
	scripts := tr.poolScripts(ctx)
	if !slices.Contains(scripts, "c1") || len(scripts) != len(PoolScripts)+1 {
		t.Errorf("scripts %v: want PoolScripts and c1 only", scripts)
	}
	if d, ok := tr.dexFor("c1"); !ok || d.dex != "VyFinance" {
		t.Errorf("c1 read as %+v, %v", d, ok)
	}
	tr.poolScripts(ctx)
	tr.now = func() time.Time { return testNow.Add(vyfiEvery) }
	tr.poolScripts(ctx)
	if asked != 2 {
		t.Errorf("API asked %d times, want 2 (start and an hour later)", asked)
	}
}

// TestPoolScriptsFitInOneRequest: with the most VyFinance pools read, the
// credential_txs request is still under Koios's size limit.
func TestPoolScriptsFitInOneRequest(t *testing.T) {
	scripts := slices.Clone(PoolScripts)
	for range vyfiMaxPools {
		scripts = append(scripts, strings.Repeat("f", 56))
	}
	body, _ := json.Marshal(map[string]any{"_payment_credentials": scripts, "_after_block_height": 99_999_999})
	if len(body) >= koios.MaxBodyBytes {
		t.Errorf("request body %d bytes, Koios accepts less than %d", len(body), koios.MaxBodyBytes)
	}
}
