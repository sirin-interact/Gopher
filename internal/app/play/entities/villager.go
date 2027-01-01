package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Shops shows players what a trader has to offer. EndTrade has to be called when the window closes, also when Open does it.
type Shops interface {
	Open(p *Player, trader *entity.Entity, t *container.Trader) bool
}

const (
	noJob, nitwit key.Key = "minecraft:none", "minecraft:nitwit"

	mostLevels = 5
	tradeReach = 256.0
	learnPause = 40
	refusal    = 40 // ticks that it shakes its head
)

// levelXP is how much experience a villager needs for the level after each one.
var levelXP = [mostLevels]int32{10, 70, 150, 250, 1 << 30}

func (x *Villager) load(s *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.loadTrade(s, c)
	x.Mind.load(c)
	x.settled, _ = c.Bool(deadSettled)
	for i := range s.folk {
		if f := s.folk[i].load; f != nil {
			f(s, x, c)
		}
	}
}

// loadTrade reads what a villager keeps when it becomes a zombie.
func (x *Villager) loadTrade(s *Entities, c *nbt.Compound) {
	about, _ := c.Compound("VillagerData")
	kind, _ := about.String("type")
	work, _ := about.String("profession")
	if x.Type = s.data.ID(villagerTypes, key.Full(kind)); x.Type == registry.None {
		x.Type = max(s.data.ID(villagerTypes, "minecraft:plains"), 0)
	}
	if x.Job = s.data.ID(professions, key.Full(work)); x.Job == registry.None {
		x.Job = max(s.data.ID(professions, "minecraft:none"), 0)
	}
	x.Trader.Level, x.Trader.XP = min(max(number(about, "level", 1), 1), mostLevels), number(c, "Xp", 0)
	saved, _ := c.Compound("Offers")
	if _, ok := saved.List("Recipes"); ok {
		x.stocked = true
		x.Trader.Offers, x.unread = s.ReadOffers(saved)
	} else {
		x.stocked = false
	}
}

// ReadOffers reads the saved form of a trader's offers. unread are those that this version cannot make sense of.
func (s *Entities) ReadOffers(saved *nbt.Compound) (offers []item.Offer, unread []*nbt.Compound) {
	list, _ := saved.List("Recipes")
	for o := range compounds(list) {
		if offer, ok := s.readOffer(o); ok {
			offers = append(offers, offer)
		} else {
			unread = append(unread, o)
		}
	}
	return offers, unread
}

func (s *Entities) readOffer(c *nbt.Compound) (o item.Offer, ok bool) {
	o.First, o.Second, o.Result = s.savedStack(c, "buy"), s.savedStack(c, "buyB"), s.savedStack(c, "sell")
	o.Uses, o.MaxUses, o.XP = number(c, "uses", 0), number(c, "maxUses", 4), number(c, "xp", 1)
	o.Demand, o.Discount, o.PriceFactor = number(c, "demand", 0), number(c, "specialPrice", 0), float32(decimal(c, "priceMultiplier", 0))
	o.Extra = c
	if second, ok := c.Compound("buyB"); ok {
		if _, err := s.env.Items.Decode(second); err != nil {
			return o, false
		}
	}
	return o, o.First.Count > 0 && o.Result.Count > 0
}

func (x *Villager) save(s *Entities, c *nbt.Compound) {
	x.saveTrade(s, c)
	x.Mind.save(s, c)
	note(c, deadSettled, switched(x.settled), !x.settled)
	for i := range s.folk {
		if f := s.folk[i].save; f != nil {
			f(s, x, c)
		}
	}
}

func (x *Villager) saveTrade(s *Entities, c *nbt.Compound) {
	about := nbt.NewCompound().Put("type", string(s.data.Reg[villagerTypes].Key(x.Type))).Put("profession", string(s.data.Reg[professions].Key(x.Job))).
		Put("level", x.Trader.Level)
	c.Put("VillagerData", about).Put("Xp", x.Trader.XP)
	if !x.stocked {
		c.Delete("Offers")
		return
	}
	c.Put("Offers", s.WriteOffers(x.Trader.Offers, x.unread...))
}

