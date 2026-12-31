package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	netherLamps    = 11 // light of blocks up to which piglins appear
	netherAnyLight = 15
	netherSight    = 16.0
	netherLeastRun = 5 * perSecond
	netherRunMore  = 15 * perSecond // at random
	netherJoins    = 2              // blocks from its own kind at which a stroll ends
	netherVisits   = 3              // the same from others whom it looks at
	netherShy      = 8.5            // blocks to what it cannot stand
)

// netherLore is what those of the Nether know about the loaded version. It is filled at the start.
type netherLore struct {
	withers  []registry.ID // that piglins hate
	everyone []registry.ID // that zoglins hate

	piglinDreads, hoglinDreads []registry.State
}

func nether() batch {
	x := &netherLore{}
	return batch{
		kinds: map[string]*species{
			"Piglin": piglins(x), "PiglinBrute": brutes(x), "ZombifiedPiglin": deadPiglins(), "Hoglin": hoglins(x), "Zoglin": zoglins(x),
		},
		learns: func(s *Entities) {
			x.withers = s.typesOf(func(_ registry.ID, x *registry.EntityType) bool { return x.Is("WitherSkeleton") || x.Is("WitherBoss") })
			x.everyone = s.typesOf(func(_ registry.ID, x *registry.EntityType) bool {
				return x.Is("Mob") && x.Class != "Zoglin" && x.Class != "Creeper" && x.Class != "Ghast" || x.Is("ArmorStand") || x.Is("Mannequin")
			})
			x.piglinDreads, x.hoglinDreads = s.netherRepellents("minecraft:piglin_repellents"), s.netherRepellents("minecraft:hoglin_repellents")
		},
		alters: func(s *Entities, kinds map[string]*species) {
			kinds["Piglin"].gentle = s.has("minecraft:sulfur_cube")
			kinds["ZombifiedPiglin"].roves = s.data.Version.Data < version263
		},
	}
}

// netherRepellents returns the sorted states of the blocks of a tag, without campfires that are out.
func (s *Entities) netherRepellents(tag key.Key) (list []registry.State) {
	for _, state := range s.statesOf(func(_ *registry.Block, id registry.ID) bool { return s.data.Tagged(blocks, tag, id) }) {
		if lit, ok := s.data.BlockOf(state).Value(state, "lit"); !ok || lit == "true" {
			list = append(list, state)
		}
	}
	return list
}

// netherGround lets beings appear anywhere but on nether wart blocks, up to some light of blocks.
func netherGround(most uint8) func(*worker, dice, geom.BlockPos) bool {
	return func(w *worker, _ dice, at geom.BlockPos) bool {
		below, _ := w.room.Blocks.Get(geom.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z})
		return w.s.data.BlockOf(below).Key != "minecraft:nether_wart_block" && w.lamps(at) <= most
	}
}

// netherVoice returns the sounds of a being that has only some. mood names the one that fits what it is up to when it calls.
func netherVoice(voice string, mood func(*Mob) string, has ...string) func(*Mob, string) (key.Key, float32, float32) {
	return func(m *Mob, sound string) (key.Key, float32, float32) {
		switch {
		case sound == "ambient" && !m.Dull:
			sound = mood(m)
		case sound == netherRelief:
			sound = "ambient"
		}
		if !slices.Contains(has, sound) {
			return "", 0, 0
		}
		return key.Key("minecraft:entity." + voice + "." + sound), 1, 1
	}
}

// netherRelief is the usual call of somebody who has something to do.
const netherRelief = "relief"

// netherFights is what those do that are busy only with whom they hunt.
func netherFights(m *Mob) key.Key {
	if m.mind.target != 0 {
		return busyFighting
	}
	return ""
}

// netherMood is the mood of those that know no other.
func netherMood(m *Mob) string {
	if m.mind.target != 0 {
		return "angry"
	}
	return "ambient"
}

// netherHolds keeps a being after somebody whom others have chosen for it.
func netherHolds(rank int8) goal {
	return goal{rank: rank, uses: aims, begin: func(*thought) bool { return false }, stay: keeps, end: gives}
}

