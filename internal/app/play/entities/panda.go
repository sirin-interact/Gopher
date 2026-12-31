package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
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
	left   int32 // ticks of what it does
	sneeze int32 // ticks until it sneezes, 0 when it does not
	sulks  int32 // ticks until it shakes its head again
	shakes int32 // ticks in which it shakes its head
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
	pandaGrove      = 3 // blocks sideways in which bamboo has to grow
	pandaGroveUp    = 1
)

// Estimates.
const (
	pandaShakes   = 32 // ticks
	pandaSulks    = 600
	pandaMeal     = 100
	pandaChews    = 5  // ticks between two bites
	pandaTickles  = 20 // ticks before a sneeze
	pandaSees     = 6.0
	pandaForages  = 40 // ticks between two looks for food
	pandaRollTime = 32
	pandaTumbles  = 8 // ticks between two pushes of a roll
	pandaPush     = 0.2
	pandaHop      = 0.27
	pandaNaps     = 400 // ticks on its back, and at most as many again
	pandaNapOdds  = 200 // one of so many tries
	pandaRollOdds = 200
	pandaBabyOdds = 1000
	pandaHelps    = 10.0 // blocks
)

func pandaKind(f *farmFinds) *species {
	k := animal("panda", 2, 1, 1.25, "minecraft:panda_food")
	k.nature = func() nature { return &Panda{gene: pandaNormal} }
	worried := func(t *thought) bool { return pandaIs(t, pandaWorried) }
	k.goals = []goal{
		staysAfloat(0), keepsSeat(neverCalm), pandaCowers(1), panics(1, 2), pandaBreeds(2, f), fights(3, 1.2, nil),
		onlyWhen(worried, shunsPlayers(3, 8, 2, 2, nil)), farmRarely(10, onlyWhen(worried, shuns(3, "Monster", 4, 2, 2))),
		pandaDines(3), pandaNap(3), tempted(3, 1), pandaTumble(4), followsParent(4, 1.25), pandaSeeksFood(4), stroll(5, 1), watches(6, 6), glances(7),
	}
	k.hunts = []goal{onlyWhen(farmGrown, strikesBack(1, false))}
	k.act, k.dreads, k.hit, k.wounded, k.sound = pandaMinds, farmDread, pandaStops, pandaCallsOthers, pandaSound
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
		x.does, x.left, x.seat = old.does, old.left, old.seat
	}
}

func (x *Panda) barred(t *thought) bool { return x.refused() && !t.w.s.pandaLikes(t.m.Gear[MainHand]) }
func (x *Panda) rises()                 { x.sits = false }
func (x *Panda) stays()                 {}

func (x *Panda) show(s *Entities, e *entity.Entity) {
	if gene := pandaShown(e.Extra); gene != x.gene {
		x.gene = gene
		s.pandaGrows(e, gene)
	}
	bits := uint8(x.does &^ pandaEats)
	if x.seat.sits {
		bits |= uint8(pandaEats)
	}
	if x.sneeze > 0 {
		bits |= pandaSneezes
	}
	count := func(on bool) int32 {
		if on {
			return 1
		}
		return 0
	}
	s.mark(e, "Panda", "DATA_ID_FLAGS", int8(bits))
	s.mark(e, "Panda", "SNEEZE_COUNTER", count(x.sneeze > 0))
	s.mark(e, "Panda", "EAT_COUNTER", count(x.does == pandaEats))
	s.mark(e, "Panda", "UNHAPPY_COUNTER", x.shakes)
}

// --- genes --------------------------------------------------------------------------------------------------------------

// pandaGrows gives a panda the health and the speed of its gene.
func (s *Entities) pandaGrows(e *entity.Entity, gene string) {
	m := e.Logic.(*Mob)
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
	s.farmLitter(e, b)
	m.Nature.show(s, e)
}

func pandaBears(s *Entities, child, a, b *entity.Entity) {
	m := child.Logic.(*Mob)
	one, two := s.pandaGeneOf(a), s.pandaGeneOf(b)
	if s.rand.IntN(2) == 0 {
		one, two = two, one
	}
	child.Extra.Put(pandaMain, one).Put(pandaHidden, two)
	m.Nature.show(s, child)
	s.SetHealth(child, float32(m.Value(s.known.maxHealth)))
}

