package entities

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// gunnerRange is a meadow by night in every version.
func gunnerRange(t *testing.T, run func(t *testing.T, b *lab, sky *testSky, blasts *testBlasts)) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			sky, blasts := &testSky{darkness: night}, &testBlasts{}
			b := newPackLab(t, v, sky)
			b.env.Blasts = blasts
			run(t, b, sky, blasts)
		})
	}
}

// events counts how often an event of the game was shown.
func (b *lab) events(name string) (n int) {
	code := b.data.LevelEvents[name]
	for _, m := range b.audience.near {
		if x, ok := m.(*out.WorldEvent); ok && x.Code == code {
			n++
		}
	}
	return n
}

// gunnerJudge refuses what a test tells it to, and leaves something of its own in every shot.
type gunnerJudge struct {
	Quiet
	hits, jumps, births bool
	spared              entity.ID
	power               float32     // of every shot
	asked               int         // how often something wanted to teleport
	harm                registry.ID // of the last hit
}

func (x *gunnerJudge) Hurting(_ *entity.Entity, h *Hit) bool {
	x.harm = h.Type
	return !x.hits
}
func (x *gunnerJudge) Spawning(*entity.Entity, *tick.Level, Reason) bool { return !x.births }
func (x *gunnerJudge) Teleporting(*entity.Entity, *Place, string) bool {
	x.asked++
	return !x.jumps
}
func (x *gunnerJudge) Targeting(_ *entity.Entity, to **entity.Entity, _ Aim) bool {
	return *to == nil || (*to).ID != x.spared
}
func (x *gunnerJudge) Launching(e, _ *entity.Entity) bool {
	e.Extra = nbt.NewCompound().Put("mark", int32(7))
	if x.power > 0 {
		e.Logic.(*Projectile).Power = x.power
	}
	return true
}

func TestBlazeVolley(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 10.5)
		e, _ := b.put("blaze", 0.5, 64, 0.5)
		b.SetTarget(e, p.Entity, AimByPlugin)
		slot := b.Types.Of(e.Type, "Blaze", "DATA_FLAGS_ID")
		start := b.until("it glows", 20, func() bool { return e.Flag(slot, blazeBurns) })
		known, times := map[entity.ID]bool{}, []int{}
		dark := 0
		for i := 1; i <= blazeCharges+3*blazeGap+blazePause+blazeCharges+blazeGap; i++ {
			p.Health = 20
			b.pass(1)
			for _, x := range b.of("small_fireball") {
				if !known[x.ID] {
					known[x.ID] = true
					times = append(times, i)
				}
			}
			if dark == 0 && !e.Flag(slot, blazeBurns) {
				dark = i
			}
		}
		want := []int{60, 66, 72, 78 + 100 + 60}
		if len(times) < 4 || !slices.Equal(times[:4], want) || dark != 78 {
			t.Errorf("it glowed after %d ticks and shot after %v, want %v, dark after %d", start, times, want, dark)
		}
		n := len(times)
		equal(t, "events", b.events("SOUND_BLAZE_FIREBALL"), n)
		e.Set(b.known.silent, true)
		b.until("another one", 20, func() bool { return len(b.of("small_fireball")) > 0 })
		b.pass(2*blazeGap + 1)
		equal(t, "events of a silent one", b.events("SOUND_BLAZE_FIREBALL"), n)
	})
}

func TestBlazeDislikesWetThings(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 10.5)
		p.Mode = Creative
		e, m := b.put("blaze", 0.5, 64, 0.5)
		m.Still = true
		was := m.Health
		ball := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:snowball"), By: p.Entity, At: geom.Vec3{X: 0.5, Y: 65, Z: 4}, Way: geom.Vec3{Z: -1}, Force: 1.5})
		b.until("a snowball lands", 20, func() bool { return !alive(ball) })
		equal(t, "health after a snowball", m.Health, was-3)
		b.pass(hurtPause)
		b.douse(b.rooms[0], e, &Projectile{flight: &flight{}}, []Splash{{Entity: e}}, b.Damage("minecraft:indirect_magic"), soaks{sore: true})
		equal(t, "health after water", m.Health, was-4)
	})
}

func TestBlazeAims(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 16.5)
		e, m := b.put("blaze", 0.5, 64, 0.5)
		m.Still = true
		widest := 0.0
		for range 500 {
			blazeShoots(b.Entities, e, m, &deed{other: p.ID, at: e.Body.Pos})
			shot := b.of("small_fireball")[0]
			equal(t, "it starts at", shot.Body.Pos, plus(e.Body.Pos, geom.Vec3{Y: float64(e.Body.Size.Height)/2 + 0.5}))
			near(t, "its way to somebody whose middle is as high as that of the blaze", shot.Body.Vel.Y, 0)
			widest = max(widest, math.Abs(shot.Body.Vel.X/shot.Body.Vel.Z))
			b.exit(shot, entity.Discarded)
		}
		// At 16 blocks it misses by up to 4 * blazeSpread on both axes.
		if miss := 4 * blazeSpread; widest < miss/16*0.8 || widest > miss/(16-miss) {
			t.Errorf("it misses by up to %v", widest)
		}
	})
}

func TestBlazeStopsGlowing(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 10.5)
		q, _ := b.join("Bela", 5.5, 64, 10.5)
		b.env.Listener = &gunnerJudge{spared: q.ID}
		// The volley ends in about the tick in which a listener protects who has hit the blaze.
		for wait := range int32(4) {
			e, m := b.put("blaze", 0.5, 64, 0.5)
			x, slot := m.Nature.(*Blaze), b.Types.Of(e.Type, "Blaze", "DATA_FLAGS_ID")
			b.until("it glows", 200, func() bool { return e.Flag(slot, blazeBurns) })
			x.shots, x.wait = blazeVolley+1, wait
			b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: q.Entity, Direct: q.Entity}, 1)
			b.until("it hunts nobody", 6, func() bool { return m.mind.target == 0 })
			p.Mode, q.Mode = Spectator, Spectator
			b.pass(3)
			equal(t, fmt.Sprint("glows when the volley ends after ", wait), e.Flag(slot, blazeBurns), false)
			p.Mode, q.Mode = Survival, Survival
			b.exit(e, entity.Discarded)
		}
	})
}

func TestBlazeMoves(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, sky *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 90, 10.5)
		b.blocks.Put(0, 89, 10, "stone")
		e, m := b.put("blaze", 0.5, 64, 0.5)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it rises", 400, func() bool { p.Health = 20; return e.Body.Pos.Y > 80 })
		b.pin(e, -30.5, 64, -30.5)
		b.SetTarget(e, nil, AimByPlugin)
		q, _ := b.join("Bela", 20.5, 64, 0.5)
		c, k := b.put("blaze", 20.5, 64, 2)
		q.Health = 20
		b.SetTarget(c, q.Entity, AimByPlugin)
		b.until("it hits with its body", 60, func() bool { return q.Health < 20 })
		equal(t, "the damage", q.Health, 20-float32(6))
		b.Kill(q.Entity)
		was := k.Health
		b.blocks.Fill(19, 64, 0, 22, 65, 3, "water")
		c.Body.Pos, c.Next.Pos = geom.Vec3{X: 20.5, Y: 64, Z: 2}, geom.Vec3{X: 20.5, Y: 64, Z: 2}
		b.until("water hurts it", 40, func() bool { return k.Health < was })
		equal(t, "by", was-k.Health, float32(waterDamage))
		health := m.Health
		b.Hurt(e, b.Damage("minecraft:in_fire"), 5)
		equal(t, "after fire", m.Health, health)
	})
}

// pin puts a being somewhere, where it does not move.
func (b *lab) pin(e *entity.Entity, x, y, z float64) {
	edit(e, func(to *entity.Body) { to.Pos, to.Vel = geom.Vec3{X: x, Y: y, Z: z}, geom.Vec3{} })
	b.level.Ents.Moved(e)
}

func TestBlazesMindRain(t *testing.T) {
	b, _ := newRealLab(t, 2)
	b.place(-20, 63, -20, 20, 63, 20, "stone")
	sky := &testSky{}
	b.env.Sky = sky
	b.data.Reg[biomes].Values = []*nbt.Compound{nbt.NewCompound().Put("has_precipitation", int8(1)).Put("temperature", float32(0.8))}
	b.teach("cow", blazeKind())
	b.join("Anna", 0.5, 64, 10.5)
	_, m := b.put("cow", 0.5, 64, 0.5)
	was := m.Health
	b.pass(20)
	equal(t, "when it is dry", m.Health, was)
	sky.raining = true
	b.pass(hurtPause)
	equal(t, "in the rain", m.Health, was-2*waterDamage)
}

func TestBlazeHeights(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 10.5)
		e, m := b.put("blaze", 0.5, 64, 0.5)
		x := m.Nature.(*Blaze)
		x.mood, x.over = 1000, 0.5
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.pass(30)
		equal(t, "its height with a target as high as it is", e.Body.Pos.Y, 64)
		b.SetTarget(e, nil, AimByPlugin)
		p.Mode = Spectator
		b.pin(e, 0.5, 85, 0.5)
		b.pass(60)
		was := e.Body.Pos.Y
		b.pass(20)
		if fell := was - e.Body.Pos.Y; fell < 2 || fell > 2.6 {
			t.Errorf("it falls %v blocks in a second", fell)
		}
	})
}

// TestBlazesStayWithoutSight has the player go around a corner.
func TestBlazesStayWithoutSight(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 12.5)
		p.Mode = Creative
		b.blocks.Fill(3, 64, 0, 3, 74, 30, "stone")
		e, m := b.put("blaze", 0.5, 64, 0.5)
		x := m.Nature.(*Blaze)
		x.mood, x.over = 1000, 100 // it does not rise
		b.aimAt(m, p.Entity)
		p.Mode = Survival
		b.pass(4)
		equal(t, "where it stands", e.Body.Pos, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		x.wait = 0
		b.pin(p.Entity, 12.5, 64, 0.5)
		b.pass(58)
		if d := e.Body.Pos.X - 0.5; math.Abs(d-0.46) > 0.01 || e.Body.Pos.Z != 0.5 {
			t.Errorf("it is at %v, not half a block closer to him", e.Body.Pos)
		}
		equal(t, "the player that it hunts", m.mind.target, p.ID)
		equal(t, "shots at nobody", len(b.of("small_fireball")), 0)
	})
}

