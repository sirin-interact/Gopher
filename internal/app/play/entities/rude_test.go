package entities

import (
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
func (x *rude) Boosting(_ *Player, e *entity.Entity, _ item.Stack, _ bool, _ *bool) bool {
	return x.hears("boosting", e)
}
func (x *rude) Releasing(e *entity.Entity, _ *tick.Level, _ geom.BlockPos) bool {
	return x.hears("releasing", e)
}
func (x *rude) Zapping(e, _, _ *entity.Entity) bool               { return x.hears("zapping", e) }
func (x *rude) Shearing(e *entity.Entity, _ *Shears) bool         { return x.hears("shearing", e) }
func (x *rude) Dyeing(e *entity.Entity, _ *Player, _ *uint8) bool { return x.hears("dyeing", e) }
func (x *rude) Hurting(e *entity.Entity, _ *Hit) bool             { return x.hears("hurting", e) }
func (x *rude) Picking(e, _ *entity.Entity, _ int32) bool         { return x.hears("picking", e) }
func (x *rude) Entered(e *entity.Entity, _ *tick.Level)           { x.hears("entered", e) }
func (x *rude) Going(e *entity.Entity, _ *tick.Level, _ Exit)     { x.hears("going", e) }
func (x *rude) Dresses() bool                                     { return true }

func (x *rude) Dressed(e *entity.Entity, _ []uint8, _, _ []item.Stack) { x.hears("dressed", e) }

func (x *rude) Placing(_ *Player, e *entity.Entity, _ geom.BlockPos, _ geom.Face, _ bool, _ item.Stack) bool {
	return x.hears("placing", e)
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
	glides := func(b *lab, p *Player) {
		p.SetFlag(b.known.flags, flagGliding, true)
		b.UseItem(p, false)
	}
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
		{"a rocket that pulls", "launching", "firework_rocket", "firework_rocket", glides},
		{"a rocket that pulls and that others hear of first", "boosting", "firework_rocket", "firework_rocket", glides},
		{"a rocket of a villager", "launching", "firework_rocket", "stone", func(b *lab, _ *Player) {
			e, m := b.put("villager", 3.5, 64, 0.5)
			villagerFires(b.Entities, e, m, nil)
		}},
		{"what comes out of a spawner", "releasing", "minecart", "stone", func(b *lab, _ *Player) {
			b.Uncage(b.level, geom.BlockPos{Y: 64}, &Caged{Being: nbt.NewCompound().Put("id", "minecraft:minecart"), Reach: 1, Crowd: 9, Why: FromCage})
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
			to := geom.Vec3{X: 1, Y: 63.5, Z: 0.5}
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
		done = b.dyeWool(e, nil, 5)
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
	for _, asked := range []string{"hurting", "wearing", "tiring"} {
		dressed()
		x.at, x.does, x.deaths = asked, func(e *entity.Entity) { b.Kill(e); b.Respawn(p, at) }, 0
		b.Hurt(p.Entity, b.Damage(mobAttack), 9)
		equal(t, asked+": deaths of one who comes back at once", x.deaths, 1)
		equal(t, asked+": health in its next life", p.Health, float32(20))
	}

	for _, damage := range []float32{100, 1} { // more than absorption takes, and less
		e, m := b.put("zombie", 2.5, 64, 0.5)
		m.Absorption, x.deaths = 4, 0
		b.env.Count = func(_ *entity.Entity, _, name key.Key, _ int64) {
			if name == "minecraft:damage_dealt_absorbed" {
				b.env.Count = nil
				b.Kill(e)
			}
		}
		b.hits(p, e, damage)
		equal(t, "counted", b.env.Count == nil, true)
		equal(t, "deaths of a being because of a statistic", x.deaths, 1)
	}

	e, m := b.put("zombie", 2.5, 64, 0.5)
	m.Absorption, x.deaths = 4, 0
	b.env.Count = func(_ *entity.Entity, _, name key.Key, _ int64) {
		if name == "minecraft:damage_dealt_absorbed" {
			b.env.Count = nil
			if err := b.Rewrite(e, b.Save(e)); err != nil {
				t.Error(err)
			}
		}
	}
	b.hits(p, e, 100)
	equal(t, "a rewritten being has no health but has not died", LivingOf(e).Dead() && x.deaths == 0, false)
	b.Vanish(e)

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

	e, m := b.put("zombie", 0.5, 64, 0.5)
	m.Gear[Head] = b.stack("iron_helmet", 1)
	bare := b.Save(e)
	bare.Delete("equipment")
	told := false
	x.at, x.does = "scuffing", func(*entity.Entity) {
		if err := b.Rewrite(e, bare); err != nil {
			t.Error(err)
		}
		x.at, x.does = "dressed", func(*entity.Entity) { told = true }
	}
	for range 40 {
		feelsTheSun(b.Entities, e, m, nil)
	}
	equal(t, "heard of the helmet that wears off", x.at, "dressed")
	equal(t, "one without a helmet puts it on", told, false)
}

// TestGolemsThatAreRobbedAtAChest has a plugin that takes away what a golem holds as soon as the first part of it is in a chest.
func TestGolemsThatAreRobbedAtAChest(t *testing.T) {
	b, x := newRude(t)
	c := b.testChests()
	at := b.chest(c, "chest", 3, 64, 0, b.stack("cobblestone", 60))
	e, m := b.put("copper_golem", 0.5, 64, 0.5)
	m.Gear[MainHand] = b.stack("cobblestone", 16)
	x.at, x.does = "dressed", b.strips(MainHand)
	b.copperGolemFills(b.rooms[0], e, m, c, at, 27, true)
	equal(t, "in the chest, in the hand, on the ground", [3]int32{c.count(at), m.Gear[MainHand].Count, b.dropped()["minecraft:cobblestone"]}, [3]int32{64, 0, 12})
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

// TestAllaysOfThoseWhoAreGone has plugins that end a player as soon as an allay lets go of what the player takes from it.
func TestAllaysOfThoseWhoAreGone(t *testing.T) {
	for what, does := range map[string]func(b *lab, p *Player){
		"kicked": func(b *lab, p *Player) { b.Leave(p) }, "killed": func(b *lab, p *Player) { b.Kill(p.Entity) },
	} {
		b, x := newRude(t)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("allay", 1.5, 64, 0.5)
		m.Gear[MainHand] = b.stack("diamond", 1)
		x.at, x.does = "dressed", func(*entity.Entity) { does(b, p) }
		b.Interact(p, e, Touch{})
		equal(t, what+": diamonds on the ground", m.Gear[MainHand].Count+b.dropped()["minecraft:diamond"], int32(1))
	}
}

// TestTheDeadTakeNothing has players who die right before they would pick something up.
func TestTheDeadTakeNothing(t *testing.T) {
	b, x := newRude(t)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.DropItem(b.level, p.Body.Pos, geom.Vec3{}, b.stack("diamond", 1), 0)
	x.at, x.does = "picking", func(e *entity.Entity) { b.Kill(e) }
	b.gather(b.rooms[0], p)
	equal(t, "killed: diamonds on the ground", b.dropped()["minecraft:diamond"], int32(1))

	b, x = newRude(t)
	b.rules.difficulty = hard
	p, _ = b.join("Anna", 0.5, 64, 0.5)
	b.DropItem(b.level, p.Body.Pos, geom.Vec3{}, b.stack("diamond", 1), 0)
	p.Health, p.Food = 1, Food{timer: healTicks - 1}
	asked := false
	x.at, x.does = "picking", func(*entity.Entity) { asked = true }
	b.pass(1)
	equal(t, "starved: is asked to pick something up", asked, false)
	equal(t, "starved: is dead", p.Dead(), true)
	equal(t, "starved: diamonds on the ground", b.dropped()["minecraft:diamond"], int32(1))
}
