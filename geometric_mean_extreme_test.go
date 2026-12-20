package stats

import (
	"math"
	"testing"
)

func TestGeometricMeanExtremeBounds(t *testing.T) {
	large := math.MaxFloat64
	below := math.Nextafter(large, 0)
	adjacent := make(Float64Data, 70)
	for i := range adjacent {
		adjacent[i] = large
	}
	adjacent[0] = below

	for _, tt := range []struct {
		name     string
		data     Float64Data
		min, max float64
	}{
		{"smallest values", Float64Data{math.SmallestNonzeroFloat64, math.SmallestNonzeroFloat64}, math.SmallestNonzeroFloat64, math.SmallestNonzeroFloat64},
		{"unequal subnormal values", Float64Data{math.SmallestNonzeroFloat64, 16 * math.SmallestNonzeroFloat64}, 4 * math.SmallestNonzeroFloat64, 4 * math.SmallestNonzeroFloat64},
		{"largest value", Float64Data{large}, large, large},
		{"adjacent large values", adjacent, below, large},
		// mpmath: 1.3038404810405298e308. On amd64 math.Exp overflows
		// here, and clamping that to the max would return 1.7e308.
		{"spread large values", Float64Data{1e308, 1.7e308}, 1.3038404810405298e308 * (1 - 1e-12), 1.3038404810405298e308 * (1 + 1e-12)},
		// log/exp roundoff gives 2.9999999999999996 before clamping.
		{"single value", Float64Data{3}, 3, 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := GeometricMean(tt.data)
			if err != nil || !(tt.min <= got && got <= tt.max) {
				t.Errorf("GeometricMean = %g, %v; want between %g and %g", got, err, tt.min, tt.max)
			}
		})
	}
}
func TestGeometricMeanSpecialValues(t *testing.T) {
	for _, tt := range []struct {
		data Float64Data
		want float64
		err  error
	}{
		{Float64Data{math.NaN(), 2}, math.NaN(), nil},
		{Float64Data{2, math.NaN()}, math.NaN(), nil},
		{Float64Data{math.Inf(1), 2}, math.Inf(1), nil},
		{Float64Data{2, math.Inf(1)}, math.Inf(1), nil},
		{Float64Data{math.NaN(), math.Inf(1)}, math.NaN(), nil},
		{Float64Data{2, -1}, math.NaN(), NegativeErr},
		{Float64Data{2, 0}, math.NaN(), ZeroErr},
	} {
		got, err := GeometricMean(tt.data)
		if err != tt.err || (got != tt.want && !(math.IsNaN(got) && math.IsNaN(tt.want))) {
			t.Errorf("GeometricMean(%v) = %g, %v; want %g, %v", tt.data, got, err, tt.want, tt.err)
		}
	}
}
