package vyfi

import (
	"encoding/json"
	"testing"

	"cardano-analytics/internal/koios"
)

// iag is IAG's policy and name, as in VyFinance's unitsPair.
const iag = "5d16cc1a177b5d9ba9cfa9793b07e60f1fb70fea1f8aef064415d114494147"

func TestPaymentCredential(t *testing.T) {
	// Minswap V1's pool address and its known script hash.
	got, err := paymentCredential("addr1w8snz7c4974vzdpxu65ruphl3zjdvtxw8strf2c2tmqnxzgusf9xw")
	if err != nil || got != "e1317b152faac13426e6a83e06ff88a4d62cce3c1634ab0a5ec13309" {
		t.Errorf("credential %q, %v", got, err)
	}
	if _, err := paymentCredential("not an address"); err == nil {
		t.Error("a bad address was read")
	}
}

func TestRead(t *testing.T) {
	p, ok := read(listed{
		UnitsPair: "lovelace/" + iag,
		Address:   "addr1w8snz7c4974vzdpxu65ruphl3zjdvtxw8strf2c2tmqnxzgusf9xw",
		JSON:      `{"mainNFT":{"currencySymbol":"aa11","tokenName":""},"aAsset":{"currencySymbol":"","tokenName":""}}`,
		IsLive:    true,
	})
	if !ok || !p.Assets[0].IsADA() || p.Assets[1].PolicyID != iag[:56] || p.Assets[1].AssetName != "494147" || p.NFTPolicy != "aa11" || p.FeesSwapped {
		t.Errorf("pool %+v, ok %v", p, ok)
	}
	if _, ok := read(listed{UnitsPair: "lovelace", JSON: "{}"}); ok {
		t.Error("an entry without a pair was read")
	}
}

// pool is a VyFinance ADA/IAG pool UTxO with its NFT, with or without its datum.
func pool(t *testing.T, datum string) koios.UTxO {
	t.Helper()
	raw := `{"tx_hash": "vy", "tx_index": 0, "block_time": 1791180000, "value": "50003000000",
	  "asset_list": [{"policy_id": "` + iag[:56] + `", "asset_name": "494147", "decimals": 6, "quantity": "300000500000"},
	                 {"policy_id": "aa11", "asset_name": "", "decimals": 0, "quantity": "1"}]` + datum + `}`
	var u koios.UTxO
	if err := json.Unmarshal([]byte(raw), &u); err != nil {
		t.Fatal(err)
	}
	return u
}

func TestParse(t *testing.T) {
	def := Pool{NFTPolicy: "aa11", Assets: [2]koios.Asset{{}, {PolicyID: iag[:56], AssetName: "494147"}}}
	// With the datum: 2 ADA kept aside and the fees (1 ADA, 0.5 IAG) taken off.
	p, err := Parse(pool(t, `, "inline_datum": {"bytes": "", "value": {"constructor": 0, "fields": [{"int": 1000000}, {"int": 500000}, {"int": 777}]}}`), def)
	if err != nil || p.ReserveA.String() != "50000000000" || p.ReserveB.String() != "300000000000" || p.Liquidity.String() != "777" {
		t.Errorf("with datum: %s / %s, liquidity %v, %v", p.ReserveA, p.ReserveB, p.Liquidity, err)
	}
	// Without it: what the UTxO holds, minus the 2 ADA kept aside.
	p, err = Parse(pool(t, ""), def)
	if err != nil || p.ReserveA.String() != "50001000000" || p.ReserveB.String() != "300000500000" || p.LPAsset.PolicyID != "aa11" {
		t.Errorf("without datum: %s / %s, pool id %+v, %v", p.ReserveA, p.ReserveB, p.LPAsset, err)
	}
}
