package entities

import (
	"math"
	"slices"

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
	traderFearsUp   = 3  // blocks between it and an enemy above or below
	traderNear      = 2  // blocks from the place it goes to
	traderBeside    = 8  // blocks to the side of a home that is out of its reach above or below the ground
	traderSide      = 16 // blocks along each axis to where it runs from somebody, or walks on its way home
	traderUp        = 7
	traderWaits     = 5  // looks for a way that gets it nearer in every so many turns, one is two ticks
	traderDrinksFor = 32 // ticks
	traderQuiet     = 9  // of them before the first gulp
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

	NoPotion, NoMilk bool // it does not drink that, because a plugin wants it so

	reach  int32 // blocks from there, less than 0 for any
	sips   int32 // ticks that it still drinks
	again  bool  // it drinks the same once more after that
	astray bool  // it looks for a place on its way home
}

// traderEnemies are those whom a trader runs away from, and from how many blocks away.
type traderEnemies struct {
	kinds []registry.ID
	reach map[registry.ID]float64
	most  float64
}

func (x *traderEnemies) read(s *Entities) {
	x.reach = map[registry.ID]float64{}
	x.kinds = s.typesOf(func(id registry.ID, kind *registry.EntityType) bool {
		for _, foe := range []struct {
			class string
			reach float64
		}{{"Zombie", 8}, {"Vindicator", 8}, {"Vex", 8}, {"Zoglin", 10}, {"Evoker", 12}, {"Illusioner", 12}, {"Pillager", 15}} {
			if kind.Is(foe.class) {
				x.reach[id], x.most = foe.reach, max(x.most, foe.reach)
				return true
			}
		}
		return false
	})
}

func wanderingTrader(enemies *traderEnemies) *species {
	k := &species{
		goals: []goal{
			staysAfloat(0), traderDrinks(0), trades(1), traderShuns(1, enemies), panics(1, traderFlees), traderGoes(2), traderReturns(3), stroll(8, traderPace), watchesAt(9, 3, rareLooks), traderWatches(10, 8),
		},
		costs: path.Plain, voice: "wandering_trader", loud: 1, calls: 80, grown: true, act: traderActs,
		nature: func() nature { return &Trader{Villager: Villager{Trader: container.Trader{Level: 1}}, reach: -1} },
		hooks: hooks{
			keeps: func(m *Mob, at geom.Vec3) bool { return m.Nature.(*Trader).homely(at) },
			wares: []key.Key{"minecraft:wandering_trader/buying", "minecraft:wandering_trader/uncommon", "minecraft:wandering_trader/common"},
			stays: func(*Mob) bool { return true },
			// Up to 26.3 nobody trades with the egg of a villager in the hand.
			uses: func(s *Entities, c *click) (done, swings bool) {
				return s.data.Version.Protocol < protocol26_4 && c.st.Count > 0 && s.data.Hatches(c.st.Item) == s.Types.ID("minecraft:villager"), false
			},
		},
	}
	k.costs[path.Fire] = -1
	return k
}

func (x *Trader) load(s *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Leaves = number(c, "DespawnDelay", 0)
	v, _ := c.Get("wander_target")
	if at, ok := v.([]int32); ok && len(at) == 3 {
		x.Goal = &geom.BlockPos{X: at[0], Y: at[1], Z: at[2]}
	}
	x.Home, _ = skySpot(c, "home_pos")
	x.reach = number(c, "home_radius", -1)
	x.NoPotion, _ = c.Bool(savedNoPotion)
	x.NoMilk, _ = c.Bool(savedNoMilk)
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
	if c.Delete(savedNoPotion); x.NoPotion {
		c.PutBool(savedNoPotion, true)
	}
	if c.Delete(savedNoMilk); x.NoMilk {
		c.PutBool(savedNoMilk, true)
	}
	if x.stocked {
		c.Put("Offers", s.WriteOffers(x.Trader.Offers, x.unread...))
	} else {
		c.Delete("Offers")
	}
}

func (x *Trader) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Trader)
	f.goesOn(&x.Villager)
	f.sips, f.again, f.astray = x.sips, x.again, x.astray
	*x = *f
}

func (x *Trader) leavesIn() int32 { return x.Leaves }

func (*Trader) show(*Entities, *entity.Entity) {}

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
	hidden, x := t.m.Effect(t.w.s.data.ID(effectTypes, traderPotion)) > 0, t.m.Nature.(*Trader)
	dark := t.w.room.darkness >= sunset
	return dark && !hidden && !x.NoPotion, !dark && hidden && !x.NoMilk
}

// traderCups are what the hand of a trader may hold when it wants to drink.
var traderCups = [...]key.Key{traderMilk, "minecraft:potion", "minecraft:bucket", "minecraft:glass_bottle"}

func (s *Entities) traderFree(m *Mob) bool {
	have := m.Gear[MainHand]
	return have.Count <= 0 || slices.ContainsFunc(traderCups[:], func(name key.Key) bool { return s.isItem(have, name) })
}

// traderDrinks lets a trader drink. It does so twice in a row, since it is still seen, or unseen, in the moment in which its cup is empty.
func traderDrinks(rank int8) goal {
	return goal{name: "use_item", rank: rank, each: true, begin: func(t *thought) bool {
		potion, milk := traderThirst(t)
		if !potion && !milk || !t.w.s.traderFree(t.m) {
			return false
		}
		x := t.m.Nature.(*Trader)
		x.sips, x.again = traderDrinksFor+1, true
		starts := deed{do: traderRaises}
		if milk {
			starts.name = traderMilk
		}
		t.plan(starts)
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Trader).sips >= 0 }, run: func(t *thought) {
		x := t.m.Nature.(*Trader)
		switch x.sips--; {
		case x.sips == -1:
			t.plan(deed{do: traderLowers})
		case x.sips == 0:
			last := deed{do: traderSwallows}
			if x.again {
				last.n, x.sips, x.again = 1, traderDrinksFor, false
			}
			t.plan(last)
		case x.sips > 0 && traderDrinksFor-x.sips >= traderQuiet && (traderDrinksFor-x.sips-traderQuiet)%traderGulps == 0:
			t.plan(deed{do: traderSips})
		}
	}}
}

