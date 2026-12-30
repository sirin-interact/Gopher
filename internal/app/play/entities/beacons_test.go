package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestWhoIsOnLocatorBars(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		reach := b.known.waypoints
		sends := func(blocks float64) *nbt.List {
			return nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:waypoint_transmit_range").Put("base", blocks))
		}
		beacons := func(what string, want ...*entity.Entity) {
			t.Helper()
			if got := b.Beacons(b.level); !slices.Equal(got, want) {
				t.Errorf("%s: %d beacons, want %d: %v", what, len(got), len(want), got)
			}
		}
		b.join("Anna", 0.5, 64, 0.5)
		plain := b.load(t, "pig", geom.Vec3{X: 3, Y: 64}, "NoAI", int8(1))
		beacons("a pig and a player")
		pig := b.load(t, "pig", geom.Vec3{X: 40, Y: 64}, "NoAI", int8(1), "attributes", sends(1000))
		stand, _ := b.stand(t, geom.Vec3{X: -3, Y: 64}, "attributes", sends(20), "Invisible", int8(1))
		beacons("a loud pig and an invisible stand", pig, stand)
		LivingOf(plain).SetBase(reach, 5)
		beacons("the plain pig got a range", pig, stand, plain)

		b.afflict(pig, "invisibility", 0, 100)
		beacons("one drank a potion", stand, plain)
		b.RemoveEffect(pig, b.effect("invisibility"), ByOrder)
		beacons("it is seen again", stand, plain, pig)
		masked := b.load(t, "zombie", geom.Vec3{X: 5, Y: 64}, "NoAI", int8(1), "attributes", sends(1000),
			"equipment", nbt.NewCompound().Put("head", nbt.NewCompound().Put("id", "minecraft:carved_pumpkin").Put("count", int32(1))))
		beacons("a zombie with a pumpkin on its head", stand, plain, pig)
		b.exit(masked, entity.Discarded)

		if err := b.Rewrite(pig, b.Save(pig).Put("Air", int16(7))); err != nil {
			t.Fatal(err)
		}
		beacons("a pig with new data", stand, plain, pig)
		if err := b.Rewrite(plain, b.Save(plain).Put("attributes", sends(0))); err != nil {
			t.Fatal(err)
		}
		beacons("the plain pig has no range any more", stand, pig)
		b.Mark(pig)
		if err := b.Rewrite(pig, b.Save(pig).Put("attributes", sends(0))); err != nil {
			t.Fatal(err)
		}
		beacons("the other pig was marked and has no range any more", stand)
		b.Mark(pig)
		if err := b.Rewrite(pig, b.Save(pig).Put("Air", int16(8))); err != nil {
			t.Fatal(err)
		}
		beacons("a marked pig without a range has new data", stand, pig)
		LivingOf(pig).SetBase(reach, 1000)

		b.Mark(plain)
		beacons("somebody gave it a color", stand, pig, plain)
		LivingOf(plain).SetBase(reach, 5)
		LivingOf(plain).SetBase(reach, 0)
		beacons("its range came and went", stand, pig)
		b.Mark(plain)
		saved := b.Save(plain)
		b.exit(plain, entity.Unloaded)
		beacons("it is unloaded", stand, pig)
		again, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Enter(again, b.level); err != nil {
			t.Fatal(err)
		}
		beacons("nobody remembers the color after loading", stand, pig)

		nether := b.addLevel("minecraft:the_nether", 1)
		moved := b.Move(pig, Place{Level: nether, Pos: geom.Vec3{Y: 64}})
		beacons("the pig is in the nether", stand)
		if got := b.Beacons(nether); !slices.Equal(got, []*entity.Entity{moved}) {
			t.Errorf("beacons of the nether: %v", got)
		}
	})
}
