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
		return math.Ldexp(sum/l, e), nil
	}

	return sum / l, nil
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
		if n < math.SmallestNonzeroFloat64*(1<<52) {
			// Scale subnormals into the normal range before taking their logarithm.
			p += math.Log(math.Ldexp(n, 52)) - 52*math.Ln2
		} else {
			p += math.Log(n)
		}
	}

	logMean := p / float64(l)
	var mean float64
	if logMean > 700 {
		// amd64's math.Exp overflows above about 709.44, short of the
		// true limit of 709.78, so take the square root first.
		h := math.Exp(logMean / 2)
		mean = h * h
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
