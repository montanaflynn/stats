package stats_test

import (
	"math/rand"
	"sync"
	"testing"

	"github.com/montanaflynn/stats"
)

// The sampling functions must not reseed the global math/rand source, which
// would discard a seed the caller set and change every later rand call.
func TestRandomFunctionsLeaveGlobalSourceAlone(t *testing.T) {
	data := stats.Float64Data{1, 2, 3, 4, 5}
	for name, call := range map[string]func(){
		"Sample":           func() { _, _ = stats.Sample(data, 3, false) },
		"SampleReplace":    func() { _, _ = stats.Sample(data, 3, true) },
		"StableSample":     func() { _, _ = stats.StableSample(data, 3) },
		"NormSample":       func() { stats.NormSample(0, 1, 3) },
		"NormPpfRvs":       func() { stats.NormPpfRvs(0, 1, 3) },
		"NormBoxMullerRvs": func() { stats.NormBoxMullerRvs(0, 1, 3) },
	} {
		rand.Seed(42)
		want := rand.Int63()
		rand.Seed(42)
		call()
		if got := rand.Int63(); got != want {
			t.Errorf("%s changed the global math/rand state", name)
		}
	}
}

func TestRandomFunctionsConcurrent(t *testing.T) {
	data := stats.Float64Data{1, 2, 3, 4, 5}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				_, _ = stats.Sample(data, 3, j%2 == 0)
				_, _ = stats.StableSample(data, 3)
				stats.NormPpfRvs(0, 1, 2)
				stats.NormBoxMullerRvs(0, 1, 2)
			}
		}()
	}
	wg.Wait()
}
