package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Panda is what only pandas have. Its genes are a part of the saved form.
type Panda struct {
	gene   string // that decides how it is
	does   pandaDeed
	left   int32 // ticks of a roll that are over
	eats   int32 // ticks of a meal that are over, 0 when it does not eat
	sneeze int32 // ticks since it feels a tickle, 0 when it does not
	sulks  int32 // ticks until it shakes its head again
	shakes int32 // ticks in which it shakes its head
	rests  int32 // ticks until it sits down again
	wakes  int32 // ticks until it lies down again
	pushed geom.Vec3
	food   entity.ID
	seat
}

// pandaDeed is what a panda does with its whole body. Its values are bits that clients know.
type pandaDeed uint8

const (
	pandaNothing pandaDeed = 0
	pandaRolls   pandaDeed = 4
	pandaEats    pandaDeed = 8
	pandaLies    pandaDeed = 16

	pandaSneezes = 2
)

const (
	pandaMain   = "MainGene"
	pandaHidden = "HiddenGene"

	pandaNormal     = "normal"
	pandaLazy       = "lazy"
	pandaWorried    = "worried"
	pandaPlayful    = "playful"
	pandaBrown      = "brown"
	pandaWeak       = "weak"
	pandaAggressive = "aggressive"

	pandaMutates    = 32 // one of so many genes changes
	pandaWeakHealth = 10
	pandaLazySpeed  = float64(float32(0.07))
	pandaSneeze     = 6000 // one of so many ticks
	pandaSneezeWeak = 500
	pandaSneezeFar  = 10.0
	pandaSneezeLoot = "minecraft:gameplay/panda_sneeze"
	pandaGrove      = 7 // blocks sideways in which bamboo has to grow
	pandaGroveUp    = 2 // and up from its feet

	pandaShakes    = 32 // ticks
	pandaTickles   = 20 // ticks before a sneeze
	pandaRollTime  = 32
	pandaHop       = 0.27
	pandaPush      = 0.2
	pandaPushYoung = 0.1
	pandaRollOdds  = 37 // one of so many looks, which are two ticks apart
	pandaBabyOdds  = 335
	pandaNapOdds   = 200
	pandaWakeOdds  = 1000
	pandaNapGap    = 200  // ticks between two naps
	pandaHelps     = 16.0 // blocks to the side

	pandaSitOdds   = 200 // one of so many looks takes one to food on the ground
	pandaRiseOdds  = 280
	pandaHunger    = 80  // one of so many ticks on its bottom begins a meal
	pandaBites     = 5   // ticks between two bites
	pandaMeal      = 80  // ticks of a meal at least
	pandaEndOdds   = 20  // one of so many ticks after that ends it
	pandaFull      = 100 // ticks of a meal after which everything in its paw is gone
	pandaRest      = 20  // ticks, 10 to 160 times
	pandaRestLeast = 10
	pandaRestMore  = 151
)

// Estimates.
const (
	pandaSulks   = 600
	pandaSees    = 6.0
	pandaHurries = 1.2 // pace to its food
	pandaHelpsUp = 10.0
)

func pandaKind(f *farmFinds) *species {
	k := animal("panda", 2, 1, 1.25, "minecraft:panda_food")
	k.nature = func() nature { return &Panda{gene: pandaNormal} }
	worried := func(t *thought) bool { return pandaIs(t, pandaWorried) }
	k.goals = []goal{
		staysAfloat(0), keepsSeat(neverCalm), pandaCowers(1), panics(1, 2), pandaBreeds(2, f), fightsOn(3, 1.2, nil),
		pandaDines(3), pandaNap(3), tempted(3, 1), onlyWhen(worried, shunsPlayers(4, 8, 2, 2, nil)),
		farmRarely(10, onlyWhen(worried, shuns(4, "Monster", 4, 2, 2))), pandaTumble(4), followsParent(4, 1.25), watches(6, 6), glances(7), stroll(8, 1),
	}
	k.hunts = []goal{onlyWhen(farmGrown, strikesBack(1, false))}
	k.act, k.uses, k.dreads, k.hit, k.wounded, k.sound = pandaMinds, pandaFed, farmDread, pandaStops, pandaCallsOthers, pandaSound
	k.mute = true
	k.spawns, k.born, k.bears = onBlocks("minecraft:animals_spawnable_on"), pandaBorn, pandaBears
	return k
}

