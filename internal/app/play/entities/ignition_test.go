package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// fireWarden decides about everything that begins to burn down.
type fireWarden struct {
	Quiet
	asked  []int32
	fuse   int32                              // another one, unless it is 0
	files  func(e *entity.Entity, fuse int32) // writes it into what is saved of an entity
	refuse bool
}

func (x *fireWarden) Igniting(e *entity.Entity, fuse *int32) bool {
	switch x.asked = append(x.asked, *fuse); {
	case x.fuse != 0 && x.files != nil:
		x.files(e, x.fuse)
	case x.fuse != 0:
		*fuse = x.fuse
	}
	return !x.refuse
}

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
			x := &fireWarden{fuse: c.fuse, refuse: c.refuse}
			if c.files {
				x.files = func(e *entity.Entity, fuse int32) {
					if err := b.Rewrite(e, b.Save(e).Put("fuse", int16(fuse))); err != nil {
						t.Fatal(err)
					}
				}
			}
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
			equal(t, "lit by hand", b.Interact(p, cube, Touch{}), !c.refuse)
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

// TestHitsThatLightCubes: whoever is asked about the fuse takes the cube away, or the block out of it.
func TestHitsThatLightCubes(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.place(-16, 63, -16, 16, 63, 16, "stone")
	p, _ := b.join("Anna", 4.5, 64, 2.5)
	hit := func(kind string, files func(e *entity.Entity, fuse int32)) (*entity.Entity, bool) {
		b.env.Listener = Quiet{}
		e, m := b.put("sulfur_cube", 4.5, 64, 0.5)
		b.SetGrowth(e, 0)
		b.sulfurSwallows(e, m, b.stack("tnt", 1))
		x := &fireWarden{fuse: 200, refuse: true, files: files}
		b.env.Listener = x
		hurt := b.Hurt(e, Source{Type: b.Damage(key.MC(kind)).Type, By: p.Entity, At: &geom.Vec3{X: 2, Y: 64, Z: 0.5}}, 2)
		equal(t, kind+": questions", len(x.asked), 1)
		return e, hurt
	}
	for _, kind := range []string{"explosion", "in_fire"} {
		gone, hurt := hit(kind, func(e *entity.Entity, _ int32) { b.exit(e, entity.Discarded) })
		equal(t, kind+": hurt although it is gone", hurt, false)
		equal(t, kind+": speed of who is gone", gone.Body.Vel, geom.Vec3{})

		e, hurt := hit(kind, func(e *entity.Entity, _ int32) {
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
