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
	var out []Quote
	for _, s := range t.tracked() {
		q := s.quote
		q.PriceUSD = q.PriceADA * usdPerADA
		q.Fingerprint, q.Created, q.Description, q.Website = s.info.Fingerprint, s.info.Created, s.info.Description, s.info.Website
		for i := len(s.trades) - 1; i >= 0 && !s.trades[i].Time.Before(cut); i-- { // the 24h volume by DEX and pair
			tr := s.trades[i]
			if q.VolumeByDEX == nil {
				q.VolumeByDEX, q.VolumeByPair = map[string]float64{}, map[string]float64{}
			}
			q.VolumeByDEX[cmp.Or(tr.DEX, "Minswap V2")] += tr.AmountADA
			q.VolumeByPair[cmp.Or(tr.DEX, "Minswap V2")+" "+cmp.Or(tr.Via, "ADA")] += tr.AmountADA
		}
		if n := s.issued(); n != nil { // minus a protocol's reserve (reserves.go)
			q.TotalSupply = scaled(n, q.Decimals)
		}
		q.Periods = periodsOf(s, now) // 5m, 1h, 4h and 24h: change, volume, buys and sells
		q.HasLogo = len(s.logo) > 0 || s.logoURL != ""
		q.TVLADA, q.TVLByDEX, q.TVLByPair, q.TVLChange24h = s.tvlNow(now, t.usdAt)
		if len(s.points) > 0 {
			q.Change24h = changePct(s.points, cut.Unix())
			q.Volume24hADA = volumeSince(s.points, cut.Unix())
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

// Logo returns a token's logo: PNG bytes (token registry, or embedded in its
// CIP-68 metadata), or else a link to its CIP-68 logo; ok is false without one.
func (t *Tracker) Logo(id string) (png []byte, link string, ok bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	for _, s := range t.states {
		if strings.EqualFold(s.slug, id) && (len(s.logo) > 0 || s.logoURL != "") {
			return s.logo, s.logoURL, true
		}
	}
	return nil, "", false
}
