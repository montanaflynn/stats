package stats_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/montanaflynn/stats"
)

func TestQuartileOutliers(t *testing.T) {
	s1 := []float64{-1000, 1, 3, 4, 4, 6, 6, 6, 6, 7, 8, 15, 18, 100}
	o, _ := stats.QuartileOutliers(s1)

	if o.Mild[0] != 15 {
		t.Errorf("First Mild Outlier %v != 15", o.Mild[0])
	}

	if o.Mild[1] != 18 {
		t.Errorf("Second Mild Outlier %v != 18", o.Mild[1])
	}

	if o.Extreme[0] != -1000 {
		t.Errorf("First Extreme Outlier %v != -1000", o.Extreme[0])
	}

	if o.Extreme[1] != 100 {
		t.Errorf("Second Extreme Outlier %v != 100", o.Extreme[1])
	}

	_, err := stats.QuartileOutliers([]float64{})
	if err == nil {
		t.Errorf("Empty slice should have returned an error")
	}
}

func TestQuartileOutliersSingleElement(t *testing.T) {
	// Quartiles are undefined for a single element, so the fences are too.
	_, err := stats.QuartileOutliers([]float64{1})
	if err != stats.EmptyInputErr {
		t.Errorf("Single element slice should have returned EmptyInputErr, got %v", err)
	}
}

func TestQuartileOutliersNaN(t *testing.T) {
	// A NaN makes every quartile, and so every fence, NaN. No value
	// compares outside a NaN fence, so there are no outliers.
	o, err := stats.QuartileOutliers([]float64{1, math.NaN(), 3, 4, 100})
	if err != nil || o.Mild != nil || o.Extreme != nil {
		t.Errorf("QuartileOutliers with NaN = %+v, %v; want no outliers and nil error", o, err)
	}
}

// outlierBenchData is unsorted, with a mild and an extreme outlier every
// 50 values.
func outlierBenchData(n int) stats.Float64Data {
	d := make(stats.Float64Data, n)
	for i := range d {
		switch i % 50 {
		case 7:
			d[i] = 250
		case 23:
			d[i] = -1e4
		default:
			d[i] = math.Sin(float64(i)) * 100
		}
	}
	return d
}

func BenchmarkQuartileOutliers(b *testing.B) {
	for _, n := range []int{10, 1000} {
		d := outlierBenchData(n)
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				o, _ := stats.QuartileOutliers(d)
				benchmarkSink = float64(len(o.Mild) + len(o.Extreme))
			}
		})
	}
}
