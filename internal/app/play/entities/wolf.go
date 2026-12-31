package entities

import (
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Wolf is what only wolves have.
type Wolf struct {
	Pet
	Fury

	enemy  entity.ID // whom it was angry at last
	grudge bool      // at a player, which outlasts the hunt
	anyone bool      // at every player
	begs   bool
	begged bool // what others see
	wet    bool
	shakes int32   // ticks until its fur is dry
	kept   float32 // damage of a hit that its armor takes
	armed  bool    // the armor has taken the last hit
}

const (
	wolfHealth     = 40 // of tame ones
	wolfWhines     = 20 // health below which tame ones whine
	wolfOdds       = 3  // one of so many bones tames
	wolfMeal       = 2  // health for each point of nutrition
	wolfCalmest    = 400
	wolfMadder     = 401 // ticks more, at random
	wolfLetsGo     = 16  // blocks to its owner at which it stops hunting
	wolfFearsLlama = 24
	wolfPackSide   = 16 // blocks from the wolf that calls
	wolfPackUp     = 10
	wolfPack       = 16 // most that come
	wolfGrudgeSide = 32 // blocks within which a dead player is forgiven
	wolfGrudgeUp   = 10
	wolfBegReach   = 8
	wolfBegLeast   = 40 // ticks
	wolfBegMore    = 41
	wolfDries      = 40
	wolfVolume     = 0.4
	wolfPants      = 3 // one of so many calls

	wolfDyes key.Key = "minecraft:wolf_collar_dyes"
)

func newWolf(f *petFinds) *species {
	return &species{
		goals: []goal{
			staysAfloat(0), petStaysDown(), petPanics(1, 1.5), petSits(2),
			onlyWhen(petStray, petShuns(3, wolfFearsLlama, 1.5, 1.5, &f.llamas, f.wolfFears)), heels(4, 1),
			leapsAt(4, 0.4), fights(5, 1, nil), petFollows(6, 1, 2, 10), breeds(7, 1), stroll(8, 1), wolfBegs(9), watches(10, 8), glances(10),
		},
		hunts: []goal{
			wolfGuards(1), petWhen(onlyWhen(wolfStrikes, strikesBack(2, false)), wolfFree), petWhen(wolfRages(3), wolfFree),
			petWhen(huntsPlayers(3, wolfHatesAll), wolfFree),
			onlyWhen(petStray, huntsAny(5, 10, &f.wolfPrey, f.petBabies)), petWhen(huntsAny(6, 5, &f.bones, nil), wolfFree),
		},
		costs: path.Plain, act: wolfLives, voice: "wolf", loud: wolfVolume, calls: 120, worth: 1, diet: "minecraft:wolf_food", grazes: true, breeds: true,
		nature: func() nature {
			return &Wolf{Pet: Pet{Collar: petRed, finds: f}, Fury: Fury{Until: calm}, grudge: true}
		},
		hooks: hooks{
			balks: func(s *Entities, e *entity.Entity, m *Mob) bool {
				return m.Nature.(*Wolf).raging(s.now(s.Level(e), e))
			},
			spawns: onBlocks("minecraft:wolves_spawnable_on"), spares: wolfSpares, uses: wolfUses, bears: wolfBears,
			wards: wolfWards, armors: wolfArmors, wounded: wolfWounded, wears: wolfWears, pairs: wolfPairs, sound: wolfSound, dreads: "minecraft:panic_environmental_causes", flock: 8,
		},
	}
}

func (x *Wolf) load(s *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Pet.load(c)
	x.Fury.load(s, c)
}

func (x *Wolf) save(_ *Entities, c *nbt.Compound) {
	x.Pet.save(c)
	x.Fury.save(c)
}

func (x *Wolf) show(s *Entities, e *entity.Entity) {
	x.voice = petVoiceOf(e, x.finds.wolfVoices)
	x.Pet.show(s, e, false)
	s.mark(e, "Wolf", "DATA_COLLAR_COLOR", int32(x.Collar))
	s.mark(e, "Wolf", "DATA_INTERESTED_ID", x.begs)
	x.begged = x.begs
	s.mark(e, "Wolf", "DATA_ANGER_END_TIME", x.Until)
}

// wolfSound picks one of the voices of a wolf. While its armor takes the hits, it does not cry.
func wolfSound(m *Mob, sound string) (key.Key, float32, float32) {
	x := m.Nature.(*Wolf)
	switch {
	case sound == "hurt" && x.armed:
		return "minecraft:item.wolf_armor.damage", 1, 1
	case sound != "ambient":
	case x.Until != calm:
		sound = "growl"
	case m.mind.dice.below(wolfPants) != 0:
	case x.owned() && m.Health < wolfWhines:
		sound = "whine"
	default:
		sound = "pant"
	}
	name, lilt := x.voice.of(m, sound)
	return name, wolfVolume, lilt
}

// wolfFree reports whether a wolf may hunt: a tame one neither sits nor leaves its owner far behind.
func wolfFree(t *thought) bool {
	x := petOf(t.m)
	if !x.owned() {
		return true
	}
	o := t.master()
	return !x.Sits && o != nil && between(o.Body.Pos, t.b.Pos) < wolfLetsGo*wolfLetsGo
}

// wolfSpares also keeps a tame wolf from hunting what explodes or flies, the horses of others, and players who may not be hurt.
func wolfSpares(t *thought, o *entity.Entity) bool {
	x := petOf(t.m)
	if !x.owned() || sparesOwn(t, o) {
		return x.owned()
	}
	if _, ok := o.Logic.(*Player); ok {
		return !t.w.s.rule(t.w.room.Level, "minecraft:pvp")
	}
	info := t.w.s.Types.Info(o.Type)
	return info.Class == "Creeper" || info.Class == "Ghast" || info.Is("AbstractHorse") && o.Flag(x.finds.horses, 2)
}

// wolfStrikes reports whether a wolf minds who has hurt it. It does not when that one is on its side.
func wolfStrikes(t *thought) bool {
	by := t.w.room.ents.ByID(t.m.attacker)
	return by != nil && !t.w.s.sided(t.w.room, t.e, t.m, by)
}

// wolfFears reports whether a wolf runs from a llama. The strongest ones always win.
func (f *petFinds) wolfFears(t *thought, o *entity.Entity) bool {
	strength := int32(0)
	if int(f.strength) < len(o.Meta) {
		strength, _ = o.Meta[f.strength].(int32)
	}
	return o.ID != t.m.mind.target && strength >= int32(roll(t.e, uint64(o.ID))*5)
}

// wolfGuards is guards, but where the game says so wolves do not mind that a hot cube has burned their owner.
func wolfGuards(rank int8) goal {
	g := petWhen(guards(rank), wolfFree)
	begin := g.begin
	g.begin = func(t *thought) bool {
		o := t.master()
		if o == nil {
			return false
		}
		l := LivingOf(o)
		by := t.w.room.ents.ByID(l.attacker)
		return (by == nil || l.blamedAt < l.struckAt || !contains(petOf(t.m).finds.cubes, by.Type)) && begin(t)
	}
	return g
}

func wolfPairs(a, b *entity.Entity) bool {
	fit := func(e *entity.Entity) bool {
		m, ok := e.Logic.(*Mob)
		if !ok {
			return false
		}
		x, ok := m.Nature.(*Wolf)
		return ok && x.owned() && !x.Sits && m.Health >= float32(m.Value(x.finds.maxHealth))
	}
	return fit(a) && fit(b)
}

func wolfBears(s *Entities, child, a, b *entity.Entity) {
	one, two := petOf(a.Logic.(*Mob)), petOf(b.Logic.(*Mob))
	heir := one
	if s.rand.IntN(2) == 0 {
		heir = two
	}
	if s.petBears(child, heir, one, two); heir.owned() {
		s.wolfThrives(child, child.Logic.(*Mob))
	}
}

func (s *Entities) wolfThrives(e *entity.Entity, m *Mob) {
	m.SetBase(s.known.maxHealth, wolfHealth)
	s.SetHealth(e, wolfHealth)
}

// --- in every tick ------------------------------------------------------------------------------------------------------

func wolfLives(t *thought) {
	x := t.m.Nature.(*Wolf)
	petHeeds(t)
	if x.Sits && t.m.fluids.Water > 0 && t.e.Age >= t.m.seated {
		t.plan(deed{do: petRises})
	}
	if x.begs != x.begged {
		t.plan(deed{do: showsItself})
	}
	x.dries(t)
	x.seethes(t)
}

// dries makes a wolf shake the water off once it stands on land.
func (x *Wolf) dries(t *thought) {
	switch {
	case t.m.fluids.Water > 0:
		if x.wet = true; x.shakes > 0 {
			x.shakes = 0
			t.plan(deed{do: wolfShakes})
		}
	case x.shakes > 0:
		x.shakes--
	case x.wet && t.b.OnGround && !t.walking():
		x.wet, x.shakes = false, wolfDries
		t.plan(deed{do: wolfShakes, n: 1})
	}
}

func wolfShakes(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	if d.n <= 0 {
		s.emit(e, "CANCEL_SHAKE_WETNESS")
		return
	}
	s.emit(e, "SHAKE_WETNESS")
	s.play(e, "minecraft:entity.wolf.shake", wolfVolume, s.voice(), true)
	s.noise(e, noise.Action)
}

// seethes makes a wolf angry at whom it hunts, and calms it down.
func (x *Wolf) seethes(t *thought) {
	target := t.m.mind.target
	if target == 0 && x.Until == calm {
		return
	}
	raging := x.raging(t.w.s.now(t.w.room.Level, t.e))
	if target != 0 {
		if target != x.enemy || !raging {
			t.plan(deed{do: wolfBristles, other: target})
		}
		return
	}
	if !raging || !x.grudge {
		t.plan(deed{do: wolfCalms})
		return
	}
	if t.odd() {
		return
	}
	if o := t.w.room.owner(&x.enemy, x.At); o != nil {
		if p, ok := o.Logic.(*Player); ok && p.Dead() {
			t.plan(deed{do: wolfForgives, other: o.ID})
		}
	}
}

func wolfBristles(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r := s.roomOf(e)
	o := r.ents.ByID(d.other)
	if o == nil {
		return
	}
	x := m.Nature.(*Wolf)
	x.enemy = o.ID
	x.rages(s.now(r.Level, e), wolfCalmest+s.rand.Int32N(wolfMadder), o)
	x.grudge = isPlayer(o)
	x.anyone = x.grudge && s.rule(r.Level, "minecraft:universal_anger")
	x.show(s, e)
}

func wolfCalms(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Wolf)
	x.calmsDown()
	x.show(s, e)
}

