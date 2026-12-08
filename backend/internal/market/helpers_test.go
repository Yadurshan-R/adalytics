// Test helpers: real Minswap pool data, and a Tracker wired to the fake Koios (fake_test.go).
package market

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
	"cardano-analytics/internal/vyfi"
)

var testNow = time.Unix(1791180000, 0)

// loadPools reads real Minswap pools (SNEK/MIN and SNEK/ADA) saved from Koios.
func loadPools(t *testing.T) []koios.UTxO {
	t.Helper()
	data, err := os.ReadFile("../minswap/testdata/snek_pools.json")
	if err != nil {
		t.Fatal(err)
	}
	var pools []koios.UTxO
	if err := json.Unmarshal(data, &pools); err != nil {
		t.Fatal(err)
	}
	return pools
}

// poolOutput is the real SNEK/ADA pool from testdata with a chosen ADA reserve.
func poolOutput(t *testing.T, txHash, reserveADA string) koios.TxOutput {
	p := loadPools(t)[1]
	out := koios.TxOutput{TxHash: txHash, TxIndex: 0, AssetList: p.AssetList}
	out.PaymentAddr.Cred = minswap.PoolCredential
	out.PaymentAddr.Bech32 = PoolAddress
	datum := *p.InlineDatum
	datum.Value.Fields = append([]koios.PlutusData(nil), datum.Value.Fields...)
	n := json.Number(reserveADA)
	datum.Value.Fields[4] = koios.PlutusData{Int: &n}
	out.InlineDatum = &datum
	return out
}

// swapOutput is the SNEK/ADA pool with chosen LP supply and reserves (SNEK has 0 decimals).
func swapOutput(t *testing.T, txHash, liquidity, reserveADA, reserveSNEK string) koios.TxOutput {
	out := poolOutput(t, txHash, reserveADA)
	fields := out.InlineDatum.Value.Fields
	l, b := json.Number(liquidity), json.Number(reserveSNEK)
	fields[3] = koios.PlutusData{Int: &l}
	fields[5] = koios.PlutusData{Int: &b}
	return out
}

// otherOutput is an output of some other Minswap pool (not one of ours).
func otherOutput(t *testing.T, txHash string) koios.TxOutput {
	p := loadPools(t)[0] // SNEK/MIN pool
	out := koios.TxOutput{TxHash: txHash, AssetList: p.AssetList, InlineDatum: p.InlineDatum}
	out.PaymentAddr.Cred = minswap.PoolCredential
	return out
}

// snekToken is SNEK from tokens.json.
func snekToken(t *testing.T) Token {
	for _, tok := range Tokens {
		if tok.Asset.AssetName == "534e454b" && strings.HasPrefix(tok.Asset.PolicyID, "279c909f") {
			return tok
		}
	}
	t.Fatal("SNEK not in tokens.json")
	return Token{}
}

// newTracker starts a fake Koios server and a Tracker for SNEK that uses it,
// with the clock fixed at testNow.
func newTracker(t *testing.T, f *fake) *Tracker {
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	tr := NewTracker(koios.New(srv.URL, "test-token"), []Token{snekToken(t)}, time.Minute, log.New(io.Discard, "", 0))
	tr.now = func() time.Time { return testNow }
	tr.async = func(f func()) { f() }                                             // the rest of the first day, read in place
	tr.vyfi.list = func(context.Context) ([]vyfi.Pool, error) { return nil, nil } // no VyFinance API in tests
	return tr
}
