package sundae

import (
	"encoding/json"
	"testing"

	"cardano-analytics/internal/koios"
)

const strike = `{"policy_id": "f13ac4d66b3ee19a6aa0f2a22298737bd907cc95121662fc971b5275", "asset_name": "535452494b45", "decimals": 6, "quantity": "900000000000"}`

// adaStrike is a SundaeSwap V3 ADA/STRIKE pool UTxO the way Koios returns it:
// assets as bare lists, the NFT named 000de140 + the identifier, and 2 ADA
// of protocol fees in the last field.
const adaStrike = `{
  "tx_hash": "bb22", "tx_index": 1, "block_time": 1791180000, "value": "302000000000",
  "asset_list": [` + strike + `,
    {"policy_id": "` + PoolCredential + `", "asset_name": "000de1409a9b", "decimals": 0, "quantity": "1"}],
  "inline_datum": {"bytes": "", "value": {"constructor": 0, "fields": [
    {"bytes": "9a9b"},
    {"list": [{"list": [{"bytes": ""}, {"bytes": ""}]}, {"list": [{"bytes": "f13ac4d66b3ee19a6aa0f2a22298737bd907cc95121662fc971b5275"}, {"bytes": "535452494b45"}]}]},
    {"int": 5000000000}, {"int": 30}, {"int": 30},
    {"constructor": 1, "fields": []}, {"int": 0},
    {"int": 2000000000}
  ]}}
}`

// usdmIUSD is a stable pool: USDM/iUSD, with fees held in both tokens.
const usdmIUSD = `{
  "tx_hash": "cc33", "tx_index": 0, "block_time": 1791180000, "value": "5000000",
  "asset_list": [
    {"policy_id": "c48cbb3d5e57ed56e276bc45f99ab39abe94e6cd7ac39fb402da47ad", "asset_name": "0014df105553444d", "decimals": 6, "quantity": "800000000000"},
    {"policy_id": "f66d78b4a3cb3d37afa0ec36461e51ecbde00f26c8f0a68f94b69880", "asset_name": "69555344", "decimals": 6, "quantity": "700000000000"},
    {"policy_id": "` + StableCredential + `", "asset_name": "000de14077", "decimals": 0, "quantity": "1"}],
  "inline_datum": {"bytes": "", "value": {"constructor": 0, "fields": [
    {"bytes": "77"},
    {"list": [{"list": [{"bytes": "c48cbb3d5e57ed56e276bc45f99ab39abe94e6cd7ac39fb402da47ad"}, {"bytes": "0014df105553444d"}]}, {"list": [{"bytes": "f66d78b4a3cb3d37afa0ec36461e51ecbde00f26c8f0a68f94b69880"}, {"bytes": "69555344"}]}]},
    {"int": 1500000000000}, {"list": [{"int": 5}, {"int": 5}]}, {"list": [{"int": 1}, {"int": 1}]},
    {"constructor": 1, "fields": []}, {"int": 0},
    {"list": [{"int": 3000000}, {"int": 1000000}, {"int": 2000000}]},
    {"int": 200}, {"int": 0}, {"constructor": 1, "fields": []}
  ]}}
}`

func parse(t *testing.T, raw, credential string) (koios.UTxO, error) {
	t.Helper()
	var u koios.UTxO
	if err := json.Unmarshal([]byte(raw), &u); err != nil {
		t.Fatal(err)
	}
	_, err := Parse(u, credential)
	return u, err
}

func TestParseConstantProductPool(t *testing.T) {
	u, err := parse(t, adaStrike, PoolCredential)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := Parse(u, PoolCredential)
	if !p.AssetA.IsADA() || p.AssetB.AssetName != "535452494b45" {
		t.Errorf("assets %+v / %+v", p.AssetA, p.AssetB)
	}
	// ADA: 302,000 held minus 2,000 of protocol fees.
	if p.ReserveA.String() != "300000000000" || p.ReserveB.String() != "900000000000" {
		t.Errorf("reserves %s / %s", p.ReserveA, p.ReserveB)
	}
	if p.Liquidity.String() != "5000000000" || p.LPAsset.AssetName != "000de1409a9b" || p.DecimalsB != 6 {
		t.Errorf("liquidity %s, pool id %s, decimals %d", p.Liquidity, p.LPAsset.AssetName, p.DecimalsB)
	}
}

func TestParseStablePool(t *testing.T) {
	u, err := parse(t, usdmIUSD, StableCredential)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := Parse(u, StableCredential)
	// Each token minus its own protocol fees; the ADA is not a reserve here.
	if p.ReserveA.String() != "799999000000" || p.ReserveB.String() != "699998000000" {
		t.Errorf("reserves %s / %s", p.ReserveA, p.ReserveB)
	}
	if p.LPAsset.AssetName != "000de14077" || p.Liquidity.String() != "1500000000000" {
		t.Errorf("pool id %s, liquidity %s", p.LPAsset.AssetName, p.Liquidity)
	}
}

func TestParseRejectsOtherOutputs(t *testing.T) {
	var u koios.UTxO
	json.Unmarshal([]byte(adaStrike), &u)
	u.AssetList = u.AssetList[:1] // no pool NFT
	if _, err := Parse(u, PoolCredential); err == nil {
		t.Error("an output without the pool NFT was read as a pool")
	}
	u.InlineDatum = nil
	if _, err := Parse(u, PoolCredential); err == nil {
		t.Error("an output without a datum was read as a pool")
	}
}

// nightADAv4 is a SundaeSwap V4 pool of NIGHT and ADA (in that order in the
// datum), which declares its reserves; the UTxO holds a little more.
const nightADAv4 = `{"tx_hash": "v4", "tx_index": 0, "block_time": 1791180000, "value": "60001000000",
  "asset_list": [
    {"policy_id": "0691b2fecca1ac4f53cb6dfb00b7013e561d1f34403b957cbb5af1fa", "asset_name": "4e49474854", "decimals": 6, "quantity": "180000500000"},
    {"policy_id": "` + v4NFTPolicy + `", "asset_name": "000de14011", "decimals": 0, "quantity": "1"}],
  "inline_datum": {"bytes": "", "value": {"constructor": 0, "fields": [
    {"list": [
      {"list": [{"constructor": 0, "fields": [{"bytes": "0691b2fecca1ac4f53cb6dfb00b7013e561d1f34403b957cbb5af1fa"}, {"bytes": "4e49474854"}]}, {"int": 180000000000}]},
      {"list": [{"constructor": 0, "fields": [{"bytes": ""}, {"bytes": ""}]}, {"int": 60000000000}]}]},
    {"int": 900}, {"int": 800}, {"int": 0}, {"bytes": "11"}]}}}`

func TestParseV4(t *testing.T) {
	var u koios.UTxO
	if err := json.Unmarshal([]byte(nightADAv4), &u); err != nil {
		t.Fatal(err)
	}
	p, err := ParseV4(u)
	if err != nil {
		t.Fatal(err)
	}
	// ADA comes first; the declared reserves, not the extra the UTxO holds.
	if !p.AssetA.IsADA() || p.AssetB.AssetName != "4e49474854" || p.ReserveA.String() != "60000000000" || p.ReserveB.String() != "180000000000" {
		t.Errorf("assets %+v / %+v, reserves %s / %s", p.AssetA, p.AssetB, p.ReserveA, p.ReserveB)
	}
	if p.Liquidity.String() != "800" || p.LPAsset.AssetName != "000de14011" || p.DecimalsB != 6 {
		t.Errorf("liquidity %s, pool id %+v, decimals %d", p.Liquidity, p.LPAsset, p.DecimalsB)
	}
}
