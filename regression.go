package stats

import (
	"math"
	"math/bits"
)

// Series is a container for a series of data
type Series []Coordinate

// Coordinate holds the data in a series
type Coordinate struct {
	X, Y float64
}

// LinearRegression finds the least squares linear regression on data series.
// A series without at least two distinct X values returns ErrBounds.
func LinearRegression(s Series) (regressions Series, err error) {

	if len(s) == 0 {
		return nil, EmptyInputErr
	}

	// Test the actual range: the mean of identical X values can round
	// away from them, and the variance of distinct X can underflow.
	lo, hi := s[0], s[0]
	for _, c := range s[1:] {
		lo.X, hi.X = math.Min(lo.X, c.X), math.Max(hi.X, c.X)
		lo.Y, hi.Y = math.Min(lo.Y, c.Y), math.Max(hi.Y, c.Y)
	}
	if lo.X == hi.X {
		return nil, ErrBounds
	}
	// Two finite points determine their line exactly. Rounding a slope
	// first can turn a fitted endpoint at MaxFloat64 into infinity.
	if len(s) == 2 && lo.X >= -math.MaxFloat64 && hi.X <= math.MaxFloat64 &&
		lo.Y >= -math.MaxFloat64 && hi.Y <= math.MaxFloat64 {
		return Series{s[0], s[1]}, nil
	}
	meanYOriginal := compensatedYSum(s) / float64(len(s))

	// Fit in the transformed units. The slope itself need not fit in
	// float64 in the original units, so undo the scaling only on output.
	x0, sx := linearAxis(lo.X, hi.X)
	y0, sy := linearAxis(lo.Y, hi.Y)
	regressions = make(Series, len(s))
	var sumX, sumY float64
	for i, c := range s {
		x, y := (c.X-x0)*sx, (c.Y-y0)*sy
		regressions[i] = Coordinate{x, y}
		sumX += x
		sumY += y
	}
	meanX := sumX / float64(len(s))
	meanY := sumY / float64(len(s))
	meanYFit := y0 + meanY/sy
	useOriginalMean := false
	if !math.IsNaN(meanYOriginal) && !math.IsInf(meanYOriginal, 0) {
		meanScale := math.Max(math.Abs(meanYOriginal), math.Abs(meanYFit))
		if meanScale == 0 {
			meanScale = 1
		}
		useOriginalMean = math.Max(math.Abs(lo.Y), math.Abs(hi.Y)) > math.Ldexp(meanScale, 26)
	}

	var covariance, variance float64
	for _, coordinate := range regressions {
		dx := coordinate.X - meanX
		covariance += dx * (coordinate.Y - meanY)
		variance += dx * dx
	}
	gradient := covariance / variance

	for i, c := range regressions {
		fit := y0 + (meanY+gradient*(c.X-meanX))/sy
		if useOriginalMean {
			fit = meanYOriginal + gradient*(c.X-meanX)/sy
		}
		regressions[i] = Coordinate{X: s[i].X, Y: fit}
	}
	return regressions, nil
}

// compensatedYSum keeps a small residual when large coordinates
// cancel. The transformed fit still handles overflow in the slope sums, while
// the original mean retains the intercept's low-order bits.
func compensatedYSum(s Series) float64 {
	var sum, correction float64
	for _, c := range s {
		v := c.Y
		t := sum + v
		if math.Abs(sum) >= math.Abs(v) {
			correction += (sum - t) + v
		} else {
			correction += (v - t) + sum
		}
		sum = t
	}
	return sum + correction
}

// linearAxis returns an origin and a power-of-two scale for one axis.
func linearAxis(lo, hi float64) (origin, scale float64) {
	// If the common offset costs at least half the significand, subtract
	// one endpoint first. This is exact for nearby values and keeps the
	// mean of adjacent floats from rounding to one endpoint.
	if hi-lo <= math.Abs(lo)*0x1p-26 {
		origin = lo
	}

	// Keep the largest deviation's exponent within [-448, 448]. This
	// leaves room to square even a one-ulp difference and to sum up to
	// 2^63 products. Scaling all the way to 1 can erase small residuals.
	const limit = 448
	_, e := math.Frexp(math.Max(math.Abs(lo-origin), math.Abs(hi-origin)))
	switch {
	case e > limit:
		return origin, math.Ldexp(1, limit-e)
	case e < -limit:
		return origin, math.Ldexp(1, -limit-e)
	default:
		return origin, 1
	}
}

