package entities

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// rude does something to whoever others are asked about, the first time that it hears one of the questions.
type rude struct {
	Quiet
	at     string
	does   func(e *entity.Entity)
	deaths int
	xp     int32
}

func (x *rude) hears(at string, e *entity.Entity) bool {
	if does := x.does; at == x.at && does != nil {
		x.does = nil
		does(e)
	}
	return true
}

func (x *rude) Launching(e, _ *entity.Entity) bool                  { return x.hears("launching", e) }
func (x *rude) Throwing(_ *Player, e *entity.Entity, _ *Throw) bool { return x.hears("throwing", e) }
func (x *rude) Bending(_, e *entity.Entity, _ *BowShot) bool        { return x.hears("bending", e) }
func (x *rude) Zapping(e, _, _ *entity.Entity) bool                 { return x.hears("zapping", e) }
func (x *rude) Shearing(e *entity.Entity, _ *Shears) bool           { return x.hears("shearing", e) }
func (x *rude) Dyeing(e *entity.Entity, _ *Player, _ *uint8) bool   { return x.hears("dyeing", e) }
func (x *rude) Hurting(e *entity.Entity, _ *Hit) bool               { return x.hears("hurting", e) }
func (x *rude) Picking(e, _ *entity.Entity, _ int32) bool           { return x.hears("picking", e) }
func (x *rude) Entered(e *entity.Entity, _ *tick.Level)             { x.hears("entered", e) }
func (x *rude) Going(e *entity.Entity, _ *tick.Level, _ Exit)       { x.hears("going", e) }
func (x *rude) Spawning(e *entity.Entity, _ *tick.Level, _ Reason) bool {
	return x.hears("spawning", e)
}
func (x *rude) Dresses() bool { return true }

func (x *rude) Dressed(e *entity.Entity, _ []uint8, _, _ []item.Stack) { x.hears("dressed", e) }

func (x *rude) Placing(_ *Player, e *entity.Entity, _ geom.BlockPos, _ geom.Face, _ bool, _ item.Stack) bool {
	return x.hears("placing", e)
}

func (x *rude) Framing(_ *Player, e *entity.Entity, _ *item.Stack, _ FrameDeed) bool {
	return x.hears("framing", e)
}

func (x *rude) Smashing(e, _ *entity.Entity, _ item.Stack, usual bool) bool {
	x.hears("smashing", e)
	return usual
}

func (x *rude) Tiring(p *Player, _ Effort, points float32) float32 {
	x.hears("tiring", p.Entity)
	return points
}

func (x *rude) Wearing(p *Player, _ item.Stack, _ uint8, _, points int32) int32 {
	x.hears("wearing", p.Entity)
	return points
}

func (x *rude) Scuffing(e *entity.Entity, _ item.Stack, points int32) int32 {
	x.hears("scuffing", e)
	return points
}

func (x *rude) Dying(_ *entity.Entity, d *Death) bool {
	x.deaths, x.xp = x.deaths+1, x.xp+d.Experience
	return true
}

// eavesdropper does something as soon as somebody cries out.
type eavesdropper struct {
	listeningGround
	hears func()
}

func (g *eavesdropper) Noise(_ *tick.Level, what noise.Event, _ geom.Vec3, _ *entity.Entity, _ registry.State) {
	if hears := g.hears; hears != nil && what == noise.Hurt {
		g.hears = nil
		hears()
	}
}

func newRude(t *testing.T) (*lab, *rude) {
	b, x := newPackLab(t, "26.4.1", &testSky{}), &rude{}
	b.env.Listener = x
	return b, x
}

// everywhere counts the entities of a kind in all levels, without the dead.
func (b *lab) everywhere(name string) (n int) {
	for _, r := range b.rooms {
		for e := range r.ents.All() {
			if l := LivingOf(e); b.data.Entities[e.Type].Key == key.MC(name) && (l == nil || !l.Dead()) {
				n++
			}
		}
	}
	return n
}

