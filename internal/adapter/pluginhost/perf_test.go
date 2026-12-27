package pluginhost

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
)

// checkTime fails on a missed budget only on a quiet machine, which GOPHER_PERF=1 declares.
func checkTime(t *testing.T, what string, got, budget time.Duration) {
	t.Helper()
	t.Logf("%-40s %10v  budget %v", what, got, budget)
	if got > budget && os.Getenv("GOPHER_PERF") == "1" {
		t.Errorf("%s takes %v, the budget is %v", what, got, budget)
	}
}

func median(n int, f func()) time.Duration { return quantile(n, 0.5, f) }

func quantile(n int, q float64, f func()) time.Duration {
	took := make([]time.Duration, n)
	for i := range took {
		start := now()
		f()
		took[i] = now() - start
	}
	slices.Sort(took)
	return took[int(float64(n)*q)]
}

// TestBudgets measures with 1, 2, 4 and 8 CPUs for both processes together.
func TestBudgets(t *testing.T) {
	if testing.Short() {
		t.Skip("measures for some seconds")
	}
	for _, cpus := range []int{1, 2, 4, 8} {
		if cpus > runtime.NumCPU() {
			continue
		}
		t.Run(fmt.Sprint(cpus, " CPUs"), func(t *testing.T) {
			restore := limitCPUs(t, cpus)
			defer restore()
			defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(cpus))
			c := &core{}
			j := startJVM(t, c)
			c.host = j.Host
			defer j.stop()

			with, without, move := &event.BlockBreak{}, &event.BlockBreak{}, &event.PlayerMove{}
			j.ask("ops 5")
			warm := 20000
			if cpus <= 2 {
				warm = 4000
			}
			for range warm {
				j.Fire(with)
				j.Fire(move)
			}
			tick := func() {
				for range 20 {
					j.Fire(with)
				}
			}
			budget := 200 * time.Microsecond
			if cpus <= 2 {
				budget = 2 * time.Millisecond
			}
			ticks := func(n int) (took []time.Duration) {
				for range n {
					time.Sleep(20 * time.Millisecond)
					j.Prewake()
					for start := now(); now()-start < 200*time.Microsecond; {
						procyield(10)
					}
					start := now()
					tick()
					took = append(took, now()-start)
				}
				slices.Sort(took)
				return took
			}(60)
			checkTime(t, "20 events x 5 calls in a tick, p50", ticks[len(ticks)/2], budget)
			t.Logf("%-40s %10v", "same, p90", ticks[len(ticks)*9/10])
			t.Logf("%-40s %10v", "same without pause between ticks, p50", median(200, tick))

			j.ask("ops 0")
			for range 200 {
				j.Fire(without)
			}
			hot := time.Microsecond
			if cpus <= 2 {
				hot = 50 * time.Microsecond
			}
			checkTime(t, "event without calls, hot, p50", median(4000, func() { j.Fire(without) }), hot)
			checkTime(t, "PlayerMove with an empty handler, p50", median(4000, func() { j.Fire(move) }), 2*hot)
			if cpus > 2 {
				nanos := func(line string) time.Duration {
					v, err := strconv.ParseFloat(j.ask("%s", line), 64)
					if err != nil {
						t.Fatal(err)
					}
					return time.Duration(math.Ceil(v))
				}
				checkTime(t, "block read from a copied section", nanos("reads 5000000"), 10*time.Nanosecond)
				checkTime(t, "copying a section", nanos("fetches 5000"), 5*time.Microsecond)
			}
			t.Logf("%-40s %10v", "one call of an op, inside a handler", func() time.Duration {
				start := now()
				j.ask("get 20000")
				return (now() - start) / 20000
			}())
		})
	}
}

func BenchmarkFire(b *testing.B) {
	c := &core{}
	j := startJVM(b, c)
	for _, ops := range []int{0, 5} {
		b.Run(fmt.Sprint(ops, " ops"), func(b *testing.B) {
			j.ask("ops %d", ops)
			e := &event.BlockBreak{}
			b.ReportAllocs()
			for b.Loop() {
				j.Fire(e)
			}
		})
	}
}
