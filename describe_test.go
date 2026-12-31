package stats_test

import (
	"math"
	"testing"

	"github.com/montanaflynn/stats"
)

func TestDescribeValidDataset(t *testing.T) {
	_, err := stats.Describe([]float64{1.0, 2.0, 3.0}, false, &[]float64{25.0, 50.0, 75.0})
	if err != nil {
		t.Errorf("Returned an error")
	}
}

func TestDescribeEmptyDataset(t *testing.T) {
	_, err := stats.Describe([]float64{}, false, nil)
	if err != stats.ErrEmptyInput {
		t.Errorf("Did not return empty input error")
	}
}

func TestDescribeEmptyDatasetNaN(t *testing.T) {
	describe, err := stats.Describe([]float64{}, true, nil)
	if err != nil {
		t.Errorf("Returned an error")
	}

	if !math.IsNaN(describe.Max) || !math.IsNaN(describe.Mean) || !math.IsNaN(describe.Min) || !math.IsNaN(describe.Range) || !math.IsNaN(describe.Std) {
		t.Errorf("Was not NaN")
	}
}

func TestDescribeValidDatasetNaN(t *testing.T) {
	describe, err := stats.Describe([]float64{1.0, 2.0, 3.0}, true, &[]float64{25.0, 50.0, 75.0})
	if err != nil {
		t.Errorf("Returned an error")
	}

	if math.IsNaN(describe.Max) || math.IsNaN(describe.Range) {
		t.Errorf("Was NaN")
	}
}

func TestDescribeValues(t *testing.T) {
	dataSet := []float64{1.0, 2.0, 3.0}
	percentiles := []float64{25.0, 50.0, 75.0}
	describe, _ := stats.Describe(dataSet, true, &percentiles)
	if describe.Count != len(dataSet) {
		t.Errorf("Count was not == length of dataset")
	}
	if len(describe.DescriptionPercentiles) != len(percentiles) {
		t.Errorf("Percentiles length was not == length of input percentiles")
	}

	max, _ := stats.Max(dataSet)
	if max != describe.Max {
		t.Errorf("Max was not equal to Max(dataset)")
	}

	min, _ := stats.Min(dataSet)
	if min != describe.Min {
		t.Errorf("Min was not equal to Min(dataset)")
	}

	rng, _ := stats.Range(dataSet)
	if rng != describe.Range {
		t.Errorf("Range was not equal to Range(dataset)")
	}

	mean, _ := stats.Mean(dataSet)
	if mean != describe.Mean {
		t.Errorf("Mean was not equal to Mean(dataset)")
	}

	std, _ := stats.StandardDeviation(dataSet)
	if std != describe.Std {
		t.Errorf("Std was not equal to StandardDeviation(dataset)")
	}
}

func TestDescribeString(t *testing.T) {
	describe, _ := stats.Describe([]float64{1.0, 2.0, 3.0}, true, &[]float64{25.0, 50.0, 75.0})
	if describe.String(2) != "count\t3\nmean\t2.00\nstd\t0.82\nmax\t3.00\nmin\t1.00\nrange\t2.00\n25.00%\t1.50\n50.00%\t2.00\n75.00%\t2.50\nNaN OK\ttrue" {
		t.Errorf("String output is not correct")
	}
}

func TestDescribePercentileOrder(t *testing.T) {
	data := stats.Float64Data{7, 1, 9, 3}
	percents := []float64{75, 0, 25, 75, 50}
	got, err := stats.Describe(data, false, &percents)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.DescriptionPercentiles) != 4 {
		t.Fatalf("unexpected percentiles: %v", got.DescriptionPercentiles)
	}
	for i, p := range []float64{75, 25, 75, 50} {
		want, _ := stats.Percentile(data, p)
		if v := got.DescriptionPercentiles[i]; v.Percentile != p || v.Value != want {
			t.Errorf("percentile %d: got %v, want %v%% = %v", i, v, p, want)
		}
	}
}

func BenchmarkDescribeQuartiles(b *testing.B) {
	data := stats.Float64Data{
		34, 28, 43, 56, 23, 47, 51, 30, 19, 42, 55, 29, 38, 26, 44, 31,
		48, 33, 39, 22, 41, 27, 59, 40, 32, 45, 36, 24, 52, 37, 49, 35,
	}
	percents := []float64{25, 50, 75}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		d, _ := stats.Describe(data, false, &percents)
		benchmarkSink = d.DescriptionPercentiles[1].Value
	}
}
