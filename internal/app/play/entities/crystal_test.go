package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// ends are the oldest and the newest version.
var ends = []string{"1.21.11", "26.4.1"}

// bang remembers explosions and hurts what is near with them.
type bang struct {
	*lab
	list []Blast
}

func (x *bang) Explode(l *tick.Level, b Blast) {
	x.list = append(x.list, b)
	x.rooms[l.Index].ents.InBox(entity.Grow(geom.AABB{Min: b.At, Max: b.At}, 3, 3, 3), func(e *entity.Entity) bool {
		if e != b.Source {
			x.Hurt(e, Source{Type: x.Damage("minecraft:explosion").Type, Direct: b.Source}, 1)
		}
		return true
	})
}

func TestEndCrystals(t *testing.T) {
	for _, version := range ends {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			blasts := &bang{lab: b}
			b.env.Blasts = blasts
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.hold(p, "end_crystal", 3)
			on := geom.BlockPos{X: 2, Y: 64}
			click := func() bool { return b.UseOn(p, false, on, geom.North, [3]float32{}) }
			equal(t, "on air", click(), false)
			b.blocks.Put(on.X, on.Y, on.Z, "obsidian")
			equal(t, "on obsidian", click(), true)
			equal(t, "on another crystal", click(), false)
			equal(t, "crystals that are left", p.Inventory.Get(p.Held).Count, 2)
			e := b.must("EndCrystal")
			equal(t, "place", e.Body.Pos, geom.Vec3{X: 2.5, Y: 65, Z: 0.5})
			saved := b.Save(e)
			if bottom, ok := saved.Bool("ShowBottom"); bottom || !ok {
				t.Errorf("shows a base: %s", nbt.Format(saved))
			}
			again, err := b.Load(saved.Clone().Put("beam_target", []int32{1, 2, 3}))
			if err != nil {
				t.Fatal(err)
			}
			if at, _ := b.Save(again).Get("beam_target"); at.([]int32)[2] != 3 {
				t.Errorf("the beam leads to %v", at)
			}

			// A hit lets it explode, and other crystals only vanish by that.
			b.blocks.Put(0, 64, 2, "bedrock")
			equal(t, "on bedrock", b.UseOn(p, false, geom.BlockPos{Y: 64, Z: 2}, geom.Up, [3]float32{}), true)
			b.pass(2)
			equal(t, "crystals", len(b.byClass("EndCrystal")), 2)
			equal(t, "hits", b.Attack(p, e), true)
			equal(t, "crystals after the hit", len(b.byClass("EndCrystal")), 0)
			if len(blasts.list) != 1 || blasts.list[0].Power != 6 || blasts.list[0].Spares || blasts.list[0].By != p.Entity {
				t.Errorf("explosions %+v", blasts.list)
			}

		})
	}
}

func TestCrystalsAndArrows(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	blasts := &bang{lab: b}
	b.env.Blasts = blasts
	e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:end_crystal").Put("Pos", doubles(geom.Vec3{X: 5.5, Y: 64, Z: 0.5})))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Enter(e, b.level); err != nil {
		t.Fatal(err)
	}
	b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 1.5, Y: 65, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 2})
	b.until("the arrow hits", 10, func() bool { return !alive(e) })
	equal(t, "explosions", len(blasts.list), 1)
}

func TestEyesAreUsedUpBeforeAnybodyHears(t *testing.T) {
	for _, version := range ends {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			b.env.Seek = func(_ *tick.Level, _ geom.BlockPos, _ key.Key, done func(*geom.BlockPos)) {
				done(&geom.BlockPos{X: 1000})
			}
			x := &avenger{b: b}
			b.env.Listener = x
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.hold(p, "ender_eye", 3)
			x.p = p
			b.UseItem(p, false)
			b.must("EyeOfEnder")
			equal(t, "the player is dead", p.Dead(), true)
			equal(t, "left", x.left, 2)
		})
	}
}

func TestEyesOfEnder(t *testing.T) {
	for _, version := range ends {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			goal := &geom.BlockPos{X: 1000}
			asked := 0
			b.env.Seek = func(_ *tick.Level, _ geom.BlockPos, tag key.Key, done func(*geom.BlockPos)) {
				asked++
				equal(t, "structures", tag, key.Key("minecraft:eye_of_ender_located"))
				done(goal)
			}
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.hold(p, "ender_eye", 2)
			b.blocks.Put(0, 64, 2, "end_portal_frame[facing=north]")
			b.Look(p.Entity, geom.Rot{Pitch: 30})
			equal(t, "at a frame", b.UseItem(p, false), false)
			b.Look(p.Entity, geom.Rot{Yaw: 180})
			equal(t, "throws", b.UseItem(p, false), true)
			equal(t, "eyes that are left", p.Inventory.Get(p.Held).Count, 1)
			e := b.must("EyeOfEnder")
			b.pass(40)
			if at := e.Body.Pos; at.X < 4 || at.X > 13 || at.Y < 66 || at.Y > 74 {
				t.Errorf("after two seconds it is at %v", at)
			}
			e.Logic.(*Eye).Drops = true
			again, err := b.Load(b.Save(e))
			if err != nil {
				t.Fatal(err)
			}
			equal(t, "saved life", again.Logic.(*Eye).Life, int32(40))
			b.pass(45)
			equal(t, "is still there", alive(e), false)
			equal(t, "eyes on the ground", b.dropped()["minecraft:ender_eye"], int32(1))

			goal = nil
			equal(t, "throws without a stronghold", b.UseItem(p, false), true)
			b.pass(1)
			equal(t, "flies then", [2]int{asked, len(b.byClass("EyeOfEnder"))}, [2]int{2, 0})
		})
	}
}
