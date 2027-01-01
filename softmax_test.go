package stats_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/montanaflynn/stats"
)

func ExampleSoftMax() {
	sm, _ := stats.SoftMax([]float64{3.0, 1.0, 0.2})
	fmt.Println(sm)
	// Output: [0.8360188027814407 0.11314284146556013 0.05083835575299916]
}

func TestSoftMaxEmptyInput(t *testing.T) {
	_, err := stats.SoftMax([]float64{})
	if err != stats.EmptyInputErr {
		t.Errorf("Should have returned empty input error")
	}
}

func TestSoftMax(t *testing.T) {
	sm, err := stats.SoftMax([]float64{3.0, 1.0, 0.2})
	if err != nil {
		t.Error(err)
	}

	a := 0.8360188027814407
	if sm[0] != a {
		t.Errorf("%v != %v", sm[0], a)
	}

	a = 0.11314284146556013
	if sm[1] != a {
		t.Errorf("%v != %v", sm[1], a)
	}

	a = 0.05083835575299916
	if sm[2] != a {
		t.Errorf("%v != %v", sm[1], a)
	}
}

func TestSoftMaxLargeOffset(t *testing.T) {
	input := stats.Float64Data{1000, 999, 1000}
	got, err := stats.SoftMax(input)
	if err != nil {
		t.Fatal(err)
	}
	sum := 2 + math.Exp(-1)
	for i, want := range []float64{1 / sum, math.Exp(-1) / sum, 1 / sum} {
		if math.IsNaN(got[i]) || math.Abs(got[i]-want) > 1e-15 {
			t.Errorf("probability %d = %g, want %g", i, got[i], want)
		}
	}
	if input[0] != 1000 || input[1] != 999 || input[2] != 1000 {
		t.Errorf("SoftMax changed the input to %v", input)
	}
}

func BenchmarkSoftMax(b *testing.B) {
	for _, size := range []int{16, 1024, 32768} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			input := make(stats.Float64Data, size)
			for i := range input {
				input[i] = float64(i%101) / 10
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				r, _ := stats.SoftMax(input)
				benchmarkSink = r[len(r)-1]
			}
		})
	}
}
