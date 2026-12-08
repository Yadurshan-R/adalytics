package market

import (
	"cmp"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Quotes returns the top TopN tokens ranked by 24h trading volume. Only tokens
// with a Minswap pool holding at least MinPoolADA are ranked; tokens that did
// not trade in 24h follow, by pool size.
func (t *Tracker) Quotes() []Quote {
	t.mu.RLock()
	defer t.mu.RUnlock()
	now := t.now()
	cut := now.Add(-24 * time.Hour)
	usdPerADA := t.usdPerADA()
	week := t.rangeReady(RangeList[1])
	var out []Quote
	for _, s := range t.tracked() {
		q := s.quote
		q.PriceUSD = q.PriceADA * usdPerADA
		q.Fingerprint, q.Created, q.Description, q.Website = s.info.Fingerprint, s.info.Created, s.info.Description, s.info.Website
		traders := map[string]bool{}
		for i := len(s.trades) - 1; i >= 0; i-- {
			tr := s.trades[i]
			if tr.Time.Before(cut) {
				break
			}
			if tr.Wallet != "" {
				traders[tr.Wallet] = true
			}
			q.Trades24h++
			if q.VolumeByDEX == nil {
				q.VolumeByDEX, q.VolumeByPair = map[string]float64{}, map[string]float64{}
			}
			q.VolumeByDEX[cmp.Or(tr.DEX, "Minswap V2")] += tr.AmountADA
			q.VolumeByPair[cmp.Or(tr.DEX, "Minswap V2")+" "+cmp.Or(tr.Via, "ADA")] += tr.AmountADA
			if tr.method != "" { // the Minswap V2 ADA pool: how each batch was counted, for volumecheck
				if q.VolumeByMethod == nil {
					q.VolumeByMethod, q.BatchesByMethod = map[string]float64{}, map[string]int{}
				}
				q.VolumeByMethod[tr.method] += tr.AmountADA
				if tr.Fill == 0 {
					q.BatchesByMethod[tr.method]++
				}
			}
			if tr.Side == "buy" {
				q.Buys24h++
				q.BuyVol24hADA += tr.AmountADA
			} else {
				q.Sells24h++
				q.SellVol24hADA += tr.AmountADA
			}
		}
		for i := len(s.history) - 1; i >= 0 && !s.history[i].pool.LastSwap.Before(cut); i-- {
			st := s.history[i] // swaps in batches that also changed the liquidity (skipped.go)
			for method, v := range map[string]float64{"skipped": st.skipped, "zapped": st.zapped} {
				if v > 0 {
					if q.VolumeByMethod == nil {
						q.VolumeByMethod, q.BatchesByMethod = map[string]float64{}, map[string]int{}
					}
					q.VolumeByMethod[method] += v
					q.BatchesByMethod[method]++
				}
			}
		}
		q.MissingTxs = missingTxs(s.history, cut.Unix()) // transactions on the pool never read (skipped.go)
		if n := s.issued(); n != nil {                   // minus a protocol's reserve (reserves.go)
			q.TotalSupply = scaled(n, q.Decimals)
		}
		q.Traders24h = len(traders)
		q.PolicyState = s.mint.state(now)
		q.Periods = periodsOf(s, now)
		q.HasLogo = len(s.logo) > 0
		q.TVLADA, q.TVLByDEX, q.TVLByPair, q.TVLChange24h = s.tvlNow(now, t.usdAt)
		if len(s.points) > 0 {
			q.Change1h = changePct(s.points, now.Add(-time.Hour).Unix())
			q.Change24h = changePct(s.points, now.Add(-24*time.Hour).Unix())
			q.Volume24hADA = volumeSince(s.points, now.Add(-24*time.Hour).Unix())
			q.Sparkline = sparkline(s.points, now.Add(-24*time.Hour), now, time.Hour)
			if week {
				c := changePct(s.points, now.Add(-7*24*time.Hour).Unix())
				q.Change7d = &c
				q.Sparkline7d = sparkline(s.points, now.Add(-7*24*time.Hour), now, 2*time.Hour)
			}
		}
		out = append(out, q)
	}
	// Highest 24h volume first; equal volumes (usually no trades) by pool size.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Volume24hADA != out[j].Volume24hADA {
			return out[i].Volume24hADA > out[j].Volume24hADA
		}
		return out[i].ReserveADA > out[j].ReserveADA
	})
	if len(out) > TopN {
		out = out[:TopN]
	}
	for i := range out {
		out[i].Rank = i + 1
	}
	return out
}

// sparkline is the price at every step from start to end, for the list's small lines.
func sparkline(points []Point, start, end time.Time, step time.Duration) []float64 {
	spark := bucket(points, start, end, step)
	out := make([]float64, len(spark))
	for i, p := range spark {
		out[i] = p.Price
	}
	return out
}

// usdPerADA is the ADA/USD rate from the USDM pool (1 USDM ≈ 1 USD), or 0 if
// that pool is not tracked. Call with t.mu held.
func (t *Tracker) usdPerADA() float64 {
	for _, s := range t.states {
		if s.token.Asset == USDM && s.quote.PriceADA > 0 {
			return 1 / s.quote.PriceADA
		}
	}
	return 0
}

// ErrRangeLoading means the range's history is still loading.
var ErrRangeLoading = errors.New("this range is still loading")

// Chart returns one token's chart for a range: evenly spaced line points, or
// candles when candles is true.
func (t *Tracker) Chart(id, rangeKey string, candlesticks bool) (Quote, Range, []ChartPoint, []Candle, error) {
	r, ok := RangeByKey(rangeKey)
	if !ok {
		return Quote{}, Range{}, nil, nil, fmt.Errorf("unknown range %q: use 24H, 7D or 30D", rangeKey)
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	for _, s := range t.states {
		if !strings.EqualFold(s.slug, id) {
			continue
		}
		if !t.rangeReady(r) {
			return s.quote, r, nil, nil, ErrRangeLoading
		}
		if len(s.points) == 0 {
			return s.quote, r, []ChartPoint{}, []Candle{}, nil // still loading
		}
		now := t.now()
		if candlesticks {
			return s.quote, r, nil, candles(s.points, now.Add(-r.Span), now, r.CandleInterval), nil
		}
		return s.quote, r, bucket(s.points, now.Add(-r.Span), now, r.Interval), nil, nil
	}
	return Quote{}, r, nil, nil, fmt.Errorf("unknown token %q", id)
}

// Logo returns a token's PNG logo from the token registry, if it has one.
func (t *Tracker) Logo(id string) ([]byte, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	for _, s := range t.states {
		if strings.EqualFold(s.slug, id) && len(s.logo) > 0 {
			return s.logo, true
		}
	}
	return nil, false
}
