package market

import (
	"math/big"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// What the Tracker keeps in memory for each token and each pool state.

// tokenState is everything the Tracker keeps in memory for one token.
type tokenState struct {
	token      Token
	slug       string // unique id for page addresses
	lp         koios.Asset
	poolRef    string          // current pool UTxO "tx_hash#index"; empty until found
	lastHeight int             // block height of the newest pool state we read
	history    []poolState     // every pool state in the kept history, oldest first
	refs       map[string]bool // pool UTxOs already in history, so none is added twice
	points     []Point         // one per pool state, oldest first (built from history)
	trades     []Trade         // swaps with amounts, oldest first (built from history)
	readFrom   int             // when the pool is spent but its swap not read yet: block to read from
	cross      []*crossPool    // token/token pools this token is in (crosspools.go)
	supply     *big.Int        // total supply in the smallest unit, from asset_info
	reserved   *big.Int        // part of supply in its protocol's reserve, not given out (reserves.go)
	logo       []byte          // PNG from the token registry
	mint       *mintPolicy     // the minting policy from script_info; nil until read
	info       Quote           // fingerprint, created, description and website from asset_info
	infoDone   bool            // asset_info answered for this token (details.go)
	quote      Quote
}

// poolState is a pool right after one transaction.
type poolState struct {
	pool    minswap.Pool
	before  *minswap.Pool // the pool as the transaction spent it (its input); nil if not known
	height  int
	order   int64       // sorts states in chain order: block height, then position in the block
	fills   []fill      // each wallet's part of the swap; nil if it could not be split
	cfills  []crossFill // the same for a Minswap pool of two tokens (crossfills.go)
	offers  []*big.Int  // what a batch's orders offered of asset A and B (orderbatches.go)
	skipped float64     // ADA of swaps in a batch that also changed the liquidity, not counted (skipped.go)
	zapped  float64     // ADA swapped inside its deposits or withdrawals, not counted (skipped.go)
	current bool        // found as the pool is now (asset_utxos, credential_utxos), not read from its transaction
}

// chainOrder gives one number for sorting transactions in the order they
// happened: block height first, then position inside the block.
func chainOrder(height, blockIndex int) int64 { return int64(height)*100_000 + int64(blockIndex) }