// WriteOffers is the opposite of ReadOffers.
func (s *Entities) WriteOffers(offers []item.Offer, unread ...*nbt.Compound) *nbt.Compound {
	list := nbt.NewList(nbt.CompoundKind)
	for i := range offers {
		o := &offers[i]
		saved := nbt.NewCompound()
		if o.Extra != nil {
			saved = o.Extra.Clone()
		}
		saved.Put("buy", s.env.Items.Encode(o.First)).Put("sell", s.env.Items.Encode(o.Result)).Put("uses", o.Uses).Put("maxUses", o.MaxUses).
			PutBool("rewardExp", o.Rewards()).Put("xp", o.XP).Put("priceMultiplier", o.PriceFactor).Put("specialPrice", o.Discount).Put("demand", o.Demand)
		if o.Second.Count > 0 {
			saved.Put("buyB", s.env.Items.Encode(o.Second))
		} else {
			saved.Delete("buyB")
		}
		list.Append(saved)
	}
	for _, c := range unread {
		list.Append(c)
	}
	return nbt.NewCompound().Put("Recipes", list)
}

// goesOn takes over from its former state who trades with it.
func (x *Villager) goesOn(was *Villager) {
	x.customer, x.wait, x.learns = was.customer, was.wait, was.learns
	x.Trader.ID, x.Trader.Traded = was.Trader.ID, was.Trader.Traded
}

// renewed changes the former state in place, because windows show its offers.
func (x *Villager) renewed(s *Entities, was nature) nature {
	if old, ok := was.(*Villager); ok {
		x.goesOn(old)
		for i := range s.folk {
			if f := s.folk[i].renews; f != nil {
				f(x, old)
			}
		}
		*old = *x
		return old
	}
	return x
}

func villagerIn(e *entity.Entity) *Villager {
	if m, ok := e.Logic.(*Mob); ok {
		return shopOf(m)
	}
	return nil
}

// Trader returns what an entity offers, or nil when it does not trade.
func (s *Entities) Trader(e *entity.Entity) *container.Trader {
	x := villagerIn(e)
	if x == nil {
		return nil
	}
	if !x.stocked {
		s.stock(e, x, 1)
	}
	return &x.Trader
}

// SetOffers replaces what an entity offers. It is false when it does not trade.
func (s *Entities) SetOffers(e *entity.Entity, offers []item.Offer) bool {
	x := villagerIn(e)
	if x == nil {
		return false
	}
	x.Trader.Offers, x.stocked, x.unread = offers, true, nil
	return true
}

// Trade opens the offers of an entity for a player. It is false when it has none or is a child, or somebody else trades with it.
func (s *Entities) Trade(p *Player, e *entity.Entity) bool {
	x := villagerIn(e)
	return x != nil && !e.Logic.(*Mob).Baby() && len(s.Trader(e).Offers) > 0 && s.trade(p, e, e.Logic.(*Mob), x)
}

func (x *Villager) show(s *Entities, e *entity.Entity) {
	e.Set(s.known.villager, [3]int32{int32(x.Type), int32(x.Job), x.Trader.Level})
	if x.settled {
		s.mark(e, "Villager", "DATA_VILLAGER_DATA_FINALIZED", true)
	}
	x.rest(s, e)
}

// SetJob gives a villager a profession. Its offers are made anew.
func (s *Entities) SetJob(e *entity.Entity, job registry.ID, level int32) {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return
	}
	if x, ok := m.Nature.(*Villager); ok {
		x.Job, x.Trader = job, container.Trader{Level: min(max(level, 1), mostLevels), Villager: true}
		x.stocked, x.unread = false, nil
		x.show(s, e)
	}
}

func (s *Entities) jobless(x *Villager) bool {
	name := s.data.Reg[professions].Key(x.Job)
	return name == noJob || name == nitwit
}

// stock makes the offers of all levels that a villager has not made yet.
func (s *Entities) stock(e *entity.Entity, x *Villager, from int32) {
	x.stocked = true
	if s.env.Loot == nil {
		return
	}
	if k := e.Logic.(*Mob).kind; k != nil && k.wares != nil {
		for _, set := range k.wares {
			s.offer(e, x, set)
		}
		return
	}
	if s.jobless(x) {
		return
	}
	name := string(s.data.Reg[professions].Key(x.Job))
	for level := from; level <= x.Trader.Level; level++ {
		s.offer(e, x, key.Key(name+"/level_"+string(rune('0'+level))))
	}
}

