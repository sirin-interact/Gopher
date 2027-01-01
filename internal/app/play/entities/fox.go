package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Fox is what only foxes have. What one has in its mouth is in its main hand.
type Fox struct {
	Snow    bool
	Trusted [2]entity.UUID // the first and the last player that it trusts

	finds *petFinds
	ids   [2]entity.ID // of those it trusts
	heard [2]int32     // age of each at the last hit that it has reacted to

	bits  uint8 // how it lies, sits or jumps, in the bits of its metadata
	held  uint8 // what one of its goals wants of them
	shown uint8
	seat
	defends bool
	ambush  ambush
	day     foxDay

	alone  bool  // at night, without a player close by
	stuck  int32 // ticks with its head in the snow
	wary   int32 // ticks until it sits down or sleeps again
	rests  int32 // ticks that it still sits
	turns  int32 // times that it looks elsewhere before it gets up
	chewed int32
	prize  entity.ID // that it fetches
	spot   geom.BlockPos
	picks  int32 // half ticks that it has been at its berries
}

// Bits of the metadata of a fox.
const (
	foxSits    = 1
	foxSneaks  = 4
	foxTilts   = 8
	foxFlies   = 16
	foxSleeps  = 32
	foxPlants  = 64
	foxDefence = 128
)

const (
	foxPair        = 2  // of those who appear together are grown up, the others are kits
	foxShy         = 16 // blocks to players
	foxShyKin      = 8  // to wolves and polar bears
	foxWatch       = 24
	foxFlight      = 1.4
	foxFlightFar   = 1.6
	foxPanic       = 2.2
	foxRun         = 1.2
	foxLandReach   = 16 // blocks to its prey
	foxFishReach   = 20
	foxDefendReach = 15
	foxDive        = 2 // blocks to each side of its prey in the water
	foxStuck       = 40
	foxDigOdds     = 5
	foxWary        = 100
)

func newFox(f *petFinds) *species {
	when := func(so func(x *Fox) bool) func(*thought) bool {
		return func(t *thought) bool { return so(foxOf(t.m)) }
	}
	calm := when(func(x *Fox) bool { return !x.defends })
	up := when(func(x *Fox) bool { return x.bits&foxSleeps == 0 })
	told := when(func(x *Fox) bool { return x.bits&foxSits != 0 && x.held&foxSits == 0 })
	red := when(func(x *Fox) bool { return !x.Snow && x.bits&foxSleeps == 0 })
	snow := when(func(x *Fox) bool { return x.Snow && x.bits&foxSleeps == 0 })
	land := func(t *thought, o *entity.Entity, m *Mob) bool {
		return petNear(o.Body.Pos, t.b.Pos, foxLandReach) && f.petBabies(t, o, m)
	}
	fish := func(t *thought, o *entity.Entity, _ *Mob) bool { return petNear(o.Body.Pos, t.b.Pos, foxFishReach) }
	k := &species{
		goals: []goal{
			foxPulls(0), petWhen(staysAfloat(0), func(t *thought) bool { return !foxDives(t) }), keepsSeat(neverCalm), petWhen(panics(1, foxPanic), calm),
			shunsPlayers(2, foxShy, foxFlightFar, foxFlight, foxShuns), petShuns(2, foxShyKin, foxFlightFar, foxFlight, &f.foxFears, foxFears),
			foxPounces(3), foxStalks(4), fightsWith(5, foxRun, foxFights, fighting{pause: strikePause, hit: foxSnaps, stays: true}), foxNaps(6), foxSeeksShade(6), breeds(7, 1),
			petWhen(followsParent(8, 1.25), up), foxForages(9), foxFetches(10), onlyWhen(told, foxRests(11)), foxVisits(11, 1), stroll(11, 1), foxRests(12), watches(12, foxWatch),
		},
		hunts: []goal{
			foxDefends(1),
			petWhen(huntsAny(4, huntOdds, &f.foxPrey, land), red), petWhen(huntsAny(4, 2*huntOdds, &f.foxFish, fish), snow),
			petWhen(huntsAny(5, 2*huntOdds, &f.foxFish, fish), red), petWhen(huntsAny(5, huntOdds, &f.foxPrey, land), snow),
		},
		costs: path.Plain, act: foxLives, voice: "fox", loud: foxScreamForce, calls: 120, worth: 1, diet: "minecraft:fox_food", grazes: true, breeds: true,
		nature: func() nature { return &Fox{finds: f} },
		hooks: hooks{
			spawns: onBlocks("minecraft:foxes_spawnable_on"), born: foxBorn, bears: foxBears, wards: foxWards, wounded: foxWounded, sound: foxSound, light: true, even: true, robed: robedNever,
		},
	}
	k.costs[path.Thorns], k.costs[path.NearThorns], k.slips = 0, 0, true
	return k
}

func foxOf(m *Mob) *Fox { return m.Nature.(*Fox) }

