package stats

import "math"

// Round a float to a specific decimal place or precision
func Round(input float64, places int) (rounded float64, err error) {
	if math.IsNaN(input) {
		return math.NaN(), NaNErr
	}

	// Zero and infinities stay as they are at every precision
	if input == 0 || math.IsInf(input, 0) {
		return input, nil
	}

	precision := math.Pow(10, float64(places))
	scaled := input * precision

	// 10^places underflows to 0 only far above MaxFloat64, where every
	// input rounds to 0, which is what scaled already is
	if precision == 0 {
		return scaled, nil
	}

	// When 10^places overflows, scale in two steps, so an input that is
	// tiny enough to have digits past that place is still rounded
	if math.IsInf(precision, 1) {
		rest := math.Pow(10, float64(places-308))
		scaled = input * 1e308 * rest
		if !math.IsInf(scaled, 0) {
			return math.Round(scaled) / rest / 1e308, nil
		}
	}

	// A product that overflows means the input has no digits that far
	// right, so there is nothing to round
	if math.IsInf(scaled, 0) {
		return input, nil
	}

	return math.Round(scaled) / precision, nil
}
