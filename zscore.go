package stats

import "math"

// ZScore standardizes the input values by subtracting the mean
// and dividing by the sample standard deviation, returning the
// number of standard deviations each value is from the mean. A
// single element returns ErrTooFew and constant input returns ErrZero.
func ZScore(input Float64Data) ([]float64, error) {
	// A common positive scale cancels in the z-score. Scale before taking
	// the mean so subnormal values retain precision and differences between
	// large values of opposite signs stay finite.
	f := math.Ldexp(1, -unitExponent(input))
	z := make([]float64, len(input))
	for i, v := range input {
		z[i] = v * f
	}

	sd, err := StandardDeviationSample(z)
	if err != nil {
		return nil, err
	}

	if sd == 0 {
		return nil, ErrZero
	}

	m, _ := Mean(z)
	for i, v := range z {
		z[i] = (v - m) / sd
	}
	return z, nil
}

// ZScore standardizes the input values by subtracting the mean
// and dividing by the sample standard deviation
func (f Float64Data) ZScore() ([]float64, error) {
	return ZScore(f)
}
