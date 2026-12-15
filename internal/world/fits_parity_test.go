package world

import (
	"math"
	"math/rand"
	"testing"
)

func TestFitsCorners(t *testing.T) {
	m := Generate(Seed)
	randSource := rand.New(rand.NewSource(42))
	check := func(p V, r float64) {
		t.Helper()
		want := true
		for _, dx := range [2]float64{-r, r} {
			for _, dy := range [2]float64{-r, r} {
				if !m.Open(p.Add(V{dx, dy})) {
					want = false
				}
			}
		}
		if m.Fits(p, r) != want {
			t.Fatalf("position %v, radius %g", p, r)
		}
	}
	for range 50000 {
		p := V{randSource.Float64()*(Size+4) - 2, randSource.Float64()*(Size+4) - 2}
		check(p, .22)
		check(p, randSource.NormFloat64())
	}
	for _, x := range []float64{0, .22, .5, 1, Size - .22, Size, math.NaN(), math.Inf(1)} {
		check(V{x, x}, .22)
	}
}
