package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	nautilusBottom = 38
	nautilusTop    = 58
	nautilusCruise = 0.325 // blocks per tick, for each point of its speed
	nautilusLazy   = 0.34  // pace without a rider
	nautilusCalls  = 120
	nautilusTames  = 3    // one of so many
	nautilusPeace  = 2400 // least ticks between two hunts for a pufferfish, and at most half of that more
	nautilusScents = 10.0 // blocks to a pufferfish that it hunts then
	nautilusFree   = 32.0
	nautilusBound  = 16.0 // blocks from home with a saddle
	nautilusSlack  = 1.25 // how much faster than allowed the client of a rider may go
	nautilusSpare  = 0.1

	nautilusDashes = 1.2 // blocks per tick at first
	nautilusKeeps  = 0.9 // share of it that is left after a tick
	nautilusFar    = nautilusDashes / (1 - nautilusKeeps)
	nautilusCharge = 0.61 // blocks per tick of a dash of its own, however fast it is else
	zombieCharge   = 0.51
	nautilusDashed = 21   // ticks of it when it hits nobody
	nautilusLate   = 5    // ticks until the client has heard of it
	nautilusRests  = 40   // ticks from one to the next with a rider
	nautilusWaits  = 83   // and from the end of a dash of its own
	nautilusAims   = 11.0 // blocks to its prey, from the beginning of a dash to its end
	nautilusHits   = 0.3  // blocks around its box

	nautilusBreath = 40 // ticks
	nautilusRenews = 40
	nautilusAsks   = 20 // ticks between two looks at whom its rider hunts
)

// nautilusGives is why its rider holds the breath, in the words of the plugin API.
const nautilusGives Dose = "NAUTILUS"

// Nautilus is what nautiluses of both kinds have.
type Nautilus struct {
	Tame
	ridden
	seaDips
	Dashing bool

	dash  int32 // ticks that its own dash still takes
	hunts int32 // age at which it looks for a pufferfish, 0 for not yet known
	homed bool
	home  geom.Vec3
	rider entity.ID // whose breath it holds
}

func (x *Nautilus) shares() bool { return true }

// mourn is called when a nautilus has died. It tells its owner.
func (x *Nautilus) mourn(s *Entities, e *entity.Entity) { x.mourned(s, e) }

func (x *Nautilus) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) { x.Tame.load(c) }
func (x *Nautilus) save(_ *Entities, c *nbt.Compound)                   { x.Tame.save(c) }

func (x *Nautilus) show(s *Entities, e *entity.Entity) {
	x.Tame.show(s, e)
	s.mark(e, "AbstractNautilus", "DASH", x.Dashing)
}

func nautilus(prey *[]registry.ID) *species {
	k := nautilusLike("nautilus", nautilusCharge)
	k.hunts = append(k.hunts, nautilusHunts(2, prey))
	k.goals = append(k.goals, brainBreeds(3, nautilusLazy, 2), followsParent(6, nautilusLazy))
	k.breeds = true
	k.airs = func(t *thought) bool {
		if t.m.Still {
			return t.restsLungs(t.m.MostAir())
		}
		return t.gaspsAshore(driedOut)
	}
	k.spawns = seaBetween(nautilusBottom, nautilusTop)
	k.bears = func(_ *Entities, child, a, _ *entity.Entity) {
		child.Logic.(*Mob).Nature.(*Nautilus).Owner = a.Logic.(*Mob).Nature.(*Nautilus).Owner
	}
	return k
}

func zombieNautilus() *species {
	k := nautilusLike("zombie_nautilus", zombieCharge)
	k.gills, k.burns, k.shade, k.lurks = true, true, BodyArmor, true
	k.balks = func(s *Entities, e *entity.Entity, m *Mob) bool { return m.mind.target != 0 || monsterRides(s, e, m) }
	return k
}

