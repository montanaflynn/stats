package stats_test

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/montanaflynn/stats"
)

func ExamplePercentile() {
	p, _ := stats.Percentile([]float64{1, 2, 3, 4, 5}, 75)
	fmt.Println(p)
	// Output: 4
}

func ExamplePercentileNearestRank() {
	p, _ := stats.PercentileNearestRank([]float64{35, 20, 15, 40, 50}, 75)
	fmt.Println(p)
	// Output: 40
}

func TestPercentile(t *testing.T) {
	m, _ := stats.Percentile([]float64{43, 54, 56, 61, 62, 66}, 90)
	if m != 64.0 {
		t.Errorf("%.1f != %.1f", m, 64.0)
	}
	m, _ = stats.Percentile([]float64{43}, 90)
	if m != 43.0 {
		t.Errorf("%.1f != %.1f", m, 43.0)
	}
	m, _ = stats.Percentile([]float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, 50)
	if m != 5.5 {
		t.Errorf("%.1f != %.1f", m, 5.5)
	}
	m, _ = stats.Percentile([]float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, 99.9)
	if !close(m, 9.991) {
		t.Errorf("%v != %v", m, 9.991)
	}
	m, _ = stats.Percentile([]float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, 100)
	if m != 10.0 {
		t.Errorf("%.1f != %.1f", m, 10.0)
	}
	_, err := stats.Percentile([]float64{}, 99.9)
	if err != stats.EmptyInputErr {
		t.Errorf("Empty slice didn't return expected error; got %v", err)
	}
	_, err = stats.Percentile([]float64{1, 2, 3, 4, 5}, 0)
	if err != stats.BoundsErr {
		t.Errorf("Zero percent didn't return expected error; got %v", err)
	}
	m, err = stats.Percentile([]float64{1, 2, 3, 4, 5}, 0.13)
	if err != nil {
		t.Errorf("Too low percent shouldn't return an error; got %v", err)
	}
	if !close(m, 1.0052) {
		t.Errorf("%v != %v", m, 1.0052)
	}
	_, err = stats.Percentile([]float64{1, 2, 3, 4, 5}, 101)
	if err != stats.BoundsErr {
		t.Errorf("Too high percent didn't return expected error; got %v", err)
	}
	_, err = stats.Percentile([]float64{1, 2, 3, 4, 5}, math.NaN())
	if err != stats.BoundsErr {
		t.Errorf("NaN percent didn't return expected error; got %v", err)
	}
	for _, percent := range []float64{0, -1, 101, math.NaN()} {
		_, err = stats.Percentile([]float64{43}, percent)
		if err != stats.BoundsErr {
			t.Errorf("Percent %v on one value didn't return expected error; got %v", percent, err)
		}
	}
}

func TestPercentile_BoundsIndependentOfLength(t *testing.T) {
	invalid := []float64{0, -1, 101, math.NaN(), math.Inf(1), math.Inf(-1)}
	valid := []float64{0.13, 50, 90, 100}

	for length := 1; length <= 5; length++ {
		input := makeFloatSlice(length)

		for _, percent := range invalid {
			got, err := stats.Percentile(input, percent)
			if err != stats.BoundsErr {
				t.Errorf("length %d, percent %v: expected BoundsErr, got %v", length, percent, err)
			}
			if !math.IsNaN(got) {
				t.Errorf("length %d, percent %v: expected NaN value on error, got %v", length, percent, got)
			}
		}

		for _, percent := range valid {
			if _, err := stats.Percentile(input, percent); err != nil {
				t.Errorf("length %d, percent %v: unexpected error %v", length, percent, err)
			}
		}
	}

	// A single value is its own percentile for every valid percent.
	for _, percent := range valid {
		got, err := stats.Percentile([]float64{43}, percent)
		if err != nil || got != 43 {
			t.Errorf("percent %v on one value: expected 43, got %v (err %v)", percent, got, err)
		}
	}
}