// TestTakenAwayBeforeTheyFly has a plugin that removes what is about to get into the world, instead of forbidding it.
func TestTakenAwayBeforeTheyFly(t *testing.T) {
	aborts := func(e *entity.Entity) { e.Removed = entity.Discarded }
	fence := geom.BlockPos{X: 1, Y: 64, Z: 0}
	for _, c := range []struct {
		what, at, kind, item string
		does                 func(b *lab, p *Player)
	}{
		{"an arrow from a bow", "launching", "arrow", "bow", func(b *lab, p *Player) { b.ShootBow(p, false, 20) }},
		{"an arrow that others hear of first", "bending", "arrow", "bow", func(b *lab, p *Player) { b.ShootBow(p, false, 20) }},
		{"a snowball", "launching", "snowball", "snowball", func(b *lab, p *Player) { b.ThrowItem(p, false) }},
		{"a snowball that others hear of first", "throwing", "snowball", "snowball", func(b *lab, p *Player) { b.ThrowItem(p, false) }},
		{"a rocket on a block", "launching", "firework_rocket", "firework_rocket", func(b *lab, p *Player) {
			b.UseOn(p, false, geom.BlockPos{Y: 63}, geom.Up, [3]float32{0.5, 1, 0.5})
		}},
		{"a rocket on a block that others hear of first", "throwing", "firework_rocket", "firework_rocket", func(b *lab, p *Player) {
			b.UseOn(p, false, geom.BlockPos{Y: 63}, geom.Up, [3]float32{0.5, 1, 0.5})
		}},
		{"a rocket that pulls", "launching", "firework_rocket", "firework_rocket", func(b *lab, p *Player) {
			p.SetFlag(b.known.flags, flagGliding, true)
			b.UseItem(p, false)
		}},
		{"a rocket of a villager", "launching", "firework_rocket", "stone", func(b *lab, _ *Player) {
			e, m := b.put("villager", 3.5, 64, 0.5)
			villagerFires(b.Entities, e, m, nil)
		}},
		{"a knot", "placing", "leash_knot", "lead", func(b *lab, p *Player) {
			b.place(fence.X, fence.Y, fence.Z, fence.X, fence.Y, fence.Z, "oak_fence")
			e, _ := b.put("cow", 2.5, 64, 0.5)
			b.Lead(e, p.Entity)
			b.Tie(p, fence, false)
		}},
	} {
		b, x := newRude(t)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		p.Inventory.Set(inventorySlots[OffHand], b.stack("arrow", 5))
		b.hold(p, c.item, 1)
		x.at, x.does = c.at, aborts
		c.does(b, p)
		equal(t, c.what+": is taken away", x.does == nil, true)
		equal(t, c.what+": is there all the same", b.everywhere(c.kind), 0)
		equal(t, c.what+": left in both hands", [2]int32{p.Inventory.Get(p.Held).Count, p.Inventory.Get(inventorySlots[OffHand]).Count}, [2]int32{1, 5})
	}
}

// TestSentAwayByAStep has a plugin that does something to a player who gets hungry from a jump or from the way.
func TestSentAwayByAStep(t *testing.T) {
	for _, jumps := range []bool{true, false} {
		for what, does := range map[string]func(b *lab, p *Player){
			"sent away": func(b *lab, p *Player) {
				b.Teleport(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 20.5, Y: 70, Z: 0.5}}, "PLUGIN")
			},
			"sent to another level": func(b *lab, p *Player) {
				b.Teleport(p.Entity, Place{Level: b.rooms[1].Level, Pos: geom.Vec3{X: 20.5, Y: 70, Z: 0.5}}, "PLUGIN")
			},
			"kicked": func(b *lab, p *Player) { b.Leave(p) },
			"killed and brought back": func(b *lab, p *Player) {
				b.Kill(p.Entity)
				b.Respawn(p, Place{Level: b.level, Pos: geom.Vec3{X: 20.5, Y: 70, Z: 0.5}})
			},
		} {
			b, x := newRude(t)
			b.addLevel("minecraft:the_nether", 1)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			var there geom.Vec3
			x.at, x.does = "tiring", func(*entity.Entity) { does(b, p); there = p.Body.Pos }
			to := geom.Vec3{X: 1, Y: 64, Z: 0.5}
			if jumps {
				to = geom.Vec3{X: 0.5, Y: 64.42, Z: 0.5}
			} else {
				b.Sprint(p, true)
			}
			equal(t, what+": goes on", b.Walk(p, to, !jumps), false)
			equal(t, what+": heard of it", x.does == nil, true)
			equal(t, what+": is where it was sent", p.Body.Pos, there)
			equal(t, what+": falls", p.Fallen, 0.0)
		}
	}
}

// generous makes more of an arrow.
type generous struct {
	Quiet
	st item.Stack
}

