package feature

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const clayDisk = `{"type":"disk","half_height":1,"radius":{"type":"uniform","max_inclusive":3,"min_inclusive":2},
	"state_provider":{"id":"minecraft:clay"},"target":{"type":"matching_blocks","blocks":["minecraft:stone","minecraft:clay"]}}`

func diskOf(tb testing.TB, changes ...string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(clayDisk)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// A disk fills a round of the ground with clay, and nothing outside of its radius or above its height.
func TestDiskFillsARoundOfGround(t *testing.T) {
	f := realFacts(t)
	clay := parse(t, f, "minecraft:clay")
	d, total := diskOf(t), 0
	for seed := range int64(20) {
		a := flatArea(f, 60)
		if !d.Place(a, random.NewXoroshiro(seed), 8, 58, 8) {
			t.Fatalf("seed %d: no disk", seed)
		}
		l := a.ofBlock(clay)
		if len(l) < 39 || len(l) > 87 { // 13 and 29 columns of three blocks
			t.Errorf("seed %d: %d blocks of clay", seed, len(l))
		}
		for _, p := range l {
			dx, dz := p[0]-8, p[2]-8
			if dx*dx+dz*dz > 9 || p[1] < 57 || p[1] > 59 {
				t.Errorf("seed %d: clay at %v", seed, p)
			}
		}
		total += len(l)
	}
	if total < 20*39 || total > 20*87 {
		t.Errorf("%d blocks of clay in 20, want %d to %d", total, 20*39, 20*87)
	}
}

// What the JSON asks for decides how much and what a disk puts.
func TestDiskFields(t *testing.T) {
	f := realFacts(t)
	for _, c := range []struct {
		name     string
		changes  []string
		wants    string
		places   bool
		min, max int // of 20 disks
	}{
		{"three layers high", nil, "clay", true, 20 * 39, 20 * 87},
		{"seven layers high", []string{`"half_height":1`, `"half_height":3`}, "clay", true, 20 * 7 * 13, 20 * 7 * 29},
		{"radius of five", []string{`"max_inclusive":3,"min_inclusive":2`, `"max_inclusive":5,"min_inclusive":5`}, "clay", true, 20 * 3 * 81, 20 * 3 * 81},
		{"radius of one", []string{`"max_inclusive":3,"min_inclusive":2`, `"max_inclusive":1,"min_inclusive":1`}, "clay", true, 20 * 3 * 5, 20 * 3 * 5},
		{"gravel as the target", []string{`"minecraft:stone"`, `"minecraft:gravel"`}, "clay", false, 0, 0},
		{"gold instead of clay", []string{`"minecraft:clay"`, `"minecraft:gold_block"`}, "gold_block", true, 20 * 39, 20 * 87},
	} {
		n, one := 0, diskOf(t, c.changes...)
		wanted := parse(t, f, "minecraft:"+c.wants)
		for seed := range int64(20) {
			a := flatArea(f, 60)
			if c.places && !one.Place(a, random.NewXoroshiro(seed), 8, 58, 8) {
				t.Errorf("%s, seed %d: nothing", c.name, seed)
			}
			n += len(a.ofBlock(wanted))
		}
		if n < c.min || n > c.max {
			t.Errorf("%s: %d blocks in 20, want %d to %d", c.name, n, c.min, c.max)
		}
	}
}

// Where nothing of the ground is the target nothing changes at all.
func TestDiskStopsWhenNothingMatches(t *testing.T) {
	f := realFacts(t)
	for _, c := range []struct {
		name    string
		feature Feature
		y       int32
	}{
		{"gravel where there is stone", diskOf(t, `"minecraft:stone"`, `"minecraft:gravel"`), 58},
		{"above the world", diskOf(t), 400},
	} {
		a := flatArea(f, 60)
		before := keepArea(a)
		if c.feature.Place(a, random.NewXoroshiro(1), 8, c.y, 8) {
			t.Errorf("%s: a disk", c.name)
		}
		if !before.sameArea(a) {
			t.Errorf("%s: something changed", c.name)
		}
	}
}

func TestDiskTakesNoMemory(t *testing.T) {
	f := realFacts(t)
	d, a, r := diskOf(t), flatArea(f, 60), random.NewXoroshiro(1)
	if n := testing.AllocsPerRun(50, func() { d.Place(a, r, 8, 58, 8) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkDisk(b *testing.B) {
	f := realFacts(b)
	d, a, r := diskOf(b), flatArea(f, 60), random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		d.Place(a, r, 8, 58, 8)
	}
}
