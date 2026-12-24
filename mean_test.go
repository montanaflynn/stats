package stats_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/montanaflynn/stats"
)

func ExampleHarmonicMean() {
	hm, _ := stats.HarmonicMean([]float64{1, 2, 3, 4, 5})
	fmt.Println(hm)
	// Output: 2.18978102189781
}

func TestMean(t *testing.T) {
	for _, c := range []struct {
		in  []float64
		out float64
	}{
		{[]float64{1, 2, 3, 4, 5}, 3.0},
		{[]float64{1, 2, 3, 4, 5, 6}, 3.5},
		{[]float64{1}, 1.0},
	} {
		got, _ := stats.Mean(c.in)
		if got != c.out {
			t.Errorf("Mean(%.1f) => %.1f != %.1f", c.in, got, c.out)
		}
	}
	_, err := stats.Mean([]float64{})
	if err == nil {
		t.Errorf("Empty slice should have returned an error")
	}
}

func ExampleMean() {
	a, _ := stats.Mean([]float64{1, 2, 3, 4, 5})
	fmt.Println(a)
	// Output: 3
}

func ExampleGeometricMean() {
	gm, _ := stats.GeometricMean([]float64{10, 51.2, 8})
	fmt.Println(gm)
	// Output: 16.000000000000007
}

func TestMeanOverflow(t *testing.T) {
	m := math.MaxFloat64
	for _, c := range []struct {
		in  []float64
		out float64
	}{
		{[]float64{m, m, m}, m},
		{[]float64{-m, -m, -m}, -m},
		{[]float64{1e308, 1e308, -1e308}, 1e308 / 3},
		{[]float64{m, math.Inf(1)}, math.Inf(1)},
	} {
		if got, err := stats.Mean(c.in); err != nil || !veryclose(got, c.out) {
			t.Errorf("Mean(%v) => %v, %v; want %v", c.in, got, err, c.out)
		}
	}
	if got, _ := stats.Mean([]float64{math.Inf(1), math.Inf(-1)}); !math.IsNaN(got) {
		t.Errorf("Mean(+Inf, -Inf) => %v; want NaN", got)
	}
}

// The plain sum of equal values can round, which used to carry the mean just
// outside of the data: below 0.1 for ten values, above it for three.
func TestMeanWithinRange(t *testing.T) {
	m := math.MaxFloat64
	for _, c := range []struct {
		in  []float64
		out float64
	}{
		{repeat(0.1, 3), 0.1},
		{repeat(0.1, 10), 0.1},
		{repeat(-0.1, 3), -0.1},
		{repeat(-0.1, 10), -0.1},
		{repeat(m, 10), m},
		{repeat(-m, 10), -m},
		{[]float64{1, 0, 1}, 2.0 / 3},
		{[]float64{0, 1, 0}, 1.0 / 3},
	} {
		if got, err := stats.Mean(c.in); err != nil || got != c.out {
			t.Errorf("Mean(%v) => %v, %v; want %v", c.in, got, err, c.out)
		}
	}
}

// Statistics that divide by the spread of the data depend on the deviations
// of constant data being exactly zero.
func TestConstantInputRounding(t *testing.T) {
	for _, n := range []int{3, 10} {
		data := stats.Float64Data(repeat(0.1, n))
		ramp := make(stats.Float64Data, n)
		for i := range ramp {
			ramp[i] = float64(i)
		}
		for name, call := range map[string]func() error{
			"Correlation":     func() error { _, err := stats.Correlation(data, ramp); return err },
			"AutoCorrelation": func() error { _, err := stats.AutoCorrelation(data, 1); return err },
			"Skewness":        func() error { _, err := stats.Skewness(data); return err },
			"Kurtosis":        func() error { _, err := stats.Kurtosis(data); return err },
			"ZScore":          func() error { _, err := stats.ZScore(data); return err },
		} {
			if err := call(); err != stats.ErrZero {
				t.Errorf("%s of %d equal values: got error %v, want ErrZero", name, n, err)
			}
		}
		if got, p, err := stats.TTest(data, nil, 0.1); got != 0 || p != 1 || err != nil {
			t.Errorf("one-sample TTest of %d equal values => %v, %v, %v; want 0, 1, nil", n, got, p, err)
		}
		if got, p, err := stats.TTest(data, data[:2], 0); got != 0 || p != 1 || err != nil {
			t.Errorf("two-sample TTest of %d equal values => %v, %v, %v; want 0, 1, nil", n, got, p, err)
		}
		if _, _, err := stats.TTest(data, nil, 0.2); err != stats.ErrBounds {
			t.Errorf("TTest of %d equal values against another mean: got error %v, want ErrBounds", n, err)
		}
	}
}