func wolfForgives(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r := s.roomOf(e)
	o := r.ents.ByID(d.other)
	if o == nil || !s.rule(r.Level, "minecraft:forgive_dead_players") {
		return
	}
	if entity.Overlap(entity.Grow(e.Body.Box(), wolfGrudgeSide, wolfGrudgeUp, wolfGrudgeSide), o.Body.Box()) {
		wolfCalms(s, e, m, d)
	}
}

func wolfHatesAll(t *thought) bool {
	x := t.m.Nature.(*Wolf)
	return x.anyone && x.raging(t.w.s.now(t.w.room.Level, t.e))
}

// wolfRages makes a wolf hunt the player again that it is still angry at.
func wolfRages(rank int8) goal {
	return goal{name: "nearest_attackable", rank: rank, uses: aims, begin: func(t *thought) bool {
		x := t.m.Nature.(*Wolf)
		if x.Until == calm || !x.grudge || t.m.mind.dice.below(huntOdds) != 0 || !x.raging(t.w.s.now(t.w.room.Level, t.e)) {
			return false
		}
		o := t.fair(t.w.room.owner(&x.enemy, x.At))
		if o == nil || o.UUID != x.At || !isPlayer(o) || !petNear(o.Body.Pos, t.b.Pos, t.sight()) || !t.sees(o) {
			return false
		}
		t.aim(o, AtPlayer)
		return true
	}, stay: keeps, end: gives}
}