func (x *generous) Taking(*Player, *entity.Entity, item.Stack, int32) (item.Stack, bool) {
	return x.st, true
}

func TestArrowsThatBecomeMoreThanFits(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.env.Listener = &generous{st: b.stack("diamond", 64)}
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for i := range mainSlots {
		p.Inventory.Set(i, b.stack("stone", 64))
	}
	p.Inventory.Set(3, b.stack("diamond", 60))
	p.Inventory.Set(4, b.stack("arrow", 1))
	e := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: p.Body.Pos, Way: geom.Vec3{Y: -1}, Force: 1, Pickup: Anybody, Item: b.stack("arrow", 1)})
	x := e.Logic.(*Projectile)
	x.stuck, x.shake = true, 0
	b.collect(p, e, x)
	items, _ := b.things()
	equal(t, "diamonds in the bag and on the ground", [2]int32{p.Inventory.Get(3).Count, items["minecraft:diamond"]}, [2]int32{64, 60})
	equal(t, "the arrow is still there", alive(e), false)
}

// TestKilledWhileItTurns has plugins that kill whatever is about to become something else. Its loot lies there already.
func TestKilledWhileItTurns(t *testing.T) {
	b, x := newRude(t)
	kills := func(e *entity.Entity) { b.Kill(e) }
	bolt := b.Flash(b.level, geom.Vec3{X: 8.5, Y: 64, Z: 0.5}, ByWeather, true, nil)
	pig, _ := b.put("pig", 0.5, 64, 0.5)
	x.at, x.does = "zapping", kills
	b.turnsInto(b.level, pig, bolt, "minecraft:zombified_piglin")
	equal(t, "a dead pig that lightning strikes", [2]int{b.everywhere("zombified_piglin"), x.deaths}, [2]int{0, 1})

	mooshroom, _ := b.put("mooshroom", 0.5, 64, 0.5)
	x.at, x.does, x.deaths = "entered", kills, 0
	b.Shear(mooshroom, &Shears{Tool: b.stack("shears", 1)})
	equal(t, "a cow that is killed as soon as it is there", [2]int{b.everywhere("cow"), x.deaths}, [2]int{0, 1})
}

func TestSheepThatChangeInTheHand(t *testing.T) {
	b, x := newRude(t)
	rewrites := func(e *entity.Entity) {
		if err := b.Rewrite(e, b.Save(e)); err != nil {
			t.Error(err)
		}
	}
	for what, does := range map[string]func(e *entity.Entity){"rewritten": rewrites, "killed": func(e *entity.Entity) { b.Kill(e) }} {
		e, _ := b.put("sheep", 0.5, 64, 0.5)
		x.at, x.does = "shearing", does
		done := b.Shear(e, &Shears{Tool: b.stack("shears", 1)})
		equal(t, what+": gives wool as if it had any left", done, e.Logic.(*Mob).Nature.(*Sheep).Sheared && !LivingOf(e).Dead())

		e, _ = b.put("sheep", 0.5, 64, 0.5)
		x.at, x.does = "dyeing", does
		done = b.Dye(e, nil, 5)
		equal(t, what+": uses up a dye for nothing", done, e.Logic.(*Mob).Nature.(*Sheep).Color == 5 && !LivingOf(e).Dead())
	}
}

// TestKilledByTheWayOfAHit has plugins that end a life while others are asked what a hit does besides the damage.
func TestKilledByTheWayOfAHit(t *testing.T) {
	b, x := newRude(t)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	dressed := func() {
		p.XP.Level = 3
		p.Inventory.Set(inventorySlots[Chest], b.stack("iron_chestplate", 1))
		p.wear(b.Entities)
	}
	kills := func(e *entity.Entity) { b.Kill(e) }
	dressed()
	x.at, x.does = "wearing", kills
	b.Hurt(p.Entity, b.Damage(mobAttack), 1)
	equal(t, "deaths of a player whose armor wears off", x.deaths, 1)
	equal(t, "points of experience", x.xp, 3*deathPoints)

	at := Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}}
	b.Respawn(p, at)
	dressed()
	x.at, x.does, x.deaths = "wearing", func(e *entity.Entity) { b.Kill(e); b.Respawn(p, at) }, 0
	b.Hurt(p.Entity, b.Damage(mobAttack), 9)
	equal(t, "deaths of one who comes back at once", x.deaths, 1)
	equal(t, "health in its next life", p.Health, float32(20))

	e, m := b.put("zombie", 2.5, 64, 0.5)
	m.Absorption, x.deaths = 4, 0
	b.env.Count = func(_ *entity.Entity, _, name key.Key, _ int64) {
		if name == "minecraft:damage_dealt_absorbed" {
			b.env.Count = nil
			b.Kill(e)
		}
	}
	b.hits(p, e, 100)
	equal(t, "counted", b.env.Count == nil, true)
	equal(t, "deaths of a being because of a statistic", x.deaths, 1)

	e, _ = b.put("zombie", 2.5, 64, 0.5)
	x.deaths = 0
	b.SetFeeling(&eavesdropper{hears: func() { b.Kill(e) }})
	b.hits(p, e, 1)
	equal(t, "deaths of a being that sculk hears", x.deaths, 1)
}

