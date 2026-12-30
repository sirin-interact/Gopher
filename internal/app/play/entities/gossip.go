package entities

import (
	"math"
	"math/rand/v2"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	FixedPrice = "Paper.IgnoreDiscounts" // in an offer, by plugins
	HeroNote   = "Gopher.Hero"           // in an offer: how much cheaper it is for a hero of the village

	pricesStay = 777 // protocol from which on special prices are made anew after each trade and are kept

	leastRumor  = 2
	rumorsAtOne = 10   // that a villager is told in a talk, some of them more than once
	talkPause   = 1200 // ticks
	talkEvery   = 40   // ticks between two looks for somebody to talk to
	talkReach   = 4.0
	workBegins  = 2000 // time of day at which villagers with a place to work have no time to talk
	workEnds    = 9000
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

// gossip is all that a villager knows about players.
type gossip struct {
	rumors []rumor
	faded  int64 // game time at which it last forgot some of it
	talked int64
	buyer  entity.UUID // who has bought something in this tick
}

func (x *gossip) load(c *nbt.Compound) {
	list, _ := c.List("Gossips")
	x.rumors = nil
	for o := range compounds(list) {
		name, _ := o.String("Type")
		kind := slices.IndexFunc(rumors[:], func(k rumorType) bool { return k.name == name })
		id, _ := o.Get("Target")
		if about, ok := uuidOf(id); ok && kind >= 0 {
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

// gossips is what a villager does with what it knows.
func (x *Villager) gossips(t *thought) {
	now := t.w.s.now(t.w.room.Level, t.e)
	if x.buyer != (entity.UUID{}) {
		t.plan(deed{do: remembersTrade})
	}
	if x.faded == 0 || now >= x.faded+dayLength {
		t.plan(deed{do: gossipFades})
	}
	if (t.e.Age+int32(t.e.ID))%talkEvery != 0 || x.customer != 0 || now < x.talked+talkPause || t.w.s.env.Sky == nil {
		return
	}
	if hour := t.w.s.DayTime(t.w.room.Level, Days) % dayLength; hour >= workBegins && hour < workEnds && x.claims[claimWork].Dim != "" || t.w.s.resting(t.w.room.Level) {
		return
	}
	if o := t.closest(talkReach, talkReach, func(_ *entity.Entity, m *Mob) bool { _, ok := m.Nature.(*Villager); return ok }); o != nil && t.sees(o) {
		t.plan(deed{do: talksTo, other: o.ID})
	}
}

func remembersTrade(s *Entities, _ *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Villager)
	x.notes(x.buyer, hasTraded, 2)
	if s.data.Version.Protocol >= pricesStay && x.customer != 0 && x.Trader.Changed != nil {
		s.haggle(x, x.buyer)
		x.Trader.Changed()
	}
	x.buyer = entity.UUID{}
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

func talksTo(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	if n, ok := o.Logic.(*Mob); ok {
		if from, ok := n.Nature.(*Villager); ok {
			x := &m.Nature.(*Villager).gossip
			x.hears(&from.gossip, s.rand)
			x.talked = s.now(s.Level(e), e)
			s.callGolem(e, golemGossip)
		}
	}
}

// remembersBlow lets villagers take notice of a player who hurts or kills one of them. It is a wounded hook.
func remembersBlow(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	p, ok := s.playerOf(h.By)
	if !ok {
		return
	}
	if hand, _ := s.totemOf(e, &m.Living); !m.Dead() || hand != NoTotem {
		m.Nature.(*Villager).notes(p.UUID, hasHurt, 25)
		return
	}
	r := s.roomOf(e)
	r.ents.InBox(entity.Grow(e.Body.Box(), killSeen, killSeen, killSeen), func(o *entity.Entity) bool {
		if n, ok := o.Logic.(*Mob); ok && o != e && between(o.Body.Pos, e.Body.Pos) <= killSeen*killSeen && s.netherSees(r, o, e) {
			if x, ok := n.Nature.(*Villager); ok {
				x.notes(p.UUID, hasKilled, 25)
			}
		}
		return true
	})
}

// haggle makes prices for somebody out of what is known about them.
func (s *Entities) haggle(x *Villager, by entity.UUID) {
	if !x.Trader.Villager {
		return
	}
	known := float32(x.reputation(by))
	for i := range x.Trader.Offers {
		o := &x.Trader.Offers[i]
		if fixed, _ := o.Extra.Bool(FixedPrice); fixed {
			continue
		}
		if s.data.Version.Protocol >= pricesStay {
			less, _ := o.Extra.Int32(HeroNote)
			o.Discount = -less
		}
		o.Discount -= int32(math.Floor(float64(o.PriceFactor * known)))
	}
}

// haggled ends the special prices of a customer.
func (s *Entities) haggled(x *Villager) {
	if !x.Trader.Villager || s.data.Version.Protocol >= pricesStay {
		return
	}
	for i := range x.Trader.Offers {
		if fixed, _ := x.Trader.Offers[i].Extra.Bool(FixedPrice); !fixed {
			x.Trader.Offers[i].Discount = 0
		}
	}
}