// --- what they do -------------------------------------------------------------------------------------------------------

// pandaFree reports whether a panda has time for itself.
func (t *thought) pandaFree() bool {
	return t.b.OnGround && t.m.fluids.Water <= 0 && t.m.mind.target == 0 && t.e.Age >= t.m.scared && t.m.Fire <= 0 && t.e.Vehicle == 0
}

// begins starts something that takes a while, or ends it.
func (x *Panda) begins(t *thought, what pandaDeed, ticks int32) {
	x.does, x.left = what, ticks
	t.plan(deed{do: pandaShows})
}

func pandaShows(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.settles(e, m, m.Nature.(*Panda).does == pandaEats)
}

// pandaMinds lets babies sneeze, adults pick up food, and counts.
func pandaMinds(t *thought) {
	x, d := t.m.Nature.(*Panda), &t.m.mind.dice
	x.sulks = max(x.sulks-1, 0)
	if x.shakes > 0 {
		if x.shakes--; x.shakes == 0 {
			t.plan(deed{do: showsItself})
		}
	}
	if !t.m.Baby() {
		if x.sneeze > 0 {
			x.sneeze = 0
			t.plan(deed{do: showsItself})
		}
		if x.gene != pandaWorried && !t.w.s.pandaLikes(t.m.Gear[MainHand]) {
			t.gathers(pandaWants)
		}
		return
	}
	odds := int32(pandaSneeze)
	if x.gene == pandaWeak {
		odds = pandaSneezeWeak
	}
	if x.sneeze > 0 {
		if x.sneeze--; x.sneeze == 0 {
			t.plan(deed{do: pandaBlasts})
		}
	} else if d.below(odds) == 0 {
		x.sneeze = pandaTickles
		t.plan(deed{do: pandaTickled})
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
	look := geom.Rot{Yaw: e.Body.Rot.Yaw}.Direction()
	half := float64(e.Body.Size.Width) / 2
	nose := geom.Vec3{X: at.X + look.X*half, Y: at.Y + float64(m.eyes), Z: at.Z + look.Z*half}
	s.env.Audience.Watchers(e, &out.Particles{Type: s.data.ID("minecraft:particle_type", "minecraft:sneeze"), At: nose, Count: 1})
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
		if (t.e.Age+int32(t.e.ID))%20 != 0 || !begin(t) {
			return false
		}
		if t.pandaInGrove(f.bamboo) {
			return true
		}
		if x := t.m.Nature.(*Panda); x.sulks <= 0 {
			x.sulks, x.shakes = pandaSulks, pandaShakes
			t.plan(deed{do: pandaRefuses})
		}
		return false
	}
	return g
}

func (t *thought) pandaInGrove(bamboo []registry.State) bool {
	here := blockAt(t.b.Pos)
	for dy := int32(-pandaGroveUp); dy <= pandaGroveUp; dy++ {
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

func pandaRefuses(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	m.Nature.show(s, e)
	s.play(e, "minecraft:entity.panda.cant_breed", 1, 1, true)
}

// pandaNap makes a lazy panda lie on its back.
func pandaNap(rank int8) goal {
	return goal{name: "panda_lie_on_back", rank: rank, uses: walks | looks | jumps, begin: func(t *thought) bool {
		if !pandaIs(t, pandaLazy) || !t.pandaFree() || t.m.mind.dice.below(pandaNapOdds) != 0 {
			return false
		}
		t.halt()
		t.m.Nature.(*Panda).begins(t, pandaLies, pandaNaps+t.m.mind.dice.below(pandaNaps))
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Panda)
		x.left -= 2
		return x.left > 0 && t.pandaFree()
	}, end: pandaEnds}
}

func pandaEnds(t *thought) { t.m.Nature.(*Panda).begins(t, pandaNothing, 0) }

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
		t.m.Nature.(*Panda).begins(t, pandaRolls, pandaRollTime)
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Panda).left > 0 && t.m.fluids.Water <= 0 }, run: func(t *thought) {
		x := t.m.Nature.(*Panda)
		if x.left--; x.left%pandaTumbles == 0 && t.b.OnGround {
			sin, cos := math.Sincos(float64(t.b.Rot.Yaw) * math.Pi / 180)
			t.b.Vel = plus(t.b.Vel, geom.Vec3{X: -sin * pandaPush, Y: pandaHop, Z: cos * pandaPush})
		}
	}, end: pandaEnds}
}

