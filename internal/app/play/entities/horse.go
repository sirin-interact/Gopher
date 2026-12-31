package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Steed is what horses, llamas and camels know. Their Natures embed it.
type Steed struct {
	ridden
	Tame
	Tamed  bool // although it may belong to nobody
	Bred   bool
	Temper int32

	ever                 bool    // tame, whoever it belongs to
	rears, chews, grazes int32   // ages until which it does so
	poses                int8    // those of them that others see
	fell                 float64 // blocks at its last look
	trot                 int32   // steps with a rider
}

const (
	steedTamed  = 2 // bits of its flags
	steedBred   = 8
	steedGrazes = 16
	steedRears  = 32
	steedChews  = 64

	steedPatience = 5 // points of temper for each time it throws somebody off
	horseTemper   = 100
	llamaTemper   = 30
	steedTries    = 50  // one of so many looks, two ticks apart, decides whether it gives in
	steedMends    = 900 // one of so many ticks heals a point
	steedThuds    = 1.0 // blocks from which on others hear it land

	horseTop = 43.17 // blocks per second for each point of speed

	// Start values.
	steedHurry   = 1.2
	steedRearing = 20 // ticks
	steedChewing = 30
	horseGrazing = 50
	grazeOdds    = 150 // one of so many looks, two ticks apart
	rearOdds     = 1000
)

func (x *Steed) self() *Steed { return x }

func steedOf(m *Mob) *Steed { return m.Nature.(interface{ self() *Steed }).self() }

func isSteed(m *Mob) bool {
	_, ok := m.Nature.(interface{ self() *Steed })
	return ok
}

func (x *Steed) tame() bool { return x.ever || x.Tamed || x.owned() }

func (x *Steed) load(s *Entities, e *entity.Entity, c *nbt.Compound) {
	x.Tame.load(c)
	x.Sits = false
	x.Tamed, _ = c.Bool("Tame")
	if _, said := c.Get("Tame"); said && !x.Tamed {
		x.Owner = entity.UUID{}
	}
	x.Bred, _ = c.Bool("Bred")
	x.Temper = number(c, "Temper", 0)
	if on, _ := c.Bool("EatingHaystack"); on {
		x.grazes, x.poses = horseGrazing, steedGrazes
	}
}

func (x *Steed) save(s *Entities, c *nbt.Compound) {
	if x.owned() {
		c.Put("Owner", uuidInts(x.Owner))
	}
	grazes := x.poses&steedGrazes != 0
	tame := x.tame()
	note(c, "Tame", switched(tame), !tame)
	note(c, "Bred", switched(x.Bred), !x.Bred)
	note(c, "Temper", x.Temper, x.Temper == 0)
	note(c, "EatingHaystack", switched(grazes), !grazes)
}

func (x *Steed) show(s *Entities, e *entity.Entity) {
	bits := x.poses
	if x.Tamed || x.owned() {
		bits |= steedTamed
	}
	if x.Bred {
		bits |= steedBred
	}
	s.mark(e, "AbstractHorse", "DATA_ID_FLAGS", bits)
	s.mark(e, "AbstractChestedHorse", "DATA_ID_CHEST", s.chested(e))
}

// --- species ------------------------------------------------------------------------------------------------------------

func horseKind(voice string) *species {
	k := mountable(animal(voice, 1.2, 1.25, 1, "minecraft:horse_tempt_items"), &riding{holds: steedHolds, pace: horsePace, leaps: horseLeaps})
	k.goals[1] = mountPanics(1, steedHurry)
	k.goals = append(slices.Insert(k.goals, 1, steedBucks(1, steedHurry)), horseIdles(6))
	k.nature, k.act = func() nature { return &Steed{} }, horseLives
	k.born, k.begets, k.bears, k.pairs = horseBorn, horseBegets, horseBears, horsePairs
	k.uses = steedUses(steedWays{meals: horseMeals[:], wild: true})
	k.sound, k.spawns, k.flock = mountSound(voice, "", horseLoud), onBlocks("minecraft:animals_spawnable_on"), horseGroup
	return k
}

const (
	horseLoud  = 0.8
	horseGroup = 6
)

func muleKind() *species {
	k := horseKind("mule")
	k.breeds, k.woos, k.spawns = false, true, nil
	return k
}

func steedHolds(_ *Entities, _ *Player, _ *entity.Entity, m *Mob) bool {
	return m.Gear[Saddle].Count > 0 && steedOf(m).tame()
}

func horsePace(s *Entities, _ *entity.Entity, m *Mob) float64 {
	return mountPace(m.Value(s.known.speed) * horseTop)
}

func horseLeaps(s *Entities, e *entity.Entity, m *Mob, x *ridden, share float64) {
	x.rise = leapHeight(m.Value(s.known.jumpStrength)*share+float64(hopHigher*float32(m.Effect(s.known.hop))), m.Value(s.known.gravity))
	steedOf(m).rears = e.Age + steedRearing
	name, volume := key.Key("minecraft:entity.horse.jump"), float32(0.4)
	if own := key.Key("minecraft:entity." + m.kind.voice + ".jump"); s.data.ID(sounds, own) != registry.None {
		name = own
	}
	if own := key.Key("minecraft:entity." + m.kind.voice + ".jump_water"); m.fluids.Water > 0 && s.data.ID(sounds, own) != registry.None {
		name, volume = own, 0.32
	}
	s.play(e, name, volume, 1, true)
}

