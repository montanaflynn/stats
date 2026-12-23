package stats_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/montanaflynn/stats"
)

func ExampleRound() {
	rounded, _ := stats.Round(1.534424, 1)
	fmt.Println(rounded)
	// Output: 1.5
}

func TestRound(t *testing.T) {
	for _, c := range []struct {
		number   float64
		decimals int
		result   float64
	}{
		{0.1111, 1, 0.1},
		{-0.1111, 2, -0.11},
		{5.3253, 3, 5.325},
		{5.3258, 3, 5.326},
		{5.3253, 0, 5.0},
		{5.55, 1, 5.6},
	} {
		m, err := stats.Round(c.number, c.decimals)
		if err != nil {
			t.Errorf("Returned an error")
		}
		if m != c.result {
			t.Errorf("%.1f != %.1f", m, c.result)
		}

	}
	_, err := stats.Round(math.NaN(), 2)
	if err == nil {
		t.Errorf("Round should error on NaN")
	}
}

func TestRoundExtremes(t *testing.T) {
	for _, c := range []struct {
		number float64
		places int
		result float64
	}{
		// The product with 10^places overflows
		{1e300, 10, 1e300},
		{-1e300, 10, -1e300},
		{math.MaxFloat64, 1, math.MaxFloat64},
		// 10^places overflows
		{1.5, 400, 1.5},
		{0, 400, 0},
		{5e-324, 1000, 5e-324},
		{1.26e-309, 310, 1.3e-309},
		// 10^places underflows
		{5, -400, 0},
		{math.MaxFloat64, -400, 0},
		{math.Inf(1), -400, math.Inf(1)},
		{math.Inf(-1), 400, math.Inf(-1)},
	} {
		m, err := stats.Round(c.number, c.places)
		if err != nil {
			t.Errorf("Round(%g, %d) returned an error: %v", c.number, c.places, err)
		}
		if m != c.result {
			t.Errorf("Round(%g, %d) = %g, want %g", c.number, c.places, m, c.result)
		}
	}
}

func BenchmarkRound(b *testing.B) {
	for i := 0; i < b.N; i++ {
		benchmarkSink, _ = stats.Round(0.1111, 1)
	}
}
