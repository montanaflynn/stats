// Package gen computes order statistics on slices of integers and floats.
package gen

import (
	"math"
	"slices"

	"github.com/montanaflynn/stats"
)

// Number is the set of signed and unsigned integer and floating-point
// types below, including named types with those underlying types.
type Number interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 |
		~float32 | ~float64
}

// Min returns the lowest value in input. A NaN anywhere in input
// produces a NaN. An empty input returns zero and stats.ErrEmptyInput.
func Min[T Number](input []T) (T, error) {
	if len(input) == 0 {
		return 0, stats.ErrEmptyInput
	}
	lowest := input[0]
	for _, value := range input {
		if value != value {
			return T(math.NaN()), nil
		}
		if value < lowest {
			lowest = value
		}
	}
	return lowest, nil
}

// Max returns the highest value in input. A NaN anywhere in input
// produces a NaN. An empty input returns zero and stats.ErrEmptyInput.
func Max[T Number](input []T) (T, error) {
	if len(input) == 0 {
		return 0, stats.ErrEmptyInput
	}
	highest := input[0]
	for _, value := range input {
		if value != value {
			return T(math.NaN()), nil
		}
		if value > highest {
			highest = value
		}
	}
	return highest, nil
}

// Median sorts a copy of input and returns its middle value. For an
// even-length input it averages the two middle values and rounds an
// integer result toward zero. A NaN anywhere in input produces a NaN.
// An empty input returns zero and stats.ErrEmptyInput.
func Median[T Number](input []T) (T, error) {
	if len(input) == 0 {
		return 0, stats.ErrEmptyInput
	}
	for _, value := range input {
		if value != value {
			return T(math.NaN()), nil
		}
	}

	sorted := slices.Clone(input)
	slices.Sort(sorted)
	middle := len(sorted) / 2
	if len(sorted)%2 != 0 {
		return sorted[middle], nil
	}
	return midpoint(sorted[middle-1], sorted[middle]), nil
}

// midpoint averages two ordered values without overflowing the input type.
func midpoint[T Number](lo, hi T) T {
	if T(1)/T(2) != 0 {
		// The two-element float64 mean handles overflow and signed zeros
		// exactly as the root Median does.
		mean, _ := stats.Mean(stats.Float64Data{float64(lo), float64(hi)})
		return T(mean)
	}
	var zero T
	if zero-1 > zero {
		// Unsigned difference and midpoint both fit in T.
		return lo + (hi-lo)/2
	}
	if lo < 0 && hi >= 0 {
		// The sum of opposite signs lies between the two inputs.
		return (lo + hi) / 2
	}
	if hi < 0 {
		// Round the midpoint of two negative values up, toward zero.
		return hi - (hi-lo)/2
	}
	return lo + (hi-lo)/2
}