func TestBlazesAvoidWater(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 20.5, 64, 12.5)
		p.Mode = Spectator
		b.blocks.Fill(-30, 62, 4, 30, 62, 8, "stone")
		b.blocks.Fill(-30, 63, 4, 30, 63, 8, "water")
		e, m := b.put("blaze", 0.5, 64, 0.5)
		b.pass(5)
		x := &thought{w: &b.workers[0], e: e, m: m, b: &e.Next}
		x.w.enter(b.Entities, b.rooms[0])
		equal(t, "it goes to the shore", x.leave(geom.Vec3{X: 0.5, Y: 64, Z: 12.5}, 1), true)
		b.pass(60)
		if e.Body.Pos.Z < 2 || e.Body.Pos.Z > 5 || m.fluids.Water > 0 {
			t.Errorf("it is at %v", e.Body.Pos)
		}
	})
}

func TestGunnersCallEachOther(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 10.5)
		b.blocks.Fill(8, 64, -5, 8, 67, 15, "stone")
		for _, name := range []string{"blaze", "shulker"} {
			e, m := b.put(name, 0.5, 64, 0.5)
			o, other := b.put(name, 10.5, 64, 0.5)
			b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity, Direct: p.Entity}, 1)
			b.until("both hunt", 6, func() bool { return m.mind.target == p.ID && other.mind.target == p.ID })
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
	})
}

// TestBlazesRemember hides a player behind walls, whom a blaze hunts that he has hit, and 24 others that have never seen him.
func TestBlazesRemember(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 12.5)
		b.blocks.Fill(-2, 64, 10, 3, 68, 15, "stone")
		b.blocks.Fill(0, 64, 12, 0, 67, 12, "air")
		var hit *Mob
		called := map[*entity.Entity]*Mob{}
		for i := range 25 {
			e, m := b.put("blaze", float64(i%5)*3-5.5, 64, -float64(i/5)*3)
			if called[e] = m; i == 0 {
				hit = m
				delete(called, e)
				b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity, Direct: p.Entity}, 1)
			}
		}
		hunting := func() (n int) {
			for _, m := range called {
				if m.mind.target == p.ID {
					n++
				}
			}
			return n
		}
		b.pass(290)
		equal(t, "whom it hunts", hit.mind.target, p.ID)
		equal(t, "how many others do", hunting(), 24)
		b.pass(30)
		equal(t, "whom it hunts later", hit.mind.target, entity.ID(0))
		b.pass(700)
		equal(t, "how many others still do", hunting(), 24)
		b.blocks.Fill(-2, 64, 10, 3, 68, 15, "air")
		for _, m := range called {
			b.until("it has seen him", 200, func() bool { p.Health = 20; return m.mind.lost >= 0 })
		}
		p.Mode = Spectator
		b.pass(8)
		equal(t, "how many hunt a spectator", hunting(), 0)
	})
}

func TestBlazesAppearInDimLight(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		c, at := b.blocks.Column(geom.ChunkPos{}), geom.BlockPos{X: 4, Y: 64, Z: 4}
		section := int((at.Y-c.Dim.MinY)>>4) + 1
		c.LightValid = true
		b.look(b.rooms[0])
		w := &b.workers[0]
		w.enter(b.Entities, b.rooms[0])
		for _, level := range []uint8{0, 7, 8, 11, 12, 15} {
			var lamps world.Levels
			for i := range world.Volume {
				lamps.Set(i, level)
			}
			if c.SetLevels(world.Sky, section, world.Uniform(false)) != nil || c.SetLevels(world.Glow, section, &lamps) != nil {
				t.Fatal("no memory for the light")
			}
			for n := range 50 {
				d := dice(n)
				if got, want := w.suits(&d, b.Types.ID("minecraft:blaze"), at, 30*30), level <= 11; got != want {
					t.Fatalf("a blaze in light %d: %v, want %v", level, got, want)
				}
			}
		}
	})
}

func TestSpawnersOfBlazes(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, sky *testSky, _ *testBlasts) {
		b.join("Anna", 2.5, 70, 0.5)
		for _, kind := range []string{"blaze", "silverfish", "endermite"} {
			for _, light := range []uint8{0, 11, 12, 15} {
				b.gunnerLamps(light)
				b.pass(1)
				equal(t, fmt.Sprintf("%s in light %d", kind, light), b.uncages(kind), light <= 11)
			}
		}
		b.gunnerLamps(0)
		b.pass(1)
		// Nobody comes out where somebody stands.
		being := nbt.NewCompound().Put("id", "minecraft:blaze").Put("Pos", nbt.NewList(nbt.Double, 0.5, 70.0, 2.5))
		for _, stands := range []bool{false, true} {
			if stands {
				_, m := b.put("zombie", 0.9, 70, 2.5)
				m.Still = true
			}
			e, _ := b.Uncage(b.level, geom.BlockPos{Y: 70}, &Caged{Being: being, Reach: 4, Crowd: 1000, Why: FromCage})
			equal(t, fmt.Sprint("one comes out where a zombie stands: ", stands), e != nil, !stands)
			if e != nil {
				b.exit(e, entity.Discarded)
			}
		}
		b.gunnerLamps(15)
		// Above blocks that they can enter silverfish do not mind the light.
		b.blocks.Fill(-4, 63, -4, 4, 79, 4, "stone")
		for y := int32(64); y < 80; y += 2 {
			b.blocks.Fill(-4, y, -4, 4, y, 4, "air")
		}
		for _, kind := range []string{"blaze", "silverfish", "endermite"} {
			equal(t, kind+" above stone in light 15", b.uncages(kind), kind == "silverfish")
		}
		b.blocks.Fill(-4, 64, -4, 4, 79, 4, "air")
		b.gunnerLamps(0)
		sky.darkness = 0
		b.pass(1)
		equal(t, "blazes by day", b.uncages("blaze"), false)
	})
}

// gunnerLamps gives a meadow the same light of blocks everywhere from 64 to 79.
func (b *lab) gunnerLamps(level uint8) {
	var all world.Levels
	for i := range world.Volume {
		all.Set(i, level)
	}
	for x := int32(-1); x <= 0; x++ {
		for z := int32(-1); z <= 0; z++ {
			c := b.level.Blocks.Column(geom.ChunkPos{X: x, Z: z})
			if err := c.SetLevels(world.Glow, int((64-b.level.Dim.MinY)>>4)+1, &all); err != nil {
				b.t.Fatal(err)
			}
		}
	}
}

// uncages reports whether a spawner in the air lets somebody out in 100 tries.
func (b *lab) uncages(kind string) bool {
	for range 100 {
		if e, _ := b.Uncage(b.level, geom.BlockPos{Y: 70}, &Caged{Being: nbt.NewCompound().Put("id", "minecraft:"+kind), Reach: 4, Crowd: 1000, Why: FromCage}); e != nil {
			b.exit(e, entity.Discarded)
			return true
		}
	}
	return false
}

func TestNobodyHuntsGhasts(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		o, k := b.put("ghast", 0.5, 64, 12.5)
		k.Still = true
		for _, name := range []string{"blaze", "zombie", "skeleton", "iron_golem", "breeze", "shulker"} {
			e, m := b.put(name, 0.5, 64, 0.5)
			b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: o, Direct: o}, 1)
			b.pass(6)
			equal(t, "whom a "+name+" hunts", m.mind.target, entity.ID(0))
			b.exit(e, entity.Discarded)
		}
	})
}

func TestGhastFireballs(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 30.5, 64, 0.5)
		e, m := b.put("ghast", 0.5, 66, 0.5)
		x := m.Nature.(*Ghast)
		x.Power = 3
		slot := b.Types.Of(e.Type, "Ghast", "DATA_IS_CHARGING")
		warned, opened, shot := 0, 0, 0
		b.SetTarget(e, p.Entity, AimByPlugin)
		for i := 1; i <= 60 && shot == 0; i++ {
			e.Body.Pos, e.Body.Vel = geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, geom.Vec3{}
			e.Next = e.Body
			b.pass(1)
			if open, _ := e.Meta[slot].(bool); open && opened == 0 {
				opened = i
			}
			equal(t, "where its head looks", e.Body.HeadYaw, e.Body.Rot.Yaw)
			if x.charge == ghastWarning {
				warned = i
			}
			if len(b.of("fireball")) > 0 {
				shot = i
			}
		}
		if warned == 0 || opened != warned+1 || shot != warned+ghastShot-ghastWarning {
			t.Fatalf("warned after %d ticks, mouth open after %d, shot after %d", warned, opened, shot)
		}
		ball := b.of("fireball")[0]
		equal(t, "its power", ball.Logic.(*Projectile).Power, float32(3))
		if open, _ := e.Meta[slot].(bool); open {
			t.Error("its mouth stays open")
		}
		b.SetTarget(e, nil, AimByPlugin)
		if d := ball.Body.Pos.X - e.Body.Pos.X; math.Abs(d-4) > 1.2 {
			t.Errorf("it starts %v in front", d)
		}
		equal(t, "it looks at him", e.Body.Rot.Yaw, -90)
		equal(t, "warnings", b.events("SOUND_GHAST_WARNING"), 1)
		equal(t, "shots", b.events("SOUND_GHAST_FIREBALL"), 1)
		b.exit(ball, entity.Discarded)
		b.env.Listener = &gunnerJudge{power: 5}
		ghastShoots(b.Entities, e, m, &deed{other: p.ID, at: e.Body.Pos})
		equal(t, "the power that a listener chooses", b.of("fireball")[0].Logic.(*Projectile).Power, float32(5))
	})
}

