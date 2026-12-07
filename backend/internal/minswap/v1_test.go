package minswap

import (
	"encoding/json"
	"testing"

	"cardano-analytics/internal/koios"
)

// v1Pool is a Minswap V1 ADA/SNEK pool UTxO the way Koios returns it: the
// factory token, the pool NFT and SNEK, with a datum hash and no inline datum.
const v1Pool = `{"tx_hash": "v1", "tx_index": 0, "block_time": 1791180000, "value": "40000000000",
  "datum_hash": "9e1199a988ba72ffd6e9c269cadb3b53b5f360ff99f112d9b2ee30c4d74ad88b",
  "asset_list": [
    {"policy_id": "279c909f348e533da5808898f87f9a14bb2c3dfbbacccd631d927a3f", "asset_name": "534e454b", "decimals": 0, "quantity": "14000000"},
    {"policy_id": "13aa2accf2e1561723aa26871e071fdf32c867cff7e7d50ad470d62f", "asset_name": "4d494e53574150", "decimals": 0, "quantity": "1"},
    {"policy_id": "` + V1PoolNFTPolicy + `", "asset_name": "a1b2", "decimals": 0, "quantity": "1"}]}`

// djedIUSD is the Minswap DJED/iUSD stable pool, holding a little more than
// its balances (fees not yet taken out).
const djedIUSD = `{"tx_hash": "st", "tx_index": 0, "block_time": 1791180000, "value": "5000000",
  "asset_list": [
    {"policy_id": "8db269c3ec630e06ae29f74bc39edd1f87c819f1056206e879a1cd61", "asset_name": "446a65644d6963726f555344", "decimals": 6, "quantity": "300000500000"},
    {"policy_id": "f66d78b4a3cb3d37afa0ec36461e51ecbde00f26c8f0a68f94b69880", "asset_name": "69555344", "decimals": 6, "quantity": "200000400000"},
    {"policy_id": "5d4b6afd3344adcf37ccef5558bb87f522874578c32f17160512e398", "asset_name": "444a45442d695553442d534c50", "decimals": 0, "quantity": "1"}],
  "inline_datum": {"bytes": "", "value": {"constructor": 0, "fields": [
    {"list": [{"int": 300000000000}, {"int": 200000000000}]}, {"int": 499000000000}, {"int": 200}, {"bytes": "00"}]}}}`

func utxoFrom(t *testing.T, raw string) koios.UTxO {
	t.Helper()
	var u koios.UTxO
	if err := json.Unmarshal([]byte(raw), &u); err != nil {
		t.Fatal(err)
	}
	return u
}

func TestParseV1(t *testing.T) {
	p, err := ParseV1(utxoFrom(t, v1Pool))
	if err != nil {
		t.Fatal(err)
	}
	if !p.AssetA.IsADA() || p.AssetB.AssetName != "534e454b" || p.ReserveA.String() != "40000000000" || p.ReserveB.String() != "14000000" {
		t.Errorf("pool %+v / %+v, reserves %s / %s", p.AssetA, p.AssetB, p.ReserveA, p.ReserveB)
	}
	if p.Liquidity.Sign() != 0 || p.LPAsset.PolicyID != V1PoolNFTPolicy || p.LPAsset.AssetName != "a1b2" {
		t.Errorf("liquidity %s, pool id %+v", p.Liquidity, p.LPAsset)
	}
	// A pool holding some of its own LP tokens is still a pool with ADA.
	u := utxoFrom(t, v1Pool)
	u.AssetList = append(u.AssetList, koios.AssetAmount{PolicyID: v1LPPolicy, AssetName: "a1b2", Quantity: "500"})
	if p, err := ParseV1(u); err != nil || !p.AssetA.IsADA() || p.AssetB.AssetName != "534e454b" {
		t.Errorf("pool with LP tokens: %+v / %+v, %v", p.AssetA, p.AssetB, err)
	}
	u.AssetList = u.AssetList[:1] // no factory token or NFT: not a pool
	if _, err := ParseV1(u); err == nil {
		t.Error("an output without the factory token was read as a pool")
	}
}

func TestParseStable(t *testing.T) {
	p, err := ParseStable(utxoFrom(t, djedIUSD), StablePools[0])
	if err != nil {
		t.Fatal(err)
	}
	// The balances are the reserves; the fees the UTxO holds on top are not.
	if p.ReserveA.String() != "300000000000" || p.ReserveB.String() != "200000000000" || p.AssetA != djed || p.AssetB != iusd {
		t.Errorf("reserves %s %+v / %s %+v", p.ReserveA, p.AssetA, p.ReserveB, p.AssetB)
	}
	if p.Liquidity.String() != "499000000000" || p.LPAsset != StablePools[0].NFT || p.DecimalsB != 6 {
		t.Errorf("liquidity %s, pool id %+v, decimals %d", p.Liquidity, p.LPAsset, p.DecimalsB)
	}
}
