package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// hears writes down what happens on fishing rods, and may refuse it.
type hears struct {
	Quiet
	states []FishState
	catch  []Catch // as they were before do
	no     map[FishState]bool
	do     func(p *Player, c *Catch) // nil for nothing
}

func (x *hears) Fishing(p *Player, c *Catch) bool {
	x.states, x.catch = append(x.states, c.State), append(x.catch, *c)
	if x.do != nil {
		x.do(p, c)
	}
	return !x.no[c.State]
}

// ponds are all versions, and the made-up data that is there without packs, too.
var ponds = append([]string{""}, versions...)

// pond is a lab where a player with a rod looks at water. The made-up version "" has stones for fish and no enchantments.
func pond(t *testing.T, version string) (*lab, *hears, *Player, *testClient) {
	t.Helper()
	x := &hears{no: map[FishState]bool{}}
	var b *lab
	if version == "" {
		b = newMeadow(t, func(e *Env) { e.Sky = &testSky{} })
		b.sunlight()
		b.env.Loot = &testLoot{b: b}
	} else {
		b = newPackLab(t, version, &testSky{})
		spells, err := b.env.Loot.(*loot.Tables).Spells()
		if err != nil {
			t.Fatal(err)
		}
		b.env.Spells = spells
	}
	b.env.Listener = x
	b.blocks.Fill(-20, 60, 2, 20, 63, 40, "water")
	p, c := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "fishing_rod", 1)
	return b, x, p, c
}

// bitten is a pond with a fish on the bobber.
func bitten(t *testing.T, version string) (*lab, *hears, *Player, *Bobber) {
	t.Helper()
	b, x, p, _ := pond(t, version)
	b.UseItem(p, false)
	_, h := b.bobber(p)
	b.until("the bobber is in the water", 60, func() bool { return h.swims })
	h.nibble = nibble{phase: biting, left: 40, open: true}
	return b, x, p, h
}

// rod is an enchanted fishing rod of a real version.
func (b *lab) rod(spell string, level int32) item.Stack {
	b.t.Helper()
	table, err := enchant.Load(b.env.Items.(*item.Catalog))
	if err != nil {
		b.t.Fatal(err)
	}
	return table.With(b.stack("fishing_rod", 1), []enchant.Level{{ID: b.data.ID(enchant.Registry, key.MC(spell)), Level: level}})
}

// bobber returns what a player has cast, or nil.
func (b *lab) bobber(p *Player) (*entity.Entity, *Bobber) {
	e := b.level.Ents.ByID(p.line.hook)
	h, _ := entityLogic[*Bobber](e)
	return e, h
}

func TestCasting(t *testing.T) {
	for _, version := range ponds {
		for _, off := range []bool{false, true} {
			t.Run(version, func(t *testing.T) {
				b, x, p, _ := pond(t, version)
				if off {
					p.Inventory.Set(p.slot(true), p.Inventory.Get(p.Held))
					p.Inventory.Set(p.Held, b.stack("stone", 1))
				}
				rod := p.Inventory.Get(p.slot(off))
				equal(t, "casts", b.UseItem(p, off), true)
				e, _ := b.bobber(p)
				equal(t, "bobbers", len(b.of("fishing_bobber")), 1)
				equal(t, "the bobber", b.of("fishing_bobber")[0], e)
				equal(t, "owner for the clients", b.Data(e), int32(p.ID))
				owner, _ := entity.ReadUUID(first(e.Extra.Get("Owner")))
				equal(t, "owner for plugins", owner, p.UUID)
				if speed := math.Sqrt(e.Body.Vel.Squared()); math.Abs(speed-castForce-castBoost) > 0.05 || e.Body.Vel.Z < 1 {
					t.Errorf("flies with %v", e.Body.Vel)
				}
				if m, _ := last[*out.Sound](b.audience.near); m == nil || m.Name != "minecraft:entity.fishing_bobber.throw" || m.ID == registry.None && version != "" {
					t.Errorf("sounds like %+v", m)
				}
				equal(t, "questions", len(x.catch), 1)
				equal(t, "question", x.catch[0], Catch{State: Casting, Hook: e, Rod: rod, Off: off})
				equal(t, "wear", b.env.Items.Damage(p.Inventory.Get(p.slot(off))), 0)
			})
		}
	}
}

