package helper

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/spin"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// memoryOf returns the megabytes that a process takes.
func memoryOf(tb testing.TB, pid int) int {
	tb.Helper()
	if runtime.GOOS == "windows" {
		out, err := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/FO", "CSV", "/NH").Output()
		must(tb, err)
		fields := strings.Split(strings.TrimSpace(string(out)), `","`)
		n, err := strconv.Atoi(regexp.MustCompile(`\D`).ReplaceAllString(fields[len(fields)-1], ""))
		must(tb, err)
		return n >> 10
	}
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	must(tb, err)
	kilobytes := regexp.MustCompile(`VmRSS:\s+(\d+)`).FindSubmatch(status)
	n, err := strconv.Atoi(string(kilobytes[1]))
	must(tb, err)
	return n >> 10
}

// TestSpeedOfTerrain logs what the machine gives. It needs GOPHER_PERF.
func TestSpeedOfTerrain(t *testing.T) {
	if os.Getenv("GOPHER_PERF") == "" {
		t.Skip("GOPHER_PERF is not set")
	}
	side, most := number(t, "GOPHER_TERRAIN_SIDE", 16), number(t, "GOPHER_TERRAIN_ASKED", 0)
	eachEdition(t, func(t *testing.T, e edition) {
		for _, threads := range []int{2, 4, 6} {
			for _, dim := range []key.Key{"minecraft:overworld", "minecraft:the_nether", "minecraft:the_end"} {
				t.Run(fmt.Sprintf("%d/%s", threads, dim[len("minecraft:"):]), func(t *testing.T) {
					h := e.helper(t, func(o *Options) {
						o.Threads = threads
						o.Heap = func() int64 { return int64(number(t, "GOPHER_TERRAIN_HEAP", 768)) << 20 }
					})
					e.open(t, h, t.TempDir())
					d := dimension(t, e.data, dim)
					asked := most
					if asked == 0 {
						asked = h.Parallel()
					}
					run := func(from int32, side int) time.Duration {
						start := time.Now()
						places := square(side)
						for i := range places {
							places[i].X += from
						}
						e.generate(t, h, d, places, asked, func(c *world.Column, _ []*nbt.Compound) { c.Release() })
						return time.Since(start)
					}
					first := run(0, 1)
					cold := run(100, side)
					start := time.Now()
					warm := run(200, side)
					n := float64(side * side)
					t.Logf("%d asked at once: first chunk after %v, then %.0f chunks/s, later %.0f chunks/s in %v, %d MB", asked, first.Round(time.Millisecond),
						n/cold.Seconds(), n/warm.Seconds(), time.Since(start).Round(time.Second), memoryOf(t, h.session.child.PID()))
				})
			}
		}
	})
}

// TestSpeedOfUpgrades logs how fast finished chunks of the worlds below GOPHER_OLD_WORLDS come. It needs GOPHER_PERF.
func TestSpeedOfUpgrades(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(os.Getenv("GOPHER_OLD_WORLDS"), "*", "r.*.mca"))
	must(t, err)
	if os.Getenv("GOPHER_PERF") == "" || len(files) == 0 {
		t.Skip("GOPHER_PERF or GOPHER_OLD_WORLDS is not set")
	}
	eachEdition(t, func(t *testing.T, e edition) {
		for _, file := range files {
			places := finishedIn(t, file)
			if len(places) < 50 {
				continue
			}
			dir, dim := t.TempDir(), key.Key("minecraft:overworld")
			e.place(t, dir, dim, file)
			h := e.helper(t, func(o *Options) { o.Threads = 2 })
			e.open(t, h, dir)
			saved := e.chunks(t, dir, h)
			d := dimension(t, e.data, dim)
			load(t, saved, d, places[0]).Release()
			start := time.Now()
			var group sync.WaitGroup
			room := make(chan struct{}, 2) // as many as the background of a server with 8 processors
			for _, p := range places[1:] {
				room <- struct{}{}
				group.Go(func() {
					defer func() { <-room }()
					if c, _, err := saved.Load(t.Context(), d, p); err != nil {
						t.Error(err)
					} else {
						c.Release()
					}
				})
			}
			group.Wait()
			t.Logf("%s: %.0f chunks/s", filepath.Base(filepath.Dir(file)), float64(len(places)-1)/time.Since(start).Seconds())
		}
	})
}

// TestTickBesidesTerrain logs how much later a tick starts and ends while the helper has all it can do. It needs GOPHER_PERF.
func TestTickBesidesTerrain(t *testing.T) {
	if os.Getenv("GOPHER_PERF") == "" {
		t.Skip("GOPHER_PERF is not set")
	}
	eachEdition(t, func(t *testing.T, e edition) {
		for _, threads := range []int{2, 4} {
			h := e.helper(t, func(o *Options) { o.Threads = threads })
			e.open(t, h, t.TempDir())
			d := dimension(t, e.data, "minecraft:overworld")
			phase, _ := work.Split(runtime.GOMAXPROCS(0))
			pool := work.NewPool(phase)
			t.Logf("%d threads: nothing else: %v", threads, pulse(pool, 150))
			ctx, cancel := context.WithCancel(t.Context())
			var group sync.WaitGroup
			var made atomic.Int32
			for i := range h.Parallel() {
				group.Go(func() {
					for n := int32(0); ctx.Err() == nil; n++ {
						if c, _, err := h.Generate(ctx, d, geom.ChunkPos{X: n, Z: int32(i)}); err == nil {
							made.Add(1)
							c.Release()
						}
					}
				})
			}
			for made.Load() < 200 {
				time.Sleep(10 * time.Millisecond)
			}
			before := made.Load()
			start := time.Now()
			t.Logf("%d threads: with terrain: %v, %.0f chunks/s", threads, pulse(pool, 150), float64(made.Load()-before)/time.Since(start).Seconds())
			cancel()
			group.Wait()
			pool.Close()
			must(t, h.Close())
		}
	})
}

// pulse runs a phase that takes 10 ms on every worker 20 times a second.
func pulse(pool *work.PhasePool, n int) string {
	var late, long []time.Duration
	next := time.Now()
	for range n {
		next = next.Add(50 * time.Millisecond)
		time.Sleep(time.Until(next) - 2*time.Millisecond)
		for time.Now().Before(next) {
			runtime.Gosched()
		}
		start := time.Now()
		late = append(late, start.Sub(next))
		pool.Do(pool.Workers()*20, pool.Workers(), func(int, int) {
			for end := time.Now().Add(500 * time.Microsecond); time.Now().Before(end); {
				spin.Pause(8)
			}
		})
		long = append(long, time.Since(start))
	}
	slices.Sort(late)
	slices.Sort(long)
	return fmt.Sprintf("start late p50 %v p99 %v, 10 ms phase takes p50 %v p99 %v", late[n/2], late[n*99/100], long[n/2], long[n*99/100])
}
