// Package market keeps token prices and their recent history in memory.
//
// The Tracker is split over several files:
//
//	tracker.go   the Tracker type and the main loop
//	settings.go  the fixed settings (pool address, first-day span, limits)
//	state.go     what is kept for each token and each pool state
//	trades.go    trades: from pool changes, and the trades list
//	quotes.go    what the API reads: token list, charts, trades, logos
//	startup.go   the first load (last 24 hours)
//	backfill.go  older history, loaded in the background
//	update.go    the check for new swaps every minute
//	pools.go     turning transactions into pool states, prices and trades
//	crosspools.go  token/token pools (NIGHT/USDCx) and their swaps
//	crosstrades.go those swaps as each token's trades and volume, in ADA
//	details.go   supply, logos and links
//	progress.go  loading progress for the loading screen
//	format.go    small number and text helpers
package market

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"cardano-analytics/internal/koios"
	"cardano-analytics/internal/minswap"
)

// Tracker finds every token's Minswap pool and loads the last 24 hours of swaps
// at startup, then follows new swaps on a fixed interval. Everything is kept in
// memory only.
type Tracker struct {
	client   *koios.Client
	interval time.Duration
	log      *log.Logger
	now      func() time.Time

	span time.Duration // how much history is loaded and kept (HISTORY_DAYS)

	mu          sync.RWMutex
	states      []*tokenState
	loaded      bool
	dayDone     bool                  // the whole first 24 hours are read (see day.go)
	async       func(func())          // runs the rest of the first day; tests run it in place
	infoReady   bool                  // supply and logos loaded
	reservesAt  time.Time             // when the protocol reserves were last read (reserves.go)
	lastCheck   int                   // chain block height at the previous check
	firstHeight int                   // block the first (24 hour) load started from
	coveredFrom time.Time             // history is complete from this time until now
	historyDone bool                  // the whole span has been loaded
	boot        bootProgress          // where the first load is, for the loading screen
	bootStart   time.Time             // when the first load started
	activity    []Activity            // recent messages for the loading page (see activity.go)
	cross       map[string]*crossPool // token/token pools by LP asset name (crosspools.go)
	vyfi        vyfiBook              // VyFinance pools, from its API (vyfi.go); its own lock
	idleNext    time.Time             // when to list the pools that may sit idle again (idlepools.go)
	detailsBusy atomic.Bool           // a run of loadDetails is going on (startDetails)
}

// NewTracker prepares a Tracker for the given tokens. Nothing is loaded until Run is called.
func NewTracker(client *koios.Client, tokens []Token, interval time.Duration, logger *log.Logger) *Tracker {
	t := &Tracker{client: client, interval: interval, log: logger, now: time.Now, span: MaxHistoryDays * 24 * time.Hour,
		async: func(f func()) { go f() }}
	for _, tok := range tokens {
		t.states = append(t.states, &tokenState{
			token: tok,
			lp:    koios.Asset{PolicyID: minswap.LPPolicy, AssetName: tok.PoolLP},
			quote: Quote{
				Ticker: tok.Ticker, Name: tok.Name,
				PolicyID: tok.Asset.PolicyID, AssetName: tok.Asset.AssetName,
				Decimals: tok.Decimals,
				Status:   "loading",
			},
		})
	}
	assignSlugs(t.states)
	return t
}

// SetHistoryDays sets how many days of history are loaded and kept (1 to 30).
// Call it before Run.
func (t *Tracker) SetHistoryDays(days int) {
	days = min(max(days, 1), MaxHistoryDays)
	t.span = time.Duration(days) * 24 * time.Hour
}

// assignSlugs gives each token a short unique id, normally its ticker in lower
// case; tokens sharing a ticker get part of their policy ID added.
func assignSlugs(states []*tokenState) {
	base := func(s *tokenState) string {
		src := s.token.Ticker
		if src == "" {
			src = s.token.Name
		}
		var b strings.Builder
		for _, c := range strings.ToLower(src) {
			if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
				b.WriteRune(c)
			}
		}
		if b.Len() == 0 {
			return s.token.Asset.PolicyID[:8]
		}
		return b.String()
	}
	count := map[string]int{}
	for _, s := range states {
		count[base(s)]++
	}
	for _, s := range states {
		s.slug = base(s)
		if count[s.slug] > 1 {
			s.slug += "-" + s.token.Asset.PolicyID[:6]
		}
		s.quote.ID = s.slug
	}
}

// Run loads history now, then checks for new swaps every interval, until ctx ends.
func (t *Tracker) Run(ctx context.Context) {
	t.refresh(ctx)
	go t.backfillLoop(ctx)
	tick := time.NewTicker(t.interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			t.refresh(ctx)
		}
	}
}

// refresh runs once a minute: the first time it does the first load, and after
// that it starts loading token details and reserves (startDetails) and checks for new swaps.
func (t *Tracker) refresh(ctx context.Context) {
	if !t.loaded {
		t.loadHistory(ctx)
		return
	}
	t.startDetails(ctx)  // details until loaded, and the protocol reserves, in the background (reserves.go)
	t.readIdlePools(ctx) // pools with no recent swap, once an hour (idlepools.go)
	t.update(ctx)
}

// tracked returns the tokens whose pool was found and holds at least
// MinPoolADA: the ones listed and checked every minute. Call with t.mu held.
func (t *Tracker) tracked() []*tokenState {
	var out []*tokenState
	for _, s := range t.states {
		if s.poolRef != "" && s.quote.ReserveADA >= MinPoolADA {
			out = append(out, s)
		}
	}
	return out
}

// sleepCtx waits for d, or returns early with an error when ctx is cancelled.
func sleepCtx(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// blocksIn is about how many blocks Cardano makes in d.
func blocksIn(d time.Duration) int { return int(d/time.Second) / secondsPerBlock }

// failAll records an error that affects every token and logs it once.
func (t *Tracker) failAll(err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	t.mu.Lock()
	for _, s := range t.states {
		s.quote.Error = err.Error()
		if s.quote.PriceADA == 0 {
			s.quote.Status = "error"
		}
	}
	t.mu.Unlock()
	t.log.Printf("Could not update from Koios: %v (trying again in %s)", err, t.interval)
}
