package entities

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// fireWarden decides about everything that begins to burn down.
type fireWarden struct {
	Quiet
	asked  []int32
	fuse   int32 // another one, unless it is 0
	does   func(e *entity.Entity)
	refuse bool
}

func (x *fireWarden) Igniting(e *entity.Entity, fuse *int32) bool {
	if x.asked = append(x.asked, *fuse); x.fuse != 0 {
		*fuse = x.fuse
	}
	if x.does != nil {
		x.does(e)
	}
	return !x.refuse
}

func (x *fireWarden) Kindling(*entity.Entity) bool { return !x.refuse }

func TestIgnitionsAreAskedAbout(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(-16, 63, -16, 16, 63, 16, "stone")
		b.place(0, 64, 0, 0, 64, 0, "activator_rail[powered=true,shape=east_west]")
		p, _ := b.join("Anna", 4.5, 64, 2.5)
		for _, c := range []struct {
			fuse   int32
			refuse bool
			files  bool
			want   int32
		}{{0, false, false, 80}, {200, false, false, 200}, {200, false, true, 200}, {0, true, false, unlit}} {
			x := &fireWarden{fuse: c.fuse, refuse: c.refuse, does: func(e *entity.Entity) {
				if burns := number(b.Save(e), "fuse", unlit); burns != unlit {
					t.Errorf("%+v: it has a fuse of %d before it burns", c, burns)
				}
				if c.files {
					if err := b.Rewrite(e, b.Save(e).Put("fuse", int16(30))); err != nil {
						t.Fatal(err)
					}
				}
			}}
			b.env.Listener = x
			cart := b.lay(t, "tnt_minecart", 0.5, 64.0625, 0.5)
			b.pass(1)
			equal(t, "questions", len(x.asked), 1)
			equal(t, "usual fuse of a minecart", x.asked[0], 80)
			if got := cart.Logic.(*Cart).bomb.fuse; got != c.want && got != c.want-1 {
				t.Errorf("%+v: the minecart has a fuse of %d", c, got)
			}
			b.exit(cart, entity.Discarded)

			if b.Types.ID(key.MC("sulfur_cube")) < 0 {
				continue
			}
			x.asked = nil
			cube, m := b.put("sulfur_cube", 4.5, 64, 0.5)
			s := m.Nature.(*SulfurCube)
			b.SetGrowth(cube, 0)
			b.sulfurSwallows(cube, m, b.stack("tnt", 1))
			usual := s.trait.fuse
			b.hold(p, "flint_and_steel", 1)
			was := p.Inventory.Get(p.Held)
			equal(t, "used by hand", b.Interact(p, cube, Touch{}), true)
			equal(t, "flint and steel as before", p.Inventory.Get(p.Held) == was, false)
			equal(t, "questions about a cube", len(x.asked), 1)
			equal(t, "usual fuse of a cube", x.asked[0], usual)
			want := c.want
			if c.want == 80 {
				want = usual
			}
			equal(t, "fuse of a cube", cube.Logic.(*Mob).Nature.(*SulfurCube).Fuse, want)
			b.exit(cube, entity.Discarded)
		}
	})
}

// TestLitMinecarts has what Paper 1.21.11 and 26.4.1 show of a minecart, and its fuse after the tick in which a rail lights it.
func TestLitMinecarts(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(-16, 63, -16, 16, 63, 16, "stone")
		b.place(0, 64, 0, 0, 64, 0, "activator_rail[powered=true,shape=east_west]")
		b.join("Anna", 4.5, 64, 2.5)
		seen := func(how string, cart *entity.Entity, fuse int32) {
			t.Helper()
			equal(t, how+": fuse", cart.Logic.(*Cart).bomb.fuse, fuse)
			heard := b.soundsOf("entity.tnt.primed")
			if b.shown("TNT_PRIME") != 1 || len(heard) != 1 || heard[0].Source != sourceBlocks {
				t.Errorf("%s: seen %d times, heard %+v", how, b.shown("TNT_PRIME"), heard)
			}
			b.audience.watchers, b.audience.near = nil, nil
		}
		b.audience.watchers, b.audience.near = nil, nil
		cart := b.lay(t, "tnt_minecart", 0.5, 64.0625, 0.5)
		b.pass(1)
		seen("on a rail", cart, 79)
		b.exit(cart, entity.Discarded)
		b.audience.watchers, b.audience.near = nil, nil

		cart = b.lay(t, "tnt_minecart", 4.5, 64, 0.5)
		b.Light(cart, 80)
		seen("by a plugin", cart, 80)
		b.pass(5)
		b.Light(cart, 80)
		seen("again", cart, 80)
		b.pass(1)
		equal(t, "fuse a tick later", cart.Logic.(*Cart).bomb.fuse, 79)
		b.rules.off["minecraft:tnt_explodes"] = true
		b.Light(cart, 80)
		equal(t, "fuse where nothing explodes", cart.Logic.(*Cart).bomb.fuse, 79)
		b.rules.off["minecraft:tnt_explodes"] = false
		b.exit(cart, entity.Discarded)
	})
}