func nautilusLike(voice string, charge float64) *species {
	swim := key.Key("minecraft:entity." + voice + ".swim")
	small := swim
	if voice == "nautilus" {
		small = "minecraft:entity.baby_nautilus.swim"
	}
	return &species{
		hunts: []goal{strikesBack(1, false)},
		heels: nautilusLazy,
		goals: []goal{nautilusFights(2, charge), tempted(5, nautilusLazy), nautilusGoesHome(7), strolls(8, nautilusLazy, 1), watches(9, 6)},
		costs: path.Wet, voice: voice, loud: 1, calls: nautilusCalls, worth: 1, diet: "minecraft:nautilus_food", nature: func() nature { return &Nautilus{} },
		act: func(t *thought) {
			t.m.Nature.(*Nautilus).dips(t, seaSplash)
			nautilusActs(t)
		},
		hooks: hooks{
			roams: swims, cruise: nautilusCruise, strict: true, nods: headLift, eases: true, slack: true, moves: nautilusMoves, uses: nautilusUses, sound: nautilusSound(voice), shrill: voice == "nautilus", clings: true,
			strokes: func(m *Mob) key.Key {
				if m.Baby() {
					return small
				}
				return swim
			},
			balks:   func(_ *Entities, _ *entity.Entity, m *Mob) bool { return m.mind.target != 0 },
			wounded: func(_ *Entities, _ *entity.Entity, m *Mob, h *Hit) { m.Nature.(*Nautilus).remembers(m, h) },
			spares:  func(t *thought, _ *entity.Entity) bool { return t.m.Baby() || t.m.Nature.(*Nautilus).owned() },
			wears:   func(m *Mob, slot uint8) bool { return nautilusGears(m) && (slot == Saddle || slot == BodyArmor) },
			rides: &riding{
				holds: func(_ *Entities, _ *Player, _ *entity.Entity, m *Mob) bool {
					return nautilusGears(m) && m.Gear[Saddle].Count > 0
				},
				pace: nautilusPace, leaps: nautilusLeaps,
			},
		},
	}
}

// nautilusGears reports whether it can wear anything.
func nautilusGears(m *Mob) bool { return m.Nature.(*Nautilus).owned() && !m.Baby() }

func nautilusSound(voice string) func(*Mob, string) (key.Key, float32, float32) {
	return func(m *Mob, sound string) (key.Key, float32, float32) {
		who := voice
		if m.Baby() && voice == "nautilus" {
			who = "baby_nautilus"
		}
		if m.fluids.Water <= 0 && sound != "eat" {
			sound += "_land"
		}
		return key.Key("minecraft:entity." + who + "." + sound), 1, 1
	}
}

func nautilusActs(t *thought) {
	x := t.m.Nature.(*Nautilus)
	if x.Dashing && t.e.Age >= x.rested {
		t.plan(deed{do: nautilusRested})
	}
	if x.dash > 0 {
		if o := t.nautilusTouches(); o != nil {
			x.dash = 0
			t.plan(deed{do: strikes, other: o.ID})
		}
	}
	if !x.homed || t.led() || t.w.room.leadOf(t.e) != nil {
		x.home, x.homed = t.b.Pos, true
	}
	if len(t.e.Riders) == 0 {
		x.rider = 0
		return
	}
	p := t.player(t.e.Riders[0])
	if p == nil {
		if x.rider = 0; !x.owned() && (t.e.Age+int32(t.e.ID))%nautilusAsks == 0 {
			t.plan(deed{do: nautilusHeeds})
		}
		return
	}
	if p.ID != x.rider || (t.e.Age+int32(t.e.ID))%nautilusRenews == 0 {
		t.plan(deed{do: nautilusBreathes, other: p.ID})
	}
	x.rider = p.ID
}

// nautilusTouches returns whom a dash hits: its prey, or else the closest one that is in the way.
func (t *thought) nautilusTouches() (hit *entity.Entity) {
	most := math.Inf(1)
	t.w.room.ents.Around(entity.Grow(t.b.Box(), nautilusHits, nautilusHits, nautilusHits), func(o *entity.Entity) bool {
		d := between(o.Body.Pos, t.b.Pos)
		if o.ID == t.m.mind.target {
			d = 0
		}
		if d < most && !slices.Contains(t.e.Riders, o.ID) && t.fair(o) != nil {
			hit, most = o, d
		}
		return true
	})
	return hit
}

func nautilusRested(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	m.Nature.(*Nautilus).Dashing = false
	m.Nature.show(s, e)
	nautilusSounds(s, e, m, "dash_ready", s.voice())
}

func nautilusBreathes(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		s.AddEffect(o, Effect{ID: s.known.nautilus, Ticks: nautilusBreath, Flags: Ambient | Visible | Icon}, nautilusGives, e)
	}
}

// nautilusHeeds takes over whom a monster hunts that rides it.
func nautilusHeeds(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	r := s.roomOf(e)
	if len(e.Riders) == 0 {
		return
	}
	by := r.ents.ByID(e.Riders[0])
	if !alive(by) || !s.Types.Info(by.Type).Is("Monster") {
		return
	}
	if o := r.ents.ByID(TargetOf(by)); alive(o) && m.mind.target != o.ID {
		s.SetTarget(e, o, AtPlayer)
	}
}

