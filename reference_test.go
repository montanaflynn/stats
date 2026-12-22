package stats

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The reference tests compare every exported function with expected values
// in testdata/reference, written by scripts/gen_reference.py from numpy,
// scipy, mpmath and exact rational arithmetic. Each row records which
// reference it used, and rows where this package differs from numpy or scipy
// on purpose record our documented behavior and the reason. To regenerate:
//
//	uv run --with numpy --with scipy --with mpmath python -I scripts/gen_reference.py
//
// go test -v -run TestReference logs the largest error that passed for each
// function, to help set its tolerance.

// refTolerance is how far a result may be from the reference. A value passes
// if it is within ulps units in the last place, or within rel relative error,
// or within abs absolute error.
type refTolerance struct {
	ulps uint64
	rel  float64
	abs  float64

	// worst records the largest error that passed, for the -v summary.
	worst *refWorst
}

type refWorst struct {
	ulps         uint64
	rel          float64
	row, ulpsRow string
	relRow       string
}

// refDefaultTolerance applies to functions not listed in refTolerances.
// Functions that only select, compare or copy values must match exactly.
var refDefaultTolerance = refTolerance{}

var refTolerances = map[string]refTolerance{
	// Sums round once per element, so the error grows with n; rel 2e-14
	// allows for the 200-value rows.
	"Sum":               {ulps: 4, rel: 2e-14},
	"Mean":              {ulps: 4, rel: 2e-14},
	"CumulativeSum":     {ulps: 4, rel: 2e-14},
	"CumulativeProduct": {ulps: 4},
	"Product":           {ulps: 4},
	"MovingAverage":     {ulps: 8, rel: 2e-14},
	"MovingSum":         {ulps: 8, rel: 2e-14},
	"Median":            {ulps: 1},
	"MovingMedian":      {ulps: 1},
	"Diff":              {ulps: 1},
	"PercentChange":     {ulps: 2},
	"Range":             {ulps: 1},
	"Rescale":           {ulps: 4},
	"Percentile":        {ulps: 2},
	"PercentileOfScore": {ulps: 2},
	"TrimmedMean":       {ulps: 4},
	"WeightedMean":      {ulps: 8},
	"Interp":            {ulps: 4},
	"EWMA":              {ulps: 8},
	// exp(mean(log(x))) amplifies the rounding of the logs, up to
	// |log x| <= 745, by the exponential.
	"GeometricMean": {ulps: 8, rel: 1e-13},
	"HarmonicMean":  {ulps: 8},
	"RMS":           {ulps: 4},
	"Entropy":       {ulps: 16},
	"Sigmoid":       {ulps: 4},
	// exp(x - max) amplifies the rounding of x - max by up to |x - max|.
	"SoftMax": {ulps: 8, rel: 1e-13},
	// A z-score near zero comes from cancellation in x - mean.
	"ZScore":                 {ulps: 16, abs: 1e-14},
	"CoefficientOfVariation": {ulps: 16},
	"SEM":                    {ulps: 8},
	// An edge is min + i*width; an edge near zero, or in the subnormal
	// range, keeps the absolute error of the largest edge.
	"Histogram":              {ulps: 2, rel: 1e-13, abs: 1e-322},
	"Quartile":               {ulps: 1},
	"InterQuartileRange":     {ulps: 2},
	"Midhinge":               {ulps: 2},
	"Trimean":                {ulps: 2},
	"Describe":               {ulps: 8},
	"DescribePercentileFunc": {ulps: 8},

	// Variance and its relatives use a two-pass algorithm; cancellation in
	// the deviations costs a few ulps more.
	"PopulationVariance":                {ulps: 16},
	"SampleVariance":                    {ulps: 16},
	"StandardDeviationPopulation":       {ulps: 16},
	"StandardDeviationSample":           {ulps: 16},
	"MovingStdDev":                      {ulps: 32},
	"MedianAbsoluteDeviationPopulation": {ulps: 8},
	"Covariance":                        {ulps: 16},
	"CovariancePopulation":              {ulps: 16},
	// Third and fourth moments of nearly symmetric data cancel, so a small
	// skewness has a larger relative error.
	"PopulationSkewness": {rel: 1e-13, abs: 1e-14},
	"SampleSkewness":     {rel: 1e-13, abs: 1e-14},
	"PopulationKurtosis": {rel: 1e-13, abs: 1e-14},
	"SampleKurtosis":     {rel: 1e-13, abs: 1e-14},
	"Correlation":        {rel: 1e-13, abs: 1e-15},
	"Spearman":           {rel: 1e-13, abs: 1e-15},
	"KendallTau":         {rel: 1e-13, abs: 1e-15},
	"AutoCorrelation":    {rel: 1e-13, abs: 1e-15},
	"NormFit":            {ulps: 16},

	"EuclideanDistance": {ulps: 4},
	"ManhattanDistance": {ulps: 4},
	"MinkowskiDistance": {rel: 1e-13},

	// Regressions solve least squares in float64 and evaluate the fit.
	"LinearRegression":      {rel: 1e-12, abs: 1e-300},
	"ExponentialRegression": {rel: 1e-12, abs: 1e-300},
	"LogarithmicRegression": {rel: 1e-12, abs: 1e-300},

	// Hypothesis tests: the p-values come from a continued fraction that
	// stops at a relative change of 1e-10.
	"TTest": {rel: 1e-9},
	"tSf":   {rel: 1e-9},
	"ZTest": {rel: 1e-13},

	// Normal distribution functions use math.Erfc, math.Exp and math.Log.
	// Rows in the tails carry a larger rel for the conditioning.
	"NormPdf":      {rel: 1e-14},
	"NormLogPdf":   {rel: 1e-14},
	"NormCdf":      {rel: 1e-14},
	"NormLogCdf":   {rel: 1e-14},
	"NormSf":       {rel: 1e-14},
	"NormLogSf":    {rel: 1e-14},
	"NormPpf":      {rel: 1e-14},
	"NormIsf":      {rel: 1e-14},
	"NormInterval": {rel: 1e-14},
	"NormEntropy":  {rel: 1e-14},
	"NormMoment":   {rel: 1e-14},
	"NormVar":      {ulps: 1},
	"NormStats":    {ulps: 1},

	"ProbGeom": {rel: 1e-13},
	"VarGeom":  {ulps: 2},
	"ExpGeom":  {ulps: 1},
}

