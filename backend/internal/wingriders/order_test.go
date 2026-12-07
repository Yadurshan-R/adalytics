package wingriders

import (
	"encoding/json"
	"testing"

	"cardano-analytics/internal/koios"
)

// order is a WingRiders V2 swap order for the ADA/IAG pool holding lovelace
// and IAG; direction 0 offers ADA (A), 1 offers IAG (B). The oil is 2 ADA.
func order(t *testing.T, direction, lovelace, iag string) koios.TxOutput {
	t.Helper()
	raw := `{"tx_hash": "o", "tx_index": 0, "value": "` + lovelace + `",
	  "payment_addr": {"bech32": "addr1worder", "cred": "` + OrderScripts[0] + `"},
	  "asset_list": [{"policy_id": "5d16cc1a177b5d9ba9cfa9793b07e60f1fb70fea1f8aef064415d114", "asset_name": "494147", "decimals": 6, "quantity": "` + iag + `"}],
	  "inline_datum": {"bytes": "", "value": {"constructor": 0, "fields": [
	    {"int": 2000000}, {"constructor": 0, "fields": []}, {"constructor": 0, "fields": []},
	    {"bytes": ""}, {"constructor": 0, "fields": []}, {"int": 1791180000000},
	    {"bytes": ""}, {"bytes": ""}, {"bytes": "5d16cc1a177b5d9ba9cfa9793b07e60f1fb70fea1f8aef064415d114"}, {"bytes": "494147"},
	    {"constructor": 0, "fields": [{"constructor": ` + direction + `, "fields": []}, {"int": 1}]},
	    {"int": 1}, {"int": 1}]}}}`
	var out koios.TxOutput
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestOrderOffers(t *testing.T) {
	// Offers ADA: 504 held minus the 2 ADA agent fee and the 2 ADA oil.
	_, offersA, amount, swap, ok := Order(order(t, "0", "504000000", "0"))
	if !ok || !swap || !offersA || amount.String() != "500000000" {
		t.Errorf("ADA offer: ok %v swap %v A %v amount %v, want 500000000 of A", ok, swap, offersA, amount)
	}
	// Offers IAG: all the IAG it holds.
	_, offersA, amount, swap, ok = Order(order(t, "1", "4000000", "123000000"))
	if !ok || !swap || offersA || amount.String() != "123000000" {
		t.Errorf("IAG offer: ok %v swap %v A %v amount %v, want 123000000 of B", ok, swap, offersA, amount)
	}
	other := order(t, "0", "504000000", "0")
	other.PaymentAddr.Cred = "ff"
	if _, _, _, _, ok := Order(other); ok {
		t.Error("an input that is not at an order script was read as an order")
	}
}