func pandaIs(t *thought, gene string) bool { return t.m.Nature.(*Panda).gene == gene }

// load leaves the attributes of a file as they are, which its gene has changed already.
func (x *Panda) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	if _, ok := c.List("attributes"); ok {
		x.gene = pandaShown(c)
	}
}

func (*Panda) save(*Entities, *nbt.Compound) {}

func (x *Panda) takesOver(_ *Entities, was nature) {
	if old, ok := was.(*Panda); ok {
		x.does, x.left, x.eats, x.seat = old.does, old.left, old.eats, old.seat
	}
}

func (x *Panda) barred(t *thought) bool { return x.refused() && !t.w.s.pandaLikes(t.m.Gear[MainHand]) }
func (x *Panda) rises()                 { x.sits = false }
func (x *Panda) stays()                 {}

func (x *Panda) show(s *Entities, e *entity.Entity) {
	x.gene = pandaShown(e.Extra)
	bits := uint8(x.does &^ pandaEats)
	if x.seat.sits {
		bits |= uint8(pandaEats)
	}
	if x.sneeze > 0 {
		bits |= pandaSneezes
	}
	s.mark(e, "Panda", "DATA_ID_FLAGS", int8(bits))
	s.mark(e, "Panda", "SNEEZE_COUNTER", x.sneeze)
	s.mark(e, "Panda", "EAT_COUNTER", x.eats)
	s.mark(e, "Panda", "UNHAPPY_COUNTER", x.shakes)
}

// --- genes --------------------------------------------------------------------------------------------------------------

// pandaGrows gives a new panda the health and the speed of its gene. One that is made with other genes later keeps its own.
func (s *Entities) pandaGrows(e *entity.Entity, m *Mob) {
	gene := pandaShown(e.Extra)
	health, speed := m.plain(s.known.maxHealth), m.plain(s.known.speed)
	switch gene {
	case pandaWeak:
		health = pandaWeakHealth
	case pandaLazy:
		speed = pandaLazySpeed
	}
	m.SetBase(s.known.maxHealth, health)
	m.SetBase(s.known.speed, speed)
	s.SetHealth(e, m.Health)
}

// pandaShown returns the gene that one sees. Weak and brown ones need both.
func pandaShown(c *nbt.Compound) string {
	first, _ := c.String(pandaMain)
	second, _ := c.String(pandaHidden)
	if !slices.Contains(genes, first) || (first == pandaWeak || first == pandaBrown) && first != second {
		return pandaNormal
	}
	return first
}

// pandaGeneOf returns one of the two genes of a parent, or now and then a new one.
func (s *Entities) pandaGeneOf(e *entity.Entity) string {
	name, ok := e.Extra.String([...]string{pandaMain, pandaHidden}[s.rand.IntN(2)])
	switch {
	case s.rand.IntN(pandaMutates) == 0:
		return s.gene()
	case !ok:
		return pandaNormal
	}
	return name
}

func pandaBorn(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	s.farmGroup(e, b, 1, farmBabies)
	s.pandaGrows(e, m)
	m.Nature.show(s, e)
}

func pandaBears(s *Entities, child, a, b *entity.Entity) {
	m := child.Logic.(*Mob)
	one, two := s.pandaGeneOf(a), s.pandaGeneOf(b)
	if s.rand.IntN(2) == 0 {
		one, two = two, one
	}
	child.Extra.Put(pandaMain, one).Put(pandaHidden, two)
	s.pandaGrows(child, m)
	m.Nature.show(s, child)
	s.SetHealth(child, float32(m.Value(s.known.maxHealth)))
}