// TestHitsThatLightCubes: whoever is asked about the fuse takes the cube away, or the block out of it.
func TestHitsThatLightCubes(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.place(-16, 63, -16, 16, 63, 16, "stone")
	p, _ := b.join("Anna", 4.5, 64, 2.5)
	hit := func(kind string, does func(e *entity.Entity)) (*entity.Entity, bool) {
		b.env.Listener = Quiet{}
		e, m := b.put("sulfur_cube", 4.5, 64, 0.5)
		b.SetGrowth(e, 0)
		b.sulfurSwallows(e, m, b.stack("tnt", 1))
		x := &fireWarden{refuse: true, does: does}
		b.env.Listener = x
		hurt := b.Hurt(e, Source{Type: b.Damage(key.MC(kind)).Type, By: p.Entity, At: &geom.Vec3{X: 2, Y: 64, Z: 0.5}}, 2)
		equal(t, kind+": questions", len(x.asked), 1)
		return e, hurt
	}
	for _, kind := range []string{"explosion", "in_fire"} {
		gone, hurt := hit(kind, func(e *entity.Entity) { b.exit(e, entity.Discarded) })
		equal(t, kind+": hurt although it is gone", hurt, false)
		equal(t, kind+": speed of who is gone", gone.Body.Vel, geom.Vec3{})

		e, hurt := hit(kind, func(e *entity.Entity) {
			c := b.Save(e)
			c.Delete("equipment")
			if err := b.Rewrite(e, c); err != nil {
				t.Fatal(err)
			}
		})
		equal(t, kind+": hurt without a block", hurt, true)
		equal(t, kind+": fuse without a block", e.Logic.(*Mob).Nature.(*SulfurCube).Fuse, -1)
		b.exit(e, entity.Discarded)
	}
}

// TestCubesLoseTheirFuseWithTheirBlock: whoever is asked about the fuse puts another block into the cube, or none.
func TestCubesLoseTheirFuseWithTheirBlock(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.place(-16, 63, -16, 16, 63, 16, "stone")
	p, _ := b.join("Anna", 4.5, 64, 2.5)
	for _, block := range []string{"stone", "air"} {
		for _, rewrites := range []bool{false, true} {
			b.env.Listener = Quiet{}
			e, m := b.put("sulfur_cube", 4.5, 64, 0.5)
			b.SetGrowth(e, 0)
			b.sulfurSwallows(e, m, b.stack("tnt", 1))
			b.env.Listener = &fireWarden{does: func(e *entity.Entity) {
				st := item.Stack{}
				if block != "air" {
					st = b.stack(block, 1)
				}
				if b.rearm(e, m, BodyArmor, st); rewrites {
					if err := b.Rewrite(e, b.Save(e)); err != nil {
						t.Fatal(err)
					}
				}
			}}
			b.hold(p, "flint_and_steel", 1)
			name := block + map[bool]string{true: " in new data"}[rewrites]
			b.Interact(p, e, Touch{})
			b.env.Listener = Quiet{}
			b.pass(3)
			equal(t, name+": it is there", alive(e), true)
			equal(t, name+": fuse", e.Logic.(*Mob).Nature.(*SulfurCube).Fuse, -1)
			b.exit(e, entity.Discarded)
		}
	}
}

// TestLightersWearOut: who is not allowed to light something has used flint and steel or a fire charge, as on Paper.
func TestLightersWearOut(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(-16, 63, -16, 16, 63, 16, "stone")
		p, _ := b.join("Anna", 4.5, 64, 2.5)
		for _, name := range []string{"flint_and_steel", "fire_charge"} {
			for _, kind := range []string{"creeper", "sulfur_cube", "sulfur_cube that goes away"} {
				kind, gone := strings.CutSuffix(kind, " that goes away")
				if b.Types.ID(key.MC(kind)) < 0 {
					continue
				}
				b.env.Listener = Quiet{}
				e, m := b.put(kind, 4.5, 64, 0.5)
				if x, ok := m.Nature.(*SulfurCube); ok {
					b.SetGrowth(e, 0)
					b.sulfurSwallows(e, m, b.stack("tnt", 1))
					equal(t, "burns", x.Fuse, unlit)
				}
				b.env.Listener = &fireWarden{refuse: true, does: func(e *entity.Entity) {
					if gone {
						b.exit(e, entity.Discarded)
					}
				}}
				b.hold(p, name, 2)
				was := p.Inventory.Get(p.Held)
				equal(t, kind+": used "+name, b.Interact(p, e, Touch{}), true)
				if p.Inventory.Get(p.Held) == was {
					t.Errorf("%s: %s is as before", kind, name)
				}
				if x, ok := m.Nature.(*Creeper); ok {
					equal(t, "a creeper burns", x.Lit, false)
				}
				if alive(e) {
					b.exit(e, entity.Discarded)
				}
			}
		}
	})
}
