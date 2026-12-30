package stats_test

import (
	"math/rand"
	"sync"
	"testing"

	"github.com/montanaflynn/stats"
)

// The sampling functions must not draw from the global math/rand source,
// which would change every later value a caller reads from it. The
// package draws only from its own rng (random.go), so this is a
// regression guard against a top-level rand call sneaking in.
//
// Since Go 1.24 rand.Seed is a no-op, so the global stream cannot be
// reset mid-test (the original Seed(42)/read/call/read check relied on
// that). Instead go.mod's godebug randautoseed=0 makes the global
// stream the deterministic Seed(1) sequence, a local source predicts
// it, and the test verifies a library call leaves the stream exactly
// one step further.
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
		// The suite may have consumed global values before this test, so
		// align a local source with the stream: advance it until it
		// reproduces the value the global source just returned. With a
		// fresh stream that is the first value; the bound catches a
		// stream that has drifted off the deterministic sequence (for
		// example if the godebug directive stops applying).
		local := rand.New(rand.NewSource(1))
		seen := rand.Int63()
		for i := 0; local.Int63() != seen; i++ {
			if i >= 1<<20 {
				t.Fatalf("%s: global math/rand stream is not the deterministic randautoseed sequence", name)
			}
		}

		// Both sources are at the same position. The call must not draw
		// from the global source, so the next value read from it must be
		// the one the untouched local source yields.
		call()
		if got, want := rand.Int63(), local.Int63(); got != want {
			t.Errorf("%s drew from the global math/rand source", name)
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