// --- what they do -------------------------------------------------------------------------------------------------------

// pandaFree reports whether a panda has time for itself.
func (t *thought) pandaFree() bool {
	return t.b.OnGround && t.m.fluids.Water <= 0 && t.m.mind.target == 0 && t.e.Age >= t.m.scared && t.m.Fire <= 0 && t.e.Vehicle == 0
}

// begins starts something that takes a while, or ends it.
func (x *Panda) begins(t *thought, what pandaDeed) {
	x.does, x.left, x.eats = what, 0, 0
	t.plan(deed{do: pandaShows})
}

func pandaShows(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.settles(e, m, m.Nature.(*Panda).does == pandaEats)
}

// pandaMinds lets babies sneeze, adults pick up food, and counts.
func pandaMinds(t *thought) {
	x, d := t.m.Nature.(*Panda), &t.m.mind.dice
	t.farmForgives()
	x.sulks, x.rests, x.wakes = max(x.sulks-1, 0), max(x.rests-1, 0), max(x.wakes-1, 0)
	if x.shakes > 0 {
		x.shakes--
		t.plan(deed{do: showsItself})
		if x.shakes == pandaGrumbles || x.shakes == pandaGrumblesAgain {
			t.plan(deed{do: pandaRefuses})
		}
	}
	if !t.m.Baby() {
		if x.sneeze > 0 {
			x.sneeze = 0
			t.plan(deed{do: showsItself})
		}
		if x.does == pandaEats {
			t.pandaChews(x)
		}
		if x.gene != pandaWorried && !t.w.s.pandaLikes(t.m.Gear[MainHand]) {
			t.pandaGathers()
		}
		return
	}
	odds := int32(pandaSneeze)
	if x.gene == pandaWeak {
		odds = pandaSneezeWeak
	}
	switch {
	case x.sneeze > pandaTickles-1:
		x.sneeze = 0
		t.plan(deed{do: pandaBlasts})
	case x.sneeze > 0:
		x.sneeze++
		t.plan(deed{do: showsItself})
	case d.below(odds) == 0:
		x.sneeze = 1
		t.plan(deed{do: pandaTickled})
	}
}

// What is left of the time in which it shakes its head when it complains.
const (
	pandaGrumbles      = 28
	pandaGrumblesAgain = 13
)

// pandaChews counts the ticks of the meals of a panda that sits.
func (t *thought) pandaChews(x *Panda) {
	switch d := &t.m.mind.dice; {
	case !t.pandaFree():
		x.begins(t, pandaNothing)
		return
	case !t.w.s.pandaLikes(t.m.Gear[MainHand]):
		return
	case x.eats == 0:
		if d.below(pandaHunger) != 0 {
			return
		}
		x.eats = 2
	case x.eats > pandaMeal && d.below(pandaEndOdds) == 0:
		if x.eats > pandaFull {
			t.plan(deed{do: pandaSwallows})
		}
		x.eats = 0
	default:
		if x.eats%pandaBites == 0 {
			t.plan(deed{do: pandaChewing})
		}
		x.eats++
	}
	t.plan(deed{do: showsItself})
}

// pandaGathers makes a panda pick up all of the food at its feet.
func (t *thought) pandaGathers() {
	if (t.e.Age+int32(t.e.ID))%lookForItems != 0 || t.w.room.ents.Count(t.w.s.known.item) == 0 {
		return
	}
	t.w.room.ents.Around(entity.Grow(t.b.Box(), itemReach, 0, itemReach), func(o *entity.Entity) bool {
		it, ok := o.Logic.(*Item)
		if !ok || !it.forMobs(o) || !t.w.s.pandaLikes(it.Stack) {
			return true
		}
		t.plan(deed{do: pandaPicks, other: o.ID})
		return false
	})
}