// TestKilledWhileItQuits has plugins that kill a player who leaves the game. Everything that it has is in its file by then.
func TestKilledWhileItQuits(t *testing.T) {
	for what, does := range map[string]func(b *lab, p *Player){
		"killed":        func(b *lab, p *Player) { b.Kill(p.Entity) },
		"dies":          func(b *lab, p *Player) { b.Die(p.Entity) },
		"without blood": func(b *lab, p *Player) { b.SetHealth(p.Entity, 0); b.Hurt(p.Entity, b.Damage(anything), 1) },
		"sent away":     func(b *lab, p *Player) { b.Teleport(p.Entity, Place{Level: b.rooms[1].Level}, "PLUGIN") },
	} {
		b, x := newRude(t)
		b.addLevel("minecraft:the_nether", 1)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.hold(p, "diamond", 1)
		x.at, x.does = "going", func(*entity.Entity) { does(b, p) }
		b.Leave(p)
		equal(t, what+": deaths, and diamonds on the ground", [2]int32{int32(x.deaths), b.dropped()["minecraft:diamond"]}, [2]int32{0, 0})
		equal(t, what+": players", b.everywhere("player"), 0)
	}
}

// TestDiesOfItsArmor has a plugin that kills a player for an advancement about the armor that wears off.
func TestDiesOfItsArmor(t *testing.T) {
	b, _ := newRude(t)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	slot := inventorySlots[Head]
	p.Inventory.Set(slot, b.stack("iron_helmet", 1))
	p.wear(b.Entities)
	b.env.Feats = func(_ *entity.Entity, f feat.Feat) {
		if f.Kind == "minecraft:item_durability_changed" {
			b.env.Feats = nil
			b.Kill(p.Entity)
		}
	}
	b.Hurt(p.Entity, b.Damage(mobAttack), 1)
	equal(t, "helmets on the head and on the ground", [2]int32{p.Inventory.Get(slot).Count, b.dropped()["minecraft:iron_helmet"]}, [2]int32{0, 1})
}

// TestKickedWhenItsParrotFlies has a plugin that kicks a player as soon as it hears of the parrot. The file is written then.
func TestKickedWhenItsParrotFlies(t *testing.T) {
	b, x := newRude(t)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.perch(p, 2)
	b.pass(shoulderRests)
	var saved *nbt.Compound
	x.at, x.does = "entered", func(*entity.Entity) { saved = b.SavePlayer(p); b.Leave(p) }
	p.Fallen = 2
	b.tickShoulders(nil)
	left, _ := saved.Compound(shoulders[0].saved)
	equal(t, "parrots in the world and in the file", [2]int{b.everywhere("parrot"), left.Len()}, [2]int{1, 0})
}

func TestFramesThatGetSomethingElse(t *testing.T) {
	for _, at := range []string{"hurting", "framing"} {
		b, x := newRude(t)
		p, _ := b.join("Anna", 0.5, 64, 1.5)
		b.blocks.Put(0, 65, -1, "stone")
		e := b.frame(t, "item_frame", geom.BlockPos{Y: 65}, geom.South)
		h := e.Logic.(*Hanging)
		b.setFramed(e, h, b.stack("diamond", 1))
		x.at, x.does = at, func(*entity.Entity) { b.setFramed(e, h, b.stack("emerald", 1)) } // and keeps the diamond
		b.Strike(p, e)
		items, _ := b.things()
		equal(t, at+": diamonds and emeralds on the ground", [2]int32{items["minecraft:diamond"], items["minecraft:emerald"]}, [2]int32{0, 0})
		equal(t, at+": what is in the frame", b.framed(e), b.stack("emerald", 1))
	}
}

