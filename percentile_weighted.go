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
//
// A single infinite weight holds all the mass, so the result is its
// value. Two or more leave the percentile undefined and return ErrBounds,
// as weights that are all zero do.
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

	// The total is infinite when a weight is, or when finite weights near
	// math.MaxFloat64 add up past it, and an infinite target would pick
	// the wrong value.
	if math.IsInf(totalWeight, 1) {
		// One infinite weight holds all the mass, so its value is the
		// percentile. With more than one, how the mass splits between
		// them is undefined.
		infAt := -1
		for i := range pairs {
			if math.IsInf(pairs[i].weight, 1) {
				if infAt >= 0 {
					return math.NaN(), ErrBounds
				}
				infAt = i
			}
		}
		if infAt >= 0 {
			return pairs[infAt].value, nil
		}

		// Otherwise scale the weights down by a power of two above the
		// length so their sum stays finite. Scaling is exact except for
		// weights that become subnormal, and those round away next to the
		// total, as tiny weights do on the unscaled path.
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

	// Find the smallest value with a positive weight where the cumulative
	// weight reaches the target. A zero weight can only reach it when the
	// target underflows to 0, and it has no share of the distribution.
	target := (percent / 100) * totalWeight
	cumWeight := 0.0
	for i := 0; i < l; i++ {
		cumWeight += pairs[i].weight
		if cumWeight >= target && pairs[i].weight > 0 {
			return pairs[i].value, nil
		}
	}

	// Summed in sorted order, the cumulative weight can round to just
	// below a target taken from the total summed in input order. The
	// target is then within rounding of the end, so return the largest
	// value with a positive weight.
	for i := l - 1; ; i-- {
		if pairs[i].weight > 0 {
			return pairs[i].value, nil
		}
	}
}