// --- how it swims -------------------------------------------------------------------------------------------------------

func nautilusMoves(t *thought, g gait) bool {
	x, b := t.m.Nature.(*Nautilus), t.b
	if x.dash > 0 && t.free() && !t.m.Dead() {
		x.dash, x.rested = x.dash-1, t.e.Age+nautilusWaits
		t.m.Fallen = 0
		traits := entity.Traits{Stance: t.w.s.feet(t.e, &t.m.Living), Drag: float32(airDrag), Step: float32(t.m.power(&t.w.s.known).step), Living: true}
		if !t.step(&t.drift, &traits, false) {
			return false
		}
		t.seaTurns(b.Vel, sharpestTurn)
		return true
	}
	if !t.free() {
		return t.stride(gait{}, &t.drift)
	}
	if !t.led() {
		b.Vel.Y += t.buoyed()
	}
	t.seaNoses(g, nautilusCruise*(1-seaKeeps))
	return t.seaGlides(0)
}

func nautilusGoesHome(rank int8) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x, reach := t.m.Nature.(*Nautilus), nautilusFree
		if t.m.Gear[Saddle].Count > 0 {
			reach = nautilusBound
		}
		return x.owned() && x.homed && between(x.home, t.b.Pos) > reach*reach && t.mayLook() && t.leave(x.home, nautilusLazy)
	}, stay: walking, end: halts}
}

// nautilusHunts lets a wild one dash once at a pufferfish that is near when some minutes are over. Then it waits as long again.
func nautilusHunts(rank int8, prey *[]registry.ID) goal {
	return goal{rank: rank, uses: aims, begin: func(t *thought) bool {
		x := t.m.Nature.(*Nautilus)
		if x.hunts != 0 && t.e.Age < x.hunts {
			return false
		}
		due := x.hunts != 0
		if x.hunts = t.e.Age + nautilusPeace + t.m.mind.dice.below(nautilusPeace/2+1); !due || t.e.Age < x.rested {
			return false
		}
		o := t.closestOf(*prey, nautilusScents, nautilusScents, func(o *entity.Entity, _ *Mob) bool {
			return between(o.Body.Pos, t.b.Pos) < nautilusScents*nautilusScents && t.chooses(o) != nil && t.sees(o)
		})
		if o == nil {
			return false
		}
		t.aim(o, AtPrey)
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Nautilus)
		return keeps(t) && (x.dash > 0 || t.e.Age >= x.rested)
	}, end: gives}
}

// nautilusFights lets it dash at its prey, again and again.
func nautilusFights(rank int8, charge float64) goal {
	able := func(t *thought) bool { return t.m.fluids.Water > 0 && t.prey() != nil }
	return goal{rank: rank, uses: walks | looks, each: true, begin: able, stay: able, run: func(t *thought) {
		x, o := t.m.Nature.(*Nautilus), t.prey()
		if o == nil {
			return
		}
		way := geom.Vec3{X: o.Body.Pos.X - t.b.Pos.X, Y: o.Body.Pos.Y - t.b.Pos.Y, Z: o.Body.Pos.Z - t.b.Pos.Z}
		far := math.Sqrt(way.X*way.X + way.Y*way.Y + way.Z*way.Z)
		if x.dash > 0 {
			if far > nautilusAims {
				x.dash = 0
			}
			return
		}
		t.lookAtEntity(o, headTurn)
		if t.e.Age < x.rested || far > nautilusAims || far < boxMargin || !t.sees(o) {
			t.chase(o, 1, 1)
			return
		}
		t.halt()
		speed := charge / far
		t.b.Vel = geom.Vec3{X: way.X * speed, Y: way.Y * speed, Z: way.Z * speed}
		x.dash, x.rested = nautilusDashed, t.e.Age+nautilusWaits
		t.plan(deed{do: nautilusRushes})
	}, end: halts}
}

func nautilusRushes(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	nautilusSounds(s, e, m, "dash", 1)
}

// nautilusSounds is how a dash sounds, and that it is ready for another one. Only with a rider the pitch differs.
func nautilusSounds(s *Entities, e *entity.Entity, m *Mob, what string, pitch float32) {
	name, volume, _ := m.kind.sound(m, what)
	s.play(e, name, volume, pitch, true)
}