// TestStrikesOfThoseWhoAreGone has plugins that take a player away in the middle of its blow.
func TestStrikesOfThoseWhoAreGone(t *testing.T) {
	b, x := newRude(t)
	nether := b.addLevel("minecraft:the_nether", 1)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("pig", 1.5, 64, 0.5)
	b.hold(p, "mace", 1)
	p.swung = 100
	x.at, x.does = "smashing", func(*entity.Entity) { b.Leave(p) }
	equal(t, "one who was kicked hits", b.Strike(p, e), false)
	equal(t, "health", m.Health, float32(10))

	b.Vanish(e)
	e, _ = b.put("pig", 1.5, 64, 0.5)
	q, _ := b.join("Ben", 0.5, 64, 0.5)
	b.hold(q, "iron_sword", 1)
	q.swung = 100
	o, other := b.put("pig", 1.5, 64, 1)
	o = b.Teleport(o, Place{Level: nether, Pos: o.Body.Pos}, "PLUGIN")
	x.at, x.does = "hurting", func(*entity.Entity) {
		b.Teleport(q.Entity, Place{Level: nether, Pos: q.Body.Pos}, "PLUGIN")
		q.Body.OnGround = true
	}
	b.Strike(q, e)
	equal(t, "is in the other level", b.Level(q.Entity) == nether && b.Level(o) == nether, true)
	equal(t, "health of somebody whom it has never hit", other.Health, float32(10))
}

// shutShop counts the windows that open.
type shutShop struct{ opened int }

func (s *shutShop) Open(*Player, *entity.Entity, *container.Trader) bool { s.opened++; return true }

func TestTradesWithThoseWhoAreGone(t *testing.T) {
	for what, does := range map[string]func(b *lab, p *Player, e *entity.Entity){
		"the player is kicked": func(b *lab, p *Player, _ *entity.Entity) { b.Leave(p) },
		"the villager is gone": func(b *lab, _ *Player, e *entity.Entity) { b.Vanish(e) },
		"the villager is dead": func(b *lab, _ *Player, e *entity.Entity) { b.Kill(e) },
	} {
		b, _ := newRude(t)
		shop := &shutShop{}
		b.env.Shops = shop
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.put("villager", 1.5, 64, 0.5)
		b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), 1)
		b.env.Count = func(*entity.Entity, key.Key, key.Key, int64) { does(b, p, e) }
		b.Trade(p, e)
		equal(t, what+": windows", shop.opened, 0)
	}
}

// TestGearOfThoseWhoDieOfIt has a plugin that kills a being as soon as it hears that a player has put something on it.
func TestGearOfThoseWhoDieOfIt(t *testing.T) {
	b, x := newRude(t)
	for _, c := range []struct {
		name, gear string
		slot       uint8
	}{{"pig", "saddle", Saddle}, {"strider", "saddle", Saddle}, {"horse", "iron_horse_armor", BodyArmor}, {"llama", "white_carpet", BodyArmor}, {"happy_ghast", "blue_harness", BodyArmor}, {"nautilus", "iron_nautilus_armor", BodyArmor}, {"wolf", "wolf_armor", BodyArmor}} {
		for range 9 {
			e, _ := b.put(c.name, 0.5, 64, 0.5)
			x.at, x.does = "dressed", func(e *entity.Entity) { b.Kill(e) }
			b.Harness(e, c.slot, b.stack(c.gear, 1))
		}
		equal(t, c.name+": on the ground", b.dropped()["minecraft:"+c.gear], int32(9))
		for _, o := range b.of("item") {
			b.Vanish(o)
		}
	}
	for what, does := range map[string]func(e *entity.Entity){
		"killed": func(e *entity.Entity) { b.Kill(e) }, "gone": func(e *entity.Entity) { b.Vanish(e) },
		"rewritten": func(e *entity.Entity) { _ = b.Rewrite(e, b.Save(e)) },
	} {
		e, m := b.put("zombie", 0.5, 64, 0.5)
		o := b.DropItem(b.level, e.Body.Pos, geom.Vec3{}, b.stack("diamond", 1), 0)
		x.at, x.does = "going", func(*entity.Entity) { does(e) } // when the item goes that it picks up
		gathersOne(b.Entities, e, m, &deed{other: o.ID})
		held := int32(0)
		if l := LivingOf(e); alive(e) && !l.Dead() {
			held = l.Gear[MainHand].Count
		}
		equal(t, what+": diamonds", held+b.dropped()["minecraft:diamond"], int32(1))
		b.Vanish(e)
		for _, o := range b.of("item") {
			b.Vanish(o)
		}
	}
}

