package market

import (
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"

	"cardano-analytics/internal/minswap"
)

// Trades: the Trade type, how a pool change becomes trades, and a token's
// recent trades for the API.

// Trade is one swap against a token's pool, worked out from how the pool's
// reserves changed. Minswap fills orders in batches, so a trade can be several
// orders filled in the same transaction.
type Trade struct {
	Time        time.Time `json:"time"`
	Side        string    `json:"side"`         // "buy" (ADA in, token out) or "sell"
	PriceADA    float64   `json:"price_ada"`    // ADA paid or received per whole token
	AmountADA   float64   `json:"amount_ada"`   // ADA in or out of the pool
	AmountToken float64   `json:"amount_token"` // whole tokens out of or into the pool
	TxHash      string    `json:"tx_hash"`
	Fill        int       `json:"fill"`             // which order in the transaction: one wallet can have two in one batch
	Wallet      string    `json:"wallet,omitempty"` // stake address of the trader; "" if not known
	Via         string    `json:"via,omitempty"`    // the other token, for a swap in a token/token pool (AmountADA is its value then)
	DEX         string    `json:"dex,omitempty"`    // the DEX, when not Minswap V2 (dexes.go)
	method      string    // how a Minswap V2 ADA pool trade was counted: "wallet", "offers" or "net" (Quote.VolumeByMethod)
}

// MaxTrades is the most recent trades the API returns for one token.
const MaxTrades = 50

// Trades returns a token's most recent trades of the last 24 hours, newest
// first, at most limit (and never more than MaxTrades).
func (t *Tracker) Trades(id string, limit int) (Quote, []Trade, error) {
	if limit <= 0 || limit > MaxTrades {
		limit = MaxTrades
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	cut := t.now().Add(-24 * time.Hour)
	for _, s := range t.states {
		if !strings.EqualFold(s.slug, id) {
			continue
		}
		out := []Trade{}
		for i := len(s.trades) - 1; i >= 0 && len(out) < limit; i-- {
			if s.trades[i].Time.Before(cut) {
				break
			}
			out = append(out, s.trades[i])
		}
		return s.quote, out, nil
	}
	return Quote{}, nil, fmt.Errorf("unknown token %q", id)
}

// replaceCurrent swaps the pool state found at startup for the same pool
// output read from its transaction. It reports whether one was replaced.
func replaceCurrent(s *tokenState, st poolState) bool {
	for i := range s.history {
		if s.history[i].pool.UTxO == st.pool.UTxO && s.history[i].current {
			s.history[i] = st
			return true
		}
	}
	return false
}

// tradesFrom turns a swap into trades: one per wallet when the transaction
// was split into fills; else, when its orders' offers are known, one trade
// for the buyers and one for the sellers (offerTrades); otherwise one trade
// without a wallet from the change in the pool's reserves.
func tradesFrom(p minswap.Pool, fills []fill, offers []*big.Int, diffADA, diffToken *big.Int) []Trade {
	var out []Trade
	if len(fills) == 0 {
		if sides := offerTrades(p, offers, diffADA, diffToken); sides != nil {
			for i := range sides {
				sides[i].method = "offers"
			}
			return sides
		}
		// The pool gives tokens when it gets ADA: tokens out is a negative diff.
		if tr, ok := tradeFrom(p, "", diffADA, new(big.Int).Neg(diffToken)); ok {
			tr.method = "net"
			out = append(out, tr)
		}
		return out
	}
	for i, f := range fills {
		if tr, ok := tradeFrom(p, f.wallet, f.ada, f.token); ok {
			tr.Fill = i // tx hash and Fill tell apart two orders of one wallet in one batch
			tr.method = "wallet"
			out = append(out, tr)
		}
	}
	return out
}

// offerTrades splits a batch that could not be split by wallet into its
// two sides, from what its orders offered (batchOffers): the buyers paid the
// ADA they offered and got the tokens the pool did not keep; the sellers
// paid the tokens they offered and got the ADA the pool did not keep. This
// is how Indigo's Iris counts Minswap V2 orders, each by its own offer, so a
// buy and a sell in one batch no longer cancel out. nil when there are no
// offers or the pool's change does not fit them.
func offerTrades(p minswap.Pool, offers []*big.Int, diffADA, diffToken *big.Int) []Trade {
	if offers == nil || offers[0].Sign()+offers[1].Sign() == 0 { // no order offered anything
		return nil
	}
	gotADA := new(big.Int).Sub(offers[0], diffADA)   // ADA the sellers received
	gotTok := new(big.Int).Sub(offers[1], diffToken) // tokens the buyers received
	if gotADA.Sign() < 0 || gotTok.Sign() < 0 || (gotADA.Sign() > 0) != (offers[1].Sign() > 0) || (gotTok.Sign() > 0) != (offers[0].Sign() > 0) {
		return nil
	}
	var out []Trade
	if tr, ok := tradeFrom(p, "", offers[0], gotTok); ok && offers[0].Sign() > 0 { // the buyers
		out = append(out, tr)
	}
	if tr, ok := tradeFrom(p, "", new(big.Int).Neg(gotADA), new(big.Int).Neg(offers[1])); ok && offers[1].Sign() > 0 { // the sellers
		tr.Fill = len(out)
		out = append(out, tr)
	}
	return out
}

// tradeFrom makes one trade from ADA into the pool and tokens to the trader.
// Both positive is a buy; both negative is a sell. Dust below MinTradeADA is
// left out.
func tradeFrom(p minswap.Pool, wallet string, ada, token *big.Int) (Trade, bool) {
	if ada.Sign() == 0 || ada.Sign() != token.Sign() {
		return Trade{}, false
	}
	a := math.Abs(scaled(ada, 6))
	tok := math.Abs(scaled(token, p.DecimalsB))
	if a < MinTradeADA || tok == 0 {
		return Trade{}, false
	}
	side := "sell"
	if ada.Sign() > 0 {
		side = "buy"
	}
	hash, _, _ := strings.Cut(p.UTxO, "#")
	return Trade{Time: p.LastSwap, Side: side, PriceADA: a / tok, AmountADA: a, AmountToken: tok, TxHash: hash, Wallet: wallet}, true
}
