package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func decided(change func(*Settings)) func(*Env) {
	return func(e *Env) {
		e.Settings = func(*tick.Level) Settings {
			set := Usual()
			change(&set)
			return set
		}
	}
}

func TestSettingsOfThings(t *testing.T) {
	b := newLab(t, decided(func(set *Settings) {
		set.Merge, set.MergeOrbs, set.ItemLife, set.ItemLives = 3, 4, 200, map[key.Key]int32{"minecraft:bow": 50}
	}))
	floor(b)
	stone, dirt := b.drop("stone", 1, 0.5, 64, 0.5), b.drop("bow", 1, 10.5, 64, 0.5)
	b.pass(60)
	equal(t, "removed after 60 ticks", [2]bool{alive(stone), alive(dirt)}, [2]bool{true, false})
	b.pass(150)
	equal(t, "stone after 210 ticks", alive(stone), false)

	x, y := b.drop("stone", 1, 0.5, 64, 0.5), b.drop("stone", 1, 2.8, 64, 0.5)
	b.pass(60)
	equal(t, "piles of stone", alive(x) != alive(y), true)

	b.Award(b.level, geom.Vec3{X: -5.5, Y: 64, Z: 0.5}, 3)
	b.Award(b.level, geom.Vec3{X: -5.5, Y: 64, Z: 2.5}, 100)
	orbs, points := 0, int32(0)
	for e := range b.rooms[0].ents.All() {
		if o, ok := e.Logic.(*Orb); ok {
			orbs, points = orbs+1, points+o.Value*o.Count
		}
	}
	equal(t, "orbs and points", [2]int32{int32(orbs), points}, [2]int32{1, 103})
}

func TestSettingsOfArrows(t *testing.T) {
	b := newLab(t, decided(func(set *Settings) { set.ArrowLife, set.FreeArrowLife, set.MobArrows, set.TridentLife = 1, 2, 3, 4 }))
	set, arrow, trident := &b.rooms[0].set, &flight{arrow: true}, &flight{arrow: true, kept: true}
	for want, x := range map[int32]Projectile{
		1: {Pickup: Anybody, flight: arrow}, 2: {Pickup: CreativeOnly, flight: trident}, 3: {Pickup: Nobody, flight: arrow}, 4: {Pickup: Anybody, flight: trident},
	} {
		equal(t, "life of an arrow", x.lasts(set), want)
	}
}

func TestSettingsOfHungerAndVoid(t *testing.T) {
	ceiling := 128.0
	b := newLab(t, decided(func(set *Settings) {
		set.Hunger = Hunger{Jump: 1, SprintJump: 2, Walk: 0.5, Sprint: 3}
		set.VoidDamage, set.VoidDepth, set.Ceiling = 7, 0, &ceiling
	}))
	floor(b)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.Walk(p, geom.Vec3{X: 2.5, Y: 64, Z: 0.5}, true)
	equal(t, "exhaustion of a walk", p.Food.Exhaustion, float32(1))
	b.Walk(p, geom.Vec3{X: 2.5, Y: 64.4, Z: 0.5}, false)
	equal(t, "exhaustion of a jump", p.Food.Exhaustion, float32(2))
	for _, y := range []float64{-65, 128} {
		q, _ := b.join("Bela", 0.5, 64, 5.5)
		b.Move(q.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: y, Z: 5.5}})
		b.pass(1)
		equal(t, "health in the void", q.Health, float32(13))
		b.Leave(q)
	}
}

func TestSettingsOfSpawning(t *testing.T) {
	monsters := func(change func(*Settings)) (n int, farthest int32) {
		b, set := newWild(t, oldBiome, &testSky{darkness: night}), Usual()
		change(&set)
		b.rooms[0].settle(b.Entities, set)
		b.place(-192, 63, -192, 191, 63, 191, "stone")
		b.light(64)
		b.join("Anna", 0.5, 64, 0.5)
		b.appearFor(1600)
		for _, e := range append(b.of("zombie"), b.of("spider")...) {
			at := e.Body.Pos
			n, farthest = n+1, max(farthest, abs(int32(at.X)>>4), abs(int32(at.Z)>>4))
		}
		return n, farthest
	}
	group := func(limit, every int32) func(*Settings) {
		return func(set *Settings) {
			set.Groups = map[string]Group{"monster": {Limit: limit, Every: every, Stay: -1, Gone: -1}}
		}
	}
	if n, _ := monsters(group(12, 1)); n < 8 || n > 12 {
		t.Errorf("%d monsters with a limit of 12", n)
	}
	if n, _ := monsters(group(0, 1)); n != 0 {
		t.Errorf("%d monsters with a limit of 0", n)
	}
	if n, _ := monsters(group(70, 0)); n != 0 {
		t.Errorf("%d monsters although there is no attempt", n)
	}
	if n, far := monsters(func(set *Settings) { set.SpawnReach = 3 }); n < 30 || n > 70 || far > 4 {
		t.Errorf("%d monsters up to %d chunks away with a range of 3", n, far)
	}
}

func TestAttempts(t *testing.T) {
	b := newLab(t, nil)
	r := b.rooms[0]
	for _, every := range []int32{1, 2, 3, 4, 7, 400} {
		r.every[0] = every
		n := 0
		for now := uint64(4); now < 4+2800; now += spawnTurns {
			n += r.attempts(0, now)
		}
		equal(t, "attempts in 2800 ticks", n, int(2800/every))
	}
}
