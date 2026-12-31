package entities

import (
	"math"
	"math/rand/v2"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	leastRumor  = 2
	rumorsAtOne = 10   // that a villager is told in a talk, some of them more than once
	talkPause   = 1200 // ticks after a talk in which neither of the two tells or hears anything
	talkOdds    = 30   // one of so many looks for somebody to meet
	talkReach   = 8.0  // blocks along each axis
	talkNear    = 5.0  // square of the blocks between two that tell something
	talkStands  = 9.0  // and between two that stand together
	talkPace    = 0.5
	talkLeast   = 40 // ticks that two spend together
	talkMore    = 110
	talkEvery   = 40   // ticks between two looks of one that has no company
	killSeen    = 16.0 // blocks from which others see that a villager is killed
)

type rumorKind uint8

const (
	hasKilled rumorKind = iota
	hasHurt
	hasHelped
	hasCured
	hasTraded
)

// rumorType says what a point of a kind is worth, how many there can be, and how many get lost in a day and when it is told on.
type rumorType struct {
	name                     string
	worth, most, fades, lost int32
}

var rumors = [...]rumorType{
	hasKilled: {"major_negative", -5, 100, 10, 10},
	hasHurt:   {"minor_negative", -1, 200, 20, 20},
	hasHelped: {"minor_positive", 1, 25, 1, 5},
	hasCured:  {"major_positive", 5, 20, 0, 100},
	hasTraded: {"trading", 1, 25, 2, 20},
}

// rumor is what a villager knows about a player.
type rumor struct {
	about entity.UUID
	kind  rumorKind
	value int32
}

func (r *rumor) counts() int32 { return r.value * rumors[r.kind].worth }

func (r *rumor) weight() int32 { return max(r.counts(), -r.counts()) }

// gossip is all that a villager knows about players and whoever else has hurt one of them.
type gossip struct {
	rumors []rumor
	faded  int64 // game time at which it last forgot some of it
	talked int64
	buyer  entity.UUID // who has bought something in this tick
	talk   talk
}

// talk is with whom a villager spends its time. Only deeds change it.
type talk struct {
	with  entity.ID
	until int32   // age
	apart float64 // square of the blocks at which it stops
}

func (x *gossip) load(c *nbt.Compound) {
	list, _ := c.List("Gossips")
	x.rumors = nil
	for o := range compounds(list) {
		name, _ := o.String("Type")
		kind := slices.IndexFunc(rumors[:], func(k rumorType) bool { return k.name == name })
		id, _ := o.Get("Target")
		if about, ok := entity.ReadUUID(id); ok && kind >= 0 {
			x.rumors = append(x.rumors, rumor{about, rumorKind(kind), number(o, "Value", 0)})
		}
	}
	x.faded, _ = c.Int64("LastGossipDecay")
}

func (x *gossip) save(c *nbt.Compound) {
	list := nbt.NewList(nbt.CompoundKind)
	for _, r := range x.rumors {
		list.Append(nbt.NewCompound().Put("Type", rumors[r.kind].name).Put("Target", uuidInts(r.about)).Put("Value", r.value))
	}
	c.Put("Gossips", list).Put("LastGossipDecay", x.faded)
}

func (x *gossip) find(about entity.UUID, kind rumorKind) *rumor {
	for i := range x.rumors {
		if r := &x.rumors[i]; r.about == about && r.kind == kind {
			return r
		}
	}
	return nil
}

// notes adds to what is known about a player.
func (x *gossip) notes(about entity.UUID, kind rumorKind, points int32) {
	r := x.find(about, kind)
	if r == nil {
		x.rumors = append(x.rumors, rumor{about: about, kind: kind})
		r = &x.rumors[len(x.rumors)-1]
	}
	r.value = min(r.value+points, rumors[kind].most)
}

// reputation sums up what is known about a player.
func (x *gossip) reputation(about entity.UUID) (sum int32) {
	for i := range x.rumors {
		if x.rumors[i].about == about {
			sum += x.rumors[i].counts()
		}
	}
	return sum
}

// hears takes over some of what another one knows, what counts more sooner.
func (x *gossip) hears(from *gossip, r *rand.Rand) {
	sum := int32(0)
	for i := range from.rumors {
		sum += from.rumors[i].weight()
	}
	if sum <= 0 {
		return
	}
	for range rumorsAtOne {
		n := r.Int32N(sum)
		for _, told := range from.rumors {
			if n -= told.weight(); n >= 0 {
				continue
			}
			if told.value -= rumors[told.kind].lost; told.value >= leastRumor {
				if known := x.find(told.about, told.kind); known == nil {
					x.rumors = append(x.rumors, told)
				} else {
					known.value = max(known.value, told.value)
				}
			}
			break
		}
	}
}

// gossiping lets villagers meet and tell each other about players.
func gossiping() villagerPart {
	return villagerPart{
		goals: []goal{villagerTalks(5)}, act: gossips, wounded: remembersBlow,
		load:   func(_ *Entities, x *Villager, c *nbt.Compound) { x.gossip.load(c) },
		save:   func(_ *Entities, x *Villager, c *nbt.Compound) { x.gossip.save(c) },
		renews: func(x, was *Villager) { x.talked, x.buyer, x.talk = was.talked, was.buyer, was.talk },
	}
}

// Reputation returns what a villager thinks of somebody, 0 for all that are no villagers.
func (s *Entities) Reputation(e *entity.Entity, about entity.UUID) int32 {
	if x := villagerOf(e); x != nil {
		return x.reputation(about)
	}
	return 0
}

// sociable reports whether a villager has the time to talk.
func (x *Villager) sociable(e *entity.Entity) bool {
	return (x.day.now == Idle || x.day.now == Meet) && x.customer == 0 && !x.slumber.asleep && x.mood(e) == NoAlarm
}