// refKnownFailures lists rows that fail because of open bugs. They are
// skipped, and fail the test once they pass so the list stays current. The
// key is "Function/row"; arch limits the entry to one GOARCH.
var refKnownFailures = map[string]struct {
	arch string
	why  string
}{
	// Overflow: finite data whose result fits in a float64, or whose
	// result is ±Inf, gives NaN or the wrong infinity because an
	// intermediate value overflows.
	"Covariance/near_max":                   {why: "running mean of products computes Inf - Inf = NaN; the covariance is +Inf"},
	"Covariance/near_max_signs":             {why: "running mean of products computes Inf - Inf = NaN; the covariance is -Inf"},
	"CovariancePopulation/near_max":         {why: "products of deviations overflow to -Inf and +Inf; the covariance is +Inf (arm64 gives -Inf, amd64 NaN)"},
	"ZScore/near_max_signs":                 {why: "x - mean overflows to -Inf; the z-score is -1.07"},
	"PercentChange/near_max_signs":          {why: "x[i] - x[i-1] overflows to -Inf; the change is about -2.05"},
	"NormFit/near_max_signs":                {why: "math.Pow(x-mean, 2) overflows; the standard deviation is 1.55e308"},
	"NormPdf/x1e+308_loc0_scale1e+308":      {why: "(x-loc)^2 and scale^2 overflow to Inf/Inf = NaN; the density is 2.42e-309"},
	"NormEntropy/loc0_scale1e+308":          {why: "scale*sqrt(2*pi*e) overflows; the entropy is 710.6 (quality plan section 6)"},
	"NormMoment/n3_loc0_scale1e+200":        {why: "variance overflows to Inf and Inf*0 gives NaN for odd moments, which are 0"},
	"NormMoment/n5_loc0_scale1e+200":        {why: "variance overflows to Inf and Inf*0 gives NaN for odd moments, which are 0"},
	"NormMoment/n15_loc0_scale1e+200":       {why: "variance overflows to Inf and Inf*0 gives NaN for odd moments, which are 0"},
	"LinearRegression/near_max_y":           {why: "sumY overflows, so every fitted value is NaN (quality plan section 6)"},
	"LinearRegression/near_max_x":           {why: "sumX overflows, so every fitted value is NaN (quality plan section 6)"},
	"ExponentialRegression/near_max_x":      {why: "X near MaxFloat64 overflows the weighted sums, so every fitted value is NaN"},
	"LogarithmicRegression/near_max_y":      {why: "sumY overflows, so every fitted value is NaN"},
	"Round/1e+10_300":                       {why: "x*10^places overflows to +Inf; rounding to 300 places leaves 1e10 unchanged"},
	"Round/123.456_400":                     {why: "10^400 is +Inf and Inf/Inf gives NaN; rounding to 400 places leaves x unchanged"},
	"Round/123.456_-400":                    {why: "10^-400 is 0 and 0/0 gives NaN; rounding to -400 places gives 0"},
	"Histogram/pos_inf_b1":                  {why: "edges[0] = 2*(min/2 + Inf*0) is NaN; it should be the minimum (numpy raises)"},
	"Histogram/pos_inf_b3":                  {why: "edges[0] = 2*(min/2 + Inf*0) is NaN; it should be the minimum (numpy raises)"},
	"Histogram/pos_inf_b4":                  {why: "edges[0] = 2*(min/2 + Inf*0) is NaN; it should be the minimum (numpy raises)"},
	"Histogram/pos_inf_b10":                 {why: "edges[0] = 2*(min/2 + Inf*0) is NaN; it should be the minimum (numpy raises)"},
	"NormPdf/x1e-310_loc0_scale1e-310":      {why: "scale^2 underflows to 0, giving 0/0 = NaN; the density overflows to +Inf"},
	"NormPdf/x3e-310_loc1e-310_scale1e-310": {why: "scale^2 underflows to 0, giving 0/0 = NaN; the density overflows to +Inf"},
	"NormPdf/x0_loc0_scale9.99989e-321":     {why: "scale^2 underflows to 0, giving 0/0 = NaN; the density overflows to +Inf"},

	// Subnormal data: these compute the mean, or sums of squares, before
	// scaling the data up, so the subnormal rounding of those
	// intermediates costs up to 4 digits, or makes a nonzero variance 0.
	"PopulationSkewness/subnormal":           {why: "mean rounded to the subnormal grid before scaling; 4e-4 relative error"},
	"PopulationSkewness/subnormal_signs":     {why: "mean rounded to the subnormal grid before scaling; 2e-4 relative error"},
	"SampleSkewness/subnormal":               {why: "mean rounded to the subnormal grid before scaling; 4e-4 relative error"},
	"SampleSkewness/subnormal_signs":         {why: "mean rounded to the subnormal grid before scaling; 2e-4 relative error"},
	"PopulationKurtosis/subnormal":           {why: "mean rounded to the subnormal grid before scaling; 1e-3 relative error"},
	"PopulationKurtosis/subnormal_signs":     {why: "mean rounded to the subnormal grid before scaling; 5e-4 relative error"},
	"SampleKurtosis/subnormal":               {why: "mean rounded to the subnormal grid before scaling; 1e-3 relative error"},
	"SampleKurtosis/subnormal_signs":         {why: "mean rounded to the subnormal grid before scaling; 6e-4 relative error"},
	"CoefficientOfVariation/subnormal":       {why: "divides by the mean rounded to the subnormal grid; 3e-4 relative error"},
	"CoefficientOfVariation/subnormal_signs": {why: "divides by the mean rounded to the subnormal grid; 3e-5 relative error"},
	"ZScore/subnormal":                       {why: "mean rounded to the subnormal grid before x - mean; 3e-4 relative error"},
	"ZScore/subnormal_signs":                 {why: "mean rounded to the subnormal grid before x - mean; 1e-4 relative error"},
	"TTest/one_sample_subnormal":             {why: "mean rounded to the subnormal grid; t is 1.444, not 1.384, and p 0.244, not 0.260"},
	"TTest/two_sample_subnormal":             {why: "pooled sum of squares underflows to 0, so distinct means return ErrBounds"},
	"NormFit/subnormal":                      {why: "squared deviations underflow, so the standard deviation is 0, not 1.7e-320"},
	"LinearRegression/subnormal_x":           {why: "the variance of X underflows to 0, so distinct X return ErrBounds"},
	"ExponentialRegression/subnormal_x":      {why: "the weighted variance of X underflows to 0, so distinct X return ErrBounds"},
	"Entropy/one_and_tiny":                   {why: "scaling by a power of two drops the subnormal; scipy gives 3.676e-321 (quality plan section 6)"},
	"NormSf/x1e-310_loc0_scale1e-310":        {why: "scale*Sqrt2 rounds in the subnormal range; 1.3e-14 relative error"},
	"NormSf/x3e-310_loc1e-310_scale1e-310":   {why: "scale*Sqrt2 rounds in the subnormal range; 4e-14 relative error"},

	// NaN handling that differs from the package convention that a NaN
	// propagates.
	"TrimmedMean/nan_p0.25": {why: "the sort puts NaN first and the trim drops it, giving 1.5; Mean and scipy give NaN"},
	"TrimmedMean/nan_p0.49": {why: "the sort puts NaN first and the trim drops it, giving 1.5; Mean and scipy give NaN"},
	"Winsorize/nan_p0.25":   {why: "the sort puts NaN first, so NaN counts as the smallest value; scipy counts it as the largest. Needs a convention"},
	"Winsorize/nan_p0.49":   {why: "the sort puts NaN first, so NaN counts as the smallest value; scipy counts it as the largest. Needs a convention"},

	// The percent is the decimal written, as documented since #189 and
	// #191, but weights of 0.1 add up with more rounding than the 4-ulp
	// tolerance #189 allows, a limit accepted there.
	"PercentileWeighted/one_to_250_p64.4_tenths": {why: "weights of 0.1 add up with rounding past the 4-ulp tolerance from #189, a known accepted limit"},

	// A negative scale is not rejected: the density is negative and the
	// distribution is mirrored. scipy returns NaN; these functions have
	// no error return, so NaN would be the fix.
	"NormPdf/x1_loc0_scale-1":    {why: "a negative scale gives a negative density, -0.242"},
	"NormCdf/x1_loc0_scale-1":    {why: "a negative scale mirrors the distribution, 0.159"},
	"NormLogCdf/x1_loc0_scale-1": {why: "a negative scale mirrors the distribution, -1.84"},
	"NormSf/x1_loc0_scale-1":     {why: "a negative scale mirrors the distribution, 0.841"},
	"NormLogSf/x1_loc0_scale-1":  {why: "a negative scale mirrors the distribution, -0.173"},
	"NormPpf/p0.3_loc0_scale-1":  {why: "a negative scale mirrors the distribution, 0.524"},
	"NormIsf/p0.3_loc0_scale-1":  {why: "a negative scale mirrors the distribution, -0.524"},

	// Precision of the algorithm, where the inputs determine the answer
	// to full precision.
	"NormInterval/a1e-10_loc0_scale1": {why: "(1-alpha)/2 cancels; 8e-8 relative error, the same as scipy.stats.norm.interval"},
	"tSf/t1_df1e+06":                  {arch: "arm64", why: "the continued fraction stops at a relative change of 1e-10; 1.6e-9 relative error"},
	"tSf/t0.5_df1e+10":                {why: "the continued fraction is inaccurate for huge df; 5e-6 relative error"},
	"tSf/t1_df1e+10":                  {why: "the continued fraction is inaccurate for huge df; 2e-5 relative error"},
	"tSf/t2_df1e+10":                  {why: "the continued fraction is inaccurate for huge df; 8e-6 relative error"},
	"tSf/t5_df1e+10":                  {why: "the continued fraction is inaccurate for huge df; 8e-6 relative error"},
	"tSf/t30_df1e+10":                 {why: "the continued fraction is inaccurate for huge df; 8e-6 relative error"},
}

