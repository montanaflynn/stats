package stats_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/montanaflynn/stats"
)

func assertRegressionY(
	t *testing.T,
	regression func(stats.Series) (stats.Series, error),
	data stats.Series,
	expected []float64,
	tolerance float64,
) {
	t.Helper()
	result, err := regression(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != len(expected) {
		t.Fatalf("got %d results, expected %d", len(result), len(expected))
	}
	for i, coordinate := range result {
		if math.IsNaN(coordinate.Y) || math.IsInf(coordinate.Y, 0) || math.Abs(coordinate.Y-expected[i]) > tolerance {
			t.Errorf("result[%d].Y = %v, expected %v", i, coordinate.Y, expected[i])
		}
	}
}

// assertRegressionYRelative is assertRegressionY with a tolerance relative
// to each expected value, for fits whose values span many magnitudes.
func assertRegressionYRelative(
	t *testing.T,
	regression func(stats.Series) (stats.Series, error),
	data stats.Series,
	expected []float64,
	tolerance float64,
) {
	t.Helper()
	result, err := regression(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != len(expected) {
		t.Fatalf("got %d results, expected %d", len(result), len(expected))
	}
	for i, coordinate := range result {
		if math.IsNaN(coordinate.Y) || math.IsInf(coordinate.Y, 0) || math.Abs(coordinate.Y-expected[i]) > tolerance*math.Abs(expected[i]) {
			t.Errorf("result[%d].Y = %v, expected %v", i, coordinate.Y, expected[i])
		}
	}
}

func ExampleLinearRegression() {
	data := []stats.Coordinate{
		{1, 2.3},
		{2, 3.3},
		{3, 3.7},
	}

	r, _ := stats.LinearRegression(data)
	fmt.Println(r)
	// Output: [{1 2.4} {2 3.1} {3 3.8000000000000003}]
}

func ExampleExponentialRegression() {
	data := []stats.Coordinate{
		{1, 2.3},
		{2, 3.3},
		{3, 3.7},
		{4, 4.3},
		{5, 5.3},
	}

	r, _ := stats.ExponentialRegression(data)
	for _, c := range r {
		// The last digits depend on the CPU's floating point instructions
		fmt.Printf("%v %.4f\n", c.X, c.Y)
	}
	// Output:
	// 1 2.5150
	// 2 3.0321
	// 3 3.6555
	// 4 4.4070
	// 5 5.3130
}

func ExampleLogarithmicRegression() {
	data := []stats.Coordinate{
		{1, 2.3},
		{2, 3.3},
		{3, 3.7},
		{4, 4.3},
		{5, 5.3},
	}

	r, _ := stats.LogarithmicRegression(data)
	for _, c := range r {
		// The last digits depend on the CPU's floating point instructions
		fmt.Printf("%v %.4f\n", c.X, c.Y)
	}
	// Output:
	// 1 2.1521
	// 2 3.3306
	// 3 4.0199
	// 4 4.5090
	// 5 4.8884
}

func TestLinearRegression(t *testing.T) {
	data := []stats.Coordinate{
		{1, 2.3},
		{2, 3.3},
		{3, 3.7},
		{4, 4.3},
		{5, 5.3},
	}

	r, _ := stats.LinearRegression(data)
	a := 2.3800000000000026
	if !close(r[0].Y, a) {
		t.Errorf("%v != %v", r[0].Y, a)
	}
	a = 3.08
	if r[1].Y != a {
		t.Errorf("%v != %v", r[1].Y, a)
	}
	a = 3.7800000000000002
	if r[2].Y != a {
		t.Errorf("%v != %v", r[2].Y, a)
	}
	a = 4.479999999999999
	if !veryclose(r[3].Y, a) {
		t.Errorf("%v != %v", r[3].Y, a)
	}
	a = 5.179999999999998
	if !veryclose(r[4].Y, a) {
		t.Errorf("%v != %v", r[4].Y, a)
	}

	_, err := stats.LinearRegression([]stats.Coordinate{})
	if err == nil {
		t.Errorf("Empty slice should have returned an error")
	}
}

func TestLinearRegressionWithLargeXOffset(t *testing.T) {
	data := stats.Series{{1e9, 1}, {1e9 + 1, 2}, {1e9 + 2, 3}}
	assertRegressionY(t, stats.LinearRegression, data, []float64{1, 2, 3}, 1e-12)
}

func TestLinearRegressionWithExtremeValues(t *testing.T) {
	// The points lie on a line even when the variance or slope cannot
	// be represented in the original units.
	for _, tc := range []struct {
		name string
		x, y float64
	}{
		{"overflowing variance", 0x1p520, 1},
		{"overflowing slope", math.SmallestNonzeroFloat64, 0x1p1023},
		{"underflowing slope", 0x1p1023, math.SmallestNonzeroFloat64},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := stats.Series{{tc.x, tc.y}, {0, 0}, {-tc.x, -tc.y}}
			assertRegressionY(t, stats.LinearRegression, data, []float64{tc.y, 0, -tc.y}, 0)
		})
	}
}

