package stats_test

import (
	"fmt"
	"sort"
	"testing"

	"github.com/montanaflynn/stats"
)

func ExampleSample() {
	data := []float64{0.1, 0.2, 0.3, 0.4}

	// Samples are random, but taking every value without
	// replacement always returns each value exactly once
	s, _ := stats.Sample(data, 4, false)
	sort.Float64s(s)
	fmt.Println(s)

	// With replacement a sample can be longer than the input
	s, _ = stats.Sample(data, 10, true)
	fmt.Println(len(s))
	// Output:
	// [0.1 0.2 0.3 0.4]
	// 10
}

func TestSample(t *testing.T) {
	_, err := stats.Sample([]float64{}, 10, false)
	if err == nil {
		t.Errorf("should return an error")
	}

	_, err = stats.Sample([]float64{0.1, 0.2}, 10, false)
	if err == nil {
		t.Errorf("should return an error")
	}
}

func TestSampleNegativeSize(t *testing.T) {
	arr := []float64{0.1, 0.2, 0.3}
	for _, replacement := range []bool{false, true} {
		result, err := stats.Sample(arr, -1, replacement)
		if err != stats.BoundsErr {
			t.Errorf("Sample with negative size and replacement=%v returned %v, want BoundsErr", replacement, err)
		}
		if result != nil {
			t.Errorf("Sample with negative size and replacement=%v returned %v, want nil", replacement, result)
		}
	}
}

func TestStableSampleNegativeSize(t *testing.T) {
	result, err := stats.StableSample(stats.Float64Data{1.0, 2.0}, -1)
	if err != stats.BoundsErr {
		t.Errorf("StableSample with negative size returned %v, want BoundsErr", err)
	}
	if result != nil {
		t.Errorf("StableSample with negative size returned %v, want nil", result)
	}
}

func TestSampleWithoutReplacement(t *testing.T) {
	arr := []float64{0.1, 0.2, 0.3, 0.4, 0.5}
	result, _ := stats.Sample(arr, 5, false)
	checks := map[float64]bool{}
	for _, res := range result {
		_, ok := checks[res]
		if ok {
			t.Errorf("%v already seen", res)
		}
		checks[res] = true
	}
}

func TestSampleWithReplacement(t *testing.T) {
	arr := []float64{0.1, 0.2, 0.3, 0.4, 0.5}
	numsamples := 100
	result, _ := stats.Sample(arr, numsamples, true)
	if len(result) != numsamples {
		t.Errorf("%v != %v", len(result), numsamples)
	}
}

func TestStableSample(t *testing.T) {
	_, err := stats.StableSample(stats.Float64Data{}, 10)
	if err != stats.EmptyInputErr {
		t.Errorf("should return EmptyInputError when sampling an empty data")
	}
	_, err = stats.StableSample(stats.Float64Data{1.0, 2.0}, 10)
	if err != stats.BoundsErr {
		t.Errorf("should return BoundsErr when sampling size exceeds the maximum element size of data")
	}
	arr := []float64{1.0, 3.0, 2.0, -1.0, 5.0}
	locations := map[float64]int{
		1.0:  0,
		3.0:  1,
		2.0:  2,
		-1.0: 3,
		5.0:  4,
	}
	ret, _ := stats.StableSample(arr, 3)
	if len(ret) != 3 {
		t.Errorf("returned wrong sample size")
	}
	for i := 1; i < 3; i++ {
		if locations[ret[i]] < locations[ret[i-1]] {
			t.Errorf("doesn't keep order")
		}
	}
}