func TestGhastDiesOfItsOwnFireball(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 66, 12.5)
		e, m := b.put("ghast", 0.5, 64, 0.5)
		m.Still = true
		shoot := func(by *entity.Entity) *entity.Entity {
			return b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:fireball"), By: by, At: geom.Vec3{X: 0.5, Y: 67, Z: 10.5}, Way: geom.Vec3{Z: 1}, Force: 0.1})
		}
		b.Hurt(e, b.Damage("minecraft:on_fire"), 5)
		equal(t, "after fire", m.Health, float32(10))
		ball := shoot(e)
		b.Look(p.Entity, geom.Rot{Yaw: 180})
		equal(t, "hit", b.Attack(p, ball), true)
		judge := &gunnerJudge{}
		b.env.Listener = judge
		if ball.Body.Vel.Z >= 0 && ball.Next.Vel.Z >= 0 {
			t.Fatalf("it flies on: %v", ball.Body.Vel)
		}
		b.until("it kills", 100, func() bool { return m.Dead() })
		equal(t, "the type of the damage", judge.harm, b.Damage("minecraft:fireball").Type)
		b.until("it is gone", 60, func() bool { return !alive(e) })
		if items, _ := b.things(); items["minecraft:music_disc_tears"] != 1 {
			t.Errorf("drops %v", items)
		}
		_, k := b.put("ghast", 0.5, 64, 0.5)
		k.Still = true
		c, _ := b.put("ghast", 0.5, 64, 30.5)
		ball = b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:fireball"), By: c, At: geom.Vec3{X: 0.5, Y: 67, Z: 10.5}, Way: geom.Vec3{Z: -1}, Force: 0.1})
		b.until("one of another ghast lands", 100, func() bool { return !alive(ball) })
		equal(t, "health after that", k.Health, float32(10))
	})
}

func TestArrowsTurnFireballs(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", -20.5, 64, 0.5)
		b.Look(p.Entity, geom.Rot{Yaw: -90})
		for _, name := range []string{"fireball", "wind_charge", "breeze_wind_charge"} {
			ball := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), At: geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, Way: geom.Vec3{Z: 1}, Force: 0.01})
			x := ball.Logic.(*Projectile)
			ball.Body.Vel, x.Push = geom.Vec3{}, 0
			ball.Next = ball.Body
			tnt := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:arrow"), At: geom.Vec3{X: 30, Y: 80}})
			b.Hurt(ball, Source{Type: b.Damage("minecraft:explosion").Type, By: p.Entity, Direct: tnt}, 5)
			equal(t, "an explosion turns "+name, x.shooter, entity.ID(0))
			b.exit(tnt, entity.Discarded)
			b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:arrow"), By: p.Entity, At: geom.Vec3{X: -4.5, Y: 70.25, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 2})
			b.until(name+" turns", 30, func() bool { return x.shooter == p.ID })
			near(t, "its push", x.Push, ballPush)
			if v := ball.Next.Vel; v.X <= 0 || math.Abs(v.Z) > 0.3 {
				t.Errorf("%s flies %v", name, v)
			}
			if name != "fireball" {
				near(t, "its speed", math.Sqrt(ball.Next.Vel.Squared()), 1)
			}
			b.exit(ball, entity.Discarded)
			for _, a := range b.of("arrow") {
				b.exit(a, entity.Discarded)
			}
		}
	})
}

func TestGhastHunts(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 30.5)
		e, m := b.put("ghast", 0.5, 75, 0.5)
		hold := func(y float64) {
			e.Body.Pos, e.Body.Vel = geom.Vec3{X: 0.5, Y: y, Z: 0.5}, geom.Vec3{}
			e.Next = e.Body
			b.level.Ents.Moved(e)
		}
		stay := func(y float64) entity.ID {
			for range 200 {
				hold(y)
				b.pass(1)
			}
			return m.mind.target
		}
		p.Abilities.Invulnerable = true
		equal(t, "nobody can hurt him", stay(66), entity.ID(0))
		p.Abilities.Invulnerable = false
		equal(t, "far above", stay(75), entity.ID(0))
		b.blocks.Fill(-20, 64, 20, 20, 90, 20, "stone")
		equal(t, "behind a wall", stay(66), entity.ID(0))
		b.blocks.Fill(-20, 64, 20, 20, 90, 20, "air")
		b.until("close to its height", 300, func() bool { hold(66); return m.mind.target == p.ID })
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity, Direct: p.Entity}, 1)
		for range 40 {
			hold(90)
			b.pass(1)
		}
		equal(t, "keeps it high above", m.mind.target, p.ID)
		for range 4 {
			hold(140)
			b.pass(1)
		}
		equal(t, "too far away", m.mind.target, entity.ID(0))
		b.rules.difficulty = peaceful
		b.pass(watchEvery)
		equal(t, "in peace", alive(e), false)
	})
}

// TestGhastPush sees how much faster a ghast is after it was pushed, at the usual speed and at three times as much.
func TestGhastPush(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		_, m := b.put("ghast", 0.5, 80, 0.5)
		for _, times := range []float64{1, 3} {
			speed := b.data.ID(attributes, "minecraft:flying_speed")
			if m.SetBase(speed, 0.06*times); times == 1 {
				near(t, "the usual speed", b.data.Entities[b.Types.ID("minecraft:ghast")].Attributes[speed], 0.06)
			}
			quickest := 0.0
			e := b.of("ghast")[0]
			for range 300 {
				b.pin(e, 0.5, 80, 0.5)
				b.pass(1)
				quickest = max(quickest, math.Sqrt(e.Body.Vel.Squared())/ghastAirKeeps)
			}
			near(t, fmt.Sprintf("the push at %v times the speed", times), quickest, 0.1*times)
		}
	})
}

func TestGhastNeedsSight(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 30.5)
		e, m := b.put("ghast", 0.5, 66, 0.5)
		x := m.Nature.(*Ghast)
		seen := map[entity.ID]bool{}
		var shots []int
		run := func(ticks int) {
			for i := range ticks {
				e.Body.Pos, e.Body.Vel, p.Health = geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, geom.Vec3{}, 20
				e.Next = e.Body
				b.aimAt(m, p.Entity)
				b.pass(1)
				for _, o := range b.of("fireball") {
					if !seen[o.ID] {
						seen[o.ID] = true
						shots = append(shots, i)
					}
				}
			}
		}
		run(3 * (ghastShot + ghastRest))
		if len(shots) != 3 || shots[1]-shots[0] != 60 || shots[2]-shots[1] != 60 {
			t.Fatalf("shots after %v ticks", shots)
		}
		x.charge = ghastWarning
		b.blocks.Fill(-20, 64, 15, 20, 90, 15, "stone")
		run(ghastWarning)
		equal(t, "its counter without sight", x.charge, 0)
		run(100)
		equal(t, "shots without sight", len(shots), 3)
	})
}

func TestGhastsAreRare(t *testing.T) {
	d, n := dice(7), 0
	for range 10000 {
		if ghastAppears(nil, d, geom.BlockPos{}) {
			n++
		}
		d.share()
	}
	if n < 250 || n > 750 {
		t.Errorf("%d of 10000 places", n)
	}
}

func TestGhastDrifts(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		e, m := b.put("ghast", 0.5, 100, 0.5)
		x := m.Nature.(*Ghast)
		for _, c := range []struct {
			name  string
			keeps float64
		}{{"air", ghastAirKeeps}, {"water", ghastWaterKeeps}, {"lava", ghastLavaKeeps}} {
			b.blocks.Fill(-4, 97, -4, 5, 107, 5, c.name)
			b.pin(e, 0.5, 100, 0.5)
			b.pass(1)
			b.pin(e, 0.5, 100, 0.5)
			edit(e, func(to *entity.Body) { to.Vel.X = 0.5 })
			x.push = 100
			b.pass(1)
			near(t, "its speed in "+c.name, e.Body.Vel.X, 0.5*c.keeps)
		}
		b.blocks.Fill(-4, 97, -4, 5, 107, 5, "air")
		b.pin(e, 0.5, 90, 0.5)
		for !e.Body.OnGround {
			edit(e, func(to *entity.Body) { to.Vel = geom.Vec3{Y: -1} })
			b.pass(1)
			if m.Fallen > 1 {
				t.Fatalf("it falls for %v blocks", m.Fallen)
			}
		}
	})
}

func TestGhastFlies(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.blocks.Fill(-30, 90, -30, 30, 90, 30, "stone")
		b.join("Anna", 40.5, 64, 40.5)
		e, m := b.put("ghast", 0.5, 70, 0.5)
		m.mind.target = 0
		var way float64
		for range 600 {
			was := e.Body.Pos
			b.pass(1)
			way += math.Sqrt(between(was, e.Body.Pos))
			if e.Body.Pos.Y < 64-1e-6 || e.Body.Pos.Y+float64(e.Body.Size.Height) > 90+1e-6 {
				t.Fatalf("it is at %v", e.Body.Pos)
			}
		}
		if way < 10 {
			t.Errorf("it flew %v blocks", way)
		}
		x := m.Nature.(*Ghast)
		for _, power := range []int8{0, 1, 5, 127} {
			x.Power = power
			saved := b.again(e)
			back, err := b.Load(saved)
			if err != nil || back.Logic.(*Mob).Nature.(*Ghast).Power != power {
				t.Errorf("power %d does not survive: %v", power, err)
			}
			if _, there := saved.Get("ExplosionPower"); there != (power != ghastPower) {
				t.Errorf("power %d saved: %v", power, there)
			}
		}
	})
}

func TestGhastLooksAhead(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		e, m := b.put("ghast", 0.5, 80, 0.5)
		x := m.Nature.(*Ghast)
		for _, c := range []struct {
			wall int32
			goes bool
		}{{12, true}, {5, false}} {
			b.blocks.Fill(c.wall, 75, -5, c.wall, 90, 5, "stone")
			b.pin(e, 0.5, 80, 0.5)
			x.to, x.roams, x.push = geom.Vec3{X: 16.5, Y: 80, Z: 0.5}, true, 0
			b.pass(1)
			equal(t, fmt.Sprintf("goes on with a wall at %d", c.wall), x.roams, c.goes)
		}
	})
}