func TestLinearRegressionWithAdjacentLargeX(t *testing.T) {
	// The sum overflows, and scaling alone still rounds the midpoint
	// of two adjacent floats to one of the endpoints.
	x := math.Nextafter(math.MaxFloat64, 0)
	data := stats.Series{{x, 0}, {math.MaxFloat64, 3}, {x, 2}, {math.MaxFloat64, 5}}
	assertRegressionY(t, stats.LinearRegression, data, []float64{1, 4, 1, 4}, 0)
}

func TestLinearRegressionWithExtremeEndpoints(t *testing.T) {
	// With two points, rounding the slope before evaluating the fit can
	// take a fitted value just beyond MaxFloat64.
	data := stats.Series{{-1e160, -math.MaxFloat64}, {1e160, math.MaxFloat64}}
	assertRegressionY(t, stats.LinearRegression, data, []float64{-math.MaxFloat64, math.MaxFloat64}, 0)
}

func TestLinearRegressionKeepsSmallResidual(t *testing.T) {
	// Scaling all Y values down to unit magnitude would erase the last one.
	data := stats.Series{{-1, 1e100}, {1, -1e100}, {0, 3e-240}}
	assertRegressionYRelative(t, stats.LinearRegression, data, []float64{1e100, -1e100, 1e-240}, 1e-14)
}

func TestLinearRegressionKeepsFlatResidual(t *testing.T) {
	// The covariance is exactly zero, but the mean is not.
	data := stats.Series{{-1, 1e100}, {1, 1e100}, {0, -2e100}, {0, 4e-240}}
	assertRegressionYRelative(t, stats.LinearRegression, data, []float64{1e-240, 1e-240, 1e-240, 1e-240}, 1e-14)
}

func TestLinearRegressionWithLargeSpread(t *testing.T) {
	// These points lie on y = x. Subtracting the first X from every X
	// before taking the mean would lose the small coordinate.
	data := stats.Series{{-1e180, -1e180}, {1e180, 1e180}, {3, 3}}
	assertRegressionYRelative(t, stats.LinearRegression, data, []float64{-1e180, 1e180, 3}, 1e-14)
}

func TestExponentialRegression(t *testing.T) {
	data := []stats.Coordinate{
		{1, 2.3},
		{2, 3.3},
		{3, 3.7},
		{4, 4.3},
		{5, 5.3},
	}

	r, _ := stats.ExponentialRegression(data)
	a, _ := stats.Round(r[0].Y, 3)
	if a != 2.515 {
		t.Errorf("%v != %v", r[0].Y, 2.515)
	}
	a, _ = stats.Round(r[1].Y, 3)
	if a != 3.032 {
		t.Errorf("%v != %v", r[1].Y, 3.032)
	}
	a, _ = stats.Round(r[2].Y, 3)
	if a != 3.655 {
		t.Errorf("%v != %v", r[2].Y, 3.655)
	}
	a, _ = stats.Round(r[3].Y, 3)
	if a != 4.407 {
		t.Errorf("%v != %v", r[3].Y, 4.407)
	}
	a, _ = stats.Round(r[4].Y, 3)
	if a != 5.313 {
		t.Errorf("%v != %v", r[4].Y, 5.313)
	}

	_, err := stats.ExponentialRegression([]stats.Coordinate{})
	if err == nil {
		t.Errorf("Empty slice should have returned an error")
	}
}

func TestExponentialRegressionWithLargeXOffset(t *testing.T) {
	data := stats.Series{{1e9, 1}, {1e9 + 1, 2}, {1e9 + 2, 4}}
	assertRegressionY(t, stats.ExponentialRegression, data, []float64{1, 2, 4}, 1e-12)
}

func TestExponentialRegressionYCoordErr(t *testing.T) {
	c := []stats.Coordinate{{1, -5}, {4, 25}, {6, 5}}
	_, err := stats.ExponentialRegression(c)
	if err != stats.YCoordErr {
		t.Error(err)
	}
}

