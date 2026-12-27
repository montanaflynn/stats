package stats_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/montanaflynn/stats"
)

func TestPercentileWeighted(t *testing.T) {
	// Example from the GitHub issue, matching Python statsmodels:
	// data = [1, 2, 9, 3.2, 4], weights = [0.0, 0.5, 1.0, 0.3, 0.5]
	// quantile(0.1) = 2, quantile(0.9) = 9
	data := stats.Float64Data{1, 2, 9, 3.2, 4}
	weights := stats.Float64Data{0.0, 0.5, 1.0, 0.3, 0.5}

	r, err := stats.PercentileWeighted(data, weights, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if math.Abs(r-2.0) > 0.01 {
		t.Errorf("10th percentile: got %v, want ~2.0", r)
	}

	r, err = stats.PercentileWeighted(data, weights, 90)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if math.Abs(r-9.0) > 0.01 {
		t.Errorf("90th percentile: got %v, want ~9.0", r)
	}
}

func TestPercentileWeightedUniform(t *testing.T) {
	// With uniform weights, should match regular Percentile behavior closely
	data := stats.Float64Data{1, 2, 3, 4, 5}
	weights := stats.Float64Data{1, 1, 1, 1, 1}

	r, err := stats.PercentileWeighted(data, weights, 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if math.Abs(r-3.0) > 0.01 {
		t.Errorf("50th percentile: got %v, want 3.0", r)
	}
}

func TestPercentileWeightedSingleElement(t *testing.T) {
	data := stats.Float64Data{42.0}
	weights := stats.Float64Data{1.0}

	r, err := stats.PercentileWeighted(data, weights, 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r != 42.0 {
		t.Errorf("got %v, want 42.0", r)
	}
}

func TestPercentileWeightedHeavyTail(t *testing.T) {
	// Heavy weight on last element should pull high percentiles toward it
	data := stats.Float64Data{1, 2, 3, 4, 100}
	weights := stats.Float64Data{1, 1, 1, 1, 10}

	r, err := stats.PercentileWeighted(data, weights, 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// With heavy weight on 100, the 50th percentile should be > simple median (3)
	if r <= 3 {
		t.Errorf("50th percentile with heavy tail: got %v, want > 3", r)
	}
}

func TestPercentileWeightedEmptyInput(t *testing.T) {
	_, err := stats.PercentileWeighted(stats.Float64Data{}, stats.Float64Data{}, 50)
	if err != stats.ErrEmptyInput {
		t.Errorf("expected ErrEmptyInput, got %v", err)
	}
}

func TestPercentileWeightedSizeMismatch(t *testing.T) {
	_, err := stats.PercentileWeighted(stats.Float64Data{1, 2}, stats.Float64Data{1}, 50)
	if err != stats.ErrSize {
		t.Errorf("expected ErrSize, got %v", err)
	}
}

func TestPercentileWeightedInvalidPercent(t *testing.T) {
	data := stats.Float64Data{1, 2, 3}
	weights := stats.Float64Data{1, 1, 1}

	_, err := stats.PercentileWeighted(data, weights, 0)
	if err != stats.ErrBounds {
		t.Errorf("expected ErrBounds for percent=0, got %v", err)
	}

	_, err = stats.PercentileWeighted(data, weights, 101)
	if err != stats.ErrBounds {
		t.Errorf("expected ErrBounds for percent=101, got %v", err)
	}

	_, err = stats.PercentileWeighted(data, weights, -5)
	if err != stats.ErrBounds {
		t.Errorf("expected ErrBounds for percent=-5, got %v", err)
	}

	_, err = stats.PercentileWeighted(data, weights, math.NaN())
	if err != stats.ErrBounds {
		t.Errorf("expected ErrBounds for percent=NaN, got %v", err)
	}
}

func TestPercentileWeightedNegativeWeight(t *testing.T) {
	_, err := stats.PercentileWeighted(stats.Float64Data{1, 2, 3}, stats.Float64Data{1, -1, 1}, 50)
	if err != stats.ErrNegative {
		t.Errorf("expected ErrNegative, got %v", err)
	}
}

func TestPercentileWeighted100(t *testing.T) {
	data := stats.Float64Data{1, 2, 3, 4, 5}
	weights := stats.Float64Data{1, 1, 1, 1, 1}

	r, err := stats.PercentileWeighted(data, weights, 100)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r != 5.0 {
		t.Errorf("100th percentile: got %v, want 5.0", r)
	}
}

func TestPercentileWeighted100TinyTail(t *testing.T) {
	for _, weights := range []stats.Float64Data{
		{1, math.SmallestNonzeroFloat64, 1, 0},
		{math.MaxFloat64, math.SmallestNonzeroFloat64, math.MaxFloat64, 0},
	} {
		data := stats.Float64Data{2, 3, 1, 4}
		got, err := stats.PercentileWeighted(data, weights, 100)
		if err != nil || got != 3 {
			t.Errorf("PercentileWeighted(%v, %v, 100) = (%v, %v), want (3, nil)", data, weights, got, err)
		}
	}
}

// A weight of 0 gives a value no share of the distribution, so it must
// never be the result. Rounding used to return one in two ways: the
// cumulative weight, summed in sorted order, falling just short of a
// target taken from the total summed in input order, and a target that
// underflows to 0. The answers come from the inverted CDF with exact
// rational arithmetic.
func TestPercentileWeightedZeroWeightResult(t *testing.T) {
	// 100 tiny weights that sum to more in input order than in sorted
	// order, where each one rounds away next to the weight of 1.
	data := make(stats.Float64Data, 0, 102)
	weights := make(stats.Float64Data, 0, 102)
	for v := 2.0; v <= 101; v++ {
		data = append(data, v)
		weights = append(weights, 1e-16)
	}
	data = append(data, 1, 102)
	weights = append(weights, 1, 0)

	for _, c := range []struct {
		data, weights stats.Float64Data
		percent, want float64
	}{
		{stats.Float64Data{2, 3, 1, 4}, stats.Float64Data{1e-16, 1e-16, 1, 0}, 100, 3},
		{data, weights, 100, 101},
		{data, weights, math.Nextafter(100, 0), 101},
		{stats.Float64Data{1, 2}, stats.Float64Data{0, 1e-300}, 1e-30, 2},
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{0, 0, 5e-324}, 1e-10, 3},
	} {
		got, err := stats.PercentileWeighted(c.data, c.weights, c.percent)
		if err != nil || got != c.want {
			t.Errorf("PercentileWeighted(%v, %v, %v) = (%v, %v), want (%v, nil)",
				c.data, c.weights, c.percent, got, err, c.want)
		}
	}
}

func TestPercentileWeightedZeroWeights(t *testing.T) {
	_, err := stats.PercentileWeighted(stats.Float64Data{1, 2, 3}, stats.Float64Data{0, 0, 0}, 50)
	if err != stats.ErrBounds {
		t.Errorf("expected ErrBounds for all-zero weights, got %v", err)
	}
}

// Finite weights near math.MaxFloat64 can add up past it. The answers
// come from the inverted CDF with exact rational arithmetic; numpy raises
// on these inputs and statsmodels returns the wrong value for four.
func TestPercentileWeightedWeightOverflow(t *testing.T) {
	m := math.MaxFloat64
	for _, c := range []struct {
		data, weights stats.Float64Data
		percent, want float64
	}{
		{stats.Float64Data{m, -m}, stats.Float64Data{m, m}, 50, -m},
		{stats.Float64Data{m, -m}, stats.Float64Data{m, m}, 25, -m},
		{stats.Float64Data{m, -m}, stats.Float64Data{m, m}, 75, m},
		{stats.Float64Data{m, -m}, stats.Float64Data{m, m}, 100, m},
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{m, m, m}, 50, 2},
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{m, m, m}, 34, 2},
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{m, m, m}, 33, 1},
		{stats.Float64Data{1, 2, 3, 4}, stats.Float64Data{m, m / 2, m / 2, m}, 50, 2},
		{stats.Float64Data{1, 2, 3, 4}, stats.Float64Data{m, m / 2, m / 2, m}, 51, 3},
	} {
		got, err := stats.PercentileWeighted(c.data, c.weights, c.percent)
		if err != nil || got != c.want {
			t.Errorf("PercentileWeighted(%v, %v, %v) = (%v, %v), want (%v, nil)",
				c.data, c.weights, c.percent, got, err, c.want)
		}
	}
}

