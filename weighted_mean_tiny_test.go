package stats_test

import (
	"math"
	"testing"

	"github.com/montanaflynn/stats"
)

func TestWeightedMeanTinyProducts(t *testing.T) {
	for _, c := range []struct {
		data, weights stats.Float64Data
		want          float64
	}{
		{stats.Float64Data{1e-200, 3e-200}, stats.Float64Data{1e-200, 1e-200}, 2e-200},
		{stats.Float64Data{-1e-200, -3e-200}, stats.Float64Data{1e-200, 3e-200}, -2.5e-200},
		{stats.Float64Data{math.SmallestNonzeroFloat64, math.SmallestNonzeroFloat64}, stats.Float64Data{0.125, 0.125}, math.SmallestNonzeroFloat64},
		{stats.Float64Data{1, 3}, stats.Float64Data{math.SmallestNonzeroFloat64, math.SmallestNonzeroFloat64}, 2},
		{stats.Float64Data{math.SmallestNonzeroFloat64, 2 * math.SmallestNonzeroFloat64, math.MaxFloat64}, stats.Float64Data{0.125, 0.125, 0}, 2 * math.SmallestNonzeroFloat64},
		{stats.Float64Data{1e-200, -1e-200}, stats.Float64Data{1e-200, 1e-200}, 0},
	} {
		got, err := stats.WeightedMean(c.data, c.weights)
		if err != nil || !close(got, c.want) {
			t.Errorf("WeightedMean(%v, %v) => %v, %v; want %v", c.data, c.weights, got, err, c.want)
		}
	}
}
