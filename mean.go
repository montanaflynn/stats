package stats

import "math"

// Mean gets the average of a slice of numbers
func Mean(input Float64Data) (float64, error) {

	if input.Len() == 0 {
		return math.NaN(), EmptyInputErr
	}

	sum, _ := input.Sum()
	l := float64(input.Len())

	// The sum of finite values near math.MaxFloat64 can overflow even
	// though the mean cannot, so sum again scaled down by a power of two
	// at least the length, which is exact, and scale the mean back up.
	if math.IsInf(sum, 0) {
		_, e := math.Frexp(l)
		sum = 0
		for _, n := range input {
			sum += math.Ldexp(n, -e)
		}
		return withinRange(math.Ldexp(sum/l, e), input), nil
	}

	return withinRange(sum/l, input), nil
}

// withinRange returns the mean, or the nearest value of the input if rounding
// carried the mean outside of the data. Without this the deviations of
// constant data may not be zero. It stops as soon as two values enclose the mean,
// and starts with the first and last so that sorted data needs no scan.
func withinRange(mean float64, input Float64Data) float64 {
	min, max := input[0], input[len(input)-1]
	if min > max {
		min, max = max, min
	}
	for _, v := range input {
		if v < min {
			min = v
		}
		if v > max {
			max = v
		}
		if min <= mean && mean <= max {
			return mean
		}
	}
	if mean < min {
		return min
	}
	if mean > max {
		return max
	}
	return mean // NaN
}

// GeometricMean gets the geometric mean for a slice of numbers
func GeometricMean(input Float64Data) (float64, error) {

	l := input.Len()
	if l == 0 {
		return math.NaN(), EmptyInputErr
	}

	// Get the sum of all the numbers natural logs and return an
	// error for values that cannot be included in geometric mean
	var p float64
	min, max := input[0], input[0]
	for _, n := range input {
		if n < 0 {
			return math.NaN(), NegativeErr
		} else if n == 0 {
			return math.NaN(), ZeroErr
		}
		if n < min {
			min = n
		}
		if n > max {
			max = n
		}
		if n < smallestNormal {
			p += logSubnormal(n)
		} else {
			p += math.Log(n)
		}
	}

	logMean := p / float64(l)
	var mean float64
	if logMean > 700 {
		mean = expLarge(logMean)
	} else {
		mean = math.Exp(logMean)
	}
	// Roundoff in log/exp can push the mean outside the sample's range.
	if mean < min {
		return min, nil
	}
	if mean > max {
		return max, nil
	}
	return mean, nil
}

// HarmonicMean gets the harmonic mean for a slice of numbers
func HarmonicMean(input Float64Data) (float64, error) {

	l := input.Len()
	if l == 0 {
		return math.NaN(), EmptyInputErr
	}

	// Sum the reciprocals in one pass, and return an error for values
	// that cannot be included in a harmonic mean
	var p float64
	for _, n := range input {
		if n < 0 {
			return math.NaN(), NegativeErr
		} else if n == 0 {
			return math.NaN(), ZeroErr
		}
		p += 1 / n
	}
	hm := float64(l) / p
	// p is 0 only when every value is +Inf, where +Inf is the right answer
	if !math.IsInf(p, 1) && (p == 0 || !math.IsInf(hm, 1)) {
		return hm, nil
	}

	// A reciprocal overflowed (values near 0) or l/p did (values near
	// MaxFloat64). Scaling by the smallest observation keeps every term
	// in (0, 1]. NaN never gets here, because it makes p NaN above.
	scale := math.Inf(1)
	for _, n := range input {
		if n < scale {
			scale = n
		}
	}
	var sum float64
	for _, n := range input {
		sum += scale / n
	}
	return scale / (sum / float64(l)), nil
}