// TestTakenBeforeItWearsOff has plugins that take a thing away as soon as they hear that it is about to wear off.
func TestTakenBeforeItWearsOff(t *testing.T) {
	b, x := newRude(t)
	p, _ := b.join("Anna", 8.5, 64, 0.5)
	for _, c := range []struct {
		name string
		slot uint8
		st   item.Stack
		does func(e *entity.Entity, m *Mob)
	}{
		{"zombie", Head, b.stack("iron_helmet", 1), func(e *entity.Entity, m *Mob) {
			for range 40 {
				feelsTheSun(b.Entities, e, m, nil)
			}
		}},
		{"pillager", MainHand, b.withPart(b.stack("crossbow", 1), loadedPart, nbt.NewList(nbt.CompoundKind, b.env.Items.Encode(b.stack("arrow", 1)))), func(e *entity.Entity, m *Mob) {
			shootsBolt(b.Entities, e, m, &deed{other: p.ID})
		}},
		{"wolf", BodyArmor, b.stack("wolf_armor", 1), func(e *entity.Entity, m *Mob) {
			m.Nature.(*Wolf).kept = 3
			b.wolfArmorTakes(e, m, m.Nature.(*Wolf))
		}},
	} {
		e, m := b.put(c.name, 0.5, 64, 0.5)
		m.Gear[c.slot] = c.st
		x.at, x.does = "scuffing", b.strips(c.slot)
		c.does(e, m)
		equal(t, c.name+": heard of it", x.does == nil, true)
		name := string(b.data.Items[c.st.Item].Key)
		equal(t, name+", worn and on the ground", [2]int32{m.Gear[c.slot].Count, b.dropped()[name]}, [2]int32{0, 1})
	}

	b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 4.5}, geom.Rot{})
	pig, m := b.put("pig", 0.5, 64, 4.5)
	m.Gear[Saddle] = b.stack("saddle", 1)
	b.hold(p, "carrot_on_a_stick", 1)
	equal(t, "rides", b.Mount(p.Entity, pig), true)
	x.at, x.does = "wearing", func(*entity.Entity) {
		st := p.Inventory.Get(p.Held)
		p.Inventory.Set(p.Held, item.Stack{})
		b.DropItem(b.level, p.Body.Pos, geom.Vec3{}, st, throwDelay)
	}
	b.urge(p, p.Held, p.Inventory.Get(p.Held))
	equal(t, "rods in the hand and on the ground", [2]int32{p.Inventory.Get(p.Held).Count, b.dropped()["minecraft:carrot_on_a_stick"]}, [2]int32{0, 1})
}

// TestTridentsAreNotDoubled lets a plugin drop the trident in the hand as soon as it hears that it flies.
func TestTridentsAreNotDoubled(t *testing.T) {
	b, x := newRude(t)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "trident", 1)
	x.at, x.does = "launching", func(*entity.Entity) {
		st := p.Inventory.Get(p.Held)
		p.Inventory.Set(p.Held, item.Stack{})
		b.DropItem(b.level, p.Body.Pos, geom.Vec3{}, st, throwDelay)
	}
	b.throwTrident(p, false, p.Inventory.Get(p.Held))
	list := b.of("trident")
	equal(t, "tridents that fly, and that lie around", [2]int32{int32(len(list)), b.dropped()["minecraft:trident"]}, [2]int32{1, 1})
	for _, e := range list {
		equal(t, "who can take the one that flies", e.Logic.(*Projectile).Pickup, CreativeOnly)
	}
}

