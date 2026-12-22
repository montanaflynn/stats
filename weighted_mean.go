package stats

import "math"

// WeightedMean finds the weighted mean of a slice of floats, defined as
// the sum of each data value multiplied by its weight divided by the sum
// of all the weights. This matches the behavior of Python's
// numpy.average with the weights argument.
//
// The data and weights slices must be the same length. Weights must be
// non-negative and at least one weight must be positive.
func WeightedMean(data, weights Float64Data) (float64, error) {
	l := data.Len()
	if l == 0 {
		return math.NaN(), ErrEmptyInput
	}

	if weights.Len() != l {
		return math.NaN(), ErrSize
	}

	weightedSum := 0.0
	totalWeight := 0.0
	for i := 0; i < l; i++ {
		if weights[i] < 0 {
			return math.NaN(), ErrNegative
		}
		weightedSum += data[i] * weights[i]
		totalWeight += weights[i]
	}

	if totalWeight == 0 {
		return math.NaN(), ErrZero
	}

	mean := weightedSum / totalWeight

	// Very small weights can underflow the products even when the mean
	// is representable. Normalize the weights before multiplying, and
	// scale the data up when its own magnitude is small.
	if math.Abs(weightedSum) < smallestNormal && totalWeight < 1 {
		e := unitExponent(weights)
		total := 0.0
		for _, w := range weights {
			total += math.Ldexp(w, -e)
		}
		peak := 0.0
		for i, v := range data {
			if weights[i] > 0 {
				peak = math.Max(peak, math.Abs(v))
			}
		}
		_, p := math.Frexp(peak)
		k := -p
		if k < 0 {
			k = 0
		} else if k > 1023 {
			k = 1023
		}
		return shareMean(data, weights, e, total, k), nil
	}

	// Products or sums of finite values near math.MaxFloat64 can overflow
	// even though the mean cannot. Weight half of each value by its share
	// of the total instead, with the weights scaled down by a power of two
	// at least the length so their sum stays finite.
	if math.IsInf(totalWeight, 1) || math.IsInf(mean, 0) || math.IsNaN(mean) {
		_, e := math.Frexp(float64(l))
		total := 0.0
		for _, w := range weights {
			total += math.Ldexp(w, -e)
		}
		mean = shareMean(data, weights, e, total, -1)

		// Halving drops the low bit of subnormal values, so when the mean
		// is subnormal too, scale the values up as far as they can go
		// without the sum overflowing instead.
		if math.Abs(mean) < 0x1p-1022 {
			peak := 0.0
			for _, v := range data {
				peak = math.Max(peak, math.Abs(v))
			}
			_, p := math.Frexp(peak)
			k := 1023 - p
			if k > 1023 {
				k = 1023
			}
			mean = shareMean(data, weights, e, total, k)
		}
	}

	return mean, nil
}

// shareMean weights each value, scaled by 2^k, by its weight's share of
// the total, where the weights are scaled by 2^-e, and scales the sum back.
func shareMean(data, weights Float64Data, e int, total float64, k int) float64 {
	scale := math.Ldexp(1, k)
	sum, lo, hi := 0.0, math.Inf(1), math.Inf(-1)
	for i := range data {
		if weights[i] == 0 && !math.IsNaN(data[i]) && !math.IsInf(data[i], 0) {
			continue
		}
		if weights[i] > 0 {
			lo = math.Min(lo, data[i]*scale)
			hi = math.Max(hi, data[i]*scale)
		}
		sum += data[i] * scale * (math.Ldexp(weights[i], -e) / total)
	}
	// Rounding the shares can carry the sum just past the weighted
	// values, and so past math.MaxFloat64 once scaled back.
	return math.Ldexp(math.Max(lo, math.Min(sum, hi)), -k)
}

// WeightedMean finds the weighted mean of the data using the given weights
func (f Float64Data) WeightedMean(weights Float64Data) (float64, error) {
	return WeightedMean(f, weights)
}
