package clock

import (
	"testing"
	"time"
)

func TestNowIsPrecise(t *testing.T) {
	smallest := time.Hour
	last := Now()
	for range 100_000 {
		now := Now()
		if now < last {
			t.Fatalf("went back from %v to %v", last, now)
		}
		if now > last {
			smallest = min(smallest, now-last)
		}
		last = now
	}
	if smallest > 10*time.Microsecond {
		t.Fatalf("smallest step is %v", smallest)
	}
}

func TestNowMatchesWallClock(t *testing.T) {
	wall, start := time.Now(), Now()
	time.Sleep(200 * time.Millisecond)
	mine, theirs := Now()-start, time.Since(wall)
	if d := (mine - theirs).Abs(); d > 20*time.Millisecond {
		t.Fatalf("measured %v while time.Since says %v", mine, theirs)
	}
}

func TestNowDoesNotAllocate(t *testing.T) {
	if n := testing.AllocsPerRun(1000, func() { Now() }); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func BenchmarkNow(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		Now()
	}
}