func repeat(v float64, n int) []float64 {
	s := make([]float64, n)
	for i := range s {
		s[i] = v
	}
	return s
}

func BenchmarkMeanSmallFloatSlice(b *testing.B) {
	for i := 0; i < b.N; i++ {
		benchmarkSink, _ = stats.Mean(makeFloatSlice(5))
	}
}

func BenchmarkMeanLargeFloatSlice(b *testing.B) {
	lf := makeFloatSlice(100000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkSink, _ = stats.Mean(lf)
	}
}

func TestGeometricMean(t *testing.T) {
	s1 := []float64{2, 18}
	s2 := []float64{10, 51.2, 8}
	s3 := []float64{1, 3, 9, 27, 81}
	s4 := []float64{5}
	s5 := []float64{10, -5, 2}
	s6 := []float64{1, 0, 9}

	for _, c := range []struct {
		in  []float64
		out float64
	}{
		{s1, 6},
		{s2, 16},
		{s3, 9},
		{s4, 5},
	} {
		gm, err := stats.GeometricMean(c.in)
		if err != nil {
			t.Errorf("Should not have returned an error")
		}

		gm, _ = stats.Round(gm, 0)
		if gm != c.out {
			t.Errorf("Geometric Mean %v != %v", gm, c.out)
		}
	}

	_, err := stats.GeometricMean([]float64{})
	if err == nil {
		t.Errorf("Empty slice should have returned an error")
	}

	_, err = stats.GeometricMean(s5)
	if err == nil {
		t.Errorf("Should have returned a negative number error")
	}

	_, err = stats.GeometricMean(s6)
	if err == nil {
		t.Errorf("Should have returned a zero number error")
	}
}

func TestHarmonicMeanExtremeValues(t *testing.T) {
	small := math.SmallestNonzeroFloat64
	inf := math.Inf(1)
	for _, c := range []struct {
		in   []float64
		want float64
	}{
		{[]float64{small}, small},
		{[]float64{1e-308, 1e-308}, 1e-308},
		{[]float64{math.MaxFloat64, math.MaxFloat64}, math.MaxFloat64},
		{[]float64{small, inf}, 2 * small},
		{[]float64{inf, inf}, inf},
	} {
		if got, err := stats.HarmonicMean(c.in); err != nil || got != c.want {
			t.Errorf("HarmonicMean(%v) = %v, %v; want %v", c.in, got, err, c.want)
		}
	}
	if got, err := stats.HarmonicMean([]float64{inf, math.NaN()}); err != nil || !math.IsNaN(got) {
		t.Errorf("HarmonicMean(+Inf, NaN) = %v, %v; want NaN", got, err)
	}
}

func TestHarmonicMean(t *testing.T) {
	s1 := []float64{1, 2, 3, 4, 5}
	s2 := []float64{10, -51.2, 8}
	s3 := []float64{1, 0, 9, 27, 81}

	hm, err := stats.HarmonicMean(s1)
	if err != nil {
		t.Errorf("Should not have returned an error")
	}

	hm, _ = stats.Round(hm, 2)
	if hm != 2.19 {
		t.Errorf("Harmonic Mean %v != %v", hm, 2.19)
	}

	_, err = stats.HarmonicMean(s2)
	if err == nil {
		t.Errorf("Should have returned a negative number error")
	}

	_, err = stats.HarmonicMean(s3)
	if err == nil {
		t.Errorf("Should have returned a zero number error")
	}

	_, err = stats.HarmonicMean([]float64{})
	if err == nil {
		t.Errorf("Empty slice should have returned an error")
	}
}

func BenchmarkHarmonicMean(b *testing.B) {
	for _, bc := range []struct {
		name string
		n    int
	}{{"n=10", 10}, {"n=1000", 1000}} {
		d := make(stats.Float64Data, bc.n)
		for i := range d {
			d[i] = math.Exp(math.Sin(float64(i))) * 100
		}
		b.Run(bc.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				benchmarkSink, _ = stats.HarmonicMean(d)
			}
		})
	}
}

func BenchmarkGeometricMean(b *testing.B) {
	for _, bc := range []struct {
		name string
		n    int
	}{{"n=10", 10}, {"n=1000", 1000}} {
		d := make(stats.Float64Data, bc.n)
		for i := range d {
			d[i] = math.Exp(math.Sin(float64(i))) * 100
		}
		b.Run(bc.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				benchmarkSink, _ = stats.GeometricMean(d)
			}
		})
	}
}
