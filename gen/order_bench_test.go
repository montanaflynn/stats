package gen_test

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/montanaflynn/stats"
	"github.com/montanaflynn/stats/gen"
)

var (
	medianSink    uint32
	medianErrSink error
)

// BenchmarkMedianUint32 compares native median with conversion through the
// root API. The preconverted case isolates the cost of the root call.
func BenchmarkMedianUint32(b *testing.B) {
	for _, size := range []int{8, 1024, 1 << 20} {
		random := rand.New(rand.NewSource(1))
		input := make([]uint32, size)
		for i := range input {
			input[i] = random.Uint32()
		}
		preconverted := medianInputToFloat64(input)

		cases := []struct {
			method string
			run    func() (uint32, error)
		}{
			{"manual", func() (uint32, error) {
				value, err := stats.Median(medianInputToFloat64(input))
				return uint32(value), err
			}},
			{"gen", func() (uint32, error) { return gen.Median(input) }},
			{"preconverted", func() (uint32, error) {
				value, err := stats.Median(preconverted)
				return uint32(value), err
			}},
		}
		for _, tc := range cases {
			name := fmt.Sprintf("n=%d/method=%s", size, tc.method)
			b.Run(name, func(b *testing.B) {
				if _, err := tc.run(); err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					medianSink, medianErrSink = tc.run()
				}
			})
		}
	}
}

func medianInputToFloat64(input []uint32) stats.Float64Data {
	converted := make(stats.Float64Data, len(input))
	for i, value := range input {
		converted[i] = float64(value)
	}
	return converted
}