func pandaPicks(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		if it, ok := o.Logic.(*Item); ok {
			if got := s.grab(e, m, o, it, it.Stack.Count); got.Count > 0 {
				s.equip(e, m, MainHand, got)
			}
		}
	}
}

func pandaTickled(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	m.Nature.show(s, e)
	s.play(e, "minecraft:entity.panda.pre_sneeze", 1, 1, true)
}

// pandaBlasts is a sneeze, which frightens the grown ones around.
func pandaBlasts(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	m.Nature.show(s, e)
	s.play(e, "minecraft:entity.panda.sneeze", 1, 1, true)
	r, at := s.roomOf(e), e.Body.Pos
	var others []*entity.Entity
	r.ents.InBox(entity.Grow(e.Body.Box(), pandaSneezeFar, pandaSneezeFar, pandaSneezeFar), func(o *entity.Entity) bool {
		if x, ok := o.Logic.(*Mob); ok && o.Type == e.Type && !x.Baby() && !x.Dead() && o.Body.OnGround && x.fluids.Water <= 0 {
			others = append(others, o)
		}
		return len(others) < farmHelpers
	})
	for _, o := range others {
		v := o.Body.Vel
		v.Y = o.Logic.(*Mob).Value(s.known.jumpStrength)
		s.SetVelocity(o, v)
	}
	if !s.rule(r.Level, "minecraft:mob_drops") {
		return
	}
	for _, st := range s.roll(e, pandaSneezeLoot, Occasion{}) {
		s.shed(e, r.Level, at, s.hopping(), st)
	}
}

// pandaCowers keeps a worried panda in its place during a thunderstorm. Its client shows how it shakes.
func pandaCowers(rank int8) goal {
	afraid := func(t *thought) bool {
		return pandaIs(t, pandaWorried) && t.w.room.raining && t.w.s.env.Sky.Thundering(t.w.room.Level)
	}
	return goal{name: "panda_panic", rank: rank, uses: walks | looks | jumps, begin: afraid, stay: afraid, run: halts}
}

// pandaBreeds is breeds for those who need bamboo around them.
func pandaBreeds(rank int8, f *farmFinds) goal {
	g := breeds(rank, 1)
	g.name = "panda_breed"
	begin := g.begin
	g.begin = func(t *thought) bool {
		x := t.m.Nature.(*Panda)
		if x.sulks > 0 && (t.e.Age+int32(t.e.ID))%20 != 0 || !begin(t) {
			return false
		}
		if t.pandaInGrove(f.bamboo) {
			return true
		}
		if x.sulks <= 0 {
			x.sulks, x.shakes = pandaSulks, pandaShakes
		}
		return false
	}
	run := g.run
	g.run = func(t *thought) {
		if run(t); !t.b.OnGround && t.m.fluids.Water <= 0 {
			t.m.mind.failed, t.m.mind.retry = 0, 0 // there is no way in the air, but as soon as it stands
		}
	}
	return g
}

func (t *thought) pandaInGrove(bamboo []registry.State) bool {
	here := blockAt(t.b.Pos)
	for dy := range int32(pandaGroveUp + 1) {
		for dx := int32(-pandaGrove); dx <= pandaGrove; dx++ {
			for dz := int32(-pandaGrove); dz <= pandaGrove; dz++ {
				if state, _ := t.w.room.Blocks.Get(geom.BlockPos{X: here.X + dx, Y: here.Y + dy, Z: here.Z + dz}); isOne(bamboo, state) {
					return true
				}
			}
		}
	}
	return false
}

func pandaRefuses(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.play(e, "minecraft:entity.panda.cant_breed", 1, 1, true)
}