func TestShulkerHolds(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		o, _ := b.put("shulker", 30.5, 64, 30.5)
		broken, err := b.Load(b.Save(o).Put("AttachFace", int8(99)).Put("Peek", int8(-5)).Put("Color", int8(99)))
		if err != nil {
			t.Fatal(err)
		}
		if x := broken.Logic.(*Mob).Nature.(*Shulker); x.Face > geom.East || x.Peek != 0 || x.Color > 16 {
			t.Errorf("a broken file makes %+v", x)
		}
		b.join("Anna", 40.5, 64, 40.5)
		b.blocks.Fill(-20, 63, -20, 20, 63, 20, "air")
		b.blocks.Fill(-20, 40, -20, 20, 40, 20, "stone")
		for side := geom.Down; side <= geom.East; side++ {
			p := geom.BlockPos{X: 4 * int32(side), Y: 60, Z: 0}
			wall := beside(p, side)
			b.blocks.Put(wall.X, wall.Y, wall.Z, "stone")
			e, m := b.put("shulker", float64(p.X)+0.5, float64(p.Y), float64(p.Z)+0.5)
			b.pass(2)
			equal(t, "side", m.Nature.(*Shulker).Face, side)
			equal(t, "the client knows", e.Meta[b.Types.Of(e.Type, "Shulker", "DATA_ATTACH_FACE_ID")], any(side))
			equal(t, "its place", e.Body.Pos, middle(p))
			m.Nature.(*Shulker).Color = int8(side)
			saved := b.again(e)
			back, err := b.Load(saved)
			if x := back.Logic.(*Mob).Nature.(*Shulker); err != nil || x.Face != side || x.Color != int8(side) {
				t.Errorf("side %d comes back as %+v: %v", side, x, err)
			}
			b.exit(e, entity.Discarded)
			b.blocks.Put(wall.X, wall.Y, wall.Z, "air")
		}
	})
}

func TestShulkerSits(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		e, m := b.put("shulker", 0.8, 64.3, 0.2)
		m.Dull = true
		cow, k := b.put("cow", 0.8, 64, 0.5)
		k.Still = true
		edit(e, func(to *entity.Body) { to.Rot.Yaw, to.Vel = 50, geom.Vec3{X: 1, Y: 1} })
		b.pass(5)
		equal(t, "its place", e.Body.Pos, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		equal(t, "its yaw", e.Body.Rot.Yaw, 0)
		equal(t, "a cow inside it", cow.Body.Pos, geom.Vec3{X: 0.8, Y: 64, Z: 0.5})
	})
}

func TestShulkerChoosesSides(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		for _, sides := range [][]geom.Face{{geom.Down, geom.North, geom.West}, {geom.Up, geom.South, geom.East}} {
			p := geom.BlockPos{Y: 80}
			for _, side := range sides {
				wall := beside(p, side)
				b.blocks.Put(wall.X, wall.Y, wall.Z, "stone")
			}
			e, m := b.put("shulker", 0.5, 80, 0.5)
			for _, side := range sides {
				b.pass(2)
				equal(t, "side", m.Nature.(*Shulker).Face, side)
				wall := beside(p, side)
				b.blocks.Put(wall.X, wall.Y, wall.Z, "air")
			}
			b.exit(e, entity.Discarded)
		}
		e, m := b.put("shulker", 0.5, 64, 0.5)
		b.blocks.Put(5, 90, 5, "stone")
		shulkerJumps(b.Entities, e, m, &deed{at: middle(geom.BlockPos{X: 5, Y: 89, Z: 5}), n: float32(geom.Up)})
		equal(t, "its place below a block", blockAt(e.Body.Pos), geom.BlockPos{X: 5, Y: 89, Z: 5})
		equal(t, "the client knows its side", e.Meta[b.Types.Of(e.Type, "Shulker", "DATA_ATTACH_FACE_ID")], any(geom.Up))
	})
}

func TestShulkerStays(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", -120.5, 64, 0.5)
		ghast, _ := b.put("ghast", 110.5, 70, 0.5)
		b.blocks.Fill(110, 99, 0, 126, 99, 0, "stone")
		edge, _ := b.put("shulker", 127.5, 101, 0.5)
		rider, _ := b.put("shulker", 0.5, 64, 0.5)
		boat := b.Launch(b.level, b.Types.ID("minecraft:oak_boat"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, 0)
		equal(t, "it gets into a boat", b.Ride(rider, boat), true)
		b.pass(200)
		equal(t, "a ghast far from everybody", alive(ghast), false)
		equal(t, "a shulker there", alive(edge), true)
		equal(t, "its place beside blocks that nobody knows", blockAt(edge.Body.Pos), geom.BlockPos{X: 127, Y: 101})
		equal(t, "vehicle", rider.Vehicle, boat.ID)
	})
}

func TestShulkerNeedsRoom(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		for name, leaves := range map[string]bool{"cow": false, "oak_boat": true, "shulker": true} {
			e, _ := b.put("shulker", 0.5, 64, 0.5)
			var o *entity.Entity
			if name == "oak_boat" {
				o = b.Launch(b.level, b.Types.ID("minecraft:oak_boat"), geom.Vec3{X: 0.5, Y: 65.2, Z: 0.5}, 0)
			} else {
				o, _ = b.put(name, 0.5, 65, 0.5)
			}
			if m, ok := o.Logic.(*Mob); ok {
				m.Still = true
			}
			moved := false
			for range 200 {
				b.pin(o, 0.5, 65.2, 0.5)
				b.pass(1)
				moved = moved || blockAt(e.Body.Pos) != geom.BlockPos{Y: 64}
			}
			equal(t, "it leaves because of a "+name, moved, leaves)
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
	})
}

func TestShulkerNeverGoesToTheBottom(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 40.5, 64, 40.5)
	bottom := b.level.Dim.MinY
	b.blocks.Fill(-10, bottom+1, -10, 10, bottom+1, 10, "water")
	for x := int32(-10); x <= 10; x += 2 {
		b.blocks.Fill(x, bottom, -10, x, bottom, 10, "stone")
	}
	e, _ := b.put("shulker", 0.5, float64(bottom+4), 0.5)
	b.pass(100)
	equal(t, "its place", blockAt(e.Body.Pos), geom.BlockPos{Y: bottom + 4})
}

func TestShulkerTeleports(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		for _, c := range []struct {
			name string
			y    int32
		}{{"stone", 65}, {"water", 64}, {"short_grass", 64}} {
			e, m := b.put("shulker", 0.5, 64, 0.5)
			b.pass(20)
			equal(t, "it stays", e.Body.Pos, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			b.audience.near = nil
			b.blocks.Put(0, c.y, 0, c.name)
			b.until("it leaves because of "+c.name, 200, func() bool { return blockAt(e.Body.Pos) != geom.BlockPos{Y: 64} })
			equal(t, "one hears it", b.heard("minecraft:entity.shulker.teleport"), 1)
			_, shown := b.data.LevelEvents["PARTICLES_SHULKER_TELEPORT"]
			equal(t, "one sees it", b.events("PARTICLES_SHULKER_TELEPORT") == 1, shown)
			at := blockAt(e.Body.Pos)
			if math.Abs(e.Body.Pos.X-0.5) > shulkerSide || math.Abs(e.Body.Pos.Z-0.5) > shulkerSide || !b.shulkerFits(b.rooms[0], b.rooms[0].space, e, at, m.Nature.(*Shulker).Face) {
				t.Errorf("it is at %v, side %d", at, m.Nature.(*Shulker).Face)
			}
			b.pass(100)
			equal(t, "it stays there", blockAt(e.Body.Pos), at)
			b.exit(e, entity.Discarded)
			b.blocks.Put(0, c.y, 0, "air")
		}
	})
}

// TestShulkerIsRewritten has plugins and commands change its data, which does not turn its head.
func TestShulkerIsRewritten(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		e, _ := b.put("shulker", 0.5, 64, 0.5)
		b.pass(1)
		edit(e, func(to *entity.Body) { to.HeadYaw = 70 })
		if err := b.Rewrite(e, b.Save(e).Put("Color", int8(3))); err != nil {
			t.Fatal(err)
		}
		equal(t, "its color", e.Logic.(*Mob).Nature.(*Shulker).Color, int8(3))
		equal(t, "its head", e.Body.HeadYaw, float32(70))
		x := e.Logic.(*Mob).Nature.(*Shulker)
		x.ticks, x.Peek = 40, shulkerPeek
		saved := b.Save(e)
		come, err := b.Load(b.Save(e).Put("Pos", nbt.NewList(nbt.Double, 4.0, 64.0, -3.0)))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "where it comes", come.Body.Pos, geom.Vec3{X: 4.5, Y: 64, Z: -2.5})
		for _, name := range []string{"AttachFace", "Peek"} {
			if _, ok := saved.Int32(name); !ok {
				t.Errorf("%s is not saved", name)
			}
		}
		if err := b.Rewrite(e, saved.Put("Peek", int8(shulkerOpen))); err != nil {
			t.Fatal(err)
		}
		equal(t, "ticks until it shuts its lid", e.Logic.(*Mob).Nature.(*Shulker).ticks, 40)
		equal(t, "its box", e.Body.Box(), geom.AABB{Min: geom.Vec3{Y: 64}, Max: geom.Vec3{X: 1, Y: 65, Z: 1}})
	})
}

// TestShulkersMakeRoom has more of them in one chunk than are looked at one by one.
func TestShulkersMakeRoom(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 40.5, 64, 40.5)
	for i := range 40 {
		b.put("shulker", 6.5+float64(i%4), 64, 6.5)
	}
	b.until("each has a block of its own", 1000, func() bool {
		taken := map[geom.BlockPos]bool{}
		for _, e := range b.of("shulker") {
			taken[blockAt(e.Body.Pos)] = true
		}
		return len(taken) == 40
	})
}

