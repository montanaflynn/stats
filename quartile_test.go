package stats_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/montanaflynn/stats"
)

func TestQuartile(t *testing.T) {
	s1 := []float64{6, 7, 15, 36, 39, 40, 41, 42, 43, 47, 49}
	s2 := []float64{7, 15, 36, 39, 40, 41}

	for _, c := range []struct {
		in []float64
		Q1 float64
		Q2 float64
		Q3 float64
	}{
		{s1, 15, 40, 43},
		{s2, 15, 37.5, 40},
	} {
		quartiles, err := stats.Quartile(c.in)
		if err != nil {
			t.Errorf("Should not have returned an error")
		}

		if quartiles.Q1 != c.Q1 {
			t.Errorf("Q1 %v != %v", quartiles.Q1, c.Q1)
		}
		if quartiles.Q2 != c.Q2 {
			t.Errorf("Q2 %v != %v", quartiles.Q2, c.Q2)
		}
		if quartiles.Q3 != c.Q3 {
			t.Errorf("Q3 %v != %v", quartiles.Q3, c.Q3)
		}
	}

	_, err := stats.Quartile([]float64{})
	if err == nil {
		t.Errorf("Empty slice should have returned an error")
	}
}

func TestQuartileSingleElement(t *testing.T) {
	// A single element has no halves, so Quartile must error rather than
	// return NaN with a nil error.
	quartiles, err := stats.Quartile([]float64{1})
	if err != stats.EmptyInputErr {
		t.Errorf("Single element slice should have returned EmptyInputErr, got %v", err)
	}
	if quartiles != (stats.Quartiles{}) {
		t.Errorf("Errored result should be the zero Quartiles value, got %+v", quartiles)
	}
}

func ExampleQuartile() {
	q, _ := stats.Quartile([]float64{7, 15, 36, 39, 40, 41})
	fmt.Printf("%+v\n", q)
	// Output: {Q1:15 Q2:37.5 Q3:40}
}

func ExampleInterQuartileRange() {
	iqr, _ := stats.InterQuartileRange([]float64{102, 104, 105, 107, 108, 109, 110, 112, 115, 116, 118})
	fmt.Println(iqr)
	// Output: 10
}

func ExampleMidhinge() {
	mh, _ := stats.Midhinge([]float64{1, 3, 4, 4, 6, 6, 6, 6, 7, 7, 7, 8, 8, 9, 9, 10, 11, 12, 13})
	fmt.Println(mh)
	// Output: 7.5
}

func ExampleTrimean() {
	tr, _ := stats.Trimean([]float64{1, 3, 4, 4, 6, 6, 6, 6, 7, 7, 7, 8, 8, 9, 9, 10, 11, 12, 13})
	fmt.Println(tr)
	// Output: 7.25
}

func ExampleQuartileOutliers() {
	o, _ := stats.QuartileOutliers([]float64{-1000, 1, 3, 4, 4, 6, 6, 6, 6, 7, 8, 15, 18, 100})
	fmt.Printf("%+v\n", o)
	// Output: {Mild:[15 18] Extreme:[-1000 100]}
}

func TestInterQuartileRange(t *testing.T) {
	s1 := []float64{102, 104, 105, 107, 108, 109, 110, 112, 115, 116, 118}
	iqr, _ := stats.InterQuartileRange(s1)

	if iqr != 10 {
		t.Errorf("IQR %v != 10", iqr)
	}

	_, err := stats.InterQuartileRange([]float64{})
	if err == nil {
		t.Errorf("Empty slice should have returned an error")
	}

	_, err = stats.InterQuartileRange([]float64{1})
	if err == nil {
		t.Errorf("Single element slice should have returned an error")
	}
}

func TestMidhinge(t *testing.T) {
	s1 := []float64{1, 3, 4, 4, 6, 6, 6, 6, 7, 7, 7, 8, 8, 9, 9, 10, 11, 12, 13}
	mh, _ := stats.Midhinge(s1)

	if mh != 7.5 {
		t.Errorf("Midhinge %v != 7.5", mh)
	}

	_, err := stats.Midhinge([]float64{})
	if err == nil {
		t.Errorf("Empty slice should have returned an error")
	}

	_, err = stats.Midhinge([]float64{1})
	if err == nil {
		t.Errorf("Single element slice should have returned an error")
	}
}

func TestMidhingeTrimeanOverflow(t *testing.T) {
	for _, c := range []float64{math.MaxFloat64, -math.MaxFloat64} {
		d := []float64{c, c, c, c}
		if mh, err := stats.Midhinge(d); err != nil || mh != c {
			t.Errorf("Midhinge(%v) => %v, %v; want %v", d, mh, err, c)
		}
		if tr, err := stats.Trimean(d); err != nil || tr != c {
			t.Errorf("Trimean(%v) => %v, %v; want %v", d, tr, err, c)
		}
	}
}

func TestTrimean(t *testing.T) {
	s1 := []float64{1, 3, 4, 4, 6, 6, 6, 6, 7, 7, 7, 8, 8, 9, 9, 10, 11, 12, 13}
	tr, _ := stats.Trimean(s1)

	if tr != 7.25 {
		t.Errorf("Trimean %v != 7.25", tr)
	}

	_, err := stats.Trimean([]float64{})
	if err == nil {
		t.Errorf("Empty slice should have returned an error")
	}

	_, err = stats.Trimean([]float64{1})
	if err == nil {
		t.Errorf("Single element slice should have returned an error")
	}
}

func BenchmarkQuartile(b *testing.B) {
	for _, n := range []int{10, 1000} {
		d := outlierBenchData(n)
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				q, _ := stats.Quartile(d)
				benchmarkSink = q.Q1 + q.Q2 + q.Q3
			}
		})
	}
}
