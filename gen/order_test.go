package gen_test

import (
	"math"
	"slices"
	"testing"

	"github.com/montanaflynn/stats"
	"github.com/montanaflynn/stats/gen"
)

type orderCase[T gen.Number] struct {
	description string
	input       []T
	expected    [3]T
	expectedErr error
}

func checkOrder[T gen.Number](t *testing.T, cases []orderCase[T]) {
	t.Helper()
	operations := []struct {
		name string
		call func([]T) (T, error)
	}{
		{"Min", gen.Min[T]},
		{"Max", gen.Max[T]},
		{"Median", gen.Median[T]},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			before := slices.Clone(tc.input)
			for i, op := range operations {
				got, err := op.call(tc.input)
				if got != tc.expected[i] || err != tc.expectedErr {
					t.Errorf("%s(%v) = (%v, %v), want (%v, %v)", op.name, before, got, err, tc.expected[i], tc.expectedErr)
				}
				if !slices.Equal(tc.input, before) {
					t.Fatalf("%s changed input from %v to %v", op.name, before, tc.input)
				}
			}
		})
	}
}

func TestSignedOrder(t *testing.T) {
	checkOrder(t, []orderCase[int8]{
		{description: "empty slice", input: []int8{}, expected: [3]int8{}, expectedErr: stats.ErrEmptyInput},
		{description: "singleton", input: []int8{-7}, expected: [3]int8{-7, -7, -7}},
		{description: "unsorted odd length", input: []int8{3, 1, 2}, expected: [3]int8{1, 3, 2}},
		{description: "positive midpoint avoids overflow", input: []int8{127, 126}, expected: [3]int8{126, 127, 126}},
		{description: "negative midpoint rounds toward zero", input: []int8{-128, -127}, expected: [3]int8{-128, -127, -127}},
		{description: "mixed midpoint spans signed extremes", input: []int8{127, -128}, expected: [3]int8{-128, 127, 0}},
		{description: "mixed signs round positive fraction toward zero", input: []int8{-1, 4}, expected: [3]int8{-1, 4, 1}},
	})
	checkOrder(t, []orderCase[int64]{
		{description: "full int64 range", input: []int64{math.MaxInt64, math.MinInt64}, expected: [3]int64{math.MinInt64, math.MaxInt64, 0}},
		{description: "negative int64 midpoint near minimum", input: []int64{math.MinInt64 + 1, math.MinInt64}, expected: [3]int64{math.MinInt64, math.MinInt64 + 1, math.MinInt64 + 1}},
	})
}

func TestNamedUnsignedOrder(t *testing.T) {
	type counter uint64
	checkOrder(t, []orderCase[counter]{
		{description: "preserves a value above float64 integer precision", input: []counter{1<<53 + 2, 1 << 53, 1<<53 + 1}, expected: [3]counter{1 << 53, 1<<53 + 2, 1<<53 + 1}},
		{description: "even midpoint near uint64 maximum", input: []counter{math.MaxUint64, math.MaxUint64 - 1}, expected: [3]counter{math.MaxUint64 - 1, math.MaxUint64, math.MaxUint64 - 1}},
		{description: "full uint64 range", input: []counter{math.MaxUint64, 0}, expected: [3]counter{0, math.MaxUint64, math.MaxUint64 / 2}},
	})
}

func TestNamedFloat32Order(t *testing.T) {
	type measurement float32
	checkOrder(t, []orderCase[measurement]{
		{description: "fractional midpoint", input: []measurement{3, 1.5}, expected: [3]measurement{1.5, 3, 2.25}},
		{description: "float32 maximum midpoint", input: []measurement{math.MaxFloat32, math.MaxFloat32}, expected: [3]measurement{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}},
	})
}

func TestFloat64OrderParity(t *testing.T) {
	negativeZero := math.Copysign(0, -1)
	noncanonicalNaN := math.Float64frombits(0x7ff8000000000042)
	cases := []struct {
		description string
		input       []float64
		expectedErr error
	}{
		{description: "empty", expectedErr: stats.ErrEmptyInput},
		{description: "negative zero singleton", input: []float64{negativeZero}},
		{description: "two negative zeros", input: []float64{negativeZero, negativeZero}},
		{description: "mixed zero signs", input: []float64{negativeZero, 0, negativeZero}},
		{description: "NaN payload after finite input", input: []float64{3, noncanonicalNaN, 1}},
		{description: "opposite infinities", input: []float64{math.Inf(1), math.Inf(-1)}},
		{description: "positive infinities", input: []float64{math.Inf(1), math.Inf(1)}},
		{description: "finite sum overflows", input: []float64{math.MaxFloat64, math.MaxFloat64}},
		{description: "negative subnormal midpoint", input: []float64{-math.SmallestNonzeroFloat64, 0}},
		{description: "unsorted even length", input: []float64{2.5, 2, 1, -1}},
	}
	operations := []struct {
		name    string
		root    func(stats.Float64Data) (float64, error)
		generic func([]float64) (float64, error)
	}{
		{"Min", stats.Min, gen.Min[float64]},
		{"Max", stats.Max, gen.Max[float64]},
		{"Median", stats.Median, gen.Median[float64]},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			before := slices.Clone(tc.input)
			for _, op := range operations {
				expected, rootErr := op.root(before)
				if tc.expectedErr != nil {
					expected = 0
				}
				got, err := op.generic(tc.input)
				if rootErr != tc.expectedErr || err != tc.expectedErr || math.Float64bits(got) != math.Float64bits(expected) {
					t.Errorf("%s(%v) = (%x, %v), want (%x, %v)", op.name, before, math.Float64bits(got), err, math.Float64bits(expected), tc.expectedErr)
				}
				if !slices.EqualFunc(tc.input, before, func(a, b float64) bool {
					return math.Float64bits(a) == math.Float64bits(b)
				}) {
					t.Fatalf("%s changed its input", op.name)
				}
			}
		})
	}
}