// ExponentialRegression returns an exponential regression on data series.
// A non-positive Y value returns ErrYCoord, and a series without at least two
// distinct X values returns ErrBounds. A fitted value above MaxFloat64 is +Inf.
func ExponentialRegression(s Series) (regressions Series, err error) {

	if len(s) == 0 {
		return nil, EmptyInputErr
	}

	logY := make([]float64, len(s))
	var sumY, sumDeltaXY, sumYLogY float64
	referenceX := s[0].X

	for i := 0; i < len(s); i++ {
		if s[i].Y < smallestNormal {
			if s[i].Y <= 0 {
				return nil, ErrYCoord
			}
			logY[i] = logSubnormal(s[i].Y)
		} else {
			logY[i] = math.Log(s[i].Y)
		}
		sumY += s[i].Y
		sumDeltaXY += (s[i].X - referenceX) * s[i].Y
		sumYLogY += s[i].Y * logY[i]
	}
	meanDeltaX := sumDeltaXY / sumY
	meanLogY := sumYLogY / sumY

	var covariance, variance float64
	for i, coordinate := range s {
		dx := coordinate.X - referenceX - meanDeltaX
		covariance += coordinate.Y * dx * (logY[i] - meanLogY)
		variance += coordinate.Y * dx * dx
	}

	// Each point is weighted by its Y value. Huge weights can overflow the
	// sums above, and tiny ones lose precision once the sums go subnormal.
	// Only then are the sums redone with rescaled weights, and the result
	// above is kept if rescaling cannot do better.
	var b float64
	rescaled := false
	overflowed := !(sumY <= math.MaxFloat64 && variance <= math.MaxFloat64) || covariance-covariance != 0
	if overflowed || !(sumY >= 0x1p-969 && variance >= 0x1p-969) {
		var r, m, l, slope float64
		if r, m, l, slope, rescaled = rescaledExponentialFit(s, logY, overflowed); rescaled {
			referenceX, meanDeltaX, meanLogY, b = r, m, l, slope
		}
	}
	if !rescaled {
		if variance == 0 {
			return nil, ErrBounds
		}
		b = covariance / variance
	}

	for j := 0; j < len(s); j++ {
		var fit float64
		if logFit := meanLogY + b*(s[j].X-referenceX-meanDeltaX); logFit > 700 {
			fit = expLarge(logFit)
		} else {
			fit = math.Exp(logFit)
		}
		regressions = append(regressions, Coordinate{X: s[j].X, Y: fit})
	}

	return regressions, nil
}

// rescaledExponentialFit redoes the weighted sums of ExponentialRegression
// with every weight multiplied by the same power of two, which is exact and
// leaves the fit unchanged, since only the ratios of the weights matter. The
// power is the largest that keeps every term of every sum below 2^1020, so
// small weights keep as many bits as possible. Terms are bounded using each
// point's distance from the weighted mean of X, because a heavy point there
// contributes almost nothing to the variance. X is measured from the point
// with the largest Y, so that its distance from the mean is exact rather
// than the rounding error of the mean. ok is false, and the caller
// keeps its own result, when the data is not finite, when nothing overflowed
// but the weights would have to shrink, or when a point that matters to the
// slope would still lose its weight to underflow.
func rescaledExponentialFit(s Series, logY []float64, overflowed bool) (referenceX, meanDeltaX, meanLogY, b float64, ok bool) {
	largest := 0
	for i, coordinate := range s {
		if math.IsInf(coordinate.X, 0) || math.IsNaN(coordinate.X) || math.IsInf(coordinate.Y, 1) || math.IsNaN(coordinate.Y) {
			return 0, 0, 0, 0, false
		}
		if coordinate.Y > s[largest].Y {
			largest = i
		}
	}
	referenceX = s[largest].X

	// Locate the weighted mean with the largest weight scaled into [0.5, 1).
	// Weights that underflow here are too light to move the mean.
	_, eMax := math.Frexp(s[largest].Y)
	var sumW, sumWX float64
	for _, coordinate := range s {
		w := math.Ldexp(coordinate.Y, -eMax)
		sumW += w
		sumWX += w * (coordinate.X - referenceX)
	}
	mean := sumWX / sumW

	// Bound each term in powers of two: |v| < 2^exponent(v), and a
	// difference of logs is below 2^11. bound covers every term of every
	// sum; varBound and covBound are the largest variance and covariance
	// terms without their log factor.
	bound, varBound, covBound := math.MinInt32, math.MinInt32, math.MinInt32
	for _, coordinate := range s {
		ew := exponent(coordinate.Y)
		ex := exponent(coordinate.X - referenceX)
		ed := exponent(coordinate.X - referenceX - mean)
		bound = maxInt(bound, ew+maxInt(11, ed+11, 2*ed, ex))
		varBound = maxInt(varBound, ew+2*ed)
		covBound = maxInt(covBound, ew+ed)
	}
	shift := 1020 - bits.Len(uint(len(s))) - bound
	if shift > 1023 {
		shift = 1023
	}
	usable := shift >= -1022 && (overflowed || shift > 0) && varBound+shift >= -968
	for _, coordinate := range s {
		// A weight that goes subnormal loses bits, which only matters if
		// its terms are within 2^64 of the largest.
		ew := exponent(coordinate.Y)
		ed := exponent(coordinate.X - referenceX - mean)
		lost := ew+shift < -1021 && (ew+2*ed >= varBound-64 || ew+ed >= covBound-64)
		usable = usable && !lost
	}
	if !usable {
		return 0, 0, 0, 0, false
	}
	scale := math.Ldexp(1, shift)

	// Sum the logs relative to the largest Y, so that identical Y values
	// give back exactly their log.
	logOffset := logY[largest]
	var sumY, sumDeltaXY, sumYLogY float64
	for i, coordinate := range s {
		w := coordinate.Y * scale
		sumY += w
		sumDeltaXY += (coordinate.X - referenceX) * w
		sumYLogY += w * (logY[i] - logOffset)
	}
	meanDeltaX = sumDeltaXY / sumY
	meanLogY = sumYLogY/sumY + logOffset

	var covariance, variance float64
	for i, coordinate := range s {
		w := coordinate.Y * scale
		dx := coordinate.X - referenceX - meanDeltaX
		covariance += w * dx * (logY[i] - meanLogY)
		variance += w * dx * dx
	}
	// X differences that overflow escape the bounds above, since math.Frexp
	// gives +Inf an exponent of 0, and so does a weighted mean of X that
	// overflows. Either can make the variance +Inf while the covariance
	// stays finite, which would give a flat fit, so reject that too.
	b = covariance / variance
	if variance == 0 || !(variance <= math.MaxFloat64) || math.IsInf(b, 0) || math.IsNaN(b) {
		return 0, 0, 0, 0, false
	}
	return referenceX, meanDeltaX, meanLogY, b, true
}