// talker returns whom a villager spends its time with, or nil.
func (t *thought) talker() *entity.Entity {
	x := t.villager()
	if x.talk.with == 0 || t.e.Age >= x.talk.until || !x.sociable(t.e) {
		return nil
	}
	o, _ := t.mob(x.talk.with)
	return o
}

// villagerTalks lets two villagers walk to each other and stand together for a while, whether they have something to tell or not.
func villagerTalks(rank int8) goal {
	near := func(t *thought, o *entity.Entity, most float64) bool { return between(o.Body.Pos, t.b.Pos) <= most }
	return goal{rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		if o := t.talker(); o != nil {
			if near(t, o, talkStands) {
				return true
			}
			if !t.mayLook() {
				return false
			}
			if !t.leave(o.Body.Pos, talkPace) {
				t.plan(deed{do: givesUpTalk})
				return false
			}
			return true
		}
		if x := t.villager(); x.sociable(t.e) && roll(t.e, 5)*talkOdds < 1 {
			if o := t.gossiper(talkReach); o != nil && !near(t, o, talkNear) && t.sees(o) {
				t.plan(deed{do: meetsUp, other: o.ID})
			}
		}
		return false
	}, stay: func(t *thought) bool {
		o := t.talker()
		return o != nil && (t.walking() || near(t, o, talkStands))
	}, run: func(t *thought) {
		if o := t.talker(); o != nil && t.walking() {
			t.lookAtEntity(o, headTurn)
			if near(t, o, t.villager().talk.apart) {
				t.halt()
			}
		}
	}, end: halts}
}

// gossiper returns the closest other villager.
func (t *thought) gossiper(reach float64) *entity.Entity {
	return t.closestOf(t.w.s.classes["Villager"], reach, reach, func(o *entity.Entity, _ *Mob) bool { return villagerOf(o) != nil })
}

func givesUpTalk(_ *Entities, _ *entity.Entity, m *Mob, _ *deed) { m.Nature.(*Villager).talk = talk{} }

// meetsUp brings two villagers together that both have the time.
func meetsUp(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	ticks, apart := talkLeast+s.rand.Int32N(talkMore+1), 1.7+1.3*s.rand.Float64()
	pair := [...]*entity.Entity{e, o}
	for _, a := range pair {
		if x := villagerOf(a); x == nil || LivingOf(a).Dead() || !x.sociable(a) || x.talk.with != 0 && a.Age < x.talk.until {
			return
		}
	}
	for i, a := range pair {
		villagerOf(a).talk = talk{with: pair[1-i].ID, until: a.Age + ticks, apart: apart * apart}
	}
}

// gossips is what a villager does with what it knows.
func gossips(t *thought, x *Villager) {
	now := t.w.s.now(t.w.room.Level, t.e)
	if x.buyer != (entity.UUID{}) {
		t.plan(deed{do: remembersTrade})
	}
	if x.faded == 0 || now >= x.faded+dayLength {
		t.plan(deed{do: gossipFades})
	}
	if now < x.talked+talkPause || !x.sociable(t.e) || t.w.s.env.Sky == nil {
		return
	}
	o := t.talker()
	if o == nil && (t.e.Age+int32(t.e.ID))%talkEvery == 0 {
		o = t.gossiper(math.Sqrt(talkNear))
	}
	if o != nil && between(o.Body.Pos, t.b.Pos) <= talkNear && t.sees(o) {
		t.plan(deed{do: tells, other: o.ID})
	}
}

func remembersTrade(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Villager)
	x.notes(x.buyer, hasTraded, 2)
	x.buyer = entity.UUID{}
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.happy})
	s.reprices(x)
}

func gossipFades(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := &m.Nature.(*Villager).gossip
	if x.faded != 0 {
		x.rumors = slices.DeleteFunc(x.rumors, func(r rumor) bool { return r.value-rumors[r.kind].fades < leastRumor })
		for i := range x.rumors {
			x.rumors[i].value -= rumors[x.rumors[i].kind].fades
		}
	}
	x.faded = s.now(s.Level(e), e)
}

// tells lets one of two villagers hear something from the other one.
func tells(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	now := s.now(s.Level(e), e)
	pair := [...]*entity.Entity{e, o}
	for _, a := range pair {
		if !alive(a) || villagerOf(a) == nil || LivingOf(a).Dead() || !villagerOf(a).sociable(a) || now < villagerOf(a).talked+talkPause {
			return
		}
	}
	if s.rand.IntN(2) == 0 {
		e, o = o, e
	}
	x, from := &villagerOf(e).gossip, &villagerOf(o).gossip
	x.hears(from, s.rand)
	x.talked, from.talked = now, now
	s.folkTalks(e, o)
}

// remembersBlow lets villagers take notice of who hurts or kills one of them. It is a wounded hook.
func remembersBlow(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	if h.By == nil || LivingOf(h.By) == nil {
		return
	}
	if hand, _ := s.totemOf(e, &m.Living); !m.Dead() || hand != NoTotem {
		x := m.Nature.(*Villager)
		if x.notes(h.By.UUID, hasHurt, 25); isPlayer(h.By) {
			s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.angry})
		}
		s.reprices(x)
		return
	}
	r := s.roomOf(e)
	r.ents.InBox(entity.Grow(e.Body.Box(), killSeen, killSeen, killSeen), func(o *entity.Entity) bool {
		if x := villagerOf(o); x != nil && o != e && !LivingOf(o).Dead() && between(o.Body.Pos, e.Body.Pos) <= killSeen*killSeen && s.netherSees(r, o, e) {
			x.notes(h.By.UUID, hasKilled, 25)
		}
		return true
	})
}
