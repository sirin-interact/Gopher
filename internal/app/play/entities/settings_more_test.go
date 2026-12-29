package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestSettingsOfCrowds(t *testing.T) {
	survivors := func(climbers bool) (left int) {
		b := newMeadow(t, decided(func(set *Settings) { set.CrampedClimbers = climbers }))
		b.blocks.Fill(9, 64, 9, 11, 67, 11, "stone")
		b.blocks.Fill(10, 64, 10, 10, 67, 10, "ladder")
		b.rules.cramming = 24
		var herd []*Mob
		for range 40 {
			_, m := b.put("cow", 10.5, 64, 10.5)
			m.Dull = true
			herd = append(herd, m)
		}
		b.pass(400)
		for _, m := range herd {
			if !m.Dead() {
				left++
			}
		}
		return left
	}
	equal(t, "cows on a ladder", survivors(false), 40)
	if left := survivors(true); left > 25 || left < 20 {
		t.Errorf("%d of 40 cows survive on a ladder", left)
	}

	for _, cramped := range []bool{false, true} {
		b := newMeadow(t, decided(func(set *Settings) { set.CrampedPlayers = cramped }))
		b.rules.cramming = 3
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for range 3 {
			_, m := b.put("cow", 0.5, 64, 0.5)
			m.Still, m.Invulnerable = true, true
		}
		b.pass(60)
		equal(t, "hurt in a crowd", p.Health < 20, cramped)
	}

	for _, free := range []bool{false, true} {
		b := newMeadow(t, decided(func(set *Settings) { set.OnlyPlayersPush, set.FreeVessels = true, free }))
		boat := b.launch("oak_boat", 0.5, 64, 0.5)
		b.launch("oak_boat", 1.2, 64, 0.5)
		b.pass(1)
		equal(t, "a boat moves away from another", boat.Body.Vel.X != 0, !free)
	}
}

func TestLeniency(t *testing.T) {
	for blocks, reaches := range map[float64]bool{3: true, 1: false} {
		b := newMeadow(t, decided(func(set *Settings) { set.Leniency = blocks }))
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		cow, _ := b.put("cow", 5.9, 64, 0.5)
		equal(t, "a cow in reach", b.Reaches(p, cow), reaches)
	}
}

func TestSettingsOfAges(t *testing.T) {
	b := newMeadow(t, decided(func(set *Settings) { set.Lives = map[key.Key]int32{"minecraft:cow": 50, "minecraft:player": 1} }))
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	cow, _ := b.put("cow", 3.5, 64, 0.5)
	sheep, _ := b.put("sheep", 5.5, 64, 0.5)
	b.pass(49)
	equal(t, "after 49 ticks", alive(cow), true)
	b.pass(3)
	equal(t, "after 52 ticks", [3]bool{alive(cow), alive(sheep), alive(p.Entity)}, [3]bool{false, true, true})

	for limit, want := range map[int32]bool{20: false, -1: true} {
		b := newMeadow(t, decided(func(set *Settings) { set.ArrowLife, set.MobArrows, set.FlyingArrows = 30, 30, limit }))
		arrow := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 0.5, Y: 200, Z: 0.5}, Way: geom.Vec3{Y: 1}, Force: 3})
		b.pass(55)
		equal(t, "an arrow in the air", alive(arrow), want)
	}
}

func TestItemsMergeThroughWalls(t *testing.T) {
	for _, walled := range []bool{false, true} {
		b := newMeadow(t, decided(func(set *Settings) { set.Merge, set.WalledMerge = 3, walled }))
		b.blocks.Fill(1, 64, -5, 1, 68, 5, "stone")
		x, y := b.drop("stone", 1, 0.5, 64, 0.5), b.drop("stone", 1, 2.5, 64, 0.5)
		b.pass(60)
		equal(t, "both lie behind a wall", alive(x) && alive(y), walled)
	}
}

func TestShapeOfRanges(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	r := b.rooms[0]
	for _, c := range []struct {
		cylinder  bool
		up        int32
		at        geom.Vec3
		round, is bool
	}{
		{false, -1, geom.Vec3{X: 100, Y: 120}, true, true},
		{false, 10, geom.Vec3{X: 30, Y: 73}, false, false},
		{false, 10, geom.Vec3{X: 30, Y: 75}, false, true},
		{true, -1, geom.Vec3{X: 100, Y: 120}, false, false},
		{true, 30, geom.Vec3{X: 100, Y: 100}, false, true},
		{true, 40, geom.Vec3{X: 130, Y: 100}, false, true},
	} {
		set := Usual()
		set.Cylinder, set.Groups = c.cylinder, map[string]Group{"monster": {Limit: -1, Every: -1, Stay: -1, Gone: 110, StayUp: -1, GoneUp: c.up}}
		if c.up < 0 {
			set.Groups["monster"] = Group{Limit: -1, Every: -1, Stay: -1, Gone: 110, StayUp: -1, GoneUp: 110}
		}
		r.settle(b.Entities, set)
		group := r.groups[b.Types.Info(b.Types.ID("minecraft:zombie")).Category]
		equal(t, "a sphere", r.round, c.round)
		equal(t, "beyond", r.beyond(p, c.at, group.Vanish, r.heights[b.Types.Info(b.Types.ID("minecraft:zombie")).Category][1]), c.is)
	}
}

func TestGroupsOfOrbs(t *testing.T) {
	b := newMeadow(t, decided(func(set *Settings) { set.OrbGroups = 1 }))
	for i := range 6 {
		b.enter(b.newOrb(geom.Vec3{X: 0.5 + float64(i)*0.1, Y: 64, Z: 0.5}, 7), b.level)
	}
	b.pass(60)
	equal(t, "orbs", len(b.of("experience_orb")), 1)
}

func TestItemsDoNotSayWhereBeingsAppear(t *testing.T) {
	for _, banned := range [][]string{Usual().Banned, nil} {
		b := newMeadow(t, decided(func(set *Settings) { set.Banned = banned }))
		egg := b.stack("cow_spawn_egg", 1)
		egg.Patch = &item.Patch{Set: []item.Value{{Type: b.data.ID("minecraft:data_component_type", "minecraft:entity_data"),
			Data: nbt.NewCompound().Put("id", "minecraft:cow").Put("Pos", doubles(geom.Vec3{X: 90, Y: 70, Z: 90})).Put("Age", int32(-300))}}}
		cow := b.Hatch(b.level, nil, egg, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, FromBucket)
		want := 0.5
		if banned == nil {
			want = 90
		}
		equal(t, "place and age", [2]any{cow.Body.Pos.X, cow.Logic.(*Mob).Baby()}, [2]any{want, true})
	}
}

func TestStrayPearls(t *testing.T) {
	for _, stray := range []bool{false, true} {
		b := newMeadow(t, decided(func(set *Settings) { set.LoosePearls, set.StrayPearls = true, stray }))
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.hold(p, "ender_pearl", 1)
		b.ThrowItem(p, false)
		saved := b.SaveChunk(b.level, entity.ChunkAt(b.of("ender_pearl")[0].Body.Pos))
		equal(t, "saved entities", len(saved), 1)
		equal(t, "the pearl knows who threw it", saved[0].Has("Owner"), !stray)
	}
}