// unhurtBy reports whether a bush, powder snow or a wither rose does not harm a type, which may appear in it then. Versions before 26.2
// have no tags for that.
func (s *Entities) unhurtBy(kind, block registry.ID) bool {
	info, tags := &s.data.Entities[kind], s.data.TagsOf(blocks)
	if _, ok := tags["minecraft:default_immune_to"]; ok {
		return contains(tags[info.Key+"_immune_to"], block)
	}
	switch s.touches[block].kind {
	case snow:
		return s.warmed[kind]
	case wilts:
		return info.Class == "WitherSkeleton"
	}
	return info.Class == "Fox"
}

func (x *Fox) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	for name, bit := range foxSaved {
		if on, _ := c.Bool(name); on {
			x.bits |= bit
		}
	}
	x.seat = seat{x.bits&foxSits != 0, x.bits&foxSits != 0}
	x.reads(c)
}

var foxSaved = map[string]uint8{"Sitting": foxSits, "Crouching": foxSneaks, "Sleeping": foxSleeps}

func (x *Fox) save(_ *Entities, c *nbt.Compound) {
	for _, name := range [...]string{"Sleeping", "Sitting", "Crouching"} {
		c.PutBool(name, x.bits&foxSaved[name] != 0)
	}
	if !c.Has("Type") {
		c.Put("Type", foxLook(x.Snow))
	}
	if !c.Has("Trusted") {
		c.Put("Trusted", nbt.NewList(nbt.IntArray))
	}
}

func (x *Fox) takesOver(_ *Entities, was nature) {
	old, ok := was.(*Fox)
	if !ok {
		return
	}
	x.ambush, x.day = old.ambush, old.day
	if x.bits == old.bits&(foxSits|foxSneaks|foxSleeps) { // no file has the others
		x.bits, x.held, x.seat = old.bits, old.held, old.seat
	}
}

func (x *Fox) barred(*thought) bool { return x.refused() }
func (x *Fox) rises()               { x.sits = false }
func (x *Fox) stays()               {}

// reads takes the first and the last of those that a fox trusts out of its saved form.
func (x *Fox) reads(c *nbt.Compound) {
	x.Trusted = [2]entity.UUID{}
	list, _ := c.List("Trusted")
	if n := list.Len(); n > 0 {
		x.Trusted[0], _ = entity.ReadUUID(list.Items[0])
		if n > 1 {
			x.Trusted[1], _ = entity.ReadUUID(list.Items[n-1])
		}
	}
}

func (x *Fox) flags() uint8 {
	bits := x.bits &^ foxSits
	if x.seat.sits {
		bits |= foxSits
	}
	if x.defends {
		bits |= foxDefence
	}
	return bits
}

func (x *Fox) show(s *Entities, e *entity.Entity) {
	look, _ := e.Extra.String("Type")
	x.Snow, x.shown = look == "snow", x.flags()
	s.mark(e, "Fox", "DATA_FLAGS_ID", int8(x.shown))
	for i, field := range [...]string{"DATA_TRUSTED_ID_0", "DATA_TRUSTED_ID_1"} {
		s.names(e, "Fox", field, x.Trusted[i])
	}
}

func foxSound(m *Mob, sound string) (key.Key, float32, float32) {
	volume := float32(1)
	if x := foxOf(m); sound == "ambient" {
		switch {
		case x.bits&foxSleeps != 0:
			sound = "sleep"
		case !x.alone:
		case m.mind.dice.below(foxScreamOdds) == 0:
			sound, volume = "screech", foxScreamForce
		case m.mind.dice.below(foxScreamOdds) == 0:
			sound = "screech"
		}
	}
	return key.Key("minecraft:entity.fox." + sound), volume, 1
}

func foxSnaps(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if hits(s, e, m, d); alive(e) {
		s.play(e, "minecraft:entity.fox.bite", 1, 1, true)
	}
}

func foxWards(s *Entities, _ *entity.Entity, _ *Mob, h *Hit) bool {
	return h.Type == s.Damage("minecraft:sweet_berry_bush").Type
}

func foxWounded(s *Entities, e *entity.Entity, m *Mob, _ *Hit) {
	x := foxOf(m)
	if x.wary = foxWary; x.bits&(foxSleeps|foxSits) != 0 {
		x.bits, x.held = 0, 0
		x.show(s, e)
	}
}

// --- where they come from -----------------------------------------------------------------------------------------------

func foxLook(snow bool) string {
	if snow {
		return "snow"
	}
	return "red"
}

func foxBorn(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	s.farmGroup(e, b, foxPair, 1)
	if m.Gear[MainHand].Count > 0 {
		SetDropChance(e, MainHand, alwaysDropped)
	}
}

