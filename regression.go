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

	var sumX, sumY float64
	for _, coordinate := range s {
		sumX += coordinate.X
		sumY += coordinate.Y
	}
	meanX := sumX / float64(len(s))
	meanY := sumY / float64(len(s))

	var covariance, variance float64
	for _, coordinate := range s {
		dx := coordinate.X - meanX
		covariance += dx * (coordinate.Y - meanY)
		variance += dx * dx
	}
	if variance == 0 {
		return nil, ErrBounds
	}
	gradient := covariance / variance

	// Create the new regression series
	for j := 0; j < len(s); j++ {
		regressions = append(regressions, Coordinate{
			X: s[j].X,
			Y: meanY + gradient*(s[j].X-meanX),
		})
	}

	return regressions, nil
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
