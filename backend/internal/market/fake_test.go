// The fake Koios server the tests talk to: it answers each endpoint the
// Tracker uses from the transactions and pools a test gives it.
package market

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"cardano-analytics/internal/koios"
)

// fakeTx is one transaction the fake Koios server knows about.
type fakeTx struct {
	hash   string
	height int
	time   int64
	ins    []koios.TxOutput // pools the transaction spent, for swaps counted input to output
	outs   []koios.TxOutput
}

// fake is a pretend Koios server. Tests set its transactions and pools,
// then check which requests the Tracker sent.
type fake struct {
	t       *testing.T
	mu      sync.Mutex
	txs     []fakeTx
	tip     int
	spent   bool // what utxo_info answers next
	calls   []string
	queries []string     // _after_block_height of each credential_txs call
	pools   []koios.UTxO // what asset_utxos answers: the pools as they are now
	idle    []koios.UTxO // what credential_utxos answers: every pool at a script now
	badCred string       // a script whose credential_utxos listing Koios refuses
	noCred  bool         // credential_utxos answers with payment_cred empty, as Koios may
	bodies  []int        // size of each asset_utxos request body
}

// serve answers each Koios endpoint the Tracker uses from the fake's data,
// and records every request.
func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer test-token" {
		f.t.Errorf("missing bearer token on %s", r.URL.Path)
	}
	body, _ := io.ReadAll(r.Body)
	f.calls = append(f.calls, r.URL.Path)

	switch r.URL.Path {
	case "/asset_info":
		// 76,715,880,000 SNEK (0 decimals) and a tiny PNG logo.
		w.Write([]byte(`[{"policy_id":"279c909f348e533da5808898f87f9a14bb2c3dfbbacccd631d927a3f","asset_name":"534e454b","fingerprint":"asset108xu02ckwrfc8qs9d97mgyh4kn8gdu9w8f5sxk","creation_time":1682340000,"total_supply":"76715880000","token_registry_metadata":{"decimals":0,"logo":"iVBORw0KGgo=","description":"  The snek token.  ","url":"https://snek.com"}}]`))
	case "/tip":
		json.NewEncoder(w).Encode([]koios.Tip{{BlockHeight: f.tip, BlockTime: testNow.Unix()}})
	case "/credential_txs":
		var req struct {
			Scripts []string `json:"_payment_credentials"`
			After   int      `json:"_after_block_height"`
		}
		json.Unmarshal(body, &req)
		if strings.Join(req.Scripts, " ") != strings.Join(PoolScripts, " ") {
			f.t.Errorf("credential_txs asked for %v, want every pool script (dexes.go)", req.Scripts)
		}
		f.queries = append(f.queries, strings.TrimSpace(strings.Split(string(body), "_after_block_height\":")[1][:8]))
		var rows []koios.ListedTx
		for i := len(f.txs) - 1; i >= 0; i-- {
			if f.txs[i].height >= req.After {
				rows = append(rows, koios.ListedTx{TxHash: f.txs[i].hash, BlockHeight: f.txs[i].height, BlockTime: f.txs[i].time})
			}
		}
		// Pages, like Koios: offset and limit.
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if offset > len(rows) {
			offset = len(rows)
		}
		rows = rows[offset:]
		if limit > 0 && limit < len(rows) {
			rows = rows[:limit]
		}
		json.NewEncoder(w).Encode(rows)
	case "/tx_info":
		var req struct {
			Hashes []string `json:"_tx_hashes"`
		}
		json.Unmarshal(body, &req)
		var out []koios.Tx
		for _, h := range req.Hashes {
			for _, tx := range f.txs {
				if tx.hash == h {
					out = append(out, koios.Tx{TxHash: h, BlockHeight: tx.height, TxTimestamp: tx.time, Inputs: tx.ins, Outputs: tx.outs})
				}
			}
		}
		json.NewEncoder(w).Encode(out)
	case "/utxo_info":
		var req struct {
			Refs []string `json:"_utxo_refs"`
		}
		json.Unmarshal(body, &req)
		hash, _, _ := strings.Cut(req.Refs[0], "#")
		json.NewEncoder(w).Encode([]map[string]any{{"tx_hash": hash, "tx_index": 0, "is_spent": f.spent}})
	case "/asset_utxos":
		if got := r.URL.Query().Get("address"); got != "eq."+PoolAddress && got != "" { // "": by pool NFT (vyfi.go)
			f.t.Errorf("asset_utxos not filtered to the pool address: %q", got)
		}
		f.bodies = append(f.bodies, len(body))
		pools := f.pools
		if pools == nil {
			pools = []koios.UTxO{}
		}
		json.NewEncoder(w).Encode(pools)
	case "/credential_utxos": // only the outputs at the scripts asked for, as Koios does
		var req struct {
			Scripts []string `json:"_payment_credentials"`
		}
		json.Unmarshal(body, &req)
		if slices.Contains(req.Scripts, f.badCred) {
			http.Error(w, "statement timeout", http.StatusBadRequest)
			return
		}
		idle := []koios.UTxO{}
		for _, u := range f.idle {
			if slices.Contains(req.Scripts, u.PaymentCred) {
				if f.noCred {
					u.PaymentCred = ""
				}
				idle = append(idle, u)
			}
		}
		json.NewEncoder(w).Encode(idle)
	default:
		f.t.Errorf("unexpected request %s", r.URL.Path)
	}
}
