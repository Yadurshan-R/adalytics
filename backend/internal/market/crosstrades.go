package market

import (
	"math"
	"sort"
)

// The trades a token gets from its swaps in token/token pools (crosspools.go).

// crossTrades turns a token's legs in token/token pools into trades and
// chart points, each valued in ADA at the token's price at that moment
// (points: the token's own ADA pool, oldest first). Legs older than cut are
// left out. It returns them oldest first.
func crossTrades(s *tokenState, points []Point, cut int64) ([]Trade, []Point) {
	var legs []leg
	for _, cp := range s.cross {
		for k := range cp.side {
			if cp.side[k] == s {
				legs = append(legs, cp.legs[k]...)
			}
		}
	}
	if len(legs) == 0 || len(points) == 0 {
		return nil, nil
	}
	sort.SliceStable(legs, func(i, j int) bool { return legs[i].order < legs[j].order })
	var trades []Trade
	var pts []Point
	j, price := 0, points[0].Price
	for _, l := range legs {
		at := l.time.Unix()
		for j < len(points) && points[j].Time <= at { // the last ADA pool price at or before the swap
			price = points[j].Price
			j++
		}
		if at <= cut || price <= 0 {
			continue
		}
		tok := math.Abs(l.token)
		value, paid := tok*price, price
		if l.ada > 0 { // an ADA pool: the ADA that moved, and the price it was filled at
			value, paid = l.ada, l.ada/tok
		}
		if value < MinTradeADA {
			continue
		}
		side := "sell"
		if l.token > 0 {
			side = "buy"
		}
		trades = append(trades, Trade{Time: l.time, Side: side, PriceADA: paid, AmountADA: value, AmountToken: tok, TxHash: l.tx, Wallet: l.wallet, Via: l.via, DEX: l.dex})
		pts = append(pts, Point{Time: at, Price: price, VolumeADA: value})
	}
	return trades, pts
}

// addCross adds the token's swaps in token/token pools to its trades and chart
// points, valued at the prices already built from its ADA pool. Called by
// rebuild with t.mu held.
func (s *tokenState) addCross(cut int64) {
	ct, cp := crossTrades(s, s.points, cut)
	if len(ct) == 0 {
		return
	}
	s.trades = append(s.trades, ct...)
	s.points = append(s.points, cp...)
	sort.SliceStable(s.trades, func(i, j int) bool { return s.trades[i].Time.Before(s.trades[j].Time) })
	sort.SliceStable(s.points, func(i, j int) bool { return s.points[i].Time < s.points[j].Time })
}
