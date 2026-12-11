package minswap

import "math/big"

// Band is a concentrated-liquidity pool's price range (Danogo): the square
// roots of its lowest and highest price, each as a fraction, from the pool's
// datum (sqrt_lower_price, sqrt_upper_price). Its prices are y per x, with
// x the pool's asset A and y its asset B.
type Band struct {
	LowerNum, LowerDen *big.Int // √(lowest price)
	UpperNum, UpperDen *big.Int // √(highest price)
}

// MarginalPrice is the price of one smallest unit of asset B in smallest
// units of asset A that the next small swap would get: the reserve ratio
// A/B for a constant product pool, and for a concentrated-liquidity pool
// (Band set) the ratio of its virtual reserves, the constant product
// reserves its liquidity equals inside the band. ok is false when a side is
// empty (a position outside its band, or an empty pool).
func (p Pool) MarginalPrice() (price float64, ok bool) {
	a, b := p.ReserveA, p.ReserveB
	if a == nil || b == nil || a.Sign() <= 0 || b.Sign() <= 0 {
		return 0, false
	}
	if p.Band != nil {
		a, b = virtualReserves(a, b, *p.Band)
	}
	r, _ := new(big.Rat).SetFrac(a, b).Float64()
	return r, true
}

// virtualReserves is Charli3 Dendrite's exact integer form of the Uniswap V3
// single-band identity (amm_types.py, virtual_reserves): with liquidity L,
// aᵥ = a + L/√P_upper and bᵥ = b + L·√P_lower, where L solves
// (a + L/√P_upper)(b + L·√P_lower) = L². Each offset is rounded up.
func virtualReserves(a, b *big.Int, band Band) (*big.Int, *big.Int) {
	mul := func(xs ...*big.Int) *big.Int {
		out := big.NewInt(1)
		for _, x := range xs {
			out.Mul(out, x)
		}
		return out
	}
	ceilDiv := func(n, d *big.Int) *big.Int {
		q, m := new(big.Int).QuoRem(n, d, new(big.Int))
		if m.Sign() > 0 {
			q.Add(q, big.NewInt(1))
		}
		return q
	}
	pan, pad, pbn, pbd := band.LowerNum, band.LowerDen, band.UpperNum, band.UpperDen
	denAB, numAB := mul(pad, pbd), mul(pan, pbn)
	diff := new(big.Int).Sub(mul(b, denAB), mul(a, numAB))
	root := new(big.Int).Sqrt(new(big.Int).Add(mul(diff, diff), mul(big.NewInt(4), a, b, pad, pad, pbn, pbn)))
	liqNum := new(big.Int).Add(new(big.Int).Add(mul(b, denAB), mul(a, numAB)), root)
	liqDen := mul(big.NewInt(2), new(big.Int).Sub(mul(pbn, pad), mul(pbd, pan)))
	if liqDen.Sign() <= 0 {
		return a, b // an empty band: fall back to the reserves
	}
	av := new(big.Int).Add(ceilDiv(mul(liqNum, pbd), mul(liqDen, pbn)), a)
	bv := new(big.Int).Add(ceilDiv(mul(liqNum, pan), mul(liqDen, pad)), b)
	return av, bv
}

// AtBandEdge reports whether a concentrated-liquidity pool's price has run
// to the edge of its band (within 0.5% of its lowest or highest price): it
// then holds almost only one asset and its price is the band's limit, not
// the market's. Always false for a pool without a band.
func (p Pool) AtBandEdge() bool {
	if p.Band == nil {
		return false
	}
	m, ok := p.MarginalPrice() // B in A: 1/P, with P the band's y per x
	if !ok {
		return true
	}
	square := func(n, d *big.Int) float64 {
		r, _ := new(big.Rat).SetFrac(n, d).Float64()
		return r * r
	}
	price, lo, hi := 1/m, square(p.Band.LowerNum, p.Band.LowerDen), square(p.Band.UpperNum, p.Band.UpperDen)
	return price <= lo*1.005 || price >= hi*0.995
}