// exponent returns e such that |v| < 2^e, as math.Frexp does, but -2000 for
// zero, which math.Frexp gives 0.
func exponent(v float64) int {
	if v == 0 {
		return -2000
	}
	_, e := math.Frexp(v)
	return e
}

// maxInt returns the largest of its arguments.
func maxInt(first int, rest ...int) int {
	for _, v := range rest {
		if v > first {
			first = v
		}
	}
	return first
}

// LogarithmicRegression returns a logarithmic regression on data series.
// A non-positive X value or a series without at least two distinct X values
// returns ErrBounds.
func LogarithmicRegression(s Series) (regressions Series, err error) {

	if len(s) == 0 {
		return nil, EmptyInputErr
	}
	if s[0].X <= 0 {
		return nil, ErrBounds
	}

	logX := make([]float64, len(s))
	referenceLogX := math.Log(s[0].X)
	var sumDeltaLogX, sumY float64
	var subnormal bool

	for i := 0; i < len(s); i++ {
		if s[i].X < smallestNormal {
			if s[i].X <= 0 {
				return nil, ErrBounds
			}
			subnormal = true
		}
		logX[i] = math.Log(s[i].X)
		sumDeltaLogX += logX[i] - referenceLogX
		sumY += s[i].Y
	}
	if subnormal {
		// Redo the logarithms of subnormals, which math.Log gets wrong on
		// amd64, out of the loop above so that it stays fast.
		for i := range logX {
			if s[i].X < smallestNormal {
				logX[i] = logSubnormal(s[i].X)
			}
		}
		referenceLogX = logX[0]
		sumDeltaLogX = 0
		for _, l := range logX {
			sumDeltaLogX += l - referenceLogX
		}
	}
	meanDeltaLogX := sumDeltaLogX / float64(len(s))
	meanY := sumY / float64(len(s))

	var covariance, variance float64
	for i, coordinate := range s {
		dx := logX[i] - referenceLogX - meanDeltaLogX
		covariance += dx * (coordinate.Y - meanY)
		variance += dx * dx
	}
	if variance == 0 {
		return nil, ErrBounds
	}
	a := covariance / variance

	for j := 0; j < len(s); j++ {
		regressions = append(regressions, Coordinate{
			X: s[j].X,
			Y: meanY + a*(logX[j]-referenceLogX-meanDeltaLogX),
		})
	}

	return regressions, nil
}