func TestLogarithmicRegression(t *testing.T) {
	data := []stats.Coordinate{
		{1, 2.3},
		{2, 3.3},
		{3, 3.7},
		{4, 4.3},
		{5, 5.3},
	}

	r, _ := stats.LogarithmicRegression(data)
	a := 2.1520822363811702
	if !close(r[0].Y, a) {
		t.Errorf("%v != %v", r[0].Y, a)
	}
	a = 3.33055592224922
	if !veryclose(r[1].Y, a) {
		t.Errorf("%v != %v", r[1].Y, a)
	}
	a = 4.019918836568674
	if !veryclose(r[2].Y, a) {
		t.Errorf("%v != %v", r[2].Y, a)
	}
	a = 4.509029608117273
	if !veryclose(r[3].Y, a) {
		t.Errorf("%v != %v", r[3].Y, a)
	}
	a = 4.888413396683665
	if !veryclose(r[4].Y, a) {
		t.Errorf("%v != %v", r[4].Y, a)
	}

	_, err := stats.LogarithmicRegression([]stats.Coordinate{})
	if err == nil {
		t.Errorf("Empty slice should have returned an error")
	}
}

func TestLogarithmicRegressionWithLargeLogOffset(t *testing.T) {
	data := stats.Series{
		{math.Exp(700), 1},
		{math.Exp(700.000001), 2},
		{math.Exp(700.000002), 3},
	}
	assertRegressionY(t, stats.LogarithmicRegression, data, []float64{1, 2, 3}, 1e-7)
}

func TestRegressionsRejectInvalidDomains(t *testing.T) {
	type regression func(stats.Series) (stats.Series, error)
	tests := []struct {
		name       string
		regression regression
		data       stats.Series
		expected   error
	}{
		{"linear single point", stats.LinearRegression, stats.Series{{2, 7}}, stats.ErrBounds},
		{"linear constant x", stats.LinearRegression, stats.Series{{2, 1}, {2, 3}, {2, 5}}, stats.ErrBounds},
		{"linear rounded mean x", stats.LinearRegression, stats.Series{{0.1, 1}, {0.1, 2}, {0.1, 4}}, stats.ErrBounds},
		{"exponential zero y issue 31", stats.ExponentialRegression, stats.Series{{1, 0}, {2, 3.3}}, stats.ErrYCoord},
		{"exponential single point", stats.ExponentialRegression, stats.Series{{2, 7}}, stats.ErrBounds},
		{"exponential constant x", stats.ExponentialRegression, stats.Series{{2, 1}, {2, 3}, {2, 5}}, stats.ErrBounds},
		{"logarithmic zero x", stats.LogarithmicRegression, stats.Series{{0, 1}, {2, 3.3}}, stats.ErrBounds},
		{"logarithmic negative x", stats.LogarithmicRegression, stats.Series{{-1, 1}, {2, 3.3}}, stats.ErrBounds},
		{"logarithmic later zero x", stats.LogarithmicRegression, stats.Series{{1, 1}, {0, 3.3}}, stats.ErrBounds},
		{"logarithmic single point", stats.LogarithmicRegression, stats.Series{{2, 7}}, stats.ErrBounds},
		{"logarithmic constant x", stats.LogarithmicRegression, stats.Series{{2, 1}, {2, 3}, {2, 5}}, stats.ErrBounds},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			regressions, err := test.regression(test.data)
			if err != test.expected {
				t.Fatalf("expected %v, got %v", test.expected, err)
			}
			if regressions != nil {
				t.Fatalf("expected no regressions, got %v", regressions)
			}
		})
	}
}