// nautilusPace is how fast its rider may take it, which is more after a dash.
func nautilusPace(s *Entities, e *entity.Entity, m *Mob) float64 {
	x, speed := m.Nature.(*Nautilus), m.Value(s.known.speed)
	pace := nautilusCruise * speed
	if x.Dashing {
		pace += nautilusDashes * speed * math.Pow(nautilusKeeps, float64(max(e.Age-(x.rested-nautilusRests)-nautilusLate, 0)))
	}
	return pace*nautilusSlack + nautilusSpare
}

// nautilusLeaps is a dash that its rider asks for. Their client carries it out.
func nautilusLeaps(s *Entities, e *entity.Entity, m *Mob, x *ridden, share float64) {
	x.rested, x.rise = e.Age+nautilusRests, nautilusFar*share*m.Value(s.known.speed)
	m.Nature.(*Nautilus).Dashing = true
	m.Nature.show(s, e)
	nautilusSounds(s, e, m, "dash", s.voice())
}

// --- what players do with it --------------------------------------------------------------------------------------------

type nautilusMeal struct {
	name  key.Key
	heals float32
	water bool // leaves a bucket of water
}

// nautilusMeals are what heals it. Fish also comes in buckets.
var nautilusMeals = []nautilusMeal{
	{"minecraft:pufferfish", 2, false}, {"minecraft:pufferfish_bucket", 2, true}, {"minecraft:tropical_fish", 2, false},
	{"minecraft:tropical_fish_bucket", 2, true}, {"minecraft:cod", 4, false}, {"minecraft:cod_bucket", 4, true},
	{"minecraft:salmon", 4, false}, {"minecraft:salmon_bucket", 4, true}, {"minecraft:cooked_cod", 10, false},
	{"minecraft:cooked_salmon", 12, false},
}

// nautilusUses is a uses hook.
func nautilusUses(s *Entities, c *click) (done, swings bool) {
	m, x := c.m, c.m.Nature.(*Nautilus)
	if s.isItem(c.st, "minecraft:shears") {
		return false, false
	}
	if s.ownEgg(c) {
		return !m.kind.breeds, false // its own egg makes a small one, where there are any
	}
	if !m.Baby() && !x.owned() && s.data.Tagged(itemTypes, "minecraft:nautilus_taming_items", c.st.Item) {
		water := slices.ContainsFunc(nautilusMeals, func(meal nautilusMeal) bool { return meal.water && s.isItem(c.st, meal.name) })
		if !s.nautilusFed(c, water) {
			return true, false
		}
		if s.rand.IntN(nautilusTames) != 0 || !s.befriend(c.e, m, c.p) {
			s.emit(c.e, "TAMING_FAILED")
		} else {
			x = c.e.Logic.(*Mob).Nature.(*Nautilus) // which may have been rewritten
			x.home, x.homed = c.e.Body.Pos, true
		}
		return true, true
	}
	for i := range nautilusMeals {
		meal := &nautilusMeals[i]
		if !s.isItem(c.st, meal.name) {
			continue
		}
		switch most := float32(m.Value(s.known.maxHealth)); {
		case m.Baby():
			if s.locked(c.e) || !s.nautilusFed(c, meal.water) {
				return true, false
			}
			s.ages(c.e, m, -m.Growth/perSecond/mealShare)
			s.emit(c.e, "VILLAGER_HAPPY")
			return true, true
		case !x.owned():
			return true, false
		case m.Health < most:
			if !s.nautilusFed(c, meal.water) {
				return true, false
			}
			s.Heal(c.e, meal.heals, Eating)
			return true, true
		case s.court(c.e, c.price()):
			if meal.water {
				s.givesBack(c, s.one("minecraft:water_bucket"))
			}
			s.munches(c.e, m)
			return true, true
		}
	}
	if _, free := s.mountSlot(c); free || !nautilusGears(m) || c.Sneaks {
		return false, false
	}
	return true, s.Mount(c.p.Entity, c.e)
}

// nautilusFed uses up a meal.
func (s *Entities) nautilusFed(c *click, water bool) bool {
	if water {
		if c.p.Inventory.Get(c.slot) != c.st || !s.swap(c.p, c.slot, item.Stack{Item: s.data.ID(itemTypes, "minecraft:water_bucket"), Count: 1}) {
			return false
		}
	} else if !s.takeOne(c) {
		return false
	}
	s.munches(c.e, c.m)
	return true
}
