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
// weights, except that NumPy rejects weights that are infinite or add up
// past math.MaxFloat64. Python's statsmodels DescrStatsW.quantile differs
// too: it averages a value with the next one when the cumulative weight
// is within 1e-10 of the target, weights that add up past
// math.MaxFloat64 can give it a different value, and where infinite
// weights sit on different values it returns the smallest of them
// instead of ErrBounds.
//
// A cumulative weight within rounding error of p% counts as reaching it,
// so on an exact boundary the result can differ from NumPy's by one
// rank: the 99.9th percentile of 1 through 1000 with equal weights is
// 999 here and 1000 in NumPy.
// For finite weights, the 100th percentile is the largest value with positive weight.
//
// The data and weights slices must be the same length. Weights must be
// non-negative and at least one weight must be positive. The percent
// parameter must be in the range (0, 100]. If the data or the
// weights contain a NaN the result is NaN.
//
// Infinite weights that all sit on one value hold all the mass, so the
// result is that value. Infinite weights on two or more different values
// leave the percentile undefined and return ErrBounds, as weights that
// are all zero do.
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
	weightOverflow := math.IsInf(totalWeight, 1)
	if weightOverflow {
		// Infinite weights that all sit on one value hold all the mass,
		// so that value is the percentile. On different values, how the
		// mass splits between them is undefined. The first one is kept,
		// so 0 and -0 come back as given.
		infAt := -1
		for i := range pairs {
			if math.IsInf(pairs[i].weight, 1) {
				if infAt < 0 {
					infAt = i
				} else if pairs[i].value != pairs[infAt].value {
					return math.NaN(), ErrBounds
				}
			}
		}
		if infAt >= 0 {
			return pairs[infAt].value, nil
		}
	}

	// At 100%, any positive weight extends the support even when it
	// rounds away in the total or during scaling.
	if percent == 100 {
		largest := math.Inf(-1)
		for _, p := range pairs {
			if p.weight > 0 && p.value > largest {
				largest = p.value
			}
		}
		return largest, nil
	}

	if weightOverflow {
		// Scale the weights down by a power of two above the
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
	// share of the total weight reaches the target. A zero weight can only
	// reach it when the target underflows to 0, and it has no share of the
	// distribution.
	//
	// percent/100 and the running sums round, so a share that is exactly
	// p% can land a few ulps below the target: 7/100 rounds up, and with
	// unit weights on 1..100 the 7th value came back as 8. Lowering the
	// target by 4 ulps absorbs that rounding, as R's fuzz in quantile
	// does.
	target := percent / 100 * (1 - 4*0x1p-52)
	cumWeight := 0.0
	for i := 0; i < l; i++ {
		cumWeight += pairs[i].weight
		if cumWeight/totalWeight >= target && pairs[i].weight > 0 {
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
