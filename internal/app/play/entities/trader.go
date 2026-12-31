package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	traderPace      = 0.35
	traderFlees     = 0.5
	traderFears     = 8  // blocks to its enemies
	traderNear      = 2  // blocks from the place it goes to
	traderBeside    = 8  // blocks to the side of a home that is out of its reach above or below the ground
	traderWaits     = 5  // looks for a way that gets it nearer in every so many turns, one is two ticks
	traderDrinksFor = 32 // ticks
	traderQuiet     = 7  // of them before the first gulp
	traderGulps     = 4  // ticks between two gulps

	traderPotion key.Key = "minecraft:invisibility"
	traderMilk   key.Key = "minecraft:milk_bucket"
)

// Trader is what only wandering traders have. The offers are those of the villager in it.
type Trader struct {
	Villager
	Leaves int32          // ticks until it goes away, 0 for never
	Goal   *geom.BlockPos // where it wants to be; nil for anywhere
	Home   geom.BlockPos  // around which it stays

	reach int32 // blocks from there, less than 0 for any
	sips  int32 // ticks that it still drinks
}

func wanderingTrader(enemies *[]registry.ID) *species {
	return &species{
		goals: []goal{
			staysAfloat(0), traderDrinks(0), trades(1), traderShuns(1, enemies), panics(1, traderFlees), traderGoes(2), traderReturns(3), stroll(8, traderPace), watches(9, 3), traderWatches(10, 8),
		},
		costs: path.Plain, voice: "wandering_trader", loud: 1, calls: 80, act: traderActs,
		nature: func() nature { return &Trader{Villager: Villager{Trader: container.Trader{Level: 1}}, reach: -1} },
		hooks: hooks{
			keeps: func(m *Mob, at geom.Vec3) bool { return m.Nature.(*Trader).homely(at) },
			wares: []key.Key{"minecraft:wandering_trader/buying", "minecraft:wandering_trader/uncommon", "minecraft:wandering_trader/common"},
			stays: func(*Mob) bool { return true }, sound: traderVoice,
			// A player with its egg makes no baby.
			uses: func(s *Entities, c *click) (done, swings bool) {
				return s.ownEgg(c), false
			},
		},
	}
}

func (x *Trader) load(s *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Leaves = number(c, "DespawnDelay", 0)
	v, _ := c.Get("wander_target")
	if at, ok := v.([]int32); ok && len(at) == 3 {
		x.Goal = &geom.BlockPos{X: at[0], Y: at[1], Z: at[2]}
	}
	x.reach = -1
	if at, ok := skySpot(c, "home_pos"); ok {
		x.Home, x.reach = at, number(c, "home_radius", -1)
	}
	if saved, ok := c.Compound("Offers"); ok {
		x.Trader.Offers, x.unread = s.ReadOffers(saved)
		x.stocked = true
	}
}

func (x *Trader) save(s *Entities, c *nbt.Compound) {
	if c.Put("DespawnDelay", x.Leaves); x.Goal != nil {
		c.Put("wander_target", []int32{x.Goal.X, x.Goal.Y, x.Goal.Z})
	} else {
		c.Delete("wander_target")
	}
	skyNote(c, "home_pos", x.Home, x.reach >= 0)
	note(c, "home_radius", x.reach, x.reach < 0)
	if x.stocked {
		c.Put("Offers", s.WriteOffers(x.Trader.Offers, x.unread...))
	} else {
		c.Delete("Offers")
	}
}

func (x *Trader) renewed(_ *Entities, was nature) nature {
	if old, ok := was.(*Trader); ok {
		x.goesOn(&old.Villager)
		x.sips = old.sips
		*old = *x
		return old
	}
	return x
}

func (x *Trader) leavesIn() int32 { return x.Leaves }

func (*Trader) show(*Entities, *entity.Entity) {}

func traderVoice(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	if sound == "ambient" && shopOf(m).customer != 0 {
		sound = "trade"
	}
	return key.Key("minecraft:entity.wandering_trader." + sound), 1, 1
}

func traderActs(t *thought) {
	x, m := t.m.Nature.(*Trader), &t.m.mind
	if m.pout > 0 {
		if m.pout--; m.pout == 0 {
			t.plan(deed{do: cheersUp})
		}
	}
	if x.customer != 0 && !t.there(x.customer) {
		x.customer = 0
	}
	x.Trader.XP = 0 // it learns nothing
	if x.Leaves <= 0 || x.customer != 0 {
		return
	}
	if x.Leaves == 1 {
		t.dst = append(t.dst, removeLater(t.e.ID, Despawned))
		return
	}
	x.Leaves--
}

// traderThirst returns what a trader wants to drink: a potion against monsters at night, and milk by day to be seen again.
func traderThirst(t *thought) (potion, milk bool) {
	if !t.w.room.Dim.SkyLight {
		return false, false
	}
	hidden := t.m.Effect(t.w.s.data.ID(effectTypes, traderPotion)) > 0
	dark := t.w.room.darkness >= sunset
	return dark && !hidden, !dark && hidden
}