func TestShulkerAsks(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		x := &gunnerJudge{jumps: true}
		b.env.Listener = x
		b.join("Anna", 40.5, 64, 40.5)
		e, _ := b.put("shulker", 0.5, 64, 0.5)
		b.blocks.Put(0, 65, 0, "stone")
		b.pass(5 * shulkerPatience)
		equal(t, "it stays when it may not leave", blockAt(e.Body.Pos), geom.BlockPos{Y: 64})
		if x.asked == 0 || x.asked > 5 {
			t.Errorf("it asked %d times", x.asked)
		}
		equal(t, "sounds", b.heard("minecraft:entity.shulker.teleport"), 0)
		x.jumps, x.births = false, true
		n := len(b.of("shulker"))
		b.shulkerDoubles(b.level, e, 3, geom.Vec3{X: 20.5, Y: 64, Z: 0.5}, geom.Down)
		equal(t, "others when none may appear", len(b.of("shulker"))-n, 0)
		b.until("it leaves", 200, func() bool { return blockAt(e.Body.Pos) != geom.BlockPos{Y: 64} })
	})
}

func TestShulkerAvoidsBedrock(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		tagged := false
		for i := range b.data.Blocks {
			tagged = tagged || b.data.Blocks[i].Key == "minecraft:bedrock" && b.data.Tagged(blocks, shulkerBars, registry.ID(i))
		}
		b.join("Anna", 40.5, 64, 40.5)
		for x := int32(-20); x <= 20; x += 2 {
			b.blocks.Fill(x, 63, -20, x, 63, 20, "bedrock")
		}
		on := 0
		for range 20 {
			b.blocks.Put(0, 65, 0, "air")
			e, m := b.put("shulker", 0.5, 64, 0.5)
			b.pass(2)
			equal(t, "it stays on it", blockAt(e.Body.Pos), geom.BlockPos{Y: 64})
			b.blocks.Put(0, 65, 0, "stone")
			b.until("it leaves", 400, func() bool { return blockAt(e.Body.Pos) != geom.BlockPos{Y: 64} })
			if p := beside(blockAt(e.Body.Pos), m.Nature.(*Shulker).Face); p.Y == 63 && p.X%2 == 0 {
				on++
			}
			b.exit(e, entity.Discarded)
		}
		if tagged && on > 0 || !tagged && on == 0 {
			t.Errorf("%d of 20 went to bedrock", on)
		}
	})
}

func TestShulkerCover(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 10.5)
		p.Mode = Creative
		e, m := b.put("shulker", 0.5, 64, 0.5)
		m.Still = true
		near(t, "armor of a new one", m.Value(b.known.armor), 0)
		for _, peek := range []float32{shulkerPeek, 0} {
			shulkerOpens(b.Entities, e, m, &deed{n: peek})
		}
		near(t, "armor of one that has shut its lid", m.Value(b.known.armor), shulkerArmor)
		arrow := func() *entity.Entity {
			return b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:arrow"), By: p.Entity, At: geom.Vec3{X: 0.5, Y: 64.5, Z: 6}, Way: geom.Vec3{Z: -1}, Force: 3})
		}
		arrow()
		b.pass(8)
		equal(t, "arrows on a closed one", m.Health, float32(30))
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity, Direct: p.Entity}, 5)
		if m.Health != 30-5*(1-min(20, max(20.0/5, 20-5.0/2))/25) {
			t.Errorf("a blow leaves %v", m.Health)
		}
		equal(t, "its voice", b.heard("minecraft:entity.shulker.hurt_closed"), 1)
		b.pass(hurtPause)
		shulkerOpens(b.Entities, e, m, &deed{n: shulkerOpen})
		near(t, "armor of an open one", m.Value(b.known.armor), 0)
		was := m.Health
		arrow()
		b.until("an arrow hurts it", 10, func() bool { return m.Health < was })
		if saved := b.Save(e); !saved.Has("Peek") {
			t.Error("Peek is not saved")
		}
		for peek, want := range map[float32]float64{shulkerPeek: 0, 0: shulkerArmor} {
			shulkerOpens(b.Entities, e, m, &deed{n: peek})
			back, err := b.Load(b.Save(e))
			if err != nil {
				t.Fatal(err)
			}
			near(t, fmt.Sprint("armor of a loaded one with its lid at ", peek), back.Logic.(*Mob).Value(b.known.armor), want)
		}
	})
}

func shulkerHeight(e *entity.Entity) float64 {
	box := e.Body.Box()
	return box.Max.Y - box.Min.Y
}

// TestShulkerGrowsFromItsWall has the boxes that the game shows on all six sides.
func TestShulkerGrowsFromItsWall(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		one := geom.AABB{Min: geom.Vec3{Y: 70}, Max: geom.Vec3{X: 1, Y: 71, Z: 1}}
		for side := geom.Down; side <= geom.East; side++ {
			wall := beside(geom.BlockPos{Y: 70}, side)
			b.blocks.Put(wall.X, wall.Y, wall.Z, "stone")
			e, m := b.put("shulker", 0.5, 70, 0.5)
			x := m.Nature.(*Shulker)
			b.pass(1)
			equal(t, "side", x.Face, side)
			equal(t, fmt.Sprint("closed at side ", side), e.Body.Box(), one)
			for range 21 {
				x.Peek = shulkerOpen // what it does by itself would close it
				b.pass(1)
			}
			want, way := one, facing(block.Opposite(side))
			if way.X+way.Y+way.Z > 0 {
				want.Max = plus(want.Max, way)
			} else {
				want.Min = plus(want.Min, way)
			}
			equal(t, fmt.Sprint("open at side ", side), e.Body.Box(), want)
			tip := plus(e.Body.Pos, geom.Vec3{X: way.X * 1.2, Y: 0.5 + way.Y*1.2, Z: way.Z * 1.2})
			found := false
			b.level.Ents.InBox(geom.AABB{Min: tip, Max: plus(tip, geom.Vec3{X: 0.01, Y: 0.01, Z: 0.01})}, func(o *entity.Entity) bool {
				found = found || o == e
				return true
			})
			equal(t, "others find its lid", found, true)
			b.exit(e, entity.Discarded)
			b.blocks.Put(wall.X, wall.Y, wall.Z, "air")
		}
	})
}

// A shulker is as wide as its scale says, but never wider than three blocks, and its feet stay where they are.
func TestShulkersFollowTheirScale(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		if b.known.scale == registry.None {
			t.Skip("this version has no scale")
		}
		for _, c := range []struct {
			scale, width float64
			side         geom.Face
			to           geom.Vec3 // where it gets out of the way of its wall
		}{
			{0.5, 0.5, geom.Down, geom.Vec3{}}, {2, 2, geom.Down, geom.Vec3{}}, {16, 3, geom.Down, geom.Vec3{}}, {0.5, 0.5, geom.Up, geom.Vec3{}}, {2, 2, geom.Up, geom.Vec3{Y: -1}},
			{2, 2, geom.North, geom.Vec3{Z: 1}}, {2, 2, geom.South, geom.Vec3{}}, {2, 2, geom.West, geom.Vec3{X: 1}}, {2, 2, geom.East, geom.Vec3{}}, {3, 3, geom.North, geom.Vec3{Y: -1, Z: 1}},
		} {
			name := fmt.Sprintf("scale %v at side %v: ", c.scale, c.side)
			wall := beside(geom.BlockPos{Y: 70}, c.side)
			b.blocks.Put(wall.X, wall.Y, wall.Z, "stone")
			e, m := b.put("shulker", 0.5, 70, 0.5)
			x := m.Nature.(*Shulker)
			m.Still, x.Face = true, c.side
			x.show(b.Entities, e)
			m.SetBase(b.known.scale, c.scale)
			b.pass(2)
			half, feet := c.width/2, plus(geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, c.to)
			want := geom.AABB{Min: plus(feet, geom.Vec3{X: -half, Z: -half}), Max: plus(feet, geom.Vec3{X: half, Y: c.width, Z: half})}
			equal(t, name+"closed", e.Body.Box(), want)
			equal(t, name+"eyes", m.eyes, float32(half))
			x.opened = 1
			x.resize(b.Entities, e)
			way := times(facing(block.Opposite(c.side)), c.width)
			if way.X+way.Y+way.Z > 0 {
				want.Max = plus(want.Max, way)
			} else {
				want.Min = plus(want.Min, way)
			}
			equal(t, name+"open", e.Body.Box(), want)
			b.exit(e, entity.Discarded)
			b.blocks.Put(wall.X, wall.Y, wall.Z, "air")
		}
		// Its lid needs room for all of it, and pushes as far as it goes.
		e, m := b.put("shulker", 0.5, 64, 0.5)
		m.SetBase(b.known.scale, 2)
		at := blockAt(e.Body.Pos)
		b.blocks.Put(0, 69, 0, "stone")
		equal(t, "fits below a roof five blocks up", b.shulkerFits(b.roomOf(e), b.roomOf(e).space, e, at, geom.Down), true)
		b.blocks.Put(0, 67, 0, "stone")
		equal(t, "fits below a roof three blocks up", b.shulkerFits(b.roomOf(e), b.roomOf(e).space, e, at, geom.Down), false)
		b.blocks.Put(0, 67, 0, "air")
		m.Still = true
		b.pass(2)
		pig, still := b.put("pig", 1.8, 66, 0.5)
		still.Still = true
		shulkerStretches(b.Entities, e, m, &deed{n: 0})
		near(t, "nobody is pushed yet", pig.Body.Pos.Y, 66)
		m.Nature.(*Shulker).opened = 1
		shulkerStretches(b.Entities, e, m, &deed{n: 0})
		near(t, "pushed up", pig.Body.Pos.Y, 68)
	})
}

