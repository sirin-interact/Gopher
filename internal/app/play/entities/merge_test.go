package entities

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

type holdApart struct {
	Quiet
	calls int
}

func (h *holdApart) Merging(_, _ *entity.Entity) bool { h.calls++; return false }
func (h *holdApart) Fusing(_, _ *entity.Entity) bool  { h.calls++; return false }

func TestFarmMergesInBatches(t *testing.T) {
	h := new(holdApart)
	b := newLab(t, func(env *Env) { env.Listener = h })
	b.rooms[0].set.OrbGroups = 1
	at := geom.Vec3{X: 5, Y: 64, Z: 5}
	stones := b.drop("stone", 2, 5, 64, 5)
	orb := b.newOrb(at, 7)
	b.enter(orb, b.level)
	for range mostCompared {
		b.drop("egg", 1, 5, 64, 5)
		b.drop("stone", 64, 5, 64, 5)
		full := b.newOrb(at, 7)
		full.Logic.(*Orb).Count = math.MaxInt32
		b.enter(full, b.level)
		b.enter(b.newOrb(at, 3), b.level)
	}
	const extra = 3
	for range mostCompared + extra {
		b.drop("stone", 1, 5, 64, 5)
		b.enter(b.newOrb(at, 7), b.level)
	}
	b.mergeItem(b.level, stones.ID)
	equal(t, "item events", h.calls, mostCompared)
	h.calls = 0
	b.mergeOrbs(b.level, orb.ID)
	equal(t, "orb events", h.calls, mostCompared)
	b.env.Listener = Quiet{}
	for _, n := range []int32{0, mostCompared, mostCompared + extra} {
		if n > 0 {
			b.mergeItem(b.level, stones.ID)
			b.mergeOrbs(b.level, orb.ID)
		}
		equal(t, "stones", stones.Logic.(*Item).Stack.Count, 2+n)
		equal(t, "orbs", orb.Logic.(*Orb).Count, 1+n)
	}
}

type mergers struct {
	Quiet
	heap map[*entity.Entity]int
	got  []string
}

func (m *mergers) Merging(from, to *entity.Entity) bool {
	m.got = append(m.got, fmt.Sprintf("merge %d %d", m.heap[from], m.heap[to]))
	return true
}