func TestPercentile_Issue88_ThreeValuesQ1(t *testing.T) {
	input := []float64{193.71, 197.24, 216.39}

	got, err := stats.Percentile(input, 25)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !close(got, 195.475) {
		t.Fatalf("%v != %v", got, 195.475)
	}

	// Sanity check: issue report indicates 75th percentile was already correct.
	got, err = stats.Percentile(input, 75)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !close(got, 206.815) {
		t.Fatalf("%v != %v", got, 206.815)
	}
}

func TestPercentile_Issue92(t *testing.T) {
	data := []float64{20.737737800911837, 59.05787249563947, 16.547458636949685, 78.6771074284816}

	m, _ := stats.Percentile(data, 50)
	if !close(m, 39.89780514827565) {
		t.Errorf("%v != %v", m, 39.89780514827565)
	}

	m, _ = stats.Percentile(data, 90)
	if !close(m, 72.79133694862897) {
		t.Errorf("%v != %v", m, 72.79133694862897)
	}

	m, _ = stats.Percentile(data, 95)
	if !close(m, 75.7342221885553) {
		t.Errorf("%v != %v", m, 75.7342221885553)
	}
}

func TestPercentileSortSideEffects(t *testing.T) {
	s := []float64{43, 54, 56, 44, 62, 66}
	a := []float64{43, 54, 56, 44, 62, 66}
	_, _ = stats.Percentile(s, 90)
	if !reflect.DeepEqual(s, a) {
		t.Errorf("%.1f != %.1f", s, a)
	}
}

func BenchmarkPercentileSmallFloatSlice(b *testing.B) {
	for i := 0; i < b.N; i++ {
		benchmarkSink, _ = stats.Percentile(makeFloatSlice(5), 50)
	}
}

func BenchmarkPercentileLargeFloatSlice(b *testing.B) {
	lf := makeFloatSlice(100000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkSink, _ = stats.Percentile(lf, 50)
	}
}

func TestPercentileNearestRank(t *testing.T) {
	f1 := []float64{35, 20, 15, 40, 50}
	f2 := []float64{20, 6, 7, 8, 8, 10, 13, 15, 16, 3}
	f3 := makeFloatSlice(101)

	for _, c := range []struct {
		sample  []float64
		percent float64
		result  float64
	}{
		{f1, 30, 20},
		{f1, 40, 20},
		{f1, 50, 35},
		{f1, 75, 40},
		{f1, 95, 50},
		{f1, 99, 50},
		{f1, 99.9, 50},
		{f1, 100, 50},
		{f2, 25, 7},
		{f2, 50, 8},
		{f2, 75, 15},
		{f2, 100, 20},
		{f3, 1, 100},
		{f3, 99, 9900},
		{f3, 100, 10000},
		{f3, 0, 0},
	} {
		got, err := stats.PercentileNearestRank(c.sample, c.percent)
		if err != nil {
			t.Errorf("Should not have returned an error")
		}
		if got != c.result {
			t.Errorf("%v != %v", got, c.result)
		}
	}

	_, err := stats.PercentileNearestRank([]float64{}, 50)
	if err == nil {
		t.Errorf("Should have returned an empty slice error")
	}

	_, err = stats.PercentileNearestRank([]float64{1, 2, 3, 4, 5}, -0.01)
	if err == nil {
		t.Errorf("Should have returned an percentage must be above 0 error")
	}

	_, err = stats.PercentileNearestRank([]float64{1, 2, 3, 4, 5}, 110)
	if err == nil {
		t.Errorf("Should have returned an percentage must not be above 100 error")
	}

	_, err = stats.PercentileNearestRank([]float64{1, 2, 3, 4, 5}, math.NaN())
	if err != stats.BoundsErr {
		t.Errorf("NaN percentage didn't return expected error; got %v", err)
	}

}