func TestShulkerPeeks(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		e, m := b.put("shulker", 0.5, 64, 0.5)
		x := m.Nature.(*Shulker)
		open := 0
		for range 2000 {
			b.pass(1)
			if x.Peek > 0 {
				open++
				equal(t, "percent", x.Peek, 30)
			}
			if h := shulkerHeight(e); math.Abs(h-shulkerLength(x.opened)) > 1e-6 {
				t.Fatalf("%v high with %v open", h, x.opened)
			}
		}
		if open < 700 || open > 1300 { // half of the time
			t.Errorf("open for %d of 2000 ticks", open)
		}
		if b.heard("minecraft:entity.shulker.open") == 0 || b.heard("minecraft:entity.shulker.close") == 0 {
			t.Error("nobody hears it")
		}
	})
}

func TestShulkerPushes(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 10.5)
		q, _ := b.join("Bela", 1.5, 64, 0.5)
		q.Mode = Spectator
		b.blocks.Fill(0, 63, 0, 0, 63, 0, "air")
		b.blocks.Put(-1, 64, 0, "stone")
		e, _ := b.put("shulker", 0.5, 64, 0.5)
		cow, m := b.put("cow", 1.5, 64, 0.5)
		m.Still = true
		b.until("it shoots", 600, func() bool { p.Health = 20; return len(b.of("shulker_bullet")) > 0 })
		if x := cow.Body.Pos.X; x < 2.4 {
			t.Errorf("the cow is at %v", x)
		}
		equal(t, "a player, whose client does it", q.Body.Pos.X, 1.5)
		near(t, "it is not higher", shulkerHeight(e), 1)
	})
}

func TestShulkerOpens(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 10.5)
		e, m := b.put("shulker", 0.5, 64, 0.5)
		x := m.Nature.(*Shulker)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it opens", 10, func() bool { return x.Peek == 100 })
		b.pass(5)
		near(t, "its height after a quarter", shulkerHeight(e), 1.5-math.Sqrt2/4)
		b.pass(5)
		near(t, "its height halfway", shulkerHeight(e), 1.5)
		b.pass(10)
		near(t, "its height when it is open", shulkerHeight(e), 2)
		var pauses []int
		last, n := 0, 0
		for i := range 3000 {
			p.Health = 20
			b.pass(1)
			if more := b.heard("minecraft:entity.shulker.shoot"); more > n {
				if n > 0 {
					pauses = append(pauses, i-last)
				}
				last, n = i, more
			}
			for _, o := range b.of("shulker_bullet") { // some of which would come back
				b.exit(o, entity.Discarded)
			}
		}
		if len(pauses) < 20 || slices.Min(pauses) < 20 || slices.Min(pauses) > 40 || slices.Max(pauses) > 110 || slices.Max(pauses) < 90 {
			t.Errorf("ticks between two shots: %v", pauses)
		}
	})
}

func TestShulkerFightsBack(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.env.Listener = &gunnerJudge{}
		p, _ := b.join("Anna", 0.5, 64, 10.5)
		e, m := b.put("shulker", 0.5, 64, 0.5)
		x := m.Nature.(*Shulker)
		b.until("it shoots", 600, func() bool { p.Health = 20; return len(b.of("shulker_bullet")) > 0 })
		equal(t, "open", x.Peek, int8(shulkerOpen))
		shot := b.of("shulker_bullet")[0]
		equal(t, "its prey", shot.Logic.(*Projectile).prey, p.ID)
		saved := b.Save(shot)
		target, _ := saved.Get("Target")
		if id, ok := entity.ReadUUID(target); !ok || id != p.UUID {
			t.Errorf("the target is saved as %v", target)
		}
		if mark, _ := saved.Int32("mark"); mark != 7 {
			t.Errorf("what a listener has left is gone: %s", nbt.Format(saved))
		}
		b.rules.difficulty = peaceful
		b.pass(1)
		equal(t, "what is in the air in peace", len(b.of("shulker_bullet")), 0)
		b.pass(9)
		equal(t, "it stays in peace", alive(e), true)
		equal(t, "it closes", x.Peek < shulkerOpen, true)
		cow, _ := b.put("cow", 0.5, 64, 6.5)
		b.SetTarget(e, cow, AimByPlugin)
		b.pass(150)
		equal(t, "shots in peace", len(b.of("shulker_bullet")), 0)
	})
}

func TestShulkerDoubles(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		e, m := b.put("shulker", 0.5, 64, 0.5)
		other, _ := b.put("shulker", 0.5, 64, 30.5)
		x := m.Nature.(*Shulker)
		x.Color = 3
		b.pass(1)
		hit := func() {
			s := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:shulker_bullet"), By: other, At: plus(e.Body.Pos, geom.Vec3{Y: 0.5, Z: 2}), Way: geom.Vec3{Z: -1}, Force: shulkerBulletSpeed})
			s.Logic.(*Projectile).prey = e.ID
			m.Health = 30
			b.until("the bullet lands", 60, func() bool { return !alive(s) })
			b.pass(2)
		}
		hit()
		equal(t, "a closed one stays", blockAt(e.Body.Pos), geom.BlockPos{Y: 64})
		b.Hurt(e, b.Damage("minecraft:generic"), 0)
		m.mind.hunts = 0
		at := e.Body.Pos
		for n := 0; e.Body.Pos == at && n < 100; n++ {
			b.pass(hurtPause)
			b.SetTarget(e, nil, AimByPlugin)
			x.Peek, x.ticks = shulkerPeek, 1<<20
			hit()
		}
		if e.Body.Pos == at {
			t.Fatal("it does not leave")
		}
		var child *entity.Entity
		for _, o := range b.of("shulker") {
			if o != e && o != other {
				child = o
			}
		}
		if child == nil || child.Body.Pos != at {
			t.Fatalf("no other one at %v", at)
		}
		equal(t, "effects of bullets on it", len(m.Effects()), 1)
		equal(t, "its color", child.Logic.(*Mob).Nature.(*Shulker).Color, int8(3))
		equal(t, "the client knows", child.Meta[b.Types.Of(e.Type, "Shulker", "DATA_COLOR_ID")], any(int8(3)))
		// Five others in a box of 8 blocks on each axis keep it from that.
		for _, c := range []struct{ far, most float64 }{{shulkerNear + 2, 20}, {shulkerNear, 0}} {
			at := geom.Vec3{X: -30.5, Y: 64, Z: -30.5}
			var around []*entity.Entity
			for range 5 {
				o, _ := b.put("shulker", at.X+c.far, 64, at.Z+c.far)
				around = append(around, o)
			}
			n := 0.0
			for range 20 {
				was := len(b.of("shulker"))
				b.shulkerDoubles(b.level, e, 3, at, geom.East)
				for _, o := range b.of("shulker")[was:] {
					equal(t, "side of the new one", o.Logic.(*Mob).Nature.(*Shulker).Face, geom.East)
					n++
					b.exit(o, entity.Discarded)
				}
			}
			equal(t, fmt.Sprint("new ones with five others at ", c.far), n, c.most)
			for _, o := range around {
				b.exit(o, entity.Discarded)
			}
		}
	})
}

func TestBulletFinds(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 8.5, 64, 9.5)
		e, _ := b.put("shulker", 0.5, 64, 0.5)
		e.Logic.(*Mob).Still = true
		b.blocks.Fill(-20, 64, 5, 20, 66, 5, "stone")
		hits := 0
		for range 40 {
			p.Health = 20
			b.ClearEffects(p.Entity, ByMilk)
			b.quiet()
			s := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:shulker_bullet"), By: e, At: geom.Vec3{X: 0.5, Y: 65, Z: 0.5}, Way: geom.Vec3{Y: 1}})
			s.Logic.(*Projectile).prey = p.ID
			for range 1000 {
				if b.pass(1); !alive(s) {
					break
				}
				if x := s.Logic.(*Projectile); x.sided && max(math.Abs(x.wish.X), math.Abs(x.wish.Y), math.Abs(x.wish.Z)) != math.Abs(x.wish.X+x.wish.Y+x.wish.Z) {
					t.Fatalf("it wants to fly %v", x.wish)
				}
			}
			if alive(s) { // still behind the wall
				b.exit(s, entity.Discarded)
				continue
			}
			if p.Health == 20 { // the wall, or the shulker itself
				continue
			}
			hits++
			equal(t, "the damage", p.Health, 16)
			equal(t, "sounds of a hit", b.heard("minecraft:entity.shulker_bullet.hit"), 0)
			i := slices.IndexFunc(p.Effects(), func(x Effect) bool { return x.ID == b.known.lift })
			if i < 0 {
				t.Fatal("no levitation")
			}
			if x := p.Effects()[i]; x.Level != 0 || x.Ticks < 195 || x.Ticks > 200 {
				t.Errorf("levitation %v", x)
			}
		}
		if hits < 4 {
			t.Errorf("%d of 40 find a way", hits)
		}
	})
}

