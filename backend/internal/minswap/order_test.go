package minswap

import (
	"encoding/json"
	"testing"

	"cardano-analytics/internal/koios"
)

// swapStep is an order datum with only the fields SwapExactIn reads: six
// placeholders, then the step.
func swapStep(t *testing.T, step string) *koios.InlineDatum {
	t.Helper()
	var d koios.InlineDatum
	raw := `{"bytes": "", "value": {"constructor": 0, "fields": [{"int": 0}, {"int": 0}, {"int": 0}, {"int": 0}, {"int": 0}, {"int": 0}, ` + step + `]}}`
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	return &d
}

func TestSwapExactIn(t *testing.T) {
	// A to B, a specific 1,000.
	aToB, specific, deducted, ok := SwapExactIn(swapStep(t, `{"constructor": 0, "fields": [{"constructor": 1, "fields": []}, {"constructor": 0, "fields": [{"int": 1000}]}, {"int": 1}, {"constructor": 0, "fields": []}]}`))
	if !ok || !aToB || specific.String() != "1000" || deducted != nil {
		t.Errorf("specific: ok %v aToB %v specific %v deducted %v", ok, aToB, specific, deducted)
	}
	// B to A, all the order holds minus 5.
	aToB, specific, deducted, ok = SwapExactIn(swapStep(t, `{"constructor": 0, "fields": [{"constructor": 0, "fields": []}, {"constructor": 1, "fields": [{"int": 5}]}, {"int": 1}, {"constructor": 0, "fields": []}]}`))
	if !ok || aToB || specific != nil || deducted.String() != "5" {
		t.Errorf("all: ok %v aToB %v specific %v deducted %v", ok, aToB, specific, deducted)
	}
	// Another step (constructor 1: swap exact out) is not read.
	if _, _, _, ok := SwapExactIn(swapStep(t, `{"constructor": 1, "fields": []}`)); ok {
		t.Error("a swap exact out was read as a swap exact in")
	}
}