// pandaNap makes a lazy panda lie on its back.
func pandaNap(rank int8) goal {
	return goal{name: "panda_lie_on_back", rank: rank, uses: walks | looks | jumps, begin: func(t *thought) bool {
		x := t.m.Nature.(*Panda)
		if x.gene != pandaLazy || x.wakes > 0 || !t.pandaFree() || t.m.mind.dice.below(pandaNapOdds) != 0 {
			return false
		}
		t.halt()
		x.begins(t, pandaLies)
		return true
	}, stay: func(t *thought) bool {
		return t.pandaFree() && t.m.mind.dice.below(pandaWakeOdds) != 0
	}, end: func(t *thought) {
		x := t.m.Nature.(*Panda)
		x.wakes = pandaNapGap
		x.begins(t, pandaNothing)
	}}
}

// pandaTumble makes babies and playful ones roll over, wherever that ends.
func pandaTumble(rank int8) goal {
	return goal{name: "panda_roll", rank: rank, uses: walks | looks | jumps, each: true, begin: func(t *thought) bool {
		odds := int32(pandaRollOdds)
		if !pandaIs(t, pandaPlayful) {
			odds = pandaBabyOdds
			if !t.m.Baby() {
				return false
			}
		}
		if t.m.mind.dice.below(odds) != 0 || !t.pandaFree() {
			return false
		}
		t.halt()
		t.m.Nature.(*Panda).begins(t, pandaRolls)
		return true
	}, stay: func(t *thought) bool {
		return t.m.Nature.(*Panda).left < pandaRollTime && t.m.fluids.Water <= 0
	}, run: func(t *thought) {
		x, v := t.m.Nature.(*Panda), &t.b.Vel
		switch x.left {
		case 0:
			sin, cos := math.Sincos(float64(t.b.Rot.Yaw) * math.Pi / 180)
			push := pandaPush
			if t.m.Baby() {
				push = pandaPushYoung
			}
			x.pushed = geom.Vec3{X: v.X - sin*push, Z: v.Z + cos*push}
			v.X, v.Y, v.Z = x.pushed.X, pandaHop, x.pushed.Z
		case 6, 14, 22:
			if v.X, v.Z = 0, 0; t.b.OnGround {
				v.Y = pandaHop
			}
		default:
			v.X, v.Z = x.pushed.X, x.pushed.Z
		}
		x.left++
	}, end: func(t *thought) { t.m.Nature.(*Panda).begins(t, pandaNothing) }}
}

// --- meals --------------------------------------------------------------------------------------------------------------

func (s *Entities) pandaLikes(st item.Stack) bool {
	return st.Count > 0 && s.data.Tagged(itemTypes, "minecraft:panda_eats_from_ground", st.Item)
}

// pandaDines makes a panda sit down with food in its paw, for which it goes to what lies around now and then.
func pandaDines(rank int8) goal {
	holds := func(t *thought) bool { return t.w.s.pandaLikes(t.m.Gear[MainHand]) }
	return goal{name: "panda_sit", rank: rank, uses: walks | looks | jumps, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*Panda)
		if x.rests > 0 && x.does != pandaEats || t.m.Baby() || x.gene == pandaWorried || !t.pandaFree() {
			return false
		}
		if x.food = 0; holds(t) {
			t.halt()
			return true
		}
		if t.m.mind.dice.below(pandaSitOdds) != 0 {
			return false
		}
		o := t.pandaFood()
		if o == nil || !t.mayLook() || !t.leave(o.Body.Pos, pandaHurries) {
			return false
		}
		x.food = o.ID
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Panda)
		switch {
		case !t.pandaFree() && (x.does == pandaEats || !t.walking()):
			return false
		case holds(t):
			return x.does != pandaEats || t.m.mind.dice.below(pandaRiseOdds) != 0
		}
		return x.does != pandaEats && t.w.room.ents.ByID(x.food) != nil
	}, run: func(t *thought) {
		if x := t.m.Nature.(*Panda); holds(t) && x.does != pandaEats {
			t.halt()
			x.begins(t, pandaEats)
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Panda)
		if t.halt(); x.does != pandaEats {
			return
		}
		x.rests = pandaRest * (pandaRestLeast + t.m.mind.dice.below(pandaRestMore))
		x.begins(t, pandaNothing)
		t.plan(deed{do: pandaDrops})
	}}
}