// traderRaises puts a drink into the hand of a trader, unless it has got something else meanwhile.
func traderRaises(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if !s.traderFree(m) {
		x := m.Nature.(*Trader)
		x.sips, x.again = -1, false
		return
	}
	st := s.one(traderMilk)
	if d.name != traderMilk {
		st = s.withPart(s.one("minecraft:potion"), potionPart, nbt.NewCompound().Put("potion", string(traderPotion)))
	}
	s.rearm(e, m, MainHand, st)
	draws(s, e, m, &deed{n: 1})
}

func traderSips(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	name := key.Key("drink_potion")
	if s.isItem(m.Gear[MainHand], traderMilk) {
		name = "drink_milk"
	}
	s.play(e, "minecraft:entity.wandering_trader."+name, 0.5, s.rand.Float32()*0.1+0.9, true)
}

// traderSwallows ends a drink. With n it raises another one.
func traderSwallows(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	st := m.Gear[MainHand]
	milk := s.isItem(st, traderMilk)
	if !milk && !s.isItem(st, "minecraft:potion") {
		draws(s, e, m, &deed{})
		return
	}
	traderSips(s, e, m, d)
	draws(s, e, m, &deed{})
	name, cup := key.Key("disappeared"), s.one("minecraft:glass_bottle")
	if milk {
		name, cup = "reappeared", s.one("minecraft:bucket")
	}
	s.rearm(e, m, MainHand, cup)
	if milk {
		s.ClearEffects(e, ByMilk)
	} else {
		list, _ := s.potionIn(st, 1)
		s.drink(e, list, ByDrink)
	}
	if alive(e) {
		s.play(e, "minecraft:entity.wandering_trader."+name, 1, s.rand.Float32()*0.2+0.9, true)
		if d.n > 0 && m.Gear[MainHand] == cup {
			raises := deed{}
			if milk {
				raises.name = traderMilk
			}
			traderRaises(s, e, m, &raises)
		}
	}
}

// traderLowers takes the empty cup out of the hand of a trader.
func traderLowers(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if have := m.Gear[MainHand]; s.isItem(have, "minecraft:glass_bottle") || s.isItem(have, "minecraft:bucket") {
		s.rearm(e, m, MainHand, item.Stack{})
	}
}

// traderShuns keeps a trader away from its enemies.
func traderShuns(rank int8, enemies *traderEnemies) goal {
	return goal{name: "avoid_entity", rank: rank, uses: walks, begin: func(t *thought) bool {
		o := t.closestOf(enemies.kinds, enemies.most, traderFearsUp, func(o *entity.Entity, m *Mob) bool {
			far := enemies.reach[o.Type]
			return !m.harmless() && between(o.Body.Pos, t.b.Pos) <= far*far
		})
		if o == nil || !t.mayLook() {
			return false
		}
		from := o.Body.Pos
		to, ok := t.getaway(traderSide, traderUp, from, false)
		return ok && between(to, from) >= between(t.b.Pos, from) && t.leave(to, traderFlees)
	}, stay: walking, end: halts}
}

// getaway finds a place away from another one. It guesses the height too, so on flat ground there is often none: two of three
// times, or every other time if it turns those around that lead there.
func (t *thought) getaway(side, up int32, from geom.Vec3, turns bool) (geom.Vec3, bool) {
	m, f, here := &t.m.mind, t.w.paths, blockAt(t.b.Pos)
	for range placeTries {
		d := geom.BlockPos{X: m.dice.spread(side), Y: m.dice.spread(up), Z: m.dice.spread(side)}
		if float64(d.X)*(t.b.Pos.X-from.X)+float64(d.Z)*(t.b.Pos.Z-from.Z) < 0 {
			if !turns {
				continue
			}
			d.X, d.Z = -d.X, -d.Z
		}
		p := geom.BlockPos{X: here.X + d.X, Y: here.Y + d.Y, Z: here.Z + d.Z}
		if t.heldFrom(p) || !f.Stands(p) || t.m.kind.costs[f.Kind(p)] != 0 {
			continue
		}
		if k := t.m.kind; k.keeps == nil || k.keeps(t.m, middle(p)) {
			return middle(p), true
		}
	}
	return geom.Vec3{}, false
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
	if reach < 0 || x.astray {
		return true
	}
	if math.Abs(at.Y-home.Y) < reach {
		return between(at, home) <= reach*reach
	}
	return math.Hypot(at.X-home.X, at.Z-home.Z) <= traderBeside
}

// traderReturns takes a trader home at once after something drove it away, from one place roughly in that direction to the next.
func traderReturns(rank int8) goal {
	return goal{name: "move_towards_restriction", rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Trader)
		if x.homely(t.b.Pos) || !t.mayLook() {
			return false
		}
		x.astray = true
		home := middle(x.Home)
		to, ok := t.getaway(traderSide, traderUp, geom.Vec3{X: 2*t.b.Pos.X - home.X, Z: 2*t.b.Pos.Z - home.Z}, true)
		x.astray = false
		return ok && t.leave(to, traderPace)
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