// Expected fits for subnormal inputs come from mpmath at 50 digits.
// amd64's math.Log returned about -709.09 for every subnormal, which
// flattened the exponential fit to 1.1125e-308 at every point.
func TestRegressionsWithSubnormalValues(t *testing.T) {
	t.Run("exponential subnormal y", func(t *testing.T) {
		data := stats.Series{{1, 5e-324}, {2, 1e-320}, {3, 1e-317}}
		// Subnormals are spaced 5e-324 apart, so allow two steps.
		assertRegressionY(t, stats.ExponentialRegression, data,
			[]float64{9.9858749555654816e-324, 9.9929378717825658e-321, 1.0000005783534414e-317}, 1e-323)
	})
	t.Run("exponential subnormal and normal y", func(t *testing.T) {
		data := stats.Series{{1, 1e-310}, {2, 1e-300}, {3, 1e-290}}
		assertRegressionYRelative(t, stats.ExponentialRegression, data,
			[]float64{1e-310, 1e-300, 1e-290}, 1e-12)
	})
	t.Run("logarithmic subnormal x", func(t *testing.T) {
		data := stats.Series{{5e-324, 1}, {1e-320, 2}, {1e-317, 3}}
		assertRegressionY(t, stats.LogarithmicRegression, data,
			[]float64{0.98461260808640305, 2.0323453496296614, 2.9830420422839356}, 1e-12)
	})
	t.Run("logarithmic subnormal and normal x", func(t *testing.T) {
		data := stats.Series{{1e-310, 1}, {1e-300, 2}, {1, 3}}
		assertRegressionY(t, stats.LogarithmicRegression, data,
			[]float64{1.4672395273899033, 1.5171858216970999, 3.0155746509129968}, 1e-12)
	})
	t.Run("logarithmic normal x before subnormal x", func(t *testing.T) {
		data := stats.Series{{1, 3}, {1e-300, 2}, {1e-310, 1}}
		assertRegressionY(t, stats.LogarithmicRegression, data,
			[]float64{3.0155746509129968, 1.5171858216970999, 1.4672395273899033}, 1e-12)
	})
}

// Expected fits for huge and tiny Y values come from mpmath at 50 digits.
// For huge Y the weighted sums used to overflow, which returned NaN with a
// nil error. For tiny Y the products in them went subnormal and lost
// precision, which moved the fit by several percent.
func TestExponentialRegressionWithExtremeValues(t *testing.T) {
	for _, tt := range []struct {
		name     string
		data     stats.Series
		expected []float64
	}{
		{"near MaxFloat64", stats.Series{{1, 1e308}, {2, 1.3e308}, {3, 1.7e308}},
			[]float64{9.9873616440578127e+307, 1.3025317318761563e+308, 1.6987358353581997e+308}},
		{"near MaxFloat64 with large X offset", stats.Series{{1e9, 1e308}, {1e9 + 1, 1.3e308}, {1e9 + 2, 1.7e308}},
			[]float64{9.9873616440578127e+307, 1.3025317318761563e+308, 1.6987358353581997e+308}},
		{"Y times log Y overflows", stats.Series{{1, 1e306}, {2, 2e306}, {3, 3e306}},
			[]float64{1.090138357569351e+306, 1.8346295092848034e+306, 3.0875580268942819e+306}},
		{"near MaxFloat64 in reverse order", stats.Series{{3, 1.7e308}, {2, 1.3e308}, {1, 1e308}},
			[]float64{1.6987358353581997e+308, 1.3025317318761563e+308, 9.9873616440578127e+307}},
		{"large Y that does not overflow", stats.Series{{0, 5e288}, {0.25, 6e288}, {0.5, 7e288}},
			[]float64{5.0279831285812864e+288, 5.9444485342444268e+288, 7.0279608090593132e+288}},
		{"all MaxFloat64", stats.Series{{1, math.MaxFloat64}, {2, math.MaxFloat64}, {3, math.MaxFloat64}},
			[]float64{math.MaxFloat64, math.MaxFloat64, math.MaxFloat64}},
		{"huge Y and wide X range", stats.Series{{0, 1e300}, {1e10, 2e300}, {2e10, 3e300}},
			[]float64{1.090138357569351e+300, 1.8346295092848034e+300, 3.0875580268942819e+300}},
		{"tiny Y", stats.Series{{1, 1e-300}, {2, 2e-300}, {3, 4e-300}},
			[]float64{1e-300, 2e-300, 4e-300}},
		// numpy's polyfit agrees to 6 digits: 6.581646e-317, 6.077506789056451e-298.
		{"subnormal Y around a normal Y", stats.Series{{1, 2e-323}, {2, 2e-307}, {3, 5e-324}},
			[]float64{6.5815894093073104e-317, 1.9999999999999939e-307, 6.0775593116510769e-298}},
		// Two points: the fit is the line through both.
		{"huge and tiny Y over a wide X range", stats.Series{{0, 1e300}, {1e10, 1e-300}},
			[]float64{1e300, 1e-300}},
		{"huge and tiny Y over a huge X range", stats.Series{{0, 1e300}, {math.Ldexp(1, 500), 1e-11}},
			[]float64{1e300, 1e-11}},
		{"smallest subnormal and huge Y", stats.Series{{-1, 5e-324}, {2, 2.5e305}},
			[]float64{5e-324, 2.5e305}},
		{"subnormal and huge Y, decreasing X", stats.Series{{1, 1e-310}, {0, 2.5e305}},
			[]float64{1e-310, 2.5e305}},
		{"equal subnormal Y", stats.Series{{1e-300, 5e-324}, {-1, 5e-324}},
			[]float64{5e-324, 5e-324}},
		{"subnormal and tiny Y, small X range", stats.Series{{-0.0114, 4.83e-321}, {-0.00025, 5.36e-301}},
			[]float64{4.83e-321, 5.36e-301}},
		{"tiny X range", stats.Series{{0, 1}, {1e-160, 2}, {2e-160, 4}},
			[]float64{1, 2, 4}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertRegressionYRelative(t, stats.ExponentialRegression, tt.data, tt.expected, 1e-12)
		})
	}

	// The first point is far from the heavy ones. The unscaled sums give
	// 2.8e-12 on the same data scaled down by 2^-100, so that error is in the
	// method.
	assertRegressionYRelative(t, stats.ExponentialRegression,
		stats.Series{{0, 1e300}, {1e6, 1e308}, {1e6 + 1, 1.7e308}},
		[]float64{3.1023340400008476e+285, 1.3966360874123863e+308, 1.3967089397626465e+308}, 1e-11)
}

