package stats_test

import (
	"fmt"
	"math"
	"math/big"
	"testing"

	"github.com/montanaflynn/stats"
)

type distanceFunctionType func(stats.Float64Data, stats.Float64Data) (float64, error)

var minkowskiDistanceTestMatrix = []struct {
	dataPointX []float64
	dataPointY []float64
	lambda     float64
	distance   float64
}{
	{[]float64{2, 3, 4, 5, 6, 7, 8}, []float64{8, 7, 6, 5, 4, 3, 2}, 1, 24},
	{[]float64{2, 3, 4, 5, 6, 7, 8}, []float64{8, 7, 6, 5, 4, 3, 2}, 2, 10.583005244258363},
	{[]float64{2, 3, 4, 5, 6, 7, 8}, []float64{8, 7, 6, 5, 4, 3, 2}, 99, 6},
}

var distanceTestMatrix = []struct {
	dataPointX       []float64
	dataPointY       []float64
	distance         float64
	distanceFunction distanceFunctionType
}{
	{[]float64{2, 3, 4, 5, 6, 7, 8}, []float64{8, 7, 6, 5, 4, 3, 2}, 6, stats.ChebyshevDistance},
	{[]float64{2, 3, 4, 5, 6, 7, 8}, []float64{8, 7, 6, 5, 4, 3, 2}, 24, stats.ManhattanDistance},
	{[]float64{2, 3, 4, 5, 6, 7, 8}, []float64{8, 7, 6, 5, 4, 3, 2}, 10.583005244258363, stats.EuclideanDistance},
}

func TestMinkowskiDistanceInvalidLambda(t *testing.T) {
	for _, lambda := range []float64{-1, -0.5, math.NaN(), math.Inf(-1)} {
		d, err := stats.MinkowskiDistance([]float64{1, 2, 3}, []float64{4, 5, 6}, lambda)
		if err != stats.ErrBounds {
			t.Errorf("MinkowskiDistance(lambda=%v) returned %v, want ErrBounds", lambda, err)
		}
		if !math.IsNaN(d) {
			t.Errorf("MinkowskiDistance(lambda=%v) = %v, want NaN", lambda, d)
		}
	}
	// lambda = 0 keeps its existing ErrInfValue.
	if _, err := stats.MinkowskiDistance([]float64{1, 2, 3}, []float64{4, 5, 6}, 0); err != stats.ErrInfValue {
		t.Errorf("MinkowskiDistance(lambda=0) returned %v, want ErrInfValue", err)
	}
}

func TestDataSetDistances(t *testing.T) {

	// Test Minkowski Distance with different lambda values.
	for _, testData := range minkowskiDistanceTestMatrix {
		distance, err := stats.MinkowskiDistance(testData.dataPointX, testData.dataPointY, testData.lambda)
		if err != nil && distance != testData.distance {
			t.Errorf("Failed to compute Minkowski distance.")
		}

		_, err = stats.MinkowskiDistance([]float64{}, []float64{}, 3)
		if err == nil {
			t.Errorf("Empty slices should have resulted in an error")
		}

		_, err = stats.MinkowskiDistance([]float64{1, 2, 3}, []float64{1, 4}, 3)
		if err == nil {
			t.Errorf("Different length slices should have resulted in an error")
		}

		_, err = stats.MinkowskiDistance([]float64{math.Inf(1), 999, 999}, []float64{1, 1, 1}, 3)
		if err == nil {
			t.Errorf("Infinite distance should have resulted in an error")
		}

		// 998^1000 overflows, but the distance 998 * 3^(1/1000) does not
		d, err := stats.MinkowskiDistance([]float64{999, 999, 999}, []float64{1, 1, 1}, 1000)
		if err != nil || !close(d, 999.0970175522357) {
			t.Errorf("MinkowskiDistance with overflowing powers = %v, %v; want 999.0970175522357", d, err)
		}
	}

	// Compute distance with the help of all algorithms.
	for _, testSet := range distanceTestMatrix {
		distance, err := testSet.distanceFunction(testSet.dataPointX, testSet.dataPointY)
		if err != nil && testSet.distance != distance {
			t.Errorf("Failed to compute distance.")
		}

		_, err = testSet.distanceFunction([]float64{}, []float64{})
		if err == nil {
			t.Errorf("Empty slices should have resulted in an error")
		}
	}
}

