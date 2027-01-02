package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestOwnersSwitchOffWhatMobsDo tries what mobs do with the usual settings and with those that forbid it.
func TestOwnersSwitchOffWhatMobsDo(t *testing.T) {
	b, p := newVisitorLab(t, "26.4.1", &testSky{day: 120000})
	b.rules.difficulty = hard
	r := b.rooms[0]
	usual := r.set
	night, day := &testSky{day: 120000, darkness: night}, &testSky{day: 120000}
	b.env.Rested = func(*Player) int64 { return 1 << 50 }
	b.netherGild(p, "golden_helmet")
	breaks := func(kind string) bool {
		b.place(1, 64, 0, 1, 64, 0, "oak_door[facing=west,half=lower]")
		defer b.place(1, 64, 0, 1, 64, 0, "air")
		e, m := b.put(kind, 0.5, 64, 0.5)
		defer b.exit(e, entity.Discarded)
		e.Extra.PutBool(mayBreak, true)
		b.pass(2)
		m.mind.way, m.mind.at = []geom.BlockPos{{X: 1, Y: 64}}, 0
		return battersAtOnce(1).begin(b.shoreThought(e))
	}
	takes := func(kind string) bool {
		all := true
		b.births(kind, 0, 20, func(e *entity.Entity, _ *Mob) {
			may, _ := e.Extra.Bool(mayGather)
			all = all && may
		})
		return all
	}
	for name, x := range map[string]struct {
		change func(*Settings)
		does   func() bool
		usual  bool
	}{
		"zombies break doors":                  {func(set *Settings) { set.Breakers = map[key.Key]uint8{"minecraft:zombie": 0} }, func() bool { return breaks("zombie") && breaks("husk") }, true},
		"zombies do where life is not so hard": {func(set *Settings) { set.Breakers = map[key.Key]uint8{"minecraft:zombie": 1 << normal} }, func() bool { return breaks("zombie") }, true},
		"all zombies pick things up":           {func(set *Settings) { set.ZombiesTake = true }, func() bool { return takes("zombie") }, false},
		"all skeletons pick things up":         {func(set *Settings) { set.BonesTake = true }, func() bool { return takes("skeleton") && takes("wither_skeleton") }, false},
		"zombies look for eggs": {func(set *Settings) { set.EggsLast = true }, func() bool {
			b.SetMode(p, Creative) // or it hunts her first
			defer b.SetMode(p, Survival)
			at := geom.BlockPos{X: 4, Y: 64}
			b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "turtle_egg")
			defer b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "air")
			e, m := b.put("zombie", 0.5, 64, 0.5)
			defer b.exit(e, entity.Discarded)
			b.pass(3)
			return m.mind.stomps.at == at
		}, true},
		"piglins guard chests": {func(set *Settings) { set.PiglinsShare = true }, func() bool {
			e, m := b.put("piglin", 0.5, 64, 0.5)
			defer b.exit(e, entity.Discarded)
			b.AngerPiglins(p, geom.BlockPos{}, false)
			b.pass(4)
			return m.mind.target == p.ID
		}, true},
		"patrols come": {func(set *Settings) { set.NoPatrols = true }, func() bool {
			b.env.Sky = day
			defer func() { b.env.Sky = night }()
			return len(b.visitorTries(100, b.patrolsCome)) > 0
		}, true},
		"phantoms come to players in creative mode": {func(set *Settings) { set.CreativeRest = true }, func() bool {
			b.SetMode(p, Creative)
			defer b.SetMode(p, Survival)
			return len(b.visitorTries(50, b.phantomsCome)) > 0
		}, true},
	} {
		b.env.Sky = night
		b.SetHealth(p.Entity, 20)
		r.settle(b.Entities, usual)
		equal(t, name, x.does(), x.usual)
		set := usual
		x.change(&set)
		r.settle(b.Entities, set)
		equal(t, name+" with another setting", x.does(), !x.usual)
	}
}