func (s *Entities) offer(e *entity.Entity, x *Villager, set key.Key) {
	about := s.context(e, Occasion{})
	if s.env.Chart != nil {
		about.Treasure = func(st item.Stack, want loot.Treasure) item.Stack {
			return s.env.Chart(s.Level(e), blockAt(e.Body.Pos), st, want)
		}
	}
	offers, err := s.env.Loot.Offers(set, about)
	if err != nil {
		s.warn(err)
	}
	for _, o := range offers {
		if !alive(e) {
			return // somebody who was asked about another offer has removed it
		}
		if s.env.Listener.Offering(e, &o, false) {
			x.Trader.Offers = append(x.Trader.Offers, o)
		}
	}
}

// trade opens the offers of a villager for a player.
func (s *Entities) trade(p *Player, e *entity.Entity, m *Mob, x *Villager) bool {
	if o := s.byBody[x.customer]; o != nil && s.Serves(o, e) {
		return false
	}
	if m.Baby() {
		s.refuses(e, m)
		return true
	}
	r := s.roomOf(e)
	s.env.Count.Once(p.Entity, "minecraft:talked_to_villager")
	if !x.stocked {
		s.stock(e, x, 1)
	}
	if s.env.Vain != nil {
		x.Trader.Offers = slices.DeleteFunc(x.Trader.Offers, func(o item.Offer) bool { return s.env.Vain(o.Result) })
	}
	if _, wanders := m.Nature.(*Trader); wanders && len(x.Trader.Offers) == 0 {
		return true
	} else if len(x.Trader.Offers) == 0 {
		s.refuses(e, m)
		return true
	}
	x.Trader.ID = int32(e.ID)
	x.Trader.Traded = func(o *item.Offer, gives bool) { s.traded(e, x, o, gives) }
	if s.env.Shops == nil {
		return false
	}
	if p.gone() || !s.still(r, e, m) { // others have heard of the statistic and of the offers
		return false
	}
	s.haggle(x, p.UUID)
	if x.customer = p.ID; !s.env.Shops.Open(p, e, &x.Trader) {
		s.EndTrade(p, e)
		return false
	}
	return true
}

// refuses lets a villager shake its head.
func (s *Entities) refuses(e *entity.Entity, m *Mob) {
	e.SetInt(s.known.unhappy, refusal)
	m.mind.pout = refusal
	s.call(e, "no")
}

// EndTrade lets a villager go on with its life after a player has closed its window.
func (s *Entities) EndTrade(p *Player, e *entity.Entity) {
	if m, ok := e.Logic.(*Mob); ok {
		if x := shopOf(m); x != nil && x.customer == p.ID {
			x.customer, x.wait = 0, learnPause
			s.haggled(x)
		}
	}
}

// Serves reports whether a player may go on trading with a villager.
func (s *Entities) Serves(p *Player, e *entity.Entity) bool {
	m, ok := e.Logic.(*Mob)
	if !ok || !alive(e) || m.Dead() || !alive(p.Entity) || s.roomOf(e) != s.roomOf(p.Entity) {
		return false
	}
	x := shopOf(m)
	return x != nil && x.customer == p.ID && s.Reaches(p, e)
}

func (s *Entities) traded(e *entity.Entity, x *Villager, o *item.Offer, gives bool) {
	if !alive(e) {
		return
	}
	if p := s.byBody[x.customer]; p != nil {
		x.buyer = p.UUID
	}
	x.Trader.XP += o.XP
	points := 3 + s.rand.Int32N(4)
	learns := x.Trader.Villager && x.Trader.XP >= levelXP[x.Trader.Level-1]
	if learns {
		points += 5
	}
	if gives {
		at := e.Body.Pos
		at.Y += 0.5
		if s.awardWhole(s.Level(e), at, points); !alive(e) {
			return
		}
	}
	s.call(e, "yes")
	if x.learns = learns; learns && s.data.Version.Protocol >= learnsAtOnce {
		s.rises(e, x)
		s.retells(x)
	}
}

// trades makes a villager stand still while somebody looks at its offers.
func trades(rank int8) goal {
	busy := func(t *thought) bool {
		p := t.player(shopOf(t.m).customer)
		return p != nil && between(p.Body.Pos, t.b.Pos) < tradeReach
	}
	return goal{name: "villager_trade_with_player", rank: rank, uses: walks | jumps | looks, begin: busy, stay: busy, run: func(t *thought) {
		t.halt()
		t.lookAtEntity(t.player(shopOf(t.m).customer).Entity, headTurn)
	}}
}
