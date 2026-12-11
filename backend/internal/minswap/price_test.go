package minswap

import (
	"math"
	"math/big"
	"testing"
)

// TestMarginalPrice: a constant product pool's price is its reserve ratio. A
// concentrated-liquidity band from price 1 to 4 (√: 1 to 2) holding liquidity
// 1e9 at price 2.25 (y per x) has x = 166,666,667 and y = 500,000,000; its
// marginal price of B in A is 1/2.25, not the reserve ratio 1/3. A side
// that is empty has no price.
func TestMarginalPrice(t *testing.T) {
	cp := Pool{ReserveA: big.NewInt(3000), ReserveB: big.NewInt(1000)}
	if p, ok := cp.MarginalPrice(); !ok || p != 3 {
		t.Errorf("constant product: %v %v, want 3", p, ok)
	}
	one, two := big.NewInt(1), big.NewInt(2)
	cl := Pool{ReserveA: big.NewInt(166_666_667), ReserveB: big.NewInt(500_000_000),
		Band: &Band{LowerNum: one, LowerDen: one, UpperNum: two, UpperDen: one}}
	if p, ok := cl.MarginalPrice(); !ok || math.Abs(p-1/2.25) > 1e-6 {
		t.Errorf("band: %v %v, want %v", p, ok, 1/2.25)
	}
	out := Pool{ReserveA: big.NewInt(0), ReserveB: big.NewInt(500)}
	if _, ok := out.MarginalPrice(); ok {
		t.Error("an empty side should have no price")
	}
}

// TestAtBandEdge: the band from price 1 to 4 at price 2.25 is inside; with
// only 1 unit of x left it has run to price 4, its edge. A pool without a
// band has no edge.
func TestAtBandEdge(t *testing.T) {
	one, two := big.NewInt(1), big.NewInt(2)
	band := &Band{LowerNum: one, LowerDen: one, UpperNum: two, UpperDen: one}
	in := Pool{ReserveA: big.NewInt(166_666_667), ReserveB: big.NewInt(500_000_000), Band: band}
	edge := Pool{ReserveA: big.NewInt(1), ReserveB: big.NewInt(1_000_000_000), Band: band}
	if in.AtBandEdge() || !edge.AtBandEdge() {
		t.Errorf("inside %v (want false), at the edge %v (want true)", in.AtBandEdge(), edge.AtBandEdge())
	}
	if (Pool{ReserveA: big.NewInt(3), ReserveB: big.NewInt(1)}).AtBandEdge() {
		t.Error("a pool without a band has no edge")
	}
}
