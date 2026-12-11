package market

import (
	"encoding/json"
	"testing"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// pdInt, pdBytes and pdConstr build datum values the way Koios returns them.
func pdInt(n string) koios.PlutusData   { v := json.Number(n); return koios.PlutusData{Int: &v} }
func pdBytes(b string) koios.PlutusData { return koios.PlutusData{Bytes: &b} }
func pdConstr(c int, f ...koios.PlutusData) koios.PlutusData {
	return koios.PlutusData{Constructor: &c, Fields: f}
}

// v1Order is an order at cred with Dendrite's MinswapOrderDatum: step, a 2
// ADA batcher fee and a 2 ADA deposit, holding lovelace and some token.
func v1Order(cred string, step koios.PlutusData, lovelace string, tok koios.Asset, qty string) koios.TxOutput {
	o := at("addr_o", cred, "o", 0)
	addr := pdConstr(0, pdConstr(0, pdBytes("aa")), pdConstr(1))
	o.InlineDatum = &koios.InlineDatum{Value: pdConstr(0, addr, addr, pdConstr(1), step, pdInt("2000000"), pdInt("2000000"))}
	o.Value = lovelace
	if qty != "" {
		o.AssetList = []koios.AssetAmount{{PolicyID: tok.PolicyID, AssetName: tok.AssetName, Quantity: qty}}
	}
	return o
}

// TestMinswapV1Order: a V1 order wanting the token offers its ADA less the
// fee and deposit; one wanting ADA offers the token it holds; a deposit
// is for the pool but not a swap; an order for another token is not for it.
func TestMinswapV1Order(t *testing.T) {
	tok := koios.Asset{PolicyID: "bb", AssetName: "cc"}
	p := minswap.Pool{AssetA: koios.Asset{}, AssetB: tok}
	wantTok := pdConstr(0, pdConstr(0, pdBytes("bb"), pdBytes("cc")), pdInt("1"))
	wantADA := pdConstr(0, pdConstr(0, pdBytes(""), pdBytes("")), pdInt("1"))
	other := pdConstr(0, pdConstr(0, pdBytes("dd"), pdBytes("ee")), pdInt("1"))
	cases := []struct {
		o           koios.TxOutput
		forPool, sw bool
		side        int
		amount      string
	}{
		{v1Order(minswap.V1OrderCredential, wantTok, "54000000", tok, ""), true, true, 0, "50000000"},
		{v1Order(minswap.V1OrderCredential, wantADA, "4000000", tok, "777"), true, true, 1, "777"},
		{v1Order(minswap.V1OrderCredential, pdConstr(2, pdInt("1")), "9000000", tok, "5"), true, false, 0, ""},
		{v1Order(minswap.V1OrderCredential, other, "9000000", tok, ""), false, false, 0, ""},
		{v1Order("ff", wantTok, "54000000", tok, ""), false, false, 0, ""},
	}
	for i, c := range cases {
		forPool, sw, side, amount := minswapV1Order(c.o, p)
		if forPool != c.forPool || sw != c.sw || (sw && (side != c.side || amount.String() != c.amount)) {
			t.Errorf("case %d: got %v %v %d %v", i, forPool, sw, side, amount)
		}
	}
}

// TestMinswapStableOrder: a stable order offers the asset its step's input
// index names, and only orders at that pool's own order script count.
func TestMinswapStableOrder(t *testing.T) {
	sp := minswap.StablePools[0]
	p := minswap.Pool{AssetA: sp.Assets[0], AssetB: sp.Assets[1]}
	read := minswapStableOrder(sp)
	step := pdConstr(0, pdInt("1"), pdInt("0"), pdInt("1"))
	forPool, sw, side, amount := read(v1Order(sp.Order, step, "4000000", sp.Assets[1], "1234"), p)
	if !forPool || !sw || side != 1 || amount.String() != "1234" {
		t.Errorf("got %v %v %d %v", forPool, sw, side, amount)
	}
	if forPool, _, _, _ := read(v1Order(minswap.StablePools[1].Order, step, "4000000", sp.Assets[1], "1"), p); forPool {
		t.Error("another stable pool's order counted")
	}
	if !minswap.IsOrderScript(sp.Order) || !minswap.IsOrderScript(minswap.V1OrderCredential) {
		t.Error("order scripts not known for hashed datums")
	}
}