func TestEuclideanDistanceScale(t *testing.T) {
	for _, scale := range []float64{1, 1e200, 1e-200} {
		t.Run(fmt.Sprintf("scale=%g", scale), func(t *testing.T) {
			for _, sign := range []float64{-1, 1} {
				got, err := stats.EuclideanDistance(
					stats.Float64Data{sign * 3 * scale, sign * 4 * scale},
					stats.Float64Data{0, 0},
				)
				if err != nil {
					t.Fatal(err)
				}
				want := 5 * scale
				if math.IsNaN(got) || math.IsInf(got, 0) || math.Abs(got/want-1) > 1e-15 {
					t.Errorf("distance = %g, want %g", got, want)
				}
			}
		})
	}
}

// euclideanTestData returns n-element data sets: "sincos" has ordinary values
// and "onebig" has one large difference next to many tiny ones, which a plain
// running sum of squares loses.
func euclideanTestData(kind string, n int, scale float64) (x, y stats.Float64Data) {
	x, y = make(stats.Float64Data, n), make(stats.Float64Data, n)
	for i := range x {
		switch kind {
		case "sincos":
			x[i], y[i] = math.Sin(float64(i+1)), math.Cos(float64(i+1))
		case "onebig":
			x[i] = 1e-8 * math.Sin(float64(i+1))
		}
		x[i], y[i] = x[i]*scale, y[i]*scale
	}
	if kind == "onebig" {
		x[0] = scale
	}
	return x, y
}

func TestEuclideanDistanceAccuracy(t *testing.T) {
	for _, kind := range []string{"sincos", "onebig"} {
		for _, scale := range []float64{1, 1e200, 1e-200} {
			t.Run(fmt.Sprintf("%s/scale=%g", kind, scale), func(t *testing.T) {
				x, y := euclideanTestData(kind, 1003, scale)
				sum := new(big.Float).SetPrec(300)
				for i := range x {
					delta := new(big.Float).SetPrec(300).SetFloat64(x[i])
					delta.Sub(delta, new(big.Float).SetFloat64(y[i]))
					sum.Add(sum, delta.Mul(delta, delta))
				}
				want, _ := sum.Sqrt(sum).Float64()
				got, err := stats.EuclideanDistance(x, y)
				if err != nil {
					t.Fatal(err)
				}
				if math.Abs(got/want-1) > 1e-15 {
					t.Errorf("distance = %g, want %g", got, want)
				}
			})
		}
	}
}

func TestEuclideanDistanceExtremes(t *testing.T) {
	tiny := math.SmallestNonzeroFloat64
	for _, test := range []struct {
		x, y stats.Float64Data
		want float64
	}{
		{stats.Float64Data{1, 2, 3}, stats.Float64Data{1, 2, 3}, 0},
		{stats.Float64Data{-7.25}, stats.Float64Data{0}, 7.25},
		{stats.Float64Data{math.MaxFloat64}, stats.Float64Data{0}, math.MaxFloat64},
		{stats.Float64Data{math.MaxFloat64, math.MaxFloat64}, stats.Float64Data{0, 0}, math.Inf(1)},
		{stats.Float64Data{1e308}, stats.Float64Data{-1e308}, math.Inf(1)},
		{stats.Float64Data{tiny}, stats.Float64Data{0}, tiny},
		{stats.Float64Data{3 * tiny, 4 * tiny}, stats.Float64Data{0, 0}, 5 * tiny},
		{stats.Float64Data{1e300, 1}, stats.Float64Data{0, 0}, 1e300},
		{stats.Float64Data{1e-300, 1}, stats.Float64Data{0, 0}, 1},
		{stats.Float64Data{1, 2}, stats.Float64Data{math.Inf(-1), 0}, math.Inf(1)},
	} {
		got, err := stats.EuclideanDistance(test.x, test.y)
		if err != nil || got != test.want || math.Signbit(got) {
			t.Errorf("EuclideanDistance(%v, %v) = (%g, %v), want (%g, nil)", test.x, test.y, got, err, test.want)
		}
	}
}