func TestSteepCasts(t *testing.T) {
	for pitch, c := range map[float32]struct{ up, speed float64 }{0: {0, 1.1}, -45: {0.92, 1.31}, 45: {-0.92, 1.31}, -90: {3.09, 3.15}, 90: {-3.09, 3.15}} {
		b, _, p, _ := pond(t, "")
		p.Body.Rot = geom.Rot{Yaw: 30, Pitch: pitch}
		b.UseItem(p, false)
		e, _ := b.bobber(p)
		if v := e.Body.Vel; math.Abs(v.Y-c.up) > 0.06 || math.Abs(math.Sqrt(v.Squared())-c.speed) > 0.06 {
			t.Errorf("a pitch of %v gives %v, want %v up and a speed of %v", pitch, v, c.up, c.speed)
		}
		equal(t, "looks along its way", e.Body.Rot, heading(e.Body.Vel))
	}
}

func TestRodsCoolDown(t *testing.T) {
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			b, x, p, _ := pond(t, version)
			pause := nbt.NewCompound().Put("seconds", float32(2))
			p.Inventory.Set(p.Held, b.env.Items.With(p.Inventory.Get(p.Held), b.data.ID(components, "minecraft:use_cooldown"), pause))
			for _, what := range []string{"casts", "reels in"} {
				equal(t, what, b.UseItem(p, false), true)
				b.pass(39)
				equal(t, what+" again after 39 ticks", b.UseItem(p, false), false)
				b.pass(1)
			}
			equal(t, "questions", len(x.states), 2)
			equal(t, "last question", x.states[1], ReelIn)
		})
	}
}

// charmed are enchantments of rods that no version has.
type charmed struct {
	noSpells
	seconds, luck float32
}

func (x charmed) Change(q loot.Quantity, _ string, _ item.Stack, v float32, _ *loot.Context) float32 {
	switch q {
	case loot.FishingTime:
		return x.seconds
	case loot.FishingLuck:
		return x.luck
	}
	return v
}

func TestLimitsOfEnchantments(t *testing.T) {
	for spells, want := range map[charmed]struct {
		ticks int32
		luck  float32
	}{{seconds: 5, luck: 3}: {100, 3}, {seconds: -1, luck: -1}: {0, 0}, {seconds: 1e30, luck: 0.5}: {mostSaved, 0.5}} {
		b, _, p, _ := pond(t, "")
		b.env.Spells = spells
		b.UseItem(p, false)
		_, h := b.bobber(p)
		equal(t, "ticks", h.lure, want.ticks)
		equal(t, "luck", h.luck, want.luck)
	}
}

func TestEnchantedRods(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _, p, _ := pond(t, version)
			for _, c := range []struct {
				spell string
				level int32
				lure  int32
				luck  float32
			}{{"unbreaking", 3, 0, 0}, {"lure", 1, 100, 0}, {"lure", 3, 300, 0}, {"luck_of_the_sea", 3, 0, 3}} {
				for _, off := range []bool{false, true} {
					p.Inventory.Set(p.Held, item.Stack{})
					p.Inventory.Set(p.slot(off), b.rod(c.spell, c.level))
					b.UseItem(p, off)
					_, h := b.bobber(p)
					equal(t, c.spell+": ticks", h.lure, c.lure)
					equal(t, c.spell+": luck", h.luck, c.luck)
					b.UseItem(p, off)
					p.Inventory.Set(p.slot(off), item.Stack{})
					b.pass(1)
				}
			}
		})
	}
}

