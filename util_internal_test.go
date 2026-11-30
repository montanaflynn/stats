package stats

import (
	"math"
	"math/rand"
	"testing"
)

// unitExponentMathMax is the original math.Max formulation of unitExponent,
// kept as a reference for the faster comparison loop.
func unitExponentMathMax(input Float64Data) int {
	var max float64
	for _, v := range input {
		max = math.Max(max, math.Abs(v))
	}
	_, e := math.Frexp(max)
	if e < -1021 {
		e = -1021
	}
	return e
}

func TestUnitExponentMatchesMathMax(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	inputs := []Float64Data{
		{}, {0}, {math.Copysign(0, -1)}, {1}, {-1}, {0.5}, {-3, 2},
		{nan}, {1, nan}, {nan, 1}, {inf, nan}, {nan, inf}, {-inf, 1}, {1, -inf},
		{math.MaxFloat64, -math.MaxFloat64}, {math.SmallestNonzeroFloat64}, {1e-310, -1e-320},
	}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 10000; i++ {
		d := make(Float64Data, 1+r.Intn(20))
		for j := range d {
			d[j] = (r.Float64() - 0.5) * math.Pow(10, float64(r.Intn(616)-308))
		}
		inputs = append(inputs, d)
	}
	for _, in := range inputs {
		if got, want := unitExponent(in), unitExponentMathMax(in); got != want {
			t.Errorf("unitExponent(%v) = %d, want %d", in, got, want)
		}
	}
}