// netherFlight is what those know that run from somebody for a while. Natures embed it.
type netherFlight struct {
	runs int32 // ticks
	from entity.ID
	far  float64 // blocks from there that are far enough
	anew bool    // a blow has made it run, so it looks for another way
}

func (x *netherFlight) flight() *netherFlight { return x }

func (x *netherFlight) runsFrom(o *entity.Entity, ticks int32, far float64) {
	x.runs, x.from, x.far = ticks, o.ID, far
}

// netherFlees takes a being away from whom it runs.
func netherFlees(rank int8, pace float64) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.m.Nature.(interface{ flight() *netherFlight }).flight()
		if !t.netherFrightened() || !x.anew && t.walking() && t.m.mind.pace == pace || x.anew && t.b.Vel.Y > 0 || !t.netherRunsAway(pace) {
			return false
		}
		x.anew = false
		return true
	}, stay: func(t *thought) bool {
		return t.walking() && t.netherFrightened() && !t.m.Nature.(interface{ flight() *netherFlight }).flight().anew
	}, end: halts}
}

// netherFrightened reports whether a being cares for nothing but to get away, and is about to set out.
func (t *thought) netherFrightened() bool {
	x := t.m.Nature.(netherMinded)
	return x.does(t.m) == busyFleeing && x.mind().lag == 0
}

// netherRunsAway starts to run from whom a being fears, unless that one is far enough away.
func (t *thought) netherRunsAway(pace float64) bool {
	x := t.m.Nature.(interface{ flight() *netherFlight }).flight()
	o := t.w.room.ents.ByID(x.from)
	return o != nil && between(o.Body.Pos, t.b.Pos) < x.far*x.far && t.netherLeaves(o.Body.Pos, pace)
}

// netherLeaves starts to walk to a place that is farther from another one.
func (t *thought) netherLeaves(from geom.Vec3, pace float64) bool {
	if !t.mayLook() {
		return false
	}
	to, ok := t.place(16, 7, &from)
	return ok && between(to, from) >= between(t.b.Pos, from) && t.leave(to, pace)
}

// netherShuns keeps a being that hunts nobody away from blocks. dreads returns the closest that it has seen.
func netherShuns(rank int8, dreads func(t *thought) (at geom.BlockPos, found bool)) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		at, found := dreads(t)
		return found && t.prey() == nil && between(middle(at), t.b.Pos) <= netherShy*netherShy && t.netherLeaves(middle(at), 1)
	}, stay: walking, end: halts}
}

// netherRoams is stroll for those who rest only for a moment, whoever rides them and however far away all players are. They give up places
// that are too far away for them.
func netherRoams(rank int8, pace float64) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		if _, piglin := t.m.Nature.(*Piglin); piglin && t.m.Baby() && t.e.Vehicle != 0 {
			return false // it lets the calf below it go where that one likes
		}
		return t.netherRoves(pace)
	}, stay: netherStrolls, end: halts}
}

// netherRoves decides whether a being that has not just thought of a rest walks a bit now, or rests first. It strolls about, joins the closest
// one of its own kind or goes up to whom it looks at, each as often as the others.
func (t *thought) netherRoves(pace float64) bool {
	x := t.m.Nature.(netherMinded).mind()
	if x.lag > 0 || x.pauses > 0 || t.e.Age > 0 && !t.legs().OnGround || !t.mayLook() { // only a new one thinks of a rest in the air
		return false
	}
	mate, seen := t.netherMate(), t.netherSeen()
	ways := 1 + int32(switched(mate != nil)+switched(seen != nil))
	if t.m.mind.dice.below(1+2*ways) == 0 {
		x.pauses = netherPauses + t.m.mind.dice.below(netherPausesMore)
		return false
	}
	switch way := t.m.mind.dice.below(ways); {
	case way == 0:
		return t.netherAmbles(pace)
	case way == 1 && mate != nil:
		return t.netherSetsOut(mate.Body.Pos, pace, netherJoins)
	}
	return t.netherSetsOut(seen.Body.Pos, pace, netherVisits)
}