func traderDrinks(rank int8) goal {
	return goal{name: "use_item", rank: rank, each: true, begin: func(t *thought) bool {
		potion, milk := traderThirst(t)
		if have := t.m.Gear[MainHand]; !potion && !milk || have.Count > 0 && !t.w.s.isItem(have, traderMilk) && !t.w.s.isItem(have, "minecraft:potion") {
			return false
		}
		t.m.Nature.(*Trader).sips = traderDrinksFor
		starts := deed{do: traderRaises}
		if milk {
			starts.name = traderMilk
		}
		t.plan(starts)
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Trader).sips > 0 }, run: func(t *thought) {
		x := t.m.Nature.(*Trader)
		switch x.sips--; {
		case x.sips == 0:
			t.plan(deed{do: traderSwallows})
		case x.sips > 0 && traderDrinksFor-x.sips >= traderQuiet && x.sips%traderGulps == 0:
			t.plan(deed{do: traderSips})
		}
	}}
}

// traderRaises puts a drink into the hand of a trader.
func traderRaises(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	st := s.one(traderMilk)
	if d.name != traderMilk {
		st = s.withPart(s.one("minecraft:potion"), potionPart, nbt.NewCompound().Put("potion", string(traderPotion)))
	}
	s.rearm(e, m, MainHand, st)
	draws(s, e, m, &deed{n: 1})
}

func traderSips(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	name, volume := key.Key("drink_potion"), float32(0.35)
	if s.isItem(m.Gear[MainHand], traderMilk) {
		name, volume = "drink_milk", 0.5
	}
	s.play(e, "minecraft:entity.wandering_trader."+name, volume, s.rand.Float32()*0.1+0.9, true)
}

func traderSwallows(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	draws(s, e, m, d)
	st := m.Gear[MainHand]
	milk := s.isItem(st, traderMilk)
	if !milk && !s.isItem(st, "minecraft:potion") {
		return
	}
	s.rearm(e, m, MainHand, item.Stack{})
	name := key.Key("disappeared")
	if milk {
		name = "reappeared"
		s.ClearEffects(e, ByMilk)
	} else {
		list, _ := s.potionIn(st, 1)
		s.drink(e, list, ByDrink)
	}
	if alive(e) {
		s.play(e, "minecraft:entity.wandering_trader."+name, 0.8, s.rand.Float32()*0.2+0.9, true)
	}
}

// traderShuns keeps a trader away from its enemies.
func traderShuns(rank int8, enemies *[]registry.ID) goal {
	return goal{name: "avoid_entity", rank: rank, uses: walks, begin: func(t *thought) bool {
		o := t.closestOf(*enemies, traderFears, 3, func(_ *entity.Entity, m *Mob) bool { return !m.harmless() })
		if o == nil || !t.mayLook() {
			return false
		}
		from := o.Body.Pos
		to, ok := t.place(16, 7, &from)
		return ok && between(to, from) >= between(t.b.Pos, from) && t.leave(to, traderFlees)
	}, stay: walking, end: halts}
}

// traderGoes takes a trader to where it wants to be. It forgets the place there, or when something stops it on its way. Where it
// gets no nearer it stands and waits for a way.
func traderGoes(rank int8) goal {
	far := func(t *thought) bool {
		x := t.m.Nature.(*Trader)
		return x.Goal != nil && between(middle(*x.Goal), t.b.Pos) > traderNear*traderNear
	}
	return goal{name: "wandering_trader_wander_to_position", rank: rank, uses: walks, begin: far, stay: far, run: func(t *thought) {
		m := &t.m.mind
		if m.retry--; m.retry <= 0 && !t.walking() && t.mayLook() {
			m.retry = traderWaits
			t.leave(middle(*t.m.Nature.(*Trader).Goal), traderPace)
		}
	}, end: func(t *thought) {
		halts(t)
		t.m.Nature.(*Trader).Goal = nil
	}}
}

// homely reports whether a place is close enough to the home of a trader. One that is too high or too deep it stays next to.
func (x *Trader) homely(at geom.Vec3) bool {
	home, reach := middle(x.Home), float64(x.reach)
	if reach < 0 {
		return true
	}
	if math.Abs(at.Y-home.Y) < reach {
		return between(at, home) <= reach*reach
	}
	return math.Hypot(at.X-home.X, at.Z-home.Z) <= traderBeside
}

// traderReturns takes a trader home at once after something drove it away.
func traderReturns(rank int8) goal {
	return goal{name: "move_towards_restriction", rank: rank, uses: walks, begin: func(t *thought) bool {
		x, m := t.m.Nature.(*Trader), &t.m.mind
		if x.homely(t.b.Pos) {
			return false
		}
		if m.retry--; m.retry > 0 || !t.mayLook() {
			return false
		}
		m.retry = traderWaits
		return t.leave(middle(x.Home), traderPace)
	}, stay: walking, end: halts}
}

// traderWatches makes a trader look at another being close by.
func traderWatches(rank int8, reach float64) goal {
	return goal{name: "villager_look_at_trading_player", rank: rank, uses: looks, begin: func(t *thought) bool {
		m := &t.m.mind
		if m.dice.share() >= lookOdds {
			return false
		}
		o := t.closest(reach, 3, func(*entity.Entity, *Mob) bool { return true })
		if o == nil {
			return false
		}
		m.watch, m.watching = o.ID, 20+m.dice.below(20)
		return true
	}, stay: func(t *thought) bool {
		o, _ := t.mob(t.m.mind.watch)
		return o != nil && t.m.mind.watching > 0 && between(o.Body.Pos, t.b.Pos) <= reach*reach
	}, run: func(t *thought) {
		t.m.mind.watching--
		if o, _ := t.mob(t.m.mind.watch); o != nil {
			t.lookAtEntity(o, headTurn)
		}
	}}
}