// Inputs that rescaling cannot fit keep the result the sums give without
// it: NaN for non-finite data or sums that overflow, and ErrBounds when the
// weights of the points that set the slope underflow.
func TestExponentialRegressionKeepsUnscaledResult(t *testing.T) {
	for _, tt := range []struct {
		name string
		data stats.Series
		err  error
	}{
		{"infinite Y", stats.Series{{1, 1}, {2, math.Inf(1)}, {3, 3}}, nil},
		// The weight ratio, 2^-2098, is not representable.
		{"smallest and largest Y", stats.Series{{1, 5e-324}, {2, math.MaxFloat64}}, nil},
		{"X range too wide to rescale", stats.Series{{0, 1e300}, {1e200, 2e300}, {2e200, 3e300}}, nil},
		{"X range above MaxFloat64", stats.Series{{-math.MaxFloat64, 1e308}, {math.MaxFloat64, 1e308}}, nil},
		// The weighted mean of X overflows, so the variance is +Inf while the
		// covariance stays finite, which would give a flat fit.
		{"weighted mean of X above MaxFloat64", stats.Series{{0, 3}, {1.7e308, 3}, {math.MaxFloat64, 2}}, nil},
		{"slope set by weights that underflow",
			stats.Series{{6.413672114850572e-06, 5e-324}, {-7.163923403595435e-06, 5e-324}, {0.00014731901405516196, 1.3468781659056388e+291}},
			stats.ErrBounds},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, err := stats.ExponentialRegression(tt.data)
			if err != tt.err {
				t.Fatalf("err = %v, expected %v", err, tt.err)
			}
			for i, c := range r {
				if !math.IsNaN(c.Y) {
					t.Errorf("result[%d].Y = %v, expected NaN", i, c.Y)
				}
			}
		})
	}
}

// When the fitted value itself is above MaxFloat64 it overflows to +Inf,
// as math.Exp and numpy's exp do. mpmath: 1.1658907810535174e308,
// 1.5079084186777884e308, 1.9502579796237155e308.
func TestExponentialRegressionFitAboveMaxFloat64(t *testing.T) {
	r, err := stats.ExponentialRegression(stats.Series{{1, 1e308}, {2, 1.79e308}, {3, 1.79e308}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i, want := range []float64{1.1658907810535174e308, 1.5079084186777884e308} {
		if math.Abs(r[i].Y-want) > 1e-12*want {
			t.Errorf("result[%d].Y = %v, expected %v", i, r[i].Y, want)
		}
	}
	if !math.IsInf(r[2].Y, 1) {
		t.Errorf("result[2].Y = %v, expected +Inf", r[2].Y)
	}
}

func BenchmarkExponentialRegression(b *testing.B) {
	benchmarkRegression(b, stats.ExponentialRegression)
}

func BenchmarkLogarithmicRegression(b *testing.B) {
	benchmarkRegression(b, stats.LogarithmicRegression)
}

func benchmarkRegression(b *testing.B, regression func(stats.Series) (stats.Series, error)) {
	for _, bc := range []struct {
		name string
		n    int
	}{{"n=10", 10}, {"n=1000", 1000}} {
		s := make(stats.Series, bc.n)
		for i := range s {
			s[i] = stats.Coordinate{X: float64(i + 1), Y: math.Exp(float64(i)/100) + math.Sin(float64(i))/10}
		}
		b.Run(bc.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				r, _ := regression(s)
				benchmarkSink = r[len(r)-1].Y
			}
		})
	}
}