// wolfBegs makes a wolf look at a player who holds something for it.
func wolfBegs(rank int8) goal {
	offers := func(t *thought, p *Player) bool {
		if p == nil || !petNear(p.Body.Pos, t.b.Pos, wolfBegReach) {
			return false
		}
		for _, st := range [...]uint8{MainHand, OffHand} {
			if held := p.Gear[st]; t.m.kind.eats(held) || !petStray(t) && t.w.s.isItem(held, "minecraft:bone") {
				return true
			}
		}
		return false
	}
	return goal{name: "wolf_beg", rank: rank, uses: looks, begin: func(t *thought) bool {
		if (t.e.Age+int32(t.e.ID))%petLooks != 0 {
			return false
		}
		p, _ := t.nearest()
		if !offers(t, p) {
			return false
		}
		t.m.mind.watch, t.m.mind.watching = p.ID, (wolfBegLeast+t.m.mind.dice.below(wolfBegMore))/2
		t.m.Nature.(*Wolf).begs = true
		return true
	}, stay: func(t *thought) bool {
		return t.m.mind.watching > 0 && offers(t, t.player(t.m.mind.watch))
	}, run: func(t *thought) {
		t.m.mind.watching--
		t.lookAtEntity(t.player(t.m.mind.watch).Entity, headTurn)
	}, end: func(t *thought) { t.m.Nature.(*Wolf).begs = false }}
}