// steedLives is what horses, llamas and camels do in every tick, ridden or not.
func steedLives(t *thought) {
	x, m, now := steedOf(t.m), t.m, t.e.Age
	if m.mind.dice.below(steedMends) == 0 && m.Health < float32(m.Value(t.w.s.known.maxHealth)) {
		t.plan(deed{do: mends})
	}
	poses := int8(0)
	if now < x.grazes && len(t.e.Riders) == 0 {
		poses |= steedGrazes
	}
	if now < x.rears {
		poses |= steedRears
	}
	if now < x.chews {
		poses |= steedChews
	}
	if poses != x.poses {
		x.poses = poses
		t.plan(deed{do: showsItself})
	}
}

func horseLives(t *thought) {
	steedLives(t)
	t.steedLands()
}

// steedLands lets others hear the end of a fall.
func (t *thought) steedLands() {
	x := steedOf(t.m)
	if !t.b.OnGround {
		x.fell = t.m.Fallen
		return
	}
	if x.fell > steedThuds {
		t.plan(deed{do: steedThumps})
	}
	x.fell = 0
}

func steedThumps(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	name := key.Key("minecraft:entity.horse.land")
	if own := key.Key("minecraft:entity.baby_horse.land"); m.Baby() && m.kind.voice == "horse" && s.data.ID(sounds, own) != registry.None {
		name = own
	}
	s.play(e, name, 0.4, 1, true)
}

// horseIdles makes horses eat grass, of which they leave everything, and rear for no reason.
func horseIdles(rank int8) goal {
	busy := func(t *thought) bool {
		x := steedOf(t.m)
		return t.e.Age < max(x.grazes, x.rears)
	}
	return goal{name: "horse_random_stand", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		x, d := steedOf(t.m), &t.m.mind.dice
		if len(t.e.Riders) > 0 || !t.b.OnGround {
			return false
		}
		if d.below(grazeOdds) == 0 {
			if _, _, ok := t.w.s.grass(t.w.room, t.b.Pos); ok {
				x.grazes = t.e.Age + horseGrazing
			}
		} else if d.below(rearOdds) == 0 && !t.m.Baby() {
			x.rears = t.e.Age + steedRearing
		}
		return busy(t)
	}, stay: busy, end: func(t *thought) { steedOf(t.m).grazes = 0 }}
}

// --- taming -------------------------------------------------------------------------------------------------------------

func (s *Entities) steedLimit(e *entity.Entity) int32 {
	if s.data.Entities[e.Type].Is("Llama") {
		return llamaTemper
	}
	return horseTemper
}

// steedBucks makes an untamed mount run around until it throws its rider off, or gives in.
func steedBucks(rank int8, pace float64) goal {
	wild := func(t *thought) bool {
		return len(t.e.Riders) > 0 && !steedOf(t.m).tame() && t.player(t.e.Riders[0]) != nil
	}
	return goal{name: "horse_run_around_like_crazy", rank: rank, uses: walks, begin: wild, stay: wild, run: func(t *thought) {
		if !t.walking() && t.mayLook() {
			if to, ok := t.place(5, 4, nil); ok {
				t.leave(to, pace)
			}
		}
		if t.m.mind.dice.below(steedTries) == 0 {
			t.plan(deed{do: steedDecides, other: t.e.Riders[0]})
		}
	}, end: halts}
}

func steedDecides(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, most := steedOf(m), s.steedLimit(e)
	p, ok := s.playerOf(s.roomOf(e).ents.ByID(d.other))
	if !ok || x.tame() || p.Vehicle != e.ID {
		return
	}
	if s.rand.Int32N(most) < x.Temper {
		s.befriend(e, m, p)
		return
	}
	x.Temper = min(x.Temper+steedPatience, most)
	s.Dismount(p.Entity)
	if alive(e) {
		s.steedRages(e, m)
		s.emit(e, "TAMING_FAILED")
	}
}

// steedRages shows that a mount does not like what somebody does to it.
func (s *Entities) steedRages(e *entity.Entity, m *Mob) {
	steedOf(m).rears = e.Age + steedRearing
	if name, volume, _ := m.kind.sound(m, "angry"); s.data.ID(sounds, name) != registry.None {
		s.play(e, name, volume, s.voice(), true)
	}
}

// --- meals --------------------------------------------------------------------------------------------------------------

// steedMeal is what one item does to a mount that eats it.
type steedMeal struct {
	item   key.Key
	heals  float32
	grows  int32 // seconds
	calms  int32 // points of temper
	allure bool  // it looks for a partner
}

