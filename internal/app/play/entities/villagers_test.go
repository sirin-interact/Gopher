package entities

import (
	"cmp"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const restFrom, restUntil = 12000, 10 // times of the day

// inVillages runs a test in every version, by day on a meadow with a bell in its middle.
func inVillages(t *testing.T, test func(t *testing.T, b *lab, sky *testSky, bell *bobberFeels)) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			sky, bell := &testSky{day: 2500}, &bobberFeels{}
			b := newPackLab(t, v, sky)
			b.farmLand(4)
			b.SetFeeling(bell)
			b.place(0, 64, 0, 0, 64, 0, "bell[attachment=floor,facing=north]")
			test(t, b, sky, bell)
		})
	}
}

// villageBed puts a bed with its head at a place.
func (b *lab) villageBed(x, y, z int32) {
	b.place(x, y, z, x, y, z, "red_bed[part=head,facing=south]")
	b.place(x, y, z-1, x, y, z-1, "red_bed[part=foot,facing=south]")
}

func (b *lab) here(x, y, z int32) Spot { return Spot{b.level.Dim.Key, geom.BlockPos{X: x, Y: y, Z: z}} }

func (b *lab) villager(x, z float64) (*entity.Entity, *Mob, *Villager) {
	e, m := b.put("villager", x, 64, z)
	return e, m, m.Nature.(*Villager)
}

// employ lets a villager remember a block to work at, without a ticket.
func (b *lab) employ(e *entity.Entity, block string, at geom.BlockPos) {
	b.t.Helper()
	b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, block)
	villagerOf(e).Mind.Site = Spot{b.level.Dim.Key, at}
}

// works lets a villager work now, wherever it is.
func (b *lab) works(e *entity.Entity) { toils(b.Entities, e, e.Logic.(*Mob), &deed{}) }

// pleased counts how often somebody has shown green particles since quiet.
func (b *lab) pleased(e *entity.Entity) (n int) {
	for _, m := range b.audience.watchers {
		if s, ok := m.(*out.EntityStatus); ok && s.ID == int32(e.ID) && s.Code == b.known.happy {
			n++
		}
	}
	return n
}

func must[T any](v T, _ bool) T { return v }

// TestVillagersHaveRoomForGoals counts them, as a being can only follow so many at once.
func TestVillagersHaveRoomForGoals(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		k := b.kinds[b.Types.ID("minecraft:villager")]
		if n := len(k.goals); n < 10 || n > 32 {
			t.Errorf("%s: %d goals", v, n)
		}
		if !slices.IsSortedFunc(k.goals, func(a, b goal) int { return cmp.Compare(a.rank, b.rank) }) {
			t.Errorf("%s: the goals are in no order", v)
		}
	}
}