// netherMate returns the closest one of its own kind that a sociable being would join.
func (t *thought) netherMate() *entity.Entity {
	switch t.m.Nature.(type) {
	case *Piglin, *Brute:
		if o := t.netherClosest(true); o != nil && between(o.Body.Pos, t.b.Pos) > netherJoins*netherJoins {
			return o
		}
	}
	return nil
}

// netherSeen returns whom a being looks at, unless it is a brute or close to them already.
func (t *thought) netherSeen() *entity.Entity {
	x := t.m.Nature.(netherMinded).mind()
	if _, brute := t.m.Nature.(*Brute); brute || x.gazes == 0 {
		return nil
	}
	if o := t.w.room.ents.ByID(x.gaze); alive(o) && between(o.Body.Pos, t.b.Pos) > netherVisits*netherVisits {
		return o
	}
	return nil
}

// netherAmbles starts a stroll to somewhere around.
func (t *thought) netherAmbles(pace float64) bool {
	if !t.mayLook() {
		return false
	}
	to, ok := t.place(10, 7, nil)
	return ok && t.netherSetsOut(to, pace, 0)
}

// netherSetsOut starts a stroll that ends in time. One that cannot walk does not even turn.
func (t *thought) netherSetsOut(to geom.Vec3, pace float64, reach int32) bool {
	if t.m.power(&t.w.s.known).speed <= 0 {
		return false
	}
	t.m.Nature.(netherMinded).mind().tires = t.e.Age + netherGivesUp + t.m.mind.dice.below(netherGivesUpMore)
	t.walk(to, pace, reach)
	return t.looked && t.walking()
}

func netherStrolls(t *thought) bool {
	return t.walking() && t.e.Age < t.m.Nature.(netherMinded).mind().tires
}

// notices reports whether a being is aware of somebody, who may be hard to see.
func (t *thought) notices(o *entity.Entity) bool {
	reach := t.sight()
	if p, ok := o.Logic.(*Player); ok {
		reach = max(reach*t.visible(p), leastSight)
	}
	return between(o.Body.Pos, t.b.Pos) < reach*reach
}

// netherSees is sees for the tick goroutine.
func (s *Entities) netherSees(r *room, e, o *entity.Entity) bool {
	from, to := e.Body.Pos, o.Body.Pos
	from.Y += float64(s.eye(e))
	to.Y += float64(s.eye(o))
	return r.space.Clear(from, to)
}

// netherGathers is gathers with another deed for what lies at the feet of a being, in every tick.
func (t *thought) netherGathers(do func(*Entities, *entity.Entity, *Mob, *deed), wants func(t *thought, st item.Stack) bool) {
	t.w.room.ents.Around(entity.Grow(t.b.Box(), itemReach, 0, itemReach), func(o *entity.Entity) bool {
		it, ok := entityLogic[*Item](o)
		if !ok || !it.forMobs(o) || !wants(t, it.Stack) {
			return true
		}
		t.plan(deed{do: do, other: o.ID})
		return false
	})
}

// netherGrown returns the grown beings within 16 blocks that fit. It is not for workers.
func (s *Entities) netherGrown(e *entity.Entity, fits func(o *entity.Entity, m *Mob, class string) bool) (list []*entity.Entity) {
	return s.netherWithin(e, netherSight, fits)
}

func (s *Entities) netherWithin(e *entity.Entity, reach float64, fits func(o *entity.Entity, m *Mob, class string) bool) (list []*entity.Entity) {
	s.roomOf(e).ents.InBox(entity.Grow(e.Body.Box(), reach, reach, reach), func(o *entity.Entity) bool {
		if m, ok := o.Logic.(*Mob); ok && o != e && !m.Dead() && !m.Still && !m.Baby() && fits(o, m, s.data.Entities[o.Type].Class) {
			list = append(list, o)
		}
		return true
	})
	return list
}

// netherCalls makes one of the sounds of a being.
func netherCalls(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.call(e, string(d.name)) }