func TestMinkowskiDistanceEuclidean(t *testing.T) {
	for _, scale := range []float64{1, 1e200, 1e-200} {
		got, err := stats.MinkowskiDistance(stats.Float64Data{3 * scale, -4 * scale}, stats.Float64Data{0, 0}, 2)
		if err != nil || math.Abs(got/(5*scale)-1) > 1e-15 {
			t.Errorf("MinkowskiDistance at scale %g = (%g, %v), want (%g, nil)", scale, got, err, 5*scale)
		}
	}
	x, y := euclideanTestData("sincos", 1003, 1)
	got, err := stats.MinkowskiDistance(x, y, 2)
	want, _ := stats.EuclideanDistance(x, y)
	if err != nil || got != want {
		t.Errorf("MinkowskiDistance(x, y, 2) = (%g, %v), want EuclideanDistance %g", got, err, want)
	}
	got, err = stats.MinkowskiDistance(stats.Float64Data{math.MaxFloat64, math.MaxFloat64}, stats.Float64Data{0, 0}, 2)
	if err != stats.InfValue || !math.IsNaN(got) {
		t.Errorf("MinkowskiDistance overflow = (%g, %v), want (NaN, InfValue)", got, err)
	}
}

// benchmarkSink keeps benchmarked results alive. Every benchmark stores
// its result here, and TestBenchmarksWriteSink checks that it does.
//
// In a "for i := 0; i < b.N; i++" loop, the compiler can inline a call
// whose result is never used and then delete its work, so the benchmark
// times an empty loop. Before this was enforced, BenchmarkSumLargeFloatSlice
// reported 0.29 ns per element, faster than one float addition; it takes
// 0.80 ns when the sum is kept. See https://go.dev/issue/16684 and
// https://dave.cheney.net/2013/06/30/how-to-write-benchmarks-in-go.
//
// Go 1.24 added testing.B.Loop, and the compiler keeps the calls inside a
// "for b.Loop()" loop (https://go.dev/blog/testing-b-loop). Once go.mod
// requires Go 1.24 or later, the benchmarks can use b.Loop and this
// variable and its test can go. Until then, CI runs Go 1.17, which has no
// b.Loop.
var benchmarkSink float64

func BenchmarkEuclideanDistance(b *testing.B) {
	for _, n := range []int{3, 10, 1000, 1000000} {
		x, y := euclideanTestData("sincos", n, 1)
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				benchmarkSink, _ = stats.EuclideanDistance(x, y)
			}
		})
	}
}

func TestEuclideanDistanceNonFinite(t *testing.T) {
	for _, point := range []stats.Float64Data{
		{math.NaN(), math.Inf(1)},
		{math.Inf(1), math.NaN()},
		{1e300, math.NaN()},
		{1e-300, math.NaN()},
	} {
		got, err := stats.EuclideanDistance(point, stats.Float64Data{0, 0})
		if err != nil || !math.IsNaN(got) {
			t.Errorf("distance = (%g, %v), want (NaN, nil)", got, err)
		}
	}
	got, err := stats.EuclideanDistance(stats.Float64Data{math.Inf(1)}, stats.Float64Data{0})
	if err != nil || !math.IsInf(got, 1) {
		t.Errorf("distance = (%g, %v), want (+Inf, nil)", got, err)
	}
}

func ExampleChebyshevDistance() {
	d1 := []float64{2, 3, 4, 5, 6, 7, 8}
	d2 := []float64{8, 7, 6, 5, 4, 3, 2}
	cd, _ := stats.ChebyshevDistance(d1, d2)
	fmt.Println(cd)
	// Output: 6
}

func ExampleManhattanDistance() {
	d1 := []float64{2, 3, 4, 5, 6, 7, 8}
	d2 := []float64{8, 7, 6, 5, 4, 3, 2}
	md, _ := stats.ManhattanDistance(d1, d2)
	fmt.Println(md)
	// Output: 24
}

func ExampleEuclideanDistance() {
	d1 := []float64{2, 3, 4, 5, 6, 7, 8}
	d2 := []float64{8, 7, 6, 5, 4, 3, 2}
	ed, _ := stats.EuclideanDistance(d1, d2)
	fmt.Println(ed)
	// Output: 10.583005244258363
}

