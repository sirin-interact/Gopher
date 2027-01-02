package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// hitNote is what a plugin may hear of a hit besides its type.
type hitNote struct {
	manner Manner
	block  geom.BlockPos
}

type listensToAll struct {
	Quiet
	hits map[entity.ID][]hitNote
	born map[entity.ID]Reason

	pushes map[entity.ID][]Shove
}

func (x *listensToAll) Shoving(e, _ *entity.Entity, why Shove, _ float64, push geom.Vec3) (geom.Vec3, bool) {
	x.pushes[e.ID] = append(x.pushes[e.ID], why)
	return push, true
}

func (x *listensToAll) Hurting(e *entity.Entity, h *Hit) bool {
	x.hits[e.ID] = append(x.hits[e.ID], hitNote{h.Manner, h.Block})
	return true
}

func (x *listensToAll) Spawning(e *entity.Entity, _ *tick.Level, why Reason) bool {
	x.born[e.ID] = why
	return true
}

func listens(b *lab) *listensToAll {
	x := &listensToAll{hits: map[entity.ID][]hitNote{}, born: map[entity.ID]Reason{}, pushes: map[entity.ID][]Shove{}}
	b.env.Listener = x
	return x
}

// first returns the first hit at somebody, which has to come soon.
func (x *listensToAll) first(b *lab, what string, e *entity.Entity) hitNote {
	b.t.Helper()
	b.until(what, 200, func() bool { return len(x.hits[e.ID]) > 0 })
	return x.hits[e.ID][0]
}

func TestHitsTellTheirManner(t *testing.T) {
	b := newMeadow(t, nil)
	x := listens(b)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	b.Look(p.Entity, geom.Rot{Yaw: 180})
	e, m := b.put("cow", 0.5, 64, 0.5)
	beside, n := b.put("cow", 1.6, 64, 0.5)
	m.Still, n.Still = true, true
	b.hold(p, "iron_sword", 1)
	b.pass(3)
	p.swung, p.Fallen, p.Body.OnGround = 100, 0, true
	equal(t, "Anna hits", b.Attack(p, e), true)
	equal(t, "a blow", x.first(b, "the blow", e), hitNote{})
	equal(t, "its sweep", x.first(b, "the sweep", beside), hitNote{manner: Swept})
	equal(t, "pushes by the blow", slices.Equal(x.pushes[e.ID], []Shove{ShovedByHit}), true)
	equal(t, "pushes by the sweep", slices.Equal(x.pushes[beside.ID], []Shove{ShovedByHit, ShovedBySweep}), true)

	sick, _ := b.put("cow", 20.5, 64, 0.5)
	b.afflict(sick, "poison", 0, 30)
	equal(t, "poison", x.first(b, "the poison", sick), hitNote{manner: Poisoned})

	heated, _ := b.put("cow", 30.5, 64, 0.5)
	in := hurtLater(heated.ID, b.Damage(onFire).Type, 1)
	in.Expect = registry.State(Melted)
	b.commitDamage(nil, b.level, &in)
	equal(t, "warmth", x.first(b, "the warmth", heated), hitNote{manner: Melted})
}

func TestBlocksThatHurtAreNamed(t *testing.T) {
	b := newMeadow(t, nil)
	x := listens(b)
	spines, floor, bed := geom.BlockPos{X: 20, Y: 64}, geom.BlockPos{X: 30, Y: 63}, geom.BlockPos{X: -20, Y: 64}
	b.place(spines.X, spines.Y, spines.Z, spines.X, spines.Y, spines.Z, "cactus")
	b.place(floor.X-1, floor.Y, floor.Z-1, floor.X+1, floor.Y, floor.Z+1, "magma_block")
	b.place(bed.X, bed.Y, bed.Z, bed.X, bed.Y, bed.Z, "cactus")
	pricked, _ := b.put("cow", 20.5, 64, 0.5)
	equal(t, "a cactus", x.first(b, "the cactus", pricked), hitNote{Touched, spines})
	burned, _ := b.put("cow", 30.5, 64, 0.5)
	equal(t, "magma", x.first(b, "the magma", burned), hitNote{Touched, floor})
	p, _ := b.join("Anna", -19.5, 64, 0.5)
	equal(t, "a cactus around a player", x.first(b, "her cactus", p.Entity), hitNote{Touched, bed})
}

// TestMountsSayWhatTheyAre lets a small zombie look for a chicken until it gets a new one.
func TestMountsSayWhatTheyAre(t *testing.T) {
	b := newMeadow(t, nil)
	x := listens(b)
	e, m := b.put("zombie", 0.5, 64, 0.5)
	b.SetGrowth(e, -childhood)
	for range 10_000 {
		m.mind.mounts = true
		if zombieRides(b.Entities, e, m); e.Vehicle != 0 {
			break
		}
	}
	if e.Vehicle == 0 {
		t.Fatal("it does not get a chicken")
	}
	equal(t, "the chicken comes", x.born[e.Vehicle], Mounted)
}

// launches writes down how beings are pushed.
type launches struct {
	Quiet
	why  []Shove
	push []geom.Vec3
}

func (x *launches) Shoving(e, _ *entity.Entity, why Shove, _ float64, push geom.Vec3) (geom.Vec3, bool) {
	if _, ok := e.Logic.(*Mob).Nature.(*SulfurCube); ok {
		x.why, x.push = append(x.why, why), append(x.push, push)
	}
	return push, true
}

// TestSweepsLaunchCubes: a cube with a block in it flies because of a sweep, too. Measured on Paper.
func TestSweepsLaunchCubes(t *testing.T) {
	for _, v := range []string{"26.3", "26.4.1"} {
		b, _ := newSpellLab(t, v)
		b.place(-16, 63, -16, 16, 63, 16, "stone")
		for _, c := range []struct {
			yaw  float32
			push []geom.Vec3
		}{
			{0, []geom.Vec3{{X: 0.09764, Y: 0.0576, Z: 0.01633}, {X: 0.07533, Y: 0.0576, Z: 0.06424}}},
			{20, []geom.Vec3{{X: 0.09146, Y: 0.0576, Z: -0.03789}, {X: 0.08704, Y: 0.0576, Z: 0.04718}}},
		} {
			b.env.Listener = Quiet{}
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			p.Inventory.Set(p.Held, b.with(b.stack("diamond_sword", 1), "minecraft:enchantments", nbt.NewCompound().Put("minecraft:knockback", int32(2)))) // counts for the victim alone
			cow, n := b.put("cow", 0.5, 64, 2.5)
			cube, m := b.put("sulfur_cube", 1.7, 64, 2.5)
			n.Still, m.Still = true, true
			b.SetGrowth(cube, 0)
			b.sulfurSwallows(cube, m, b.stack("stone", 1))
			b.pass(3)
			x := &launches{}
			b.env.Listener = x
			b.Look(p.Entity, geom.Rot{Yaw: c.yaw})
			p.swung, p.Fallen, p.Body.OnGround = 100, 0, true
			equal(t, "Anna hits", b.Attack(p, cow), true)
			if !slices.Equal(x.why, []Shove{ShovedByHit, ShovedBySweep}) {
				t.Fatalf("%s: the cube is pushed by %v", v, x.why)
			}
			for i, want := range c.push {
				if got := x.push[i]; between(got, want) > 1e-8 {
					t.Errorf("%s, yaw %v: push %d is %v, want %v", v, c.yaw, i, got, want)
				}
			}
			for _, e := range []*entity.Entity{cow, cube, p.Entity} {
				b.exit(e, entity.Discarded)
			}
		}
	}
}