// TestPlacedOnce lets a plugin drop what is in the hand as soon as it hears of the entity that this becomes.
func TestPlacedOnce(t *testing.T) {
	floor, rail := geom.BlockPos{Y: 63, Z: 1}, geom.BlockPos{Y: 64, Z: 1}
	for name, on := range map[string]geom.BlockPos{"oak_boat": floor, "minecart": rail, "armor_stand": floor, "zombie_spawn_egg": floor} {
		b, x := newRude(t)
		b.place(rail.X, rail.Y, rail.Z, rail.X, rail.Y, rail.Z, "rail")
		if on == floor {
			b.place(rail.X, rail.Y, rail.Z, rail.X, rail.Y, rail.Z, "air")
		}
		p, _ := b.join("Anna", 0.5, 64, -0.5)
		b.Look(p.Entity, geom.Rot{Pitch: 60})
		use := func() {
			b.hold(p, name, 1)
			if !b.UseOn(p, false, on, geom.Up, [3]float32{0.5, 1, 0.5}) {
				b.UseItem(p, false)
			}
		}
		kind := strings.TrimSuffix(name, "_spawn_egg")
		use()
		equal(t, name+": is placed", b.everywhere(kind), 1)
		b.Vanish(b.of(kind)[0])
		x.at, x.does = "spawning", func(*entity.Entity) {
			st := p.Inventory.Get(p.Held)
			p.Inventory.Set(p.Held, item.Stack{})
			b.DropItem(b.level, p.Body.Pos, geom.Vec3{}, st, throwDelay)
		}
		use()
		equal(t, name+": placed, and on the ground", [2]int32{int32(b.everywhere(kind)), b.dropped()["minecraft:"+name]}, [2]int32{0, 1})
	}
}

// TestItemsRewrittenInTheHand has a plugin that gives an item new data as soon as a player is about to take some of it.
func TestItemsRewrittenInTheHand(t *testing.T) {
	b, x := newRude(t)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for i := range mainSlots {
		p.Inventory.Set(i, b.stack("stone", 64))
	}
	p.Inventory.Set(3, b.stack("diamond", 60))
	e := b.DropItem(b.level, p.Body.Pos, geom.Vec3{}, b.stack("diamond", 10), 0)
	x.at, x.does = "picking", func(*entity.Entity) {
		if err := b.Rewrite(e, b.Save(e)); err != nil {
			t.Error(err)
		}
	}
	b.gather(b.rooms[0], p)
	equal(t, "diamonds", p.Inventory.Get(3).Count+b.dropped()["minecraft:diamond"], int32(70))
}

func TestAllaysOfThoseWhoAreKicked(t *testing.T) {
	b, x := newRude(t)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("allay", 1.5, 64, 0.5)
	m.Gear[MainHand] = b.stack("diamond", 1)
	x.at, x.does = "dressed", func(*entity.Entity) { b.Leave(p) }
	b.Interact(p, e, Touch{})
	equal(t, "diamonds", m.Gear[MainHand].Count+b.dropped()["minecraft:diamond"], int32(1))
}

// TestFishAreInOnePlace has a plugin that sends a fish away as soon as it hears that a bucket is full.
func TestFishAreInOnePlace(t *testing.T) {
	b, _ := newRude(t)
	nether := b.addLevel("minecraft:the_nether", 1)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, _ := b.put("cod", 1.5, 64, 0.5)
	b.hold(p, "water_bucket", 1)
	b.env.Feats = func(_ *entity.Entity, f feat.Feat) {
		if f.Kind == "minecraft:filled_bucket" {
			b.Teleport(e, Place{Level: nether, Pos: e.Body.Pos}, "PLUGIN")
		}
	}
	b.Interact(p, e, Touch{})
	equal(t, "fish in the bucket", b.isItem(p.Inventory.Get(p.Held), "minecraft:cod_bucket"), true)
	equal(t, "fish in the worlds", b.everywhere("cod"), 0)
}

// TestTheDeadTakeNothing has players who die right before they would pick something up.
func TestTheDeadTakeNothing(t *testing.T) {
	b, x := newRude(t)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.DropItem(b.level, p.Body.Pos, geom.Vec3{}, b.stack("diamond", 1), 0)
	x.at, x.does = "picking", func(e *entity.Entity) { b.Kill(e) }
	b.gather(b.rooms[0], p)
	equal(t, "killed: diamonds on the ground", b.dropped()["minecraft:diamond"], int32(1))

	b, _ = newRude(t)
	b.rules.difficulty = hard
	p, _ = b.join("Anna", 0.5, 64, 0.5)
	b.DropItem(b.level, p.Body.Pos, geom.Vec3{}, b.stack("diamond", 1), 0)
	p.Health, p.Food = 1, Food{timer: healTicks - 1}
	b.pass(1)
	equal(t, "starved: is dead", p.Dead(), true)
	equal(t, "starved: diamonds on the ground", b.dropped()["minecraft:diamond"], int32(1))
}