func ExampleMinkowskiDistance() {
	d1 := []float64{2, 3, 4, 5, 6, 7, 8}
	d2 := []float64{8, 7, 6, 5, 4, 3, 2}

	// Lambda 1 is the Manhattan distance and 2 the Euclidean distance.
	// As lambda grows the result approaches the Chebyshev distance.
	for _, lambda := range []float64{1, 2, 99} {
		d, _ := stats.MinkowskiDistance(d1, d2, lambda)
		fmt.Println(d)
	}
	// Output:
	// 24
	// 10.583005244258363
	// 6.042156326300995
}

func TestMinkowskiDistanceExtremeScales(t *testing.T) {
	want := math.Cbrt(8 + 27)
	for _, s := range []float64{1e200, 1e-200} {
		x, y := stats.Float64Data{1 * s, 2 * s}, stats.Float64Data{3 * s, 5 * s}
		if d, err := stats.MinkowskiDistance(x, y, 3); err != nil || !close(d, want*s) {
			t.Errorf("MinkowskiDistance(%v, %v, 3) = %v, %v; want %v", x, y, d, err, want*s)
		}
	}
	// Differences of opposite-signed coordinates overflow before scaling
	m := math.MaxFloat64
	if d, err := stats.MinkowskiDistance(stats.Float64Data{m}, stats.Float64Data{-m}, 2); err != stats.ErrInfValue {
		t.Errorf("MinkowskiDistance(MaxFloat64, -MaxFloat64) = %v, %v; want ErrInfValue", d, err)
	}
	if d, err := stats.MinkowskiDistance(stats.Float64Data{1, 2}, stats.Float64Data{1, 2}, 3); err != nil || d != 0 {
		t.Errorf("MinkowskiDistance of equal points = %v, %v; want 0", d, err)
	}
}

func TestMinkowskiDistanceInfiniteOrder(t *testing.T) {
	x := stats.Float64Data{1, -2}
	for _, y := range []stats.Float64Data{x, {4, 3}, {1.25, -2.5}} {
		want, _ := stats.ChebyshevDistance(x, y)
		got, err := stats.MinkowskiDistance(x, y, math.Inf(1))
		if err != nil || got != want {
			t.Errorf("MinkowskiDistance(%v, %v, +Inf) = (%v, %v), want %v", x, y, got, err, want)
		}
	}
}

func TestMinkowskiDistanceLargeOrder(t *testing.T) {
	// Expected values are from mpmath at 400 bits of precision.
	for _, test := range []struct {
		x, y   stats.Float64Data
		lambda float64
		want   float64
	}{
		// Every power underflowed to 0, so the distance was 0
		{stats.Float64Data{1, -2}, stats.Float64Data{4, 3}, 1e4, 5},
		{stats.Float64Data{1, -2}, stats.Float64Data{4, 3}, 1e6, 5},
		{stats.Float64Data{1, -2}, stats.Float64Data{4, 3}, math.MaxFloat64, 5},
		{stats.Float64Data{0, 0}, stats.Float64Data{4, 3}, 1075, 4},
		{stats.Float64Data{0, 0}, stats.Float64Data{0.3, 0.50001}, 2000, 0.50001},
		// The largest power was subnormal, so it kept only a few bits
		{stats.Float64Data{0, 0}, stats.Float64Data{0.3, 0.50001}, 1070, 0.50001},
		{stats.Float64Data{0, 0}, stats.Float64Data{0.3, 0.50001}, 1075, 0.50001},
		{stats.Float64Data{1e-300, 2e-300}, stats.Float64Data{0, 0}, 1.05, 2.9108021627634008e-300},
		{stats.Float64Data{1e-300, -3e-300}, stats.Float64Data{2e-300, 0}, 1.05, 3.895349597984539e-300},
	} {
		got, err := stats.MinkowskiDistance(test.x, test.y, test.lambda)
		if err != nil || !close(got, test.want) {
			t.Errorf("MinkowskiDistance(%v, %v, %g) = (%v, %v), want %v", test.x, test.y, test.lambda, got, err, test.want)
		}
	}
}