func TestUsingARodAgain(t *testing.T) {
	b, x, p, _ := pond(t, "")
	equal(t, "casts", b.UseItem(p, false), true)
	e, _ := b.bobber(p)
	equal(t, "reels in", b.UseItem(p, false), true)
	equal(t, "removed", e.Removed, entity.Discarded)
	equal(t, "casts in the same tick", b.UseItem(p, false), true)
	equal(t, "bobbers", len(b.of("fishing_bobber")), 1)
	for range mostUses {
		b.UseItem(p, false)
	}
	equal(t, "too many times", b.UseItem(p, false), false)
	b.pass(1)
	equal(t, "uses it in the next tick", b.UseItem(p, false), true)
	for i, want := range []FishState{Casting, ReelIn, Casting} {
		equal(t, "question", x.states[i], want)
	}
	equal(t, "questions", len(x.states), mostUses+1)
}

func TestFloodOfUses(t *testing.T) {
	for _, no := range []map[FishState]bool{nil, {Casting: true}, {ReelIn: true}} {
		b, x, p, _ := pond(t, "")
		x.no = no
		first := b.last
		for range 8192 {
			b.UseItem(p, false)
		}
		if len(x.states) > mostUses || b.last-first > mostUses {
			t.Errorf("refused %v: %d questions, %d new entities", no, len(x.states), b.last-first)
		}
	}
}

// ashore lets no projectile fly.
type ashore struct{ *hears }

func (ashore) Launching(_, _ *entity.Entity) bool { return false }

func TestRefusedCasts(t *testing.T) {
	for _, asked := range []bool{false, true} {
		b, x, p, _ := pond(t, "")
		if x.no[Casting] = !asked; asked {
			b.env.Listener = ashore{x}
		}
		equal(t, "casts", b.UseItem(p, false), false)
		equal(t, "questions", len(x.states), 1)
		equal(t, "bobbers", len(b.of("fishing_bobber")), 0)
		equal(t, "sounds", count[*out.Sound](b.audience.near), 0)
		equal(t, "line", p.line.hook, 0)
	}
}

func TestLines(t *testing.T) {
	from := func(blocks float64) func(*lab, *Player, *entity.Entity) {
		return func(b *lab, p *Player, e *entity.Entity) {
			b.Move(p.Entity, Place{Level: b.level, Pos: plus(e.Body.Pos, geom.Vec3{Z: -blocks})})
		}
	}
	for name, c := range map[string]struct {
		do    func(b *lab, p *Player, e *entity.Entity)
		stays bool
	}{
		"nothing":    {func(*lab, *Player, *entity.Entity) {}, true},
		"31.99 away": {from(31.99), true},
		"32.1 away":  {from(32.1), false},
		"no rod":     {func(b *lab, p *Player, _ *entity.Entity) { b.Select(p, 3) }, false},
		"death":      {func(b *lab, p *Player, _ *entity.Entity) { b.Kill(p.Entity) }, false},
		"leaves":     {func(b *lab, p *Player, _ *entity.Entity) { b.Leave(p) }, false},
		"leaves alone": {func(b *lab, p *Player, _ *entity.Entity) {
			b.env.Active = func(*tick.Level, geom.ChunkPos) bool { return false }
			b.Leave(p)
		}, false},
		"spectator":   {func(b *lab, p *Player, _ *entity.Entity) { b.SetMode(p, Spectator) }, false},
		"creative":    {func(b *lab, p *Player, _ *entity.Entity) { b.SetMode(p, Creative) }, true},
		"other line":  {func(_ *lab, p *Player, _ *entity.Entity) { p.line.hook++ }, false},
		"in the void": {func(b *lab, _ *Player, _ *entity.Entity) { b.rooms[0].set.VoidDepth = float64(b.level.Dim.MinY) - 63.9 }, false},
		"other hand": {func(_ *lab, p *Player, _ *entity.Entity) {
			p.Inventory.Set(p.slot(true), p.Inventory.Get(p.Held))
			p.Inventory.Set(p.Held, item.Stack{})
		}, true},
		"other rod": {func(b *lab, p *Player, _ *entity.Entity) {
			p.Inventory.Set(3, b.stack("fishing_rod", 1))
			b.Select(p, 3)
		}, true},
		"other level": {func(b *lab, p *Player, _ *entity.Entity) {
			b.Move(p.Entity, Place{Level: b.addLevel("minecraft:the_nether", 1), Pos: geom.Vec3{Y: 70}})
		}, false},
	} {
		b, x, p, _ := pond(t, "")
		b.rules.off["keep"] = true
		b.UseItem(p, false)
		e, h := b.bobber(p)
		b.until("the bobber is in the water", 60, func() bool { return h.swims })
		b.pass(60)
		x.no[Lured], x.states = true, nil
		c.do(b, p, e)
		b.pass(2)
		equal(t, name+": is still there", alive(e), c.stays)
		if !c.stays {
			equal(t, name+": questions", len(x.states), 0)
		}
	}
}

