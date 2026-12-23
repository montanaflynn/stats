package stats

import "math"

// MovingMedian calculates the rolling median of the input over a trailing
// window. Only fully-populated windows produce output, so the result has
// len(input)-window+1 entries and entry i is the median of input[i : i+window].
// The window must satisfy 1 <= window <= len(input) or ErrBounds is
// returned. An empty input returns ErrEmptyInput.
func MovingMedian(input Float64Data, window int) ([]float64, error) {

	if input.Len() == 0 {
		return nil, ErrEmptyInput
	}

	if window < 1 || window > input.Len() {
		return nil, ErrBounds
	}

	output := make([]float64, input.Len()-window+1)

	for i := range output {
		// Median cannot fail here since every window is non-empty
		median, _ := Median(input[i : i+window])
		output[i] = median
	}

	return output, nil
}

// MovingMin calculates the rolling minimum of the input over a trailing
// window. Only fully-populated windows produce output, so the result has
// len(input)-window+1 entries and entry i is the minimum of
// input[i : i+window]. The window must satisfy 1 <= window <= len(input) or
// ErrBounds is returned. An empty input returns ErrEmptyInput.
func MovingMin(input Float64Data, window int) ([]float64, error) {

	if input.Len() == 0 {
		return nil, ErrEmptyInput
	}

	if window < 1 || window > input.Len() {
		return nil, ErrBounds
	}

	// One pass is faster when there are many long windows to scan
	if window >= 8 && uint64(input.Len()-window+1)*uint64(window) > 4*uint64(input.Len()) {
		return movingExtreme(input, window, false), nil
	}

	output := make([]float64, input.Len()-window+1)

	for i := range output {
		// Min cannot fail here since every window is non-empty
		min, _ := Min(input[i : i+window])
		output[i] = min
	}

	return output, nil
}

// MovingMax calculates the rolling maximum of the input over a trailing
// window. Only fully-populated windows produce output, so the result has
// len(input)-window+1 entries and entry i is the maximum of
// input[i : i+window]. The window must satisfy 1 <= window <= len(input) or
// ErrBounds is returned. An empty input returns ErrEmptyInput.
func MovingMax(input Float64Data, window int) ([]float64, error) {

	if input.Len() == 0 {
		return nil, ErrEmptyInput
	}

	if window < 1 || window > input.Len() {
		return nil, ErrBounds
	}

	// One pass is faster when there are many long windows to scan
	if window >= 8 && uint64(input.Len()-window+1)*uint64(window) > 4*uint64(input.Len()) {
		return movingExtreme(input, window, true), nil
	}

	output := make([]float64, input.Len()-window+1)

	for i := range output {
		// Max cannot fail here since every window is non-empty
		max, _ := Max(input[i : i+window])
		output[i] = max
	}

	return output, nil
}

// MovingSum calculates the rolling sum of the input over a trailing
// window. Only fully-populated windows produce output, so the result has
// len(input)-window+1 entries and entry i is the sum of input[i : i+window].
// The window must satisfy 1 <= window <= len(input) or ErrBounds is
// returned. An empty input returns ErrEmptyInput.
func MovingSum(input Float64Data, window int) ([]float64, error) {

	if input.Len() == 0 {
		return nil, ErrEmptyInput
	}

	if window < 1 || window > input.Len() {
		return nil, ErrBounds
	}

	output := make([]float64, input.Len()-window+1)

	for i := range output {
		// Sum cannot fail here since every window is non-empty
		sum, _ := Sum(input[i : i+window])
		output[i] = sum
	}

	return output, nil
}

// MovingMedian returns the rolling median of the data over a trailing window
func (f Float64Data) MovingMedian(window int) ([]float64, error) {
	return MovingMedian(f, window)
}

// MovingMin returns the rolling minimum of the data over a trailing window
func (f Float64Data) MovingMin(window int) ([]float64, error) {
	return MovingMin(f, window)
}

// MovingMax returns the rolling maximum of the data over a trailing window
func (f Float64Data) MovingMax(window int) ([]float64, error) {
	return MovingMax(f, window)
}

// MovingSum returns the rolling sum of the data over a trailing window
func (f Float64Data) MovingSum(window int) ([]float64, error) {
	return MovingSum(f, window)
}

// movingExtreme returns the rolling minimum, or the rolling maximum if max is
// true, in one pass. A deque holds the indexes of the window values that can
// still be the extreme, in input order. Each index goes in and out once.
// A window with a NaN gives NaN, as Min and Max do. Equal values keep the
// first one, as Min and Max do.
func movingExtreme(input Float64Data, window int, max bool) []float64 {
	output := make([]float64, input.Len()-window+1)

	// Short windows keep the deque on the stack
	var buf [64]int
	deque := buf[:]
	if window > len(buf) {
		deque = make([]int, window)
	}
	head, size := 0, 0
	lastNaN := -1

	for i, v := range input {
		start := i - window + 1

		// Remove the index that leaves the window
		if size > 0 && deque[head] < start {
			head++
			if head == window {
				head = 0
			}
			size--
		}

		if math.IsNaN(v) {
			lastNaN = i
		} else {
			// Remove the values at the back that v replaces
			for size > 0 {
				back := head + size - 1
				if back >= window {
					back -= window
				}
				if b := input[deque[back]]; (max && b >= v) || (!max && b <= v) {
					break
				}
				size--
			}
			tail := head + size
			if tail >= window {
				tail -= window
			}
			deque[tail] = i
			size++
		}

		if start < 0 {
			continue
		}
		if lastNaN >= start {
			output[start] = math.NaN()
		} else {
			output[start] = input[deque[head]]
		}
	}

	return output
}