func TestMinkowskiDistanceLargeOrderExtremes(t *testing.T) {
	m := math.MaxFloat64
	if d, err := stats.MinkowskiDistance(stats.Float64Data{1, 2}, stats.Float64Data{1, 2}, 1e4); err != nil || d != 0 {
		t.Errorf("MinkowskiDistance of equal points = (%v, %v), want 0", d, err)
	}
	for _, test := range []struct{ x, y stats.Float64Data }{
		{stats.Float64Data{math.Inf(1), 2}, stats.Float64Data{1, 2}},
		// The largest difference is 2*MaxFloat64, which overflows
		{stats.Float64Data{m, 1}, stats.Float64Data{-m, 2}},
	} {
		if d, err := stats.MinkowskiDistance(test.x, test.y, 1e300); err != stats.ErrInfValue || !math.IsNaN(d) {
			t.Errorf("MinkowskiDistance(%v, %v, 1e300) = (%v, %v), want (NaN, ErrInfValue)", test.x, test.y, d, err)
		}
	}
	if d, err := stats.MinkowskiDistance(stats.Float64Data{math.NaN(), 2}, stats.Float64Data{1, 2}, 1e4); err != nil || !math.IsNaN(d) {
		t.Errorf("MinkowskiDistance with NaN = (%v, %v), want (NaN, nil)", d, err)
	}
}

func TestMinkowskiDistanceConvergesToChebyshev(t *testing.T) {
	// The distance never grows with lambda, never drops below the Chebyshev
	// distance, and reaches it for huge lambda.
	for _, s := range []float64{1, 1e-300, 1e300} {
		x := stats.Float64Data{1 * s, -2 * s, 0.5 * s, 3 * s}
		y := stats.Float64Data{4 * s, 3 * s, -0.25 * s, 1 * s}
		chebyshev, _ := stats.ChebyshevDistance(x, y)
		prev := math.Inf(1)
		for lambda := 1.0; lambda <= math.MaxFloat64; lambda *= 1.5 {
			got, err := stats.MinkowskiDistance(x, y, lambda)
			if err != nil || got > prev*(1+1e-15) || got < chebyshev*(1-1e-15) {
				t.Fatalf("scale %g: MinkowskiDistance(lambda=%g) = (%v, %v), previous %v, Chebyshev %v", s, lambda, got, err, prev, chebyshev)
			}
			prev = got
		}
		if prev != chebyshev {
			t.Errorf("scale %g: MinkowskiDistance(lambda near MaxFloat64) = %v, want Chebyshev %v", s, prev, chebyshev)
		}
	}
}

func BenchmarkMinkowskiDistance(b *testing.B) {
	for _, c := range []struct {
		lambda, scale float64
	}{
		{1, 1}, {2, 1}, {3, 1}, {10, 1}, {3, 1e200}, {3, 1e-200}, {1e4, 1},
	} {
		for _, n := range []int{10, 1000} {
			x, y := euclideanTestData("sincos", n, c.scale)
			b.Run(fmt.Sprintf("lambda=%g/scale=%g/n=%d", c.lambda, c.scale, n), func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					benchmarkSink, _ = stats.MinkowskiDistance(x, y, c.lambda)
				}
			})
		}
	}
}

func TestMinkowskiDistanceZeroOrder(t *testing.T) {
	// 1/lambda is infinite, so every length returns ErrInfValue. A single
	// coordinate used to return 1 whatever the points, even equal ones.
	for _, test := range []struct{ x, y stats.Float64Data }{
		{stats.Float64Data{5}, stats.Float64Data{2}},
		{stats.Float64Data{2}, stats.Float64Data{2}},
		{stats.Float64Data{1, 2}, stats.Float64Data{1, 2}},
		{stats.Float64Data{1, 2}, stats.Float64Data{3, 2}},
	} {
		if d, err := stats.MinkowskiDistance(test.x, test.y, 0); err != stats.ErrInfValue || !math.IsNaN(d) {
			t.Errorf("MinkowskiDistance(%v, %v, 0) = (%v, %v), want (NaN, ErrInfValue)", test.x, test.y, d, err)
		}
	}
}