// --- what happens to it -------------------------------------------------------------------------------------------------

func wolfWounded(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	x := m.Nature.(*Wolf)
	s.wolfArmorTakes(e, m, x)
	if x.suffers(e, m, h); m.Dead() {
		return
	}
	getsUp(s, e, m, h)
	if s.angers(e, h.Type) {
		s.wolfAlarms(e, m, h.By)
	}
}

// wolfAlarms sets the pack around on whoever has hurt one of it.
func (s *Entities) wolfAlarms(e *entity.Entity, m *Mob, by *entity.Entity) {
	if LivingOf(by) == nil || by == e || sparesOwn(&thought{m: m}, by) {
		return
	}
	if p, ok := by.Logic.(*Player); ok && p.Abilities.Invulnerable {
		return
	}
	r := s.roomOf(e)
	if s.sided(r, e, m, by) {
		return
	}
	var pack []*entity.Entity
	r.ents.InBox(entity.Grow(entity.Size{Width: 1, Height: 1}.At(e.Body.Pos), wolfPackSide, wolfPackUp, wolfPackSide), func(o *entity.Entity) bool {
		if x, ok := o.Logic.(*Mob); ok && o != e && o != by && o.Type == e.Type && x.mind.target == 0 && !x.Dead() && !petOf(x).Sits && !sparesOwn(&thought{m: x}, by) && !s.sided(r, o, x, by) {
			pack = append(pack, o)
		}
		return len(pack) < wolfPack
	})
	for _, o := range pack {
		if s.in(r, o) && s.in(r, by) {
			s.SetTarget(o, by, ForOthers)
		}
	}
}

// --- what players do with it --------------------------------------------------------------------------------------------

func wolfUses(s *Entities, c *click) (done, swings bool) {
	x := c.m.Nature.(*Wolf)
	mine := x.owned() && x.Owner == c.p.UUID
	switch armor := c.m.Gear[BodyArmor]; {
	case s.ownEgg(c):
		return false, false
	case !x.owned():
		if s.isItem(c.st, "minecraft:bone") && x.Until == calm {
			s.wolfTamed(c, x)
			return true, true
		}
		return c.m.kind.eats(c.st), s.petFeeds(c)
	case s.wolfHeals(c):
		return true, true
	case mine && (s.petDyes(c, wolfDyes) || s.wolfPutsOn(c) || s.wolfMends(c)):
		return true, true
	case armor.Count > 0 && s.isItem(c.st, "minecraft:shears"):
		return !mine, false // unharness knows how
	case s.petFeeds(c):
		return true, true
	}
	return s.petToggles(c, wolfDyes)
}

func (s *Entities) wolfTamed(c *click, x *Wolf) {
	if !s.tame(c, wolfOdds) {
		return
	}
	x = c.m.Nature.(*Wolf)
	x.Sits = c.m.fluids.Water <= 0
	s.wolfThrives(c.e, c.m)
	x.show(s, c.e)
}

// wolfHeals feeds a wolf that is not well.
func (s *Entities) wolfHeals(c *click) bool {
	return s.compoundPart(c.st, foodPart) != nil && s.petHeals(c, wolfMeal)
}
