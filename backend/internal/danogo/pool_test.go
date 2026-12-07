package danogo

import (
	"encoding/json"
	"testing"

	"cardano-analytics/internal/koios"
)

// adaNight is a Danogo ADA/NIGHT pool UTxO the way Koios returns it: token X
// is ADA (empty policy and name, a bare list), the pool NFT has the pool
// script as policy, and the datum carries the fees held in the pool.
const adaNight = `{
  "tx_hash": "aa11", "tx_index": 0, "block_time": 1791180000,
  "value": "1203500000000",
  "asset_list": [
    {"policy_id": "0691b2fecca1ac4f53cb6dfb00b7013e561d1f34403b957cbb5af1fa", "asset_name": "4e49474854", "decimals": 6, "quantity": "3600000000000"},
    {"policy_id": "d8b69fc53637bcfadbc4469083f706bc293f4d9d2296646c5ca167bb", "asset_name": "01ab", "decimals": 0, "quantity": "1"}
  ],
  "inline_datum": {"bytes": "", "value": {"constructor": 0, "fields": [
    {"list": [{"bytes": ""}, {"bytes": ""}]},
    {"list": [{"bytes": "0691b2fecca1ac4f53cb6dfb00b7013e561d1f34403b957cbb5af1fa"}, {"bytes": "4e49474854"}]},
    {"int": 30},
    {"int": 2500000000},
    {"int": 1000000},
    {"int": 1000000},
    {"constructor": 0, "fields": [{"int": 1}, {"int": 2}]},
    {"constructor": 0, "fields": [{"int": 3}, {"int": 2}]},
    {"int": 0}, {"int": 0},
    {"int": 987654321},
    {"int": 1100}
  ]}}
}`

func TestParseADAPool(t *testing.T) {
	var u koios.UTxO
	if err := json.Unmarshal([]byte(adaNight), &u); err != nil {
		t.Fatal(err)
	}
	p, err := Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	if !p.AssetA.IsADA() || p.AssetB.AssetName != "4e49474854" {
		t.Errorf("assets %+v / %+v", p.AssetA, p.AssetB)
	}
	// ADA: 1,203,500 minus 2,500 platform fee, 3 kept and 1 of swap fees.
	if got := p.ReserveA.String(); got != "1200996000000" {
		t.Errorf("ADA reserve %s, want 1200996000000", got)
	}
	if got := p.ReserveB.String(); got != "3599999000000" {
		t.Errorf("NIGHT reserve %s, want 3599999000000", got)
	}
	if p.Liquidity.String() != "987654321" || p.LPAsset.AssetName != "01ab" || p.DecimalsB != 6 {
		t.Errorf("liquidity %s, pool id %s, decimals %d", p.Liquidity, p.LPAsset.AssetName, p.DecimalsB)
	}
	if price := p.PriceADA(); price < 0.3336 || price > 0.3337 {
		t.Errorf("price %v, want about 0.33361", price)
	}
}

func TestParseRejectsOtherOutputs(t *testing.T) {
	var u koios.UTxO
	if err := json.Unmarshal([]byte(adaNight), &u); err != nil {
		t.Fatal(err)
	}
	u.AssetList = u.AssetList[:1] // no pool NFT: not a pool
	if _, err := Parse(u); err == nil {
		t.Error("an output without the pool NFT was read as a pool")
	}
	u.InlineDatum = nil
	if _, err := Parse(u); err == nil {
		t.Error("an output without a datum was read as a pool")
	}
}
