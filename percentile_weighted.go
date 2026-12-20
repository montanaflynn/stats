package stats

import (
	"math"
	"sort"
)

// PercentileWeighted finds the weighted percentile of a slice of floats
// using the weighted empirical CDF (inverse CDF / nearest-rank method).
//
// For a given percent p, it returns the smallest data value x such that
// the cumulative weight of all values <= x is at least p% of the total
// weight. This is the "inverted_cdf" method of NumPy's percentile with
// weights. Python's statsmodels DescrStatsW.quantile differs when the
// cumulative weight lands exactly on the target: it averages that value
// with the next one.
//
// The data and weights slices must be the same length. Weights must be
// non-negative and at least one weight must be positive. The percent
// parameter must be in the range (0, 100]. If the data or the
// weights contain a NaN the result is NaN.
func PercentileWeighted(data, weights Float64Data, percent float64) (percentile float64, err error) {
	l := data.Len()
	if l == 0 {
		return math.NaN(), ErrEmptyInput
	}

	if weights.Len() != l {
		return math.NaN(), ErrSize
	}

	if math.IsNaN(percent) || percent <= 0 || percent > 100 {
		return math.NaN(), ErrBounds
	}

	// Build sorted pairs by data value
	type pair struct {
		value  float64
		weight float64
	}
	pairs := make([]pair, l)
	totalWeight := 0.0
	for i := 0; i < l; i++ {
		if weights[i] < 0 {
			return math.NaN(), ErrNegative
		}
		pairs[i] = pair{data[i], weights[i]}
		totalWeight += weights[i]
	}

	if totalWeight == 0 {
		return math.NaN(), ErrBounds
	}

	// A NaN value has no rank and a NaN weight has no share of the total
	if hasNaN(data) || hasNaN(weights) {
		return math.NaN(), nil
	}

	// Finite weights near math.MaxFloat64 can add up past it, and an
	// infinite target would pick the wrong value. Scale them down by a
	// power of two above the length so their sum stays finite. Scaling
	// is exact except for weights that become subnormal, and those round
	// away next to the total, as tiny weights do on the unscaled path.
	if math.IsInf(totalWeight, 1) {
		_, e := math.Frexp(float64(l))
		totalWeight = 0
		for i := range pairs {
			pairs[i].weight = math.Ldexp(pairs[i].weight, -e)
			totalWeight += pairs[i].weight
		}
	}

	sort.Slice(pairs, func(i, j int) bool {
		return pairs[i].value < pairs[j].value
	})

	// Find the smallest value where cumulative weight >= target
	target := (percent / 100) * totalWeight
	cumWeight := 0.0
	result := pairs[l-1].value
	for i := 0; i < l; i++ {
		cumWeight += pairs[i].weight
		if cumWeight >= target {
			result = pairs[i].value
			break
		}
	}

	return result, nil
}