// Infinite weights that all sit on one value hold all the mass, so the
// result is that value: the limit as the weights grow, and what
// statsmodels returns. On two or more different values, how the mass
// splits between them is undefined, so the result is NaN with ErrBounds
// (numpy raises ValueError for any infinite weight).
func TestPercentileWeightedInfWeight(t *testing.T) {
	inf, m := math.Inf(1), math.MaxFloat64
	for _, c := range []struct {
		data, weights stats.Float64Data
		percent, want float64
	}{
		{stats.Float64Data{5}, stats.Float64Data{inf}, 50, 5},
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{0, inf, 0}, 50, 2},
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{1, inf, 1}, 1, 2},
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{1, inf, 1}, 50, 2},
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{1, inf, 1}, 100, 2},
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{1, 1, inf}, 100, 3},
		// A finite weight of MaxFloat64 next to the infinite one.
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{inf, m, 1}, 50, 1},
		// Finite weights that overflow before the infinite one.
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{m, m, inf}, 50, 3},
		{stats.Float64Data{1, 2, 3, 4}, stats.Float64Data{m, m, m, inf}, 10, 4},
		// percent/100 underflows to 0, and 0 times an infinite total is NaN.
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{0, inf, 1}, 5e-324, 2},
		{stats.Float64Data{inf, 0, 1}, stats.Float64Data{inf, 1, 1}, 50, inf},
		// Several infinite weights on the same value.
		{stats.Float64Data{2, 2}, stats.Float64Data{inf, inf}, 50, 2},
		{stats.Float64Data{2, 2, 3}, stats.Float64Data{inf, inf, 1}, 1, 2},
		{stats.Float64Data{2, 2, 3}, stats.Float64Data{inf, inf, 1}, 50, 2},
		{stats.Float64Data{2, 2, 3}, stats.Float64Data{inf, inf, 1}, 100, 2},
		{stats.Float64Data{2, 1, 2}, stats.Float64Data{inf, 1, inf}, 50, 2},
		{stats.Float64Data{inf, inf}, stats.Float64Data{inf, inf}, 50, inf},
	} {
		got, err := stats.PercentileWeighted(c.data, c.weights, c.percent)
		if err != nil || got != c.want {
			t.Errorf("PercentileWeighted(%v, %v, %v) = (%v, %v), want (%v, nil)",
				c.data, c.weights, c.percent, got, err, c.want)
		}
	}

	for _, c := range []struct {
		data, weights stats.Float64Data
		percent       float64
	}{
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{inf, inf, 1}, 1},
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{inf, inf, 1}, 50},
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{inf, inf, 1}, 99},
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{1, inf, inf}, 50},
		{stats.Float64Data{5, 6}, stats.Float64Data{inf, inf}, 100},
		{stats.Float64Data{2, 2, 3}, stats.Float64Data{inf, inf, inf}, 50},
		{stats.Float64Data{3, 2, 2}, stats.Float64Data{inf, inf, inf}, 50},
	} {
		got, err := stats.PercentileWeighted(c.data, c.weights, c.percent)
		if err != stats.ErrBounds || !math.IsNaN(got) {
			t.Errorf("PercentileWeighted(%v, %v, %v) = (%v, %v), want (NaN, ErrBounds)",
				c.data, c.weights, c.percent, got, err)
		}
	}

	// 0 and -0 are the same value, so their infinite weights don't split
	// the mass. The first one in the input is returned, as on master.
	for _, c := range []struct {
		data stats.Float64Data
		neg  bool
	}{
		{stats.Float64Data{0, math.Copysign(0, -1)}, false},
		{stats.Float64Data{math.Copysign(0, -1), 0}, true},
	} {
		got, err := stats.PercentileWeighted(c.data, stats.Float64Data{inf, inf}, 50)
		if err != nil || got != 0 || math.Signbit(got) != c.neg {
			t.Errorf("PercentileWeighted(%v, {Inf, Inf}, 50) = (%v, %v), want signed zero %v",
				c.data, got, err, c.neg)
		}
	}

	// Errors and NaN results that already applied keep precedence.
	if _, err := stats.PercentileWeighted(stats.Float64Data{1, 2, 3}, stats.Float64Data{inf, -1, inf}, 50); err != stats.ErrNegative {
		t.Errorf("negative and infinite weights: got %v, want ErrNegative", err)
	}
	if got, err := stats.PercentileWeighted(stats.Float64Data{1, math.NaN(), 3}, stats.Float64Data{inf, 1, inf}, 50); err != nil || !math.IsNaN(got) {
		t.Errorf("NaN data and infinite weights: got (%v, %v), want (NaN, nil)", got, err)
	}
	if got, err := stats.PercentileWeighted(stats.Float64Data{1, 2, 3}, stats.Float64Data{inf, math.NaN(), inf}, 50); err != nil || !math.IsNaN(got) {
		t.Errorf("NaN and infinite weights: got (%v, %v), want (NaN, nil)", got, err)
	}
}