func TestPercentileNearestRankFractionalPercent(t *testing.T) {
	// Percents in steps of 0.1 on 1..n: the rank is ceil(k*n/1000) for
	// p = k/10. The product n*p/100 rounds, and 64.4% of 250 gave 162.
	for n := 1; n <= 150; n++ {
		data := make(stats.Float64Data, n)
		for i := range data {
			data[i] = float64(i + 1)
		}
		for k := 1; k <= 1000; k++ {
			want := float64((k*n + 999) / 1000)
			got, err := stats.PercentileNearestRank(data, float64(k)/10)
			if err != nil || got != want {
				t.Fatalf("n=%d p=%v: got (%v, %v), want %v", n, float64(k)/10, got, err, want)
			}
		}
	}

	for _, c := range []struct {
		n       int
		percent float64
		want    float64
	}{
		{250, 64.4, 161},  // 64.4% of 250 is 161 exactly
		{1000, 99.9, 999}, // 99.9% of 1000 is 999 exactly
	} {
		data := make(stats.Float64Data, c.n)
		weights := make(stats.Float64Data, c.n)
		for i := range data {
			data[i], weights[i] = float64(i+1), 1
		}
		got, err := stats.PercentileNearestRank(data, c.percent)
		if err != nil || got != c.want {
			t.Errorf("1..%d p=%v: got (%v, %v), want %v", c.n, c.percent, got, err, c.want)
		}
		// Equal weights give the same rank
		w, _ := stats.PercentileWeighted(data, weights, c.percent)
		if w != got {
			t.Errorf("1..%d p=%v: PercentileWeighted gave %v, PercentileNearestRank %v", c.n, c.percent, w, got)
		}
	}
}

func BenchmarkPercentileNearestRankSmallFloatSlice(b *testing.B) {
	for i := 0; i < b.N; i++ {
		benchmarkSink, _ = stats.PercentileNearestRank(makeFloatSlice(5), 50)
	}
}

func BenchmarkPercentileNearestRankLargeFloatSlice(b *testing.B) {
	lf := makeFloatSlice(100000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkSink, _ = stats.PercentileNearestRank(lf, 50)
	}
}

func TestPercentile_ExtremeValues(t *testing.T) {
	large := math.Ldexp(1, 1023)
	for _, test := range []struct {
		name          string
		input         []float64
		percent, want float64
	}{
		{"maximum midpoint", []float64{-math.MaxFloat64, math.MaxFloat64}, 50, 0},
		{"large lower quartile", []float64{-large, large}, 25, -large / 2},
		{"large midpoint", []float64{-large, large}, 50, 0},
		{"large upper quartile", []float64{-large, large}, 75, large / 2},
		{"underflowed rank", []float64{-large, large}, math.SmallestNonzeroFloat64, -large},
		{"exact interior rank", []float64{-math.MaxFloat64, -large, math.MaxFloat64}, 50, -large},
		{"upper endpoint", []float64{-large, large}, 100, large},
		{"equal large values", []float64{large, large}, 50, large},
		{"equal subnormal values", []float64{math.SmallestNonzeroFloat64, math.SmallestNonzeroFloat64}, 50, math.SmallestNonzeroFloat64},
		{"ordinary values", []float64{0, 10}, 40, 4},
		{"exact rank beside infinity", []float64{1, 2, math.Inf(1)}, 50, 2},
		{"negative infinity endpoint", []float64{-math.Inf(1), 5}, 50, math.Inf(-1)},
		{"positive infinity endpoint", []float64{5, math.Inf(1)}, 50, math.Inf(1)},
		{"equal positive infinities", []float64{math.Inf(1), math.Inf(1)}, 50, math.Inf(1)},
		{"equal negative infinities", []float64{math.Inf(-1), math.Inf(-1)}, 50, math.Inf(-1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			original := append([]float64(nil), test.input...)
			got, err := stats.Percentile(test.input, test.percent)
			if err != nil || got != test.want {
				t.Errorf("Percentile(%v, %v) = %v, %v; want %v, nil", test.input, test.percent, got, err, test.want)
			}
			if !reflect.DeepEqual(test.input, original) {
				t.Error("Percentile changed its input")
			}
		})
	}
}