// TestHeapsFlowTogetherAsOnPaper drops the heaps of a recording and wants the same merges in the same order: for stacks of all sizes, for things that differ in their damage,
// name, owner or who threw them, and across the border of a chunk.
func TestHeapsFlowTogetherAsOnPaper(t *testing.T) {
	file, err := os.ReadFile("testdata/merges.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, heap := range strings.Split(string(file), "\nheap ")[1:] {
		name, lines, _ := strings.Cut(strings.TrimSpace(heap), "\n")
		m := &mergers{heap: map[*entity.Entity]int{}}
		b := newLab(t, func(env *Env) { env.Listener = m })
		b.blocks.Fill(0, 63, 0, 31, 63, 15, "stone")
		var want []string
		number := func(s string) float64 {
			n, err := strconv.ParseFloat(s, 64)
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
		for line := range strings.Lines(lines) {
			w := strings.Fields(line)
			if w[0] == "merge" {
				want = append(want, strings.TrimSpace(line))
				continue
			}
			alike := map[string]string{"dirt": "stone", "bow": "leather_boots"} // the lab has no dirt, and its bows stack
			st := b.stack(alike[w[1]], int32(number(w[2])))
			if n := int32(number(w[5])); n > 0 {
				st = b.with(st, "minecraft:damage", n)
			}
			if w[6] != "-" {
				st = b.with(st, "minecraft:custom_name", w[6])
			}
			e := b.DropItem(b.level, geom.Vec3{X: number(w[3]), Y: 64, Z: number(w[4])}, geom.Vec3{}, st, 10)
			it := e.Logic.(*Item)
			if w[7] != "-" {
				it.Owner = entity.UUID{15: byte(number(w[7]))}
			}
			if w[8] != "-" {
				it.Thrower = entity.UUID{15: byte(number(w[8]))}
			}
			m.heap[e] = len(m.heap)
		}
		b.pass(60)
		if len(want) == 0 || !slices.Equal(m.got, want) {
			t.Errorf("%s: of %d things flow together\n%v, want\n%v", name, len(m.heap), m.got, want)
		}
	}
}

type changeMerge struct{ Quiet }

func (changeMerge) Merging(from, _ *entity.Entity) bool {
	from.Logic.(*Item).Delay = NeverPicked
	return true
}

func (changeMerge) Fusing(from, _ *entity.Entity) bool {
	from.Logic.(*Orb).Value++
	return true
}

func TestMergeListenerChangesCandidate(t *testing.T) {
	b := newLab(t, func(env *Env) { env.Listener = changeMerge{} })
	b.rooms[0].set.OrbGroups = 1
	a, c := b.drop("stone", 2, 5, 64, 5), b.drop("stone", 1, 5, 64, 5)
	b.mergeItem(b.level, a.ID)
	equal(t, "changed stack", alive(c), true)
	equal(t, "unchanged stack", a.Logic.(*Item).Stack.Count, int32(2))
	x, y := b.newOrb(a.Body.Pos, 1), b.newOrb(a.Body.Pos, 1)
	b.enter(x, b.level)
	b.enter(y, b.level)
	b.mergeOrbs(b.level, x.ID)
	equal(t, "changed orb", alive(y), true)
	equal(t, "unchanged orb", x.Logic.(*Orb).Count, int32(1))
}

func TestOrbTargetsAcrossChunksAndTicks(t *testing.T) {
	b := newLab(t, nil)
	a, _ := b.join("Anna", 0.5, 64, 0.5)
	c, _ := b.join("Clara", -1.5, 64, 0.5)
	d, _ := b.join("Dora", 40, 64, 0.5)
	for i := range 16 {
		b.join(fmt.Sprint("Guest", i), 48, 64, 48)
	}
	r, w := b.rooms[0], &b.workers[0]
	gather := func() {
		b.look(r)
		w.enter(b.Entities, r)
		w.gather(tick.RegionKey{})
	}
	check := func(x float64, target, want entity.ID) {
		t.Helper()
		e := b.newOrb(geom.Vec3{X: x, Y: 64, Z: 0.5}, 1)
		n := orbMotion{target: target}
		w.follow(e, &e.Body, &n)
		equal(t, "orb target", n.target, want)
	}
	gather()
	check(-0.5, 0, a.ID) // same distance, across the chunk boundary
	check(32, 0, 0)      // exactly at the search radius
	check(32.01, 0, d.ID)
	check(-0.5, c.ID, c.ID) // an existing target stays
	a.Health = 0
	gather()
	check(-0.5, a.ID, c.ID)
	b.SetMode(c, Spectator)
	gather()
	check(-0.5, c.ID, 0)
}

// A listener can keep a farm full even though every pair could merge.
func BenchmarkFarmMerges(b *testing.B) {
	for _, n := range []int{8, 1024} {
		b.Run(fmt.Sprint("items/", n), func(b *testing.B) {
			h := new(holdApart)
			lab := newLab(b, func(env *Env) { env.Listener = h })
			lab.rooms[0].set.WalledMerge = true
			e := lab.drop("stone", 1, 5, 64, 5)
			for range n {
				lab.drop("stone", 1, 5.4, 64, 5)
			}
			b.ReportAllocs()
			for b.Loop() {
				lab.mergeItem(lab.level, e.ID)
			}
			b.ReportMetric(float64(h.calls)/float64(b.N), "events/op")
		})
		b.Run(fmt.Sprint("orbs/", n), func(b *testing.B) {
			h := new(holdApart)
			lab := newLab(b, func(env *Env) { env.Listener = h })
			lab.rooms[0].set.OrbGroups = 1
			at := geom.Vec3{X: 5, Y: 64, Z: 5}
			e := lab.newOrb(at, 1)
			lab.enter(e, lab.level)
			for range n {
				lab.enter(lab.newOrb(at, 1), lab.level)
			}
			b.ReportAllocs()
			for b.Loop() {
				lab.mergeOrbs(lab.level, e.ID)
			}
			b.ReportMetric(float64(h.calls)/float64(b.N), "events/op")
		})
	}
	b.Run("mixed", func(b *testing.B) {
		lab := newLab(b, nil)
		lab.rooms[0].set.WalledMerge = true
		e := lab.drop("stone", 1, 5, 64, 5)
		for range 1024 {
			lab.drop("egg", 1, 5.4, 64, 5)
		}
		// A partner seen on the worker can disappear before the tick thread gets to it.
		b.ReportAllocs()
		for b.Loop() {
			lab.mergeItem(lab.level, e.ID)
		}
	})
}

func BenchmarkFarmAttraction(b *testing.B) {
	for _, n := range []int{1, 128} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			lab := newLab(b, nil)
			for i := range n {
				lab.join(fmt.Sprint("Guest", i), 48+float64(i%32), 64, 48)
			}
			r, w := lab.rooms[0], &lab.workers[0]
			lab.look(r)
			w.enter(lab.Entities, r)
			e := lab.newOrb(geom.Vec3{X: 5, Y: 64, Z: 5}, 1)
			b.ReportAllocs()
			for b.Loop() {
				w.gather(tick.RegionKey{})
				for range partSize {
					w.follow(e, &e.Body, &orbMotion{})
				}
			}
		})
	}
}

// BenchmarkFarmSweep lets every merge through. Count both stacks and points after the whole heap has had a turn.
func BenchmarkFarmSweep(b *testing.B) {
	const n = 1024
	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		lab := newLab(b, nil)
		lab.rooms[0].set.WalledMerge = true
		lab.rooms[0].set.OrbGroups = 1
		var items, orbs [n]entity.ID
		for i := range n {
			x := 5 + float64(i%5)/10
			items[i] = lab.drop("stone", 1, x, 64, 5).ID
			e := lab.newOrb(geom.Vec3{X: x, Y: 64, Z: 5}, 7)
			lab.enter(e, lab.level)
			orbs[i] = e.ID
		}
		b.StartTimer()
		for i := range n {
			lab.mergeItem(lab.level, items[i])
			lab.mergeOrbs(lab.level, orbs[i])
		}
		b.StopTimer()
		left, points := lab.things()
		if left["minecraft:stone"] != n || points != 7*n || lab.rooms[0].ents.Len() != n/64+1 {
			b.Fatalf("left %v XP %d entities %d", left, points, lab.rooms[0].ents.Len())
		}
		b.StartTimer()
	}
}