type refFile struct {
	Functions []struct {
		Function string   `json:"function"`
		Aliases  []string `json:"aliases"`
		Rows     []refRow `json:"rows"`
	} `json:"functions"`
}

type refRow struct {
	Name string            `json:"name"`
	Args []json.RawMessage `json:"args"`
	Want json.RawMessage   `json:"want"`
	Err  string            `json:"err"`
	Ref  string            `json:"ref"`
	Abs  float64           `json:"abs"`
	Rel  float64           `json:"rel"`
	Note string            `json:"note"`
}

var refErrors = map[string]error{
	"ErrEmptyInput": ErrEmptyInput,
	"ErrNaN":        ErrNaN,
	"ErrNegative":   ErrNegative,
	"ErrZero":       ErrZero,
	"ErrBounds":     ErrBounds,
	"ErrSize":       ErrSize,
	"ErrInfValue":   ErrInfValue,
	"ErrYCoord":     ErrYCoord,
	"ErrTooFew":     ErrTooFew,
}

// refArgs decodes a row's arguments. Floats are JSON numbers or the strings
// "NaN", "+Inf" and "-Inf".
type refArgs []json.RawMessage

func refFloat(raw json.RawMessage) float64 {
	s := string(raw)
	if strings.HasPrefix(s, `"`) {
		if err := json.Unmarshal(raw, &s); err != nil {
			panic(err)
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		panic(fmt.Sprintf("bad float %s: %v", raw, err))
	}
	return f
}

func (a refArgs) float(i int) float64 { return refFloat(a[i]) }

func (a refArgs) floats(i int) Float64Data {
	if string(a[i]) == "null" {
		return nil
	}
	var raws []json.RawMessage
	if err := json.Unmarshal(a[i], &raws); err != nil {
		panic(err)
	}
	out := make(Float64Data, len(raws))
	for j, r := range raws {
		out[j] = refFloat(r)
	}
	return out
}

func (a refArgs) int(i int) int {
	n, err := strconv.Atoi(string(a[i]))
	if err != nil {
		panic(err)
	}
	return n
}

func (a refArgs) bool(i int) bool { return string(a[i]) == "true" }

func (a refArgs) str(i int) string {
	var s string
	if err := json.Unmarshal(a[i], &s); err != nil {
		panic(err)
	}
	return s
}

func (a refArgs) series(i int) Series {
	var raws [][2]json.RawMessage
	if err := json.Unmarshal(a[i], &raws); err != nil {
		panic(err)
	}
	s := make(Series, len(raws))
	for j, r := range raws {
		s[j] = Coordinate{refFloat(r[0]), refFloat(r[1])}
	}
	return s
}

type refFunc func(a refArgs) (interface{}, error)

func refF(f func(Float64Data) (float64, error)) refFunc {
	return func(a refArgs) (interface{}, error) { return f(a.floats(0)) }
}

func refFS(f func(Float64Data) ([]float64, error)) refFunc {
	return func(a refArgs) (interface{}, error) { return f(a.floats(0)) }
}

func refFF(f func(Float64Data, float64) (float64, error)) refFunc {
	return func(a refArgs) (interface{}, error) { return f(a.floats(0), a.float(1)) }
}

func refFFS(f func(Float64Data, float64) ([]float64, error)) refFunc {
	return func(a refArgs) (interface{}, error) { return f(a.floats(0), a.float(1)) }
}

func refFIS(f func(Float64Data, int) ([]float64, error)) refFunc {
	return func(a refArgs) (interface{}, error) { return f(a.floats(0), a.int(1)) }
}

func refFI(f func(Float64Data) (int, error)) refFunc {
	return func(a refArgs) (interface{}, error) { return f(a.floats(0)) }
}

func refF2(f func(Float64Data, Float64Data) (float64, error)) refFunc {
	return func(a refArgs) (interface{}, error) { return f(a.floats(0), a.floats(1)) }
}

func refSeries(f func(Series) (Series, error)) refFunc {
	return func(a refArgs) (interface{}, error) {
		s, err := f(a.series(0))
		x := make([]float64, len(s))
		y := make([]float64, len(s))
		for i, c := range s {
			x[i], y[i] = c.X, c.Y
		}
		return map[string]interface{}{"X": x, "Y": y}, err
	}
}

func refCoords(f func([]Coordinate) ([]Coordinate, error)) refFunc {
	return refSeries(func(s Series) (Series, error) { return f(s) })
}

func refNormX(f func(x, loc, scale float64) float64) refFunc {
	return func(a refArgs) (interface{}, error) { return f(a.float(0), a.float(1), a.float(2)), nil }
}

func refNormLS(f func(loc, scale float64) float64) refFunc {
	return func(a refArgs) (interface{}, error) { return f(a.float(0), a.float(1)), nil }
}

func refRandom(f func(loc, scale float64, size int) []float64) refFunc {
	return func(a refArgs) (interface{}, error) {
		return map[string]interface{}{"len": len(f(a.float(0), a.float(1), a.int(2)))}, nil
	}
}

// refSample checks the length of a random sample, that every value comes
// from the input, and for StableSample that the input order is kept.
func refSample(input Float64Data, out []float64, err error, stable bool) (interface{}, error) {
	if err != nil {
		return nil, err
	}
	pos := 0
	for _, v := range out {
		found := false
		for j := pos; j < len(input); j++ {
			if input[j] == v {
				found = true
				if stable {
					pos = j + 1
				}
				break
			}
		}
		if !found {
			return map[string]interface{}{"len": len(out), "values from input in order": false}, nil
		}
	}
	return map[string]interface{}{"len": len(out)}, nil
}

func refDescription(d *Description, err error) (interface{}, error) {
	if d == nil {
		return nil, err
	}
	ps := []interface{}{}
	for _, p := range d.DescriptionPercentiles {
		ps = append(ps, []float64{p.Percentile, p.Value})
	}
	return map[string]interface{}{
		"Count": d.Count, "Mean": d.Mean, "Std": d.Std, "Max": d.Max, "Min": d.Min,
		"Range": d.Range, "Percentiles": ps, "AllowedNaN": d.AllowedNaN,
	}, err
}

var refFuncs = map[string]refFunc{
	"Sum":                               refF(Sum),
	"Mean":                              refF(Mean),
	"GeometricMean":                     refF(GeometricMean),
	"HarmonicMean":                      refF(HarmonicMean),
	"Median":                            refF(Median),
	"Max":                               refF(Max),
	"Min":                               refF(Min),
	"Range":                             refF(Range),
	"ArgMax":                            refFI(ArgMax),
	"ArgMin":                            refFI(ArgMin),
	"PopulationVariance":                refF(PopulationVariance),
	"Variance":                          refF(Variance),
	"VarP":                              refF(VarP),
	"SampleVariance":                    refF(SampleVariance),
	"VarS":                              refF(VarS),
	"StandardDeviationPopulation":       refF(StandardDeviationPopulation),
	"StandardDeviation":                 refF(StandardDeviation),
	"StdDevP":                           refF(StdDevP),
	"StandardDeviationSample":           refF(StandardDeviationSample),
	"StdDevS":                           refF(StdDevS),
	"MedianAbsoluteDeviationPopulation": refF(MedianAbsoluteDeviationPopulation),
	"MedianAbsoluteDeviation":           refF(MedianAbsoluteDeviation),
	"PopulationSkewness":                refF(PopulationSkewness),
	"Skewness":                          refF(Skewness),
	"SampleSkewness":                    refF(SampleSkewness),
	"PopulationKurtosis":                refF(PopulationKurtosis),
	"Kurtosis":                          refF(Kurtosis),
	"SampleKurtosis":                    refF(SampleKurtosis),
	"CoefficientOfVariation":            refF(CoefficientOfVariation),
	"SEM":                               refF(SEM),
	"RMS":                               refF(RMS),
	"Product":                           refF(Product),
	"Entropy":                           refF(Entropy),
	"InterQuartileRange":                refF(InterQuartileRange),
	"Midhinge":                          refF(Midhinge),
	"Trimean":                           refF(Trimean),
	"Mode":                              refFS(Mode),
	"Quartile": func(a refArgs) (interface{}, error) {
		q, err := Quartile(a.floats(0))
		return map[string]interface{}{"Q1": q.Q1, "Q2": q.Q2, "Q3": q.Q3}, err
	},
	"QuartileOutliers": func(a refArgs) (interface{}, error) {
		o, err := QuartileOutliers(a.floats(0))
		return map[string]interface{}{"Mild": []float64(o.Mild), "Extreme": []float64(o.Extreme)}, err
	},

	"CumulativeSum":     refFS(CumulativeSum),
	"CumulativeProduct": refFS(CumulativeProduct),
	"CumulativeMax":     refFS(CumulativeMax),
	"CumulativeMin":     refFS(CumulativeMin),
	"Diff":              refFS(Diff),
	"PercentChange":     refFS(PercentChange),
	"Rank":              refFS(Rank),
	"Rescale":           refFS(Rescale),
	"Sigmoid":           refFS(Sigmoid),
	"SoftMax":           refFS(SoftMax),
	"ZScore":            refFS(ZScore),

	"Percentile":            refFF(Percentile),
	"PercentileNearestRank": refFF(PercentileNearestRank),
	"PercentileOfScore":     refFF(PercentileOfScore),
	"TrimmedMean":           refFF(TrimmedMean),
	"Winsorize":             refFFS(Winsorize),
	"EWMA":                  refFFS(EWMA),
	"Clip": func(a refArgs) (interface{}, error) {
		return Clip(a.floats(0), a.float(1), a.float(2))
	},
	"AutoCorrelation": func(a refArgs) (interface{}, error) {
		return AutoCorrelation(a.floats(0), a.int(1))
	},
	"MovingAverage": refFIS(MovingAverage),
	"MovingSum":     refFIS(MovingSum),
	"MovingMax":     refFIS(MovingMax),
	"MovingMin":     refFIS(MovingMin),
	"MovingMedian":  refFIS(MovingMedian),
	"MovingStdDev":  refFIS(MovingStdDev),
	"Histogram": func(a refArgs) (interface{}, error) {
		counts, edges, err := Histogram(a.floats(0), a.int(1))
		return map[string]interface{}{"counts": counts, "edges": edges}, err
	},

	"Correlation":          refF2(Correlation),
	"Pearson":              refF2(Pearson),
	"Spearman":             refF2(Spearman),
	"KendallTau":           refF2(KendallTau),
	"Covariance":           refF2(Covariance),
	"CovariancePopulation": refF2(CovariancePopulation),
	"EuclideanDistance":    refF2(EuclideanDistance),
	"ManhattanDistance":    refF2(ManhattanDistance),
	"ChebyshevDistance":    refF2(ChebyshevDistance),
	"WeightedMean":         refF2(WeightedMean),
	"MinkowskiDistance": func(a refArgs) (interface{}, error) {
		return MinkowskiDistance(a.floats(0), a.floats(1), a.float(2))
	},
	"PercentileWeighted": func(a refArgs) (interface{}, error) {
		return PercentileWeighted(a.floats(0), a.floats(1), a.float(2))
	},
	"Interp": func(a refArgs) (interface{}, error) {
		return Interp(a.floats(0), a.floats(1), a.floats(2))
	},

	"LinearRegression":      refSeries(LinearRegression),
	"ExponentialRegression": refSeries(ExponentialRegression),
	"LogarithmicRegression": refSeries(LogarithmicRegression),
	"LinReg":                refCoords(LinReg),
	"ExpReg":                refCoords(ExpReg),
	"LogReg":                refCoords(LogReg),

	"TTest": func(a refArgs) (interface{}, error) {
		t, p, err := TTest(a.floats(0), a.floats(1), a.float(2))
		return map[string]interface{}{"t": t, "p": p}, err
	},
	"ZTest": func(a refArgs) (interface{}, error) {
		z, p, err := ZTest(a.floats(0), a.floats(1), a.float(2), a.float(3))
		return map[string]interface{}{"z": z, "p": p}, err
	},
	"tSf": func(a refArgs) (interface{}, error) { return tSf(a.float(0), a.float(1)), nil },

	"NormPdf":     refNormX(NormPdf),
	"NormLogPdf":  refNormX(NormLogPdf),
	"NormCdf":     refNormX(NormCdf),
	"NormLogCdf":  refNormX(NormLogCdf),
	"NormSf":      refNormX(NormSf),
	"NormLogSf":   refNormX(NormLogSf),
	"NormPpf":     refNormX(NormPpf),
	"NormIsf":     refNormX(NormIsf),
	"NormMean":    refNormLS(NormMean),
	"NormMedian":  refNormLS(NormMedian),
	"NormVar":     refNormLS(NormVar),
	"NormStd":     refNormLS(NormStd),
	"NormEntropy": refNormLS(NormEntropy),
	"NormMoment": func(a refArgs) (interface{}, error) {
		return NormMoment(a.int(0), a.float(1), a.float(2)), nil
	},
	"NormFit": func(a refArgs) (interface{}, error) {
		r := NormFit(a.floats(0))
		return r[:], nil
	},
	"NormInterval": func(a refArgs) (interface{}, error) {
		r := NormInterval(a.float(0), a.float(1), a.float(2))
		return r[:], nil
	},
	"NormStats": func(a refArgs) (interface{}, error) {
		return NormStats(a.float(0), a.float(1), a.str(2)), nil
	},

	"ProbGeom": func(a refArgs) (interface{}, error) {
		return ProbGeom(a.int(0), a.int(1), a.float(2))
	},
	"ExpGeom": func(a refArgs) (interface{}, error) { return ExpGeom(a.float(0)) },
	"VarGeom": func(a refArgs) (interface{}, error) { return VarGeom(a.float(0)) },
	"Round": func(a refArgs) (interface{}, error) {
		return Round(a.float(0), a.int(1))
	},
	"Ncr": func(a refArgs) (interface{}, error) { return Ncr(a.int(0), a.int(1)), nil },

	"Describe": func(a refArgs) (interface{}, error) {
		var p *[]float64
		if string(a[2]) != "null" {
			ps := []float64(a.floats(2))
			p = &ps
		}
		return refDescription(Describe(a.floats(0), a.bool(1), p))
	},
	"DescribePercentileFunc": func(a refArgs) (interface{}, error) {
		ps := []float64(a.floats(2))
		f := map[string]func(Float64Data, float64) (float64, error){
			"Percentile":            Percentile,
			"PercentileNearestRank": PercentileNearestRank,
		}[a.str(3)]
		return refDescription(DescribePercentileFunc(a.floats(0), a.bool(1), &ps, f))
	},

	"Sample": func(a refArgs) (interface{}, error) {
		in := a.floats(0)
		out, err := Sample(in, a.int(1), a.bool(2))
		return refSample(in, out, err, false)
	},
	"StableSample": func(a refArgs) (interface{}, error) {
		in := a.floats(0)
		out, err := StableSample(in, a.int(1))
		return refSample(in, out, err, true)
	},
	"NormSample":       refRandom(NormSample),
	"NormBoxMullerRvs": refRandom(NormBoxMullerRvs),
	"NormPpfRvs":       refRandom(NormPpfRvs),
}

// refUlps is the distance between a and b in units in the last place.
func refUlps(a, b float64) uint64 {
	ia, ib := int64(math.Float64bits(a)), int64(math.Float64bits(b))
	if ia < 0 {
		ia = math.MinInt64 - ia
	}
	if ib < 0 {
		ib = math.MinInt64 - ib
	}
	if ia > ib {
		return uint64(ia - ib)
	}
	return uint64(ib - ia)
}

// refClose reports whether got matches want within tol. NaN matches NaN and
// an infinity only matches itself.
func refClose(got, want float64, tol refTolerance) bool {
	switch {
	case math.IsNaN(got) || math.IsNaN(want):
		return math.IsNaN(got) && math.IsNaN(want)
	case got == want:
		return true
	case math.IsInf(got, 0) || math.IsInf(want, 0):
		return false
	}
	d := math.Abs(got - want)
	u := refUlps(got, want)
	ok := u <= tol.ulps || d <= tol.rel*math.Abs(want) || d <= tol.abs
	if ok && tol.worst != nil {
		if u > tol.worst.ulps {
			tol.worst.ulps, tol.worst.ulpsRow = u, tol.worst.row
		}
		if r := d / math.Abs(want); r > tol.worst.rel {
			tol.worst.rel, tol.worst.relRow = r, tol.worst.row
		}
	}
	return ok
}

// refCompare compares a result with the decoded JSON want and returns the
// differences, each prefixed by its path.
func refCompare(path string, got, want interface{}, tol refTolerance) []string {
	bad := func() []string { return []string{fmt.Sprintf("%s: got %v, want %v", path, got, want)} }
	switch g := got.(type) {
	case float64:
		if w, ok := refWantFloat(want); ok && refClose(g, w, tol) {
			return nil
		}
		return bad()
	case int:
		if w, ok := want.(json.Number); ok && w.String() == strconv.Itoa(g) {
			return nil
		}
		return bad()
	case bool:
		if w, ok := want.(bool); ok && w == g {
			return nil
		}
		return bad()
	case []float64:
		items := make([]interface{}, len(g))
		for i, v := range g {
			items[i] = v
		}
		return refCompare(path, items, want, tol)
	case []int:
		items := make([]interface{}, len(g))
		for i, v := range g {
			items[i] = v
		}
		return refCompare(path, items, want, tol)
	case []interface{}:
		w, ok := want.([]interface{})
		if !ok || len(w) != len(g) {
			return []string{fmt.Sprintf("%s: got %v, want %v", path, refShow(g), want)}
		}
		var diffs []string
		for i := range g {
			diffs = append(diffs, refCompare(fmt.Sprintf("%s[%d]", path, i), g[i], w[i], tol)...)
		}
		return diffs
	case map[string]interface{}:
		w, ok := want.(map[string]interface{})
		if !ok {
			return bad()
		}
		keys := make([]string, 0, len(w))
		for k := range w {
			keys = append(keys, k)
		}
		for k := range g {
			if _, ok := w[k]; !ok {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		var diffs []string
		for _, k := range keys {
			diffs = append(diffs, refCompare(path+"."+k, g[k], w[k], tol)...)
		}
		return diffs
	}
	return bad()
}

func refWantFloat(want interface{}) (float64, bool) {
	switch w := want.(type) {
	case json.Number:
		return refFloat(json.RawMessage(w)), true
	case string:
		f, err := strconv.ParseFloat(w, 64)
		return f, err == nil
	}
	return 0, false
}

func refShow(v []interface{}) string {
	parts := make([]string, len(v))
	for i, x := range v {
		parts[i] = fmt.Sprint(x)
	}
	return "[" + strings.Join(parts, " ") + "]"
}

func refDecode(raw json.RawMessage) interface{} {
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	var v interface{}
	if err := d.Decode(&v); err != nil {
		panic(err)
	}
	return v
}

func TestReference(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "reference", "*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no reference data: %v", err)
	}
	seen := map[string]bool{}
	worst := map[string]*refWorst{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var file refFile
		if err := json.Unmarshal(data, &file); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for _, fn := range file.Functions {
			tol, ok := refTolerances[fn.Function]
			if !ok {
				tol = refDefaultTolerance
			}
			tol.worst = &refWorst{}
			worst[fn.Function] = tol.worst
			for _, name := range append([]string{fn.Function}, fn.Aliases...) {
				f := refFuncs[name]
				if f == nil {
					t.Errorf("%s: no adapter for %s", path, name)
					continue
				}
				seen[name] = true
				for _, row := range fn.Rows {
					refRun(t, fn.Function, name, row, f, tol)
				}
			}
		}
	}
	if testing.Verbose() {
		names := make([]string, 0, len(worst))
		for name := range worst {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			w := worst[name]
			t.Logf("largest passing error of %s: %d ulps (%s), %.3g relative (%s)", name, w.ulps, w.ulpsRow, w.rel, w.relRow)
		}
	}
	for name := range refFuncs {
		if !seen[name] {
			t.Errorf("no reference rows for %s", name)
		}
	}
	for key := range refKnownFailures {
		if !refKnownSeen[key] {
			t.Errorf("known failure %s matches no row", key)
		}
	}
}

var refKnownSeen = map[string]bool{}

func refRun(t *testing.T, canonical, name string, row refRow, f refFunc, tol refTolerance) {
	t.Run(name+"/"+row.Name, func(t *testing.T) {
		got, err := f(refArgs(row.Args))
		var diffs []string
		if row.Err != "" {
			if want := refErrors[row.Err]; want == nil || !errors.Is(err, want) {
				diffs = append(diffs, fmt.Sprintf("error: got %v, want %s", err, row.Err))
			}
		} else if err != nil {
			diffs = append(diffs, fmt.Sprintf("error: got %v, want nil", err))
		}
		if tol.worst != nil {
			tol.worst.row = name + "/" + row.Name
		}
		if row.Abs > tol.abs {
			tol.abs = row.Abs
		}
		if row.Rel > tol.rel {
			tol.rel = row.Rel
		}
		if len(row.Want) > 0 && string(row.Want) != "null" {
			diffs = append(diffs, refCompare("result", got, refDecode(row.Want), tol)...)
		} else if row.Err == "" {
			diffs = append(diffs, fmt.Sprintf("no expected value in the data; got %v", got))
		}
		key := canonical + "/" + row.Name
		known, isKnown := refKnownFailures[key]
		if isKnown {
			refKnownSeen[key] = true
		}
		if isKnown && (known.arch == "" || known.arch == runtime.GOARCH) {
			if len(diffs) == 0 {
				t.Errorf("known failure now passes; remove it from refKnownFailures: %s", known.why)
				return
			}
			t.Skipf("known failure (%s): %s", known.why, strings.Join(diffs, "; "))
		}
		if len(diffs) > 0 {
			t.Errorf("args %s: %s [ref %s] %s", refShowArgs(row.Args), strings.Join(diffs, "; "), row.Ref, row.Note)
		}
	})
}

func refShowArgs(args []json.RawMessage) string {
	parts := make([]string, len(args))
	for i, a := range args {
		s := string(a)
		if len(s) > 120 {
			s = s[:117] + "..."
		}
		parts[i] = s
	}
	return "(" + strings.Join(parts, ", ") + ")"
}
