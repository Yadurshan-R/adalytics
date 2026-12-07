package wingriders

import (
	"encoding/json"
	"testing"

	"cardano-analytics/internal/koios"
)

// adaIAG is a WingRiders V2 ADA/IAG pool UTxO the way Koios returns it, with
// fees held in its treasuries.
const adaIAG = `{"tx_hash": "wr", "tx_index": 0, "block_time": 1791180000, "value": "100013000000",
  "asset_list": [
    {"policy_id": "5d16cc1a177b5d9ba9cfa9793b07e60f1fb70fea1f8aef064415d114", "asset_name": "494147", "decimals": 6, "quantity": "700000200000"},
    {"policy_id": "` + lpPolicy + `", "asset_name": "4c", "decimals": 0, "quantity": "1"},
    {"policy_id": "` + lpPolicy + `", "asset_name": "77aa", "decimals": 0, "quantity": "9000000000"}],
  "inline_datum": {"bytes": "", "value": {"constructor": 0, "fields": [
    {"bytes": "00"}, {"bytes": ""}, {"bytes": ""},
    {"bytes": "5d16cc1a177b5d9ba9cfa9793b07e60f1fb70fea1f8aef064415d114"}, {"bytes": "494147"},
    {"int": 30}, {"int": 5}, {"int": 0}, {"int": 0}, {"int": 10000}, {"int": 2000000}, {"int": 1791180000000},
    {"int": 6000000}, {"int": 100000}, {"int": 2000000}, {"int": 50000}, {"int": 2000000}, {"int": 50000},
    {"constructor": 1, "fields": []}, {"constructor": 1, "fields": []}, {"constructor": 0, "fields": []}]}}}`

func TestParse(t *testing.T) {
	var u koios.UTxO
	if err := json.Unmarshal([]byte(adaIAG), &u); err != nil {
		t.Fatal(err)
	}
	p, err := Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	// ADA: 100,013 held minus 10 of treasuries and the 3 kept aside. IAG: minus 0.2.
	if !p.AssetA.IsADA() || p.ReserveA.String() != "100000000000" || p.ReserveB.String() != "700000000000" {
		t.Errorf("reserves %s / %s", p.ReserveA, p.ReserveB)
	}
	if p.Liquidity.String() != "9000000000" || p.LPAsset.AssetName != "77aa" || p.DecimalsB != 6 {
		t.Errorf("liquidity %s, pool id %+v, decimals %d", p.Liquidity, p.LPAsset, p.DecimalsB)
	}
	u.AssetList = u.AssetList[:1] // no validity token: not a pool
	if _, err := Parse(u); err == nil {
		t.Error("an output without the validity token was read as a pool")
	}
}