func TestPercentileWeightedIntegerTarget(t *testing.T) {
	// With unit weights the p-th percentile of 1..n is the value at rank
	// ceil(p*n/100). Taking p/100 first rounds, so p = 7 and n = 100 gave
	// a target of 7.000000000000001 and returned 8.
	for n := 1; n <= 200; n++ {
		data := make(stats.Float64Data, n)
		weights := make(stats.Float64Data, n)
		for i := range data {
			data[i], weights[i] = float64(i+1), 1
		}
		for p := 1; p <= 100; p++ {
			want := float64((p*n + 99) / 100)
			got, err := stats.PercentileWeighted(data, weights, float64(p))
			if err != nil || got != want {
				t.Fatalf("n=%d p=%d: got (%v, %v), want %v", n, p, got, err, want)
			}
		}
	}

	// Seven ones and 93 twos: the 7th observation is 1.
	got, err := stats.PercentileWeighted(stats.Float64Data{1, 2}, stats.Float64Data{7, 93}, 7)
	if err != nil || got != 1 {
		t.Errorf("counts 7 and 93 at p=7: got (%v, %v), want 1", got, err)
	}
}

func TestPercentileWeightedFractionalTarget(t *testing.T) {
	// Percents in steps of 0.1 with equal weights: the p-th percentile of
	// 1..n is the value at rank ceil(k*n/1000) for p = k/10. Weights of 1
	// and 0.25 describe the same distribution.
	for _, w := range []float64{1, 0.25} {
		for n := 1; n <= 150; n++ {
			data := make(stats.Float64Data, n)
			weights := make(stats.Float64Data, n)
			for i := range data {
				data[i], weights[i] = float64(i+1), w
			}
			for k := 1; k <= 1000; k++ {
				want := float64((k*n + 999) / 1000)
				got, err := stats.PercentileWeighted(data, weights, float64(k)/10)
				if err != nil || got != want {
					t.Fatalf("w=%v n=%d p=%v: got (%v, %v), want %v", w, n, float64(k)/10, got, err, want)
				}
			}
		}
	}

	for _, c := range []struct {
		n       int
		percent float64
		want    float64
	}{
		{250, 64.4, 161},  // 64.4% of 250 is 161 exactly
		{1000, 99.9, 999}, // 99.9% of 1000 is 999 exactly
	} {
		data := make(stats.Float64Data, c.n)
		weights := make(stats.Float64Data, c.n)
		for i := range data {
			data[i], weights[i] = float64(i+1), 1
		}
		got, err := stats.PercentileWeighted(data, weights, c.percent)
		if err != nil || got != c.want {
			t.Errorf("1..%d p=%v: got (%v, %v), want %v", c.n, c.percent, got, err, c.want)
		}
	}
}

func TestPercentileWeightedHundredIsLargest(t *testing.T) {
	// 100 * total / 100 rounds below the total here; p=100 must still
	// reach the largest value.
	got, err := stats.PercentileWeighted(stats.Float64Data{1, 2}, stats.Float64Data{8678689348848573, 1}, 100)
	if err != nil || got != 2 {
		t.Errorf("p=100: got (%v, %v), want 2", got, err)
	}
}

func BenchmarkPercentileWeighted(b *testing.B) {
	for _, n := range []int{10, 1000} {
		data := make(stats.Float64Data, n)
		weights := make(stats.Float64Data, n)
		for i := range data {
			data[i] = math.Sin(float64(i)) * 100
			weights[i] = 1 + math.Cos(float64(i))
		}
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				benchmarkSink, _ = stats.PercentileWeighted(data, weights, 30)
			}
		})
	}
}