// --- meals --------------------------------------------------------------------------------------------------------------

func (s *Entities) pandaLikes(st item.Stack) bool {
	return st.Count > 0 && s.data.Tagged(itemTypes, "minecraft:panda_eats_from_ground", st.Item)
}

func pandaWants(t *thought, st item.Stack) bool { return t.w.s.pandaLikes(st) }

// pandaSeeksFood takes grown pandas to food on the ground.
func pandaSeeksFood(rank int8) goal {
	lies := func(t *thought) *entity.Entity {
		o := t.w.room.ents.ByID(t.m.Nature.(*Panda).food)
		if o == nil || t.w.s.pandaLikes(t.m.Gear[MainHand]) {
			return nil
		}
		return o
	}
	return goal{name: "panda_sit", rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Panda)
		if (t.e.Age+int32(t.e.ID))%pandaForages != 0 || t.m.Baby() || x.gene == pandaWorried ||
			t.w.room.ents.Count(t.w.s.known.item) == 0 || t.w.s.pandaLikes(t.m.Gear[MainHand]) {
			return false
		}
		best := pandaSees * pandaSees
		x.food = 0
		t.w.room.ents.Around(entity.Grow(t.b.Box(), pandaSees, 1, pandaSees), func(o *entity.Entity) bool {
			if it, ok := o.Logic.(*Item); ok && it.forMobs(o) && t.w.s.pandaLikes(it.Stack) {
				if d := between(o.Body.Pos, t.b.Pos); d < best {
					x.food, best = o.ID, d
				}
			}
			return true
		})
		return x.food != 0 && t.mayLook() && t.leave(lies(t).Body.Pos, 1)
	}, stay: func(t *thought) bool { return lies(t) != nil && t.walking() }, end: halts}
}

// pandaDines makes a panda sit down and eat what it holds.
func pandaDines(rank int8) goal {
	return goal{rank: rank, uses: walks | looks | jumps, each: true, begin: func(t *thought) bool {
		if !t.w.s.pandaLikes(t.m.Gear[MainHand]) || !t.pandaFree() {
			return false
		}
		t.halt()
		t.m.Nature.(*Panda).begins(t, pandaEats, pandaMeal)
		return true
	}, stay: func(t *thought) bool {
		return t.m.Nature.(*Panda).left > 0 && t.pandaFree() && t.w.s.pandaLikes(t.m.Gear[MainHand])
	}, run: func(t *thought) {
		x := t.m.Nature.(*Panda)
		if x.left--; x.left <= 0 {
			t.plan(deed{do: pandaSwallows})
		} else if x.left%pandaChews == 0 {
			t.plan(deed{do: pandaChewing})
		}
	}, end: pandaEnds}
}

func pandaChewing(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	st := m.Gear[MainHand]
	if st.Count <= 0 {
		return
	}
	s.call(e, "eat")
	at := s.mouth(e)
	look := geom.Rot{Yaw: e.Body.Rot.Yaw}.Direction()
	at.X, at.Z = at.X+look.X*float64(e.Body.Size.Width)/2, at.Z+look.Z*float64(e.Body.Size.Width)/2
	s.env.Audience.Watchers(e, &out.Particles{
		Type: s.data.ID("minecraft:particle_type", "minecraft:item"), Options: st, At: at, Spread: [3]float32{0.1, 0.1, 0.1}, Speed: 0.05, Count: 4,
	})
}

func pandaSwallows(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	left := m.Gear[MainHand]
	if !s.pandaLikes(left) {
		return
	}
	left = shrunk(left)
	s.noise(e, noise.Eat)
	s.dress(e, &m.Living, func(slot uint8) item.Stack {
		if slot == MainHand {
			return left
		}
		return m.Gear[slot]
	})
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
		s.farmAlarm(e, h, pandaHelps, pandaHelps, func(o *Mob) bool { return !o.Baby() && o.Nature.(*Panda).gene == pandaAggressive })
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