func TestCastingFromFarAway(t *testing.T) {
	b, x, p, _ := pond(t, "")
	b.UseItem(p, false)
	old, _ := b.bobber(p)
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: -40.5}})
	equal(t, "casts anew", b.UseItem(p, false), true)
	e, _ := b.bobber(p)
	equal(t, "the old one is there", alive(old), false)
	equal(t, "the new one is there", e != old && alive(e), true)
	equal(t, "last question", x.states[len(x.states)-1], Casting)
	equal(t, "wear", b.used(), 0)
}

// TestCastingAtAWall: a bobber begins 0.3 blocks in front of the eyes, also when that is in the face of a wall.
func TestCastingAtAWall(t *testing.T) {
	const wall = 9
	b, _, p, _ := pond(t, "")
	b.blocks.Fill(-20, 60, 2, 20, 63, 40, "stone")
	b.blocks.Fill(-20, 64, wall, 20, 75, wall, "stone")
	for i := range 300 {
		z := wall - 0.3001 - float64(i%30)*0.01
		b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: z}, geom.Rot{Yaw: float32(i%17-8) * 10, Pitch: float32(i%19-9) * 10})
		b.level.Ents.(*entity.Index).Moved(p.Entity)
		b.pass(1)
		equal(t, "casts", b.UseItem(p, false), true)
		e, _ := b.bobber(p)
		if d := flat(e, p.Entity); math.Abs(d-castGap) > 1e-6 || e.Body.Pos.Y != p.Body.Pos.Y+float64(b.eye(p.Entity)) || e.Body.Pos.Z > wall {
			t.Fatalf("%v from the wall it starts at %v", wall-z, e.Body.Pos)
		}
		b.pass(5)
		if e.Body.Pos.Z > wall {
			t.Fatalf("%v from the wall it gets to %v", wall-z, e.Body.Pos)
		}
		b.UseItem(p, false)
	}
}

// TestRodsAndOrnaments hooks what hangs somewhere, which nothing moves, and armor stands, of which markers have no body.
func TestRodsAndOrnaments(t *testing.T) {
	at := geom.BlockPos{Y: 65, Z: 4}
	for _, version := range ponds {
		for name, c := range map[string]struct {
			put          func(b *lab, t *testing.T) *entity.Entity
			hooks, moves bool
		}{
			"item frame": {func(b *lab, t *testing.T) *entity.Entity { return b.frame(t, "item_frame", at, geom.North) }, true, false},
			"painting":   {func(b *lab, t *testing.T) *entity.Entity { return b.frame(t, "painting", at, geom.North) }, true, false},
			"knot": {func(b *lab, _ *testing.T) *entity.Entity {
				e := b.newKnot(b.Types.ID("minecraft:leash_knot"), at)
				b.enter(e, b.level)
				return e
			}, true, false},
			"stand": {func(b *lab, t *testing.T) *entity.Entity {
				e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 4.5})
				return e
			}, true, true},
			"marker": {func(b *lab, t *testing.T) *entity.Entity {
				e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 65, Z: 4.5}, "Marker", int8(1))
				return e
			}, false, false},
		} {
			t.Run(version+" "+name, func(t *testing.T) {
				b, _, p, _ := pond(t, version)
				b.blocks.Fill(-20, 60, 2, 20, 63, 40, "stone")
				b.blocks.Fill(-3, 64, 5, 3, 70, 5, "stone")
				e := c.put(b, t)
				b.UseItem(p, false)
				_, h := b.bobber(p)
				b.pass(8)
				equal(t, "hangs on the rod", h.on == e.ID, c.hooks)
				b.UseItem(p, false)
				equal(t, "is pulled", e.Body.Vel.Z < -0.1, c.moves)
				equal(t, "is there", alive(e), true)
			})
		}
	}
}

