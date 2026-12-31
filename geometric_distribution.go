package stats

import (
	"math"
)

// ProbGeom generates the probability for a geometric random variable
// with parameter p to achieve success in the interval of [a, b] trials.
// A p outside [0, 1], or NaN, returns ErrBounds.
// See https://en.wikipedia.org/wiki/Geometric_distribution for more information
func ProbGeom(a int, b int, p float64) (prob float64, err error) {
	if (a > b) || (a < 1) {
		return math.NaN(), ErrBounds
	}

	if math.IsNaN(p) || p < 0 || p > 1 {
		return math.NaN(), ErrBounds
	}

	// Compute (1-p)^(a-1) without rounding 1-p to 1 for small p.
	// There are no prior trials at a=1, even when logQ is -Inf (p=1).
	logQ := math.Log1p(-p)
	survival := 1.0
	if a > 1 {
		survival = math.Exp(float64(a-1) * logQ)
	}

	if a == b {
		return survival * p, nil
	}

	// Expm1 keeps 1-(1-p)^(b-a+1) accurate for short intervals.
	return survival * -math.Expm1(float64(b-a+1)*logQ), nil
}

// ProbGeom generates the expectation or average number of trials
// for a geometric random variable with parameter p
func ExpGeom(p float64) (exp float64, err error) {
	if (p > 1) || (p < 0) {
		return math.NaN(), ErrNegative
	}

	return 1 / p, nil
}

// ProbGeom generates the variance for number for a
// geometric random variable with parameter p
func VarGeom(p float64) (exp float64, err error) {
	if (p > 1) || (p < 0) {
		return math.NaN(), ErrNegative
	}
	return (1 - p) / math.Pow(p, 2), nil
}
