package stats

import (
	"math"
	"sort"
)

// float64ToInt rounds a float64 to an int
func float64ToInt(input float64) (output int) {
	r, _ := Round(input, 0)
	return int(r)
}

// copyslice copies a slice of float64s
func copyslice(input Float64Data) Float64Data {
	s := make(Float64Data, input.Len())
	copy(s, input)
	return s
}

// hasNaN reports whether the input contains a NaN, which sorting
// places below every number and comparisons silently skip
func hasNaN(input Float64Data) bool {
	for _, v := range input {
		if math.IsNaN(v) {
			return true
		}
	}
	return false
}

// unitExponent returns e such that the largest magnitude in the input
// times 2^-e is in [0.5, 1), or 0 when that magnitude is 0, Inf or NaN.
// Multiplying by 2^-e is exact, so powers of the scaled values cannot
// overflow or underflow and results can be scaled back. e is at least
// -1021 so that 2^-e is finite.
func unitExponent(input Float64Data) int {
	var max float64
	for _, v := range input {
		// A plain comparison is several times faster than math.Max. A NaN
		// still wins: a != a catches it, and nothing compares greater after.
		if a := math.Abs(v); a > max || a != a {
			max = a
		}
	}
	_, e := math.Frexp(max)
	if e < -1021 {
		e = -1021
	}
	return e
}

// smallestNormal is the smallest positive normal float64, 2^-1022.
const smallestNormal = math.SmallestNonzeroFloat64 * (1 << 52)

// logSubnormal returns math.Log(x) for a subnormal x, 0 < x < smallestNormal.
// amd64's assembly math.Log is wrong for subnormals (it returns -709.09
// instead of -744.44 for 5e-324), so x is scaled into the normal range by
// 2^52 first. Callers test x < smallestNormal themselves and call math.Log
// otherwise, which keeps the common path as fast as a plain math.Log.
func logSubnormal(x float64) float64 {
	return math.Log(math.Ldexp(x, 52)) - 52*math.Ln2
}

// expLarge returns math.Exp(x) for x > 700. amd64's assembly math.Exp
// overflows above about 709.44, short of the true limit of 709.78, so it
// takes the square root first. Callers test x > 700 themselves and call
// math.Exp otherwise, which keeps the common path as fast as a plain
// math.Exp.
func expLarge(x float64) float64 {
	h := math.Exp(x / 2)
	return h * h
}

// sortedCopy returns a sorted copy of float64s
func sortedCopy(input Float64Data) (copy Float64Data) {
	copy = copyslice(input)
	sort.Float64s(copy)
	return
}

// sortedCopyDif returns a sorted copy of float64s
// only if the original data isn't sorted.
// Only use this if returned slice won't be manipulated!
func sortedCopyDif(input Float64Data) (copy Float64Data) {
	if sort.Float64sAreSorted(input) {
		return input
	}
	copy = copyslice(input)
	sort.Float64s(copy)
	return
}