// pandaFood returns food on the ground close by.
func (t *thought) pandaFood() (food *entity.Entity) {
	if t.w.room.ents.Count(t.w.s.known.item) == 0 {
		return nil
	}
	best := pandaSees * pandaSees
	t.w.room.ents.Around(entity.Grow(t.b.Box(), pandaSees, pandaSees, pandaSees), func(o *entity.Entity) bool {
		if it, ok := o.Logic.(*Item); ok && it.forMobs(o) && t.w.s.pandaLikes(it.Stack) {
			if d := between(o.Body.Pos, t.b.Pos); d < best {
				food, best = o, d
			}
		}
		return true
	})
	return food
}

// pandaFed gives a grown panda that is in love or needs a rest from it something to eat, which it does at once.
func pandaFed(s *Entities, c *click) (done, swings bool) {
	x := c.m.Nature.(*Panda)
	if !c.m.kind.eats(c.st) || c.m.Baby() || c.m.Love <= 0 && c.m.Growth <= 0 || x.sits || c.m.fluids.Water > 0 {
		return false, false
	}
	one := c.st.WithCount(1)
	if !(&price{c.p, c.slot, c.st}).paid() {
		return true, false
	}
	x.does, x.eats = pandaEats, 1
	stays := c.m.Stays
	s.equip(c.e, c.m, MainHand, one)
	c.m.Stays = stays // unlike one that has picked it up
	if alive(c.e) {
		pandaShows(s, c.e, c.m, nil)
	}
	return true, true
}

func pandaChewing(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	st := m.Gear[MainHand]
	if st.Count <= 0 {
		return
	}
	s.play(e, "minecraft:entity.panda.eat", 0.5+0.5*float32(s.rand.IntN(2)), 1+(s.rand.Float32()-s.rand.Float32())*0.2, true)
}

// pandaSwallows empties the paw of a panda.
func pandaSwallows(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if s.pandaLikes(m.Gear[MainHand]) {
		s.noise(e, noise.Eat)
		s.pandaEmpties(e, m)
	}
}

func (s *Entities) pandaEmpties(e *entity.Entity, m *Mob) {
	s.dress(e, &m.Living, func(slot uint8) item.Stack {
		if slot == MainHand {
			return item.Stack{}
		}
		return m.Gear[slot]
	})
}

// pandaDrops makes a panda that gets up let go of its food.
func pandaDrops(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if st := m.Gear[MainHand]; s.pandaLikes(st) && !m.Nature.(*Panda).sits {
		s.pandaEmpties(e, m)
		s.shed(e, s.Level(e), e.Body.Pos, s.hopping(), st) // even if somebody has just taken the panda away
	}
}

// --- fights -------------------------------------------------------------------------------------------------------------

// pandaStops ends a fight after one hit, unless the panda is an aggressive one.
func pandaStops(s *Entities, e *entity.Entity, m *Mob, _ *entity.Entity) {
	if s.play(e, "minecraft:entity.panda.bite", 1, 1, true); m.Nature.(*Panda).gene != pandaAggressive && m.mind.target != 0 {
		m.mind.target, m.mind.lost = 0, 0
		forgetsTarget(s, e, m, nil)
	}
}

func pandaCallsOthers(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	if !m.Dead() {
		s.farmAlarm(e, h, pandaHelps, pandaHelpsUp, func(o *Mob) bool { return !o.Baby() && o.Nature.(*Panda).gene == pandaAggressive })
	}
}

func pandaSound(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	if sound == "ambient" {
		switch m.Nature.(*Panda).gene {
		case pandaAggressive:
			sound = "aggressive_ambient"
		case pandaWorried:
			sound = "worried_ambient"
		}
	}
	return key.Key("minecraft:entity.panda." + sound), 1, 1
}