func TestExperienceOfACatchFlowsTogether(t *testing.T) {
	b, _, p, _ := bitten(t, "")
	b.rooms[0].set.MergeOrbs = 3
	b.enter(b.newOrb(plus(p.Body.Pos, geom.Vec3{X: 1}), 50), b.level)
	b.UseItem(p, false)
	orbs := b.of("experience_orb")
	equal(t, "orbs", len(orbs), 1)
	if o := orbs[0].Logic.(*Orb); o.Value <= 50 || o.Value > 56 {
		t.Errorf("it holds %d points", o.Value)
	}
}

// TestOrbsOfACatchAreSeen: the official server lets an orb lie for a tick before its player takes it, half a block up and to the south of the feet.
func TestOrbsOfACatchAreSeen(t *testing.T) {
	b, _, p, _ := bitten(t, "")
	b.UseItem(p, false)
	b.workers[0].enter(b.Entities, b.rooms[0])
	orbs := b.of("experience_orb")
	equal(t, "orbs", len(orbs), 1)
	equal(t, "place", orbs[0].Body.Pos, plus(p.Body.Pos, geom.Vec3{Y: 0.5, Z: 0.5}))
	equal(t, "ripe", orbs[0].Logic.(*Orb).ripe, b.clock+1)
	points := p.XP.Total
	b.pass(1)
	equal(t, "is there after a tick", alive(orbs[0]), true)
	equal(t, "points after a tick", p.XP.Total, points)
	b.until("the player takes it", 3, func() bool { return !alive(orbs[0]) })
}

// TestPluginsDecideAboutBobbers changes how long a fish takes, and what hangs on the bobber.
func TestPluginsDecideAboutBobbers(t *testing.T) {
	b, _, p, _ := pond(t, ponds[0])
	b.UseItem(p, false)
	e, h := b.bobber(p)
	how := b.Angling(e)
	if how.WaitLeast != 100 || how.WaitMost != 600 || how.Reach != lineLength || !how.Lure {
		t.Errorf("a new bobber: %+v", how)
	}
	how.WaitLeast, how.WaitMost, how.LureLeast, how.LureMost, how.Sky, how.Rain = 7, 7, 3, 3, false, false
	equal(t, "accepted", b.SetAngling(e, how), true)
	how.WaitMost = 6
	equal(t, "a range that ends before it begins", b.SetAngling(e, how), false)
	b.until("the bobber is in the water", 60, func() bool { return h.swims })
	h.phase, h.left = waiting, 0
	equal(t, "ticks until the bite", b.until("a bite", 40, func() bool { return h.phase == biting }), 11)
	cow := b.cow(3, 64, 3)
	equal(t, "hangs", Hang(e, cow), true)
	x, _ := HookOf(e)
	equal(t, "what hangs on it", x.On, cow.ID)
	equal(t, "tugs", b.Tug(e), true)
	equal(t, "nothing hangs", Hang(e, nil), true)
	equal(t, "tugs at nothing", b.Tug(e), false)
	equal(t, "waits", Await(e, 30, false), true)
	x, _ = HookOf(e)
	equal(t, "ticks left", x.Waiting, 30)
	equal(t, "a cow is no bobber", b.SetAngling(cow, how), false)
	how.WaitMost, how.Reach = 9, 0.5
	b.SetAngling(e, how)
	b.pass(1)
	if now, _ := b.bobber(p); now != nil {
		t.Error("the line is longer than it may be")
	}
}