// foxBears makes a kit look like one of its parents and trust whoever has fed them.
func foxBears(s *Entities, child, a, b *entity.Entity) {
	like := a
	if s.rand.IntN(2) == 0 {
		like = b
	}
	look, _ := like.Extra.String("Type")
	if child.Extra.Put("Type", foxLook(look == "snow")); a == b {
		return
	}
	r := s.roomOf(a)
	for _, parent := range [...]*entity.Entity{a, b} {
		if by := r.ents.ByID(parent.Logic.(*Mob).fed); by != nil && isPlayer(by) {
			foxTrusts(child, by.UUID)
		}
	}
}

// foxTrusts makes a fox trust one more player, for life.
func foxTrusts(e *entity.Entity, id entity.UUID) {
	x := foxOf(e.Logic.(*Mob))
	if x.trusts(id) {
		return
	}
	var ids []any
	if list, ok := e.Extra.List("Trusted"); ok {
		ids = slices.Clone(list.Items)
	}
	e.Extra.Put("Trusted", nbt.NewList(nbt.IntArray, append(ids, uuidInts(id))...))
	x.reads(e.Extra)
}

func (x *Fox) trusts(id entity.UUID) bool {
	return id != (entity.UUID{}) && (id == x.Trusted[0] || id == x.Trusted[1])
}

// --- whom they fear and hunt --------------------------------------------------------------------------------------------

// foxShuns reports whether a fox runs from a player.
func foxShuns(t *thought, p *Player) bool {
	x := foxOf(t.m)
	return !x.defends && !x.trusts(p.UUID) && !p.Flag(t.w.s.known.flags, flagSneaking)
}

// foxFears reports whether a fox runs from a wolf or a bear. One that trusts somebody does not mind tame wolves.
func foxFears(t *thought, o *entity.Entity) bool {
	x := foxOf(t.m)
	return !x.defends && !(x.Trusted[0] != (entity.UUID{}) && petTame(o))
}

func petTame(e *entity.Entity) bool {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return false
	}
	x, ok := m.Nature.(pet)
	return ok && x.pet().owned()
}

// foxDefends makes a fox hunt whoever has hurt a player that it trusts.
func foxDefends(rank int8) goal {
	return goal{name: "fox_defend_trusted", rank: rank, uses: aims, begin: func(t *thought) bool {
		x := foxOf(t.m)
		for i, id := range x.Trusted {
			if id == (entity.UUID{}) {
				continue
			}
			o := t.w.room.owner(&x.ids[i], id)
			if o == nil || o.UUID != id || !petNear(o.Body.Pos, t.b.Pos, foxDefendReach) {
				continue
			}
			l := LivingOf(o)
			if l == nil || l.attacker == 0 || l.blamedAt == x.heard[i] || o.Age-l.blamedAt > blameTicks {
				continue
			}
			x.heard[i] = l.blamedAt
			by := t.chooses(t.w.room.ents.ByID(l.attacker))
			if by == nil || contains(x.finds.foxSpares, by.Type) || x.trusts(by.UUID) {
				continue
			}
			x.defends = true
			t.aim(by, ForOwner)
			t.plan(deed{do: foxSnarls})
			return true
		}
		return false
	}, stay: keeps, end: func(t *thought) {
		foxOf(t.m).defends = false
		gives(t)
	}}
}

func foxSnarls(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.play(e, "minecraft:entity.fox.aggro", 1, 1, true)
}

// foxDives reports whether a fox goes down to its prey in the water, for which it needs some air.
func foxDives(t *thought) bool {
	o := t.prey()
	if o == nil || t.m.Air <= t.m.MostAir()/3 || o.Body.Pos.Y+float64(o.Body.Size.Height) >= t.b.Pos.Y {
		return false
	}
	return math.Hypot(o.Body.Pos.X-t.b.Pos.X, o.Body.Pos.Z-t.b.Pos.Z) < foxDive
}

// foxPulls keeps a fox where it is until its head is out of the snow.
func foxPulls(rank int8) goal {
	stuck := func(t *thought) bool { return foxOf(t.m).stuck > 0 }
	return goal{name: "fox_faceplant", rank: rank, uses: walks | looks | jumps, each: true, begin: stuck, stay: stuck, run: func(t *thought) {
		x := foxOf(t.m)
		x.stuck--
		x.poses(foxPlants)
		if t.m.mind.dice.below(foxDigOdds) == 0 {
			t.plan(deed{do: foxDigs})
		}
	}, end: func(t *thought) { foxOf(t.m).poses(0) }}
}

func foxDigs(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	at := blockAt(e.Body.Pos)
	if state, _ := s.roomOf(e).Blocks.Get(at); s.data.States[state].Flags&registry.Air == 0 {
		s.happen(s.Level(e), at, "PARTICLES_AND_SOUND_DESTROY_BLOCK", int32(state))
	}
}

func (x *Fox) poses(bits uint8) { x.bits, x.held = bits, bits }

// foxAway is the squared distance to the closest player.
func foxAway(t *thought) float64 {
	if p, far := t.nearest(); p != nil {
		return far
	}
	return math.Inf(1)
}