var (
	horseMeals = [...]steedMeal{
		{"minecraft:sugar", 1, 30, 3, false}, {"minecraft:wheat", 2, 20, 3, false}, {"minecraft:apple", 3, 60, 3, false}, {"minecraft:carrot", 3, 60, 3, false},
		{"minecraft:golden_carrot", 4, 60, 5, true}, {"minecraft:golden_apple", 10, 240, 10, true}, {"minecraft:enchanted_golden_apple", 10, 240, 10, true},
		{"minecraft:hay_block", 20, 180, 0, false},
	}
	zombieHorseMeals = [...]steedMeal{{"minecraft:red_mushroom", 3, 0, 3, false}}
	llamaMeals       = [...]steedMeal{{"minecraft:wheat", 2, 10, 3, false}, {"minecraft:hay_block", 10, 90, 6, true}}
	camelMeals       = [...]steedMeal{{"minecraft:cactus", 2, 10, 0, true}}
	camelHuskMeals   = [...]steedMeal{{"minecraft:rabbit_foot", 2, 10, 0, false}}
)

// steedEats feeds a mount. It returns false when the meal would do nothing, or somebody objects.
func (s *Entities) steedEats(c *click, meal *steedMeal) bool {
	e, m, x := c.e, c.m, steedOf(c.m)
	heals := meal.heals > 0 && m.Health < float32(m.Value(s.known.maxHealth))
	grows := meal.grows > 0 && m.Baby() && !s.locked(e) && (m.kind.breeds || m.kind.woos || !s.modernMounts(e)) // undead ones stopped with it in 26.1
	loves := meal.allure && x.tame() && s.court(e, c.price())
	calms := meal.calms > 0 && x.Temper < s.steedLimit(e) && (!x.tame() || heals || grows || loves)
	if !heals && !grows && !calms && !loves || !s.still(s.roomOf(c.p.Entity), e, m) || !loves && !s.takeOne(c) {
		return loves
	}
	x.chews = e.Age + steedChewing
	s.munches(e, m)
	if calms {
		x.Temper = min(x.Temper+meal.calms, s.steedLimit(e))
	}
	if grows {
		s.ages(e, m, meal.grows)
	}
	if heals {
		s.Heal(e, meal.heals, Eating)
	}
	if !loves {
		s.waves(c.p, c.slot)
	}
	return true
}

// --- clicks -------------------------------------------------------------------------------------------------------------

// steedWays are how mounts differ when a player uses its hand on them.
type steedWays struct {
	meals  []steedMeal
	wild   bool                                                        // one can get on before it is tame
	bars   func(s *Entities, e *entity.Entity) bool                    // its egg is a thing like any other to it; may be nil
	nurses key.Key                                                     // tag of what its foals eat in 1.21.11
	stays  func(s *Entities, e *entity.Entity, m *Mob, p *Player) bool // it lets nobody get on now; may be nil
}

func steedUses(ways steedWays) func(s *Entities, c *click) (done, swings bool) {
	return func(s *Entities, c *click) (done, swings bool) {
		e, m, x := c.e, c.m, steedOf(c.m)
		if c.p.Vehicle == e.ID {
			return true, false
		}
		if s.ownEgg(c) && (ways.bars == nil || !ways.bars(s, e)) {
			return false, false
		}
		if m.Baby() && ways.nurses != "" && !s.modernMounts(e) && c.st.Count > 0 && s.data.Tagged(itemTypes, ways.nurses, c.st.Item) && s.takeOne(c) {
			s.ages(e, m, -m.Growth/perSecond/mealShare)
			return true, true
		}
		if x.tame() && !m.Baby() && c.Sneaks && s.env.Saddle != nil {
			return true, s.env.Saddle(c.p, e, s.Bag(e))
		}
		i := slices.IndexFunc(ways.meals, func(meal steedMeal) bool { return s.isItem(c.st, meal.item) })
		if i >= 0 && s.steedEats(c, &ways.meals[i]) {
			return true, true
		}
		if m.Baby() || !x.tame() && !ways.wild {
			return true, false
		}
		if s.isItem(c.st, mountChest) && s.packable(e) && !s.chested(e) {
			return s.steedLoads(c, x)
		}
		if slot, ok := s.mountSlot(c); ok {
			if !x.tame() {
				s.steedRages(e, m)
				return true, true
			}
			return s.mountDress(c, slot)
		}
		if s.mountShorn(c) {
			return false, false // unharness knows how
		}
		if c.st.Count > 0 && i < 0 && !x.tame() {
			s.steedRages(e, m)
			return true, true
		}
		if c.Sneaks || i >= 0 || ways.stays != nil && ways.stays(s, e, m, c.p) {
			return true, false
		}
		return true, s.Mount(c.p.Entity, e)
	}
}

// steedLoads puts the chest in the hand of a player on a mount.
func (s *Entities) steedLoads(c *click, x *Steed) (done, swings bool) {
	if !x.tame() {
		s.steedRages(c.e, c.m)
		return true, true
	}
	if !s.takeOne(c) || !x.packs(s, c.e, c.m) {
		return true, false
	}
	s.steedClasps(c.e, c.m)
	return true, true
}