func TestBulletBreaks(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		q, _ := b.join("Bela", 20.5, 64, 0.5)
		hover := func() *entity.Entity {
			s := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:shulker_bullet"), At: geom.Vec3{X: 0.5, Y: 65.5, Z: 3}, Way: geom.Vec3{Y: 1}, Force: 0.001})
			s.Logic.(*Projectile).prey = q.ID
			return s
		}
		s := hover()
		equal(t, "a blow", b.Attack(p, s), true)
		equal(t, "breaks it", alive(s), false)
		s = hover()
		b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:arrow"), By: p.Entity, At: geom.Vec3{X: 0.5, Y: 65.6, Z: 1}, Way: geom.Vec3{Z: 1}, Force: 1.5})
		b.until("an arrow breaks it", 10, func() bool { return !alive(s) })
		b.env.Listener = &gunnerJudge{hits: true}
		s = hover()
		equal(t, "a refused blow", b.Attack(p, s), false)
		equal(t, "leaves it", alive(s), true)
		b.exit(s, entity.Discarded)
		b.env.Listener = Quiet{}
		s = b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:shulker_bullet"), At: geom.Vec3{X: -10.5, Y: 80, Z: 0.5}, Way: geom.Vec3{Y: 1}, Force: 0.1})
		s.Logic.(*Projectile).prey = q.ID
		b.pass(3)
		was := s.Next.Vel.Y
		q.Mode = Spectator
		b.pass(2)
		near(t, "it falls when nobody can see its target", s.Next.Vel.Y, was-2*shulkerBulletFalls)
		q.Mode = Survival
		b.pass(5)
		b.Kill(q.Entity)
		b.pass(1)
		was = s.Next.Vel.Y
		b.pass(5)
		near(t, "it falls", s.Next.Vel.Y, was-5*shulkerBulletFalls)
		b.exit(s, entity.Discarded)
		s = hover()
		s.Logic.(*Projectile).prey = 0
		s.Extra = nbt.NewCompound().Put("Target", uuidInts(p.UUID))
		back, err := b.Load(b.Save(s))
		b.exit(s, entity.Discarded)
		if err != nil {
			t.Fatal(err)
		}
		back.Body.Pos, back.Body.Vel = geom.Vec3{X: 0.5, Y: 66, Z: 8}, geom.Vec3{}
		back.Next = back.Body
		b.enter(back, b.level)
		b.until("it finds him again", 200, func() bool { return p.Health < 20 })
	})
}

func TestBulletStopsAtShields(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
		equal(t, "raises its shield", b.UseItem(p, true), true)
		b.pass(6)
		s := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:shulker_bullet"), At: geom.Vec3{X: 0.5, Y: 65, Z: 3}, Way: geom.Vec3{Z: -1}, Force: shulkerBulletSpeed})
		s.Logic.(*Projectile).prey = p.ID
		b.until("it lands", 60, func() bool { return !alive(s) })
		equal(t, "health", p.Health, 20)
		equal(t, "effects", len(p.Effects()), 0)
	})
}

func TestBreezeDeflects(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		p.Mode = Creative
		_, m := b.put("breeze", 0.5, 64, 8.5)
		m.Still = true
		for _, name := range []string{"arrow", "snowball", "trident", "shulker_bullet"} {
			shot := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), By: p.Entity, At: geom.Vec3{X: 0.5, Y: 65, Z: 2}, Way: geom.Vec3{Z: 1}, Force: 1.5})
			var was geom.Vec3
			b.until(name+" comes back", 20, func() bool {
				if shot.Next.Vel.Z > 0 {
					was = shot.Next.Vel
				}
				return !alive(shot) || shot.Next.Vel.Z < 0
			})
			f := shot.Logic.(*Projectile).flight
			// An arrow falls after it was turned, others before.
			want := overlay(was, -0.5*f.drag, -0.5*f.drag, -0.5*f.drag)
			want.Y += map[string]float64{"snowball": f.gravity * f.drag, "shulker_bullet": shulkerBulletFalls}[name] / 2
			if f.arrow {
				want.Y -= f.gravity
			}
			near(t, "how fast "+name+" flies back", shot.Next.Vel.Z, want.Z)
			near(t, "how fast "+name+" flies up", shot.Next.Vel.Y, want.Y)
			b.exit(shot, entity.Discarded)
		}
		equal(t, "it is not hurt", m.Health, float32(30))
		equal(t, "one hears it", b.heard("minecraft:entity.breeze.deflect"), 4)
		for _, name := range []string{"wind_charge", "breeze_wind_charge"} {
			wind := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), By: p.Entity, At: geom.Vec3{X: 0.5, Y: 65, Z: 2}, Way: geom.Vec3{Z: 1}, Force: 1.5})
			b.until(name+" bursts", 20, func() bool { return !alive(wind) })
		}
		equal(t, "deflected after wind charges", b.heard("minecraft:entity.breeze.deflect"), 4)
	})
}

func TestBreezeSendsToOwners(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("breeze", 0.5, 64, 8.5)
		m.Still = true
		shoot := func(name string, by *entity.Entity) *entity.Entity {
			heard := b.heard("minecraft:entity.breeze.deflect")
			shot := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), By: by, Item: b.stack("trident", 1), At: geom.Vec3{X: 0.5, Y: 65, Z: 5.5}, Way: geom.Vec3{Z: 1}, Force: 1, Pickup: Anybody})
			b.until(name+" turns", 20, func() bool { return b.heard("minecraft:entity.breeze.deflect") > heard })
			return shot
		}
		trident := shoot("trident", p.Entity)
		b.until("it is stuck", 100, func() bool { return trident.Logic.(*Projectile).stuck })
		b.Move(p.Entity, Place{Level: b.level, Pos: trident.Body.Pos})
		b.until("its owner takes it", 20, func() bool { return !alive(trident) })
		equal(t, "in the hand", p.Inventory.Get(0), b.stack("trident", 1))

		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 20.5, Y: 64, Z: 0.5}})
		pearl := shoot("ender_pearl", p.Entity)
		b.until("it breaks", 100, func() bool { return !alive(pearl) })
		if p.Body.Pos.X > 10 || e.Body.Pos != (geom.Vec3{X: 0.5, Y: 64, Z: 8.5}) {
			t.Errorf("the pearl takes the player to %v, the breeze to %v", p.Body.Pos, e.Body.Pos)
		}

		z, k := b.put("shulker", 0.5, 64, -20.5)
		k.Still = true
		shulkerFires(b.Entities, z, k, &deed{other: e.ID})
		bullet := b.of("shulker_bullet")[0]
		edit(bullet, func(to *entity.Body) {
			to.Pos, to.Vel = geom.Vec3{X: 0.5, Y: 65, Z: 5.5}, geom.Vec3{Z: shulkerBulletSpeed}
		})
		// A bullet still hunts the breeze that has turned it once, and flies through it from then on.
		heard := b.heard("minecraft:entity.breeze.deflect")
		b.until("the bullet turns", 60, func() bool { return b.heard("minecraft:entity.breeze.deflect") > heard })
		equal(t, "it turns", bullet.Body.Vel.Z < 0, true)
		equal(t, "its prey", bullet.Logic.(*Projectile).prey, e.ID)
		back, err := b.Load(b.Save(bullet))
		if err != nil {
			t.Fatal(err)
		}
		for far := 0.0; far < 1; {
			wish := bullet.Logic.(*Projectile).wish
			if b.pass(1); bullet.Logic.(*Projectile).wish == wish {
				t.Fatalf("it does not steer at %v", bullet.Body.Pos)
			}
			if far = bullet.Body.Pos.Z - e.Body.Pos.Z; !alive(bullet) {
				t.Fatalf("it ends at %v", bullet.Body.Pos)
			}
		}
		equal(t, "how often it was turned", b.heard("minecraft:entity.breeze.deflect"), heard+1)
		b.exit(bullet, entity.Discarded)
		b.enter(back, b.level)
		b.pass(1)
		equal(t, "its prey after it was saved", back.Logic.(*Projectile).prey, e.ID)
	})
}

// TestBreezeRhythm has the sounds and poses of a breeze in the order and with the pauses of the game.
func TestBreezeRhythm(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 15.5, 64, 15.5)
		p.Mode = Creative
		o, k := b.put("iron_golem", 0.5, 64, 0.5)
		k.Still = true
		e, m := b.put("breeze", 0.5, 64, 6.5)
		x, pose, age, stays := m.Nature.(*Breeze), e.Body.Pose, 0, true
		b.aimAt(m, o)
		// next waits until one hears it or sees another pose. The first sound of a high fall does not count.
		next := func() (sounds, now string, after int) {
			for after = 1; after < 200; after++ {
				k.Health = 100
				b.quiet()
				b.pin(o, 0.5, 64, 0.5)
				if stays && !x.flies { // it does not leap at who is too close
					edit(e, func(to *entity.Body) { to.Pos = geom.Vec3{X: 0.5, Y: 64, Z: 6.5} })
				}
				b.pass(1)
				age++
				for _, n := range b.audience.near {
					if s, ok := n.(*out.Sound); ok && strings.HasPrefix(string(s.Name), "minecraft:entity.breeze.") {
						sounds += strings.TrimPrefix(string(s.Name), "minecraft:entity.breeze.")
						equal(t, sounds+" follows it", s.Entity == int32(e.ID), sounds == "charge")
					}
				}
				if x.flies && sounds == "land" {
					sounds = ""
				}
				if sounds != "" || e.Body.Pose != pose {
					break
				}
			}
			pose = e.Body.Pose
			for _, name := range []string{"standing", "sliding", "inhaling", "shooting", "long_jumping"} {
				if pose == b.Types.Pose(name) {
					now = name
				}
			}
			return sounds, now, after
		}
		type part struct {
			sounds, pose string
			after        int // ticks since the one before, 0 for any
		}
		b.blocks.Fill(-20, 69, -20, 20, 69, 20, "stone") // five free blocks are enough for a leap
		var want []part
		for i := range 8 {
			if i > 0 {
				want = append(want, part{"shoot", "shooting", 16}, part{"", "standing", 5})
			}
			want = append(want, part{"charge", "inhaling", min(i, 1)}, part{"jump", "long_jumping", 11}, part{"land", "standing", 0}, part{"inhale", "shooting", 2})
		}
		for i, w := range want {
			if sounds, now, after := next(); sounds != w.sounds || now != w.pose || w.after != 0 && after != w.after {
				t.Fatalf("part %d is %q with pose %q after %d ticks, want %+v", i, sounds, now, after, w)
			}
		}
		b.blocks.Fill(-20, 68, -20, 20, 68, 20, "stone") // four are not
		stays = false
		last, shots, slides := age, 0, 0
		for range 80 {
			sounds, _, _ := next()
			switch sounds {
			case "inhale":
				if age-last < 32 {
					t.Errorf("%d ticks between two shots", age-last)
				}
				last = age
				shots++
			case "slide":
				slides++
			case "jump":
				t.Error("it leaps below a roof")
			}
		}
		if shots < 12 || slides < shots/2 {
			t.Errorf("it shoots %d times and slides %d times", shots, slides)
		}
	})
}

func TestBreezeAims(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 15)
		e, m := b.put("breeze", 0.5, 64, 0.5)
		shots := func(ticks int) (n int) {
			b.SetTarget(e, p.Entity, AimByPlugin)
			was := b.heard("minecraft:entity.breeze.shoot")
			m.Nature.(*Breeze).slid = true
			for range ticks {
				p.Health = 20
				b.pin(e, 0.5, 64, 0.5)
				b.pass(1)
			}
			return b.heard("minecraft:entity.breeze.shoot") - was
		}
		if n := shots(100); n == 0 {
			t.Error("it does not shoot at 15 blocks")
		}
		b.blocks.Fill(-5, 64, 8, 5, 70, 8, "stone")
		shots(20)
		equal(t, "shots at nobody", shots(100), 0)
		b.blocks.Fill(-5, 64, 8, 5, 70, 8, "air")
		b.pin(p.Entity, 0.5, 64, 17.5)
		shots(20)
		equal(t, "shots at 17 blocks", shots(100), 0)

		b.until("it stands", 40, func() bool { b.SetTarget(e, nil, AimByPlugin); return e.Body.Pose == b.Types.Pose("standing") })
		b.pin(e, 0.5, 64, 0.5)
		b.pin(p.Entity, 0.5, 64, 10.5)
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.until("it shoots", 200, func() bool { p.Health = 20; return e.Body.Pose == b.Types.Pose("shooting") })
		p.Mode = Spectator
		b.until("it stands without a target", 60, func() bool { return e.Body.Pose == b.Types.Pose("standing") })

		m.Still = true
		b.pin(e, 0.5, 64, 0.5)
		for _, shot := range b.of("breeze_wind_charge") {
			b.exit(shot, entity.Discarded)
		}
		for difficulty, spread := range map[uint8]float64{easy: 1, normal: 3, hard: 7} {
			b.rules.difficulty = difficulty
			widest := 0.0
			for range 500 {
				breezeFires(b.Entities, e, m, &deed{other: p.ID})
				shot := b.of("breeze_wind_charge")[0]
				widest = max(widest, math.Abs(shot.Body.Vel.X/breezeForce))
				b.exit(shot, entity.Discarded)
			}
			if most := spread * shotSpread; widest < most*0.8 || widest > most {
				t.Errorf("it misses by up to %v with difficulty %d, want %v", widest, difficulty, most)
			}
		}
	})
}

func TestBreezeLeaps(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 80, 0.5)
		b.blocks.Fill(-13, 79, -13, 13, 79, 13, "stone")
		e, m := b.put("breeze", 4.5, 80, 4.5)
		x := m.Nature.(*Breeze)
		leaps := func(ticks int) (n int) {
			b.SetTarget(e, p.Entity, AimByPlugin)
			for range ticks {
				p.Health = 20
				was := x.flies
				if b.pass(1); x.flies && !was {
					n++
				}
				if e.Body.Pos.Y < 80 {
					t.Fatalf("it falls off at %v", e.Body.Pos)
				}
			}
			return n
		}
		if n := leaps(1500); n < 5 {
			t.Errorf("it leaps %d times", n)
		}
		b.until("it has landed", 100, func() bool { return !x.busy })
		b.blocks.Fill(-9, 83, -9, 9, 83, 9, "stone")
		equal(t, "leaps below a roof", leaps(600), 0)
		b.blocks.Fill(-9, 83, -9, 9, 83, 9, "air")

		b.until("it leaps", 1000, func() bool { p.Health = 20; return x.flies })
		b.blocks.Fill(-20, 64, -20, -16, 70, -16, "water")
		b.pin(e, -18, 68, -18)
		b.until("it sinks", 30, func() bool { return !x.flies })
	})
}

func TestBreezeHuntsGolems(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		b.join("Anna", 40.5, 64, 40.5)
		_, m := b.put("breeze", 0.5, 64, 0.5)
		b.put("cow", 0.5, 64, 4.5)
		o, _ := b.put("iron_golem", 0.5, 64, 9.5)
		b.until("it hunts", 300, func() bool { return m.mind.target != 0 })
		equal(t, "whom", m.mind.target, o.ID)
	})
}

func TestBreezeFalls(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		e, m := b.put("breeze", 0.5, 94, 0.5)
		b.join("Anna", 40.5, 64, 40.5)
		b.until("it lands", 200, func() bool { return e.Body.OnGround })
		equal(t, "its health", m.Health, float32(30))
	})
}

func TestBreezeThrow(t *testing.T) {
	gravity := 0.08
	for _, d := range []geom.Vec3{{X: 4}, {X: 12, Z: 3}, {Z: -8, Y: 3}, {X: 6, Y: -4}, {X: 14}, {X: 5, Y: 5}} {
		for _, angle := range breezeAngles {
			v, ok := breezeThrow(d, gravity, angle)
			if want := math.Hypot(d.X, d.Z) < 12 && (d.Y != 3 || angle != 80) && (d.Y < 5 || angle > 40) || d.Y == 0 && angle < 75; ok != want {
				t.Errorf("a way to %v at %v degrees: %v", d, angle, ok)
			}
			if !ok {
				continue
			}
			near(t, "the slope", math.Atan2(v.Y, math.Hypot(v.X, v.Z))*180/math.Pi, angle)
			after := d.X / v.X
			if d.X == 0 {
				after = d.Z / v.Z
			}
			near(t, "how high it is there", v.Y*after-gravity/2*after*after, d.Y)
		}
	}
}

func TestBreezeFriends(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", -20.5, 64, 0.5)
		p.Mode = Creative
		e, m := b.put("breeze", 0.5, 64, 0.5)
		m.Still = true
		for _, name := range []string{"zombie", "blaze"} {
			o, k := b.put(name, 0.5, 64, 6.5)
			hit := func(by *entity.Entity) {
				shot := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:breeze_wind_charge"), By: by, At: geom.Vec3{X: 0.5, Y: 65, Z: 3}, Way: geom.Vec3{Z: 1}, Force: breezeForce})
				b.until("it bursts", 20, func() bool { return !alive(shot) })
			}
			hit(e)
			if k.Health >= float32(k.Value(b.known.maxHealth)) {
				t.Errorf("%s is not hurt", name)
			}
			b.pass(3)
			equal(t, name+" hunts the breeze", k.mind.target == e.ID, name == "blaze")
			b.exit(o, entity.Discarded)
			o, k = b.put(name, 0.5, 64, 6.5)
			hit(p.Entity)
			equal(t, name+" was hit by the player", k.byPlayer, true)
			m.Still = false
			b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: o, Direct: o}, 1)
			b.pass(3)
			equal(t, "the breeze hunts a "+name, m.mind.target == o.ID, name == "blaze")
			m.Still = true
			b.exit(o, entity.Discarded)
			b.pin(e, 0.5, 64, 0.5)
		}
	})
}

// gunnerLab knows how fast ghasts fly, too.
func gunnerLab(t *testing.T) (*lab, world.Slots) {
	b, slots := newRealLab(t, 4)
	r := b.data.Reg[attributes]
	b.known.airspeed = registry.ID(len(r.Keys))
	r.ByKey["minecraft:flying_speed"] = b.known.airspeed
	r.Keys, b.data.Attributes = append(r.Keys, "minecraft:flying_speed"), append(b.data.Attributes, registry.Attribute{Default: 0.06, Max: 1024})
	b.known.airspeed = b.data.ID(attributes, "minecraft:flying_speed")
	return b, slots
}

// gunnerScene runs all four kinds in an engine and returns what has become of them.
func gunnerScene(t *testing.T, workers int) (hash string) {
	b, slots := gunnerLab(t)
	b.landscape(4)
	kinds := gunners().kinds
	for name, class := range map[string]string{"cow": "Blaze", "pig": "Ghast", "sheep": "Shulker", "chicken": "Breeze"} {
		b.teach(name, kinds[class])
	}
	pool := work.NewPool(workers)
	defer pool.Close()
	e := tick.New(tick.Options{
		Clock: noWait(), Pool: pool, Plugins: &fake.Plugins{}, Slots: slots,
		Online: func() int { return 0 }, Log: testLog{t},
	})
	e.AddLevel(b.level)
	b.Install(e, workers)
	for i := range 4 {
		p, _ := b.join(fmt.Sprint("Player", i), float64(i*9-15), 66, float64(i*7-12))
		b.SetMode(p, Survival)
	}
	b.scatterBeings(200)
	done := 0
	e.AddEnd(system{"count", func(*tick.Tick) {
		if done++; done == 60 {
			hash = b.hash()
			e.Stop("done")
		}
	}})
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	return hash
}

func TestGunnersOnAnyNumberOfWorkers(t *testing.T) {
	t.Parallel()
	one, four := gunnerScene(t, 1), gunnerScene(t, 4)
	equal(t, "with four workers", four, one)
}

func TestGunnersDoNotAllocate(t *testing.T) {
	for _, name := range []string{"Blaze", "Ghast", "Shulker", "Breeze"} {
		b, _ := gunnerLab(t)
		b.landscape(4)
		b.teach("cow", gunners().kinds[name])
		b.join("Anna", 0.5, 64, 0.5)
		b.scatterBeings(100)
		b.habitats = nil
		m, tk := motion{b.Entities}, &tick.Tick{Levels: []*tick.Level{b.level}}
		b.pass(100)
		var chunks []geom.ChunkPos
		for i := range int32(64) {
			chunks = append(chunks, geom.ChunkPos{X: i&7 - 4, Z: i>>3 - 4})
		}
		var intents []tick.Intent
		round := func() {
			intents = m.Compute(tk, 0, tick.RegionKey{}, chunks, intents[:0])
			for e := range b.level.Ents.(*entity.Index).All() {
				if m, ok := e.Logic.(*Mob); ok {
					m.deeds = m.deeds[:0]
				}
			}
		}
		for range 200 {
			round()
		}
		equal(t, "allocations of "+name, testing.AllocsPerRun(100, round), 0.0)
	}
}
