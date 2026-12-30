package entities

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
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

// Villager is what only villagers have.
type Villager struct {
	Type, Job registry.ID
	Trader    container.Trader

	settled  bool            // its job is one that it had before it was a zombie
	stocked  bool            // its offers were made
	unread   []*nbt.Compound // saved offers that this version cannot make sense of
	customer entity.ID
	wait     int32 // ticks until it rises to the next level
	restocks int   // today
	day      int64 // of the last look at its stock
	restock  int64 // time of the last one

	claims [claimKinds]Spot // without a dimension for none
	village
	gossip
	slumber
	lookout
}

const (
	noJob, nitwit key.Key = "minecraft:none", "minecraft:nitwit"

	mostLevels    = 5
	tradeReach    = 256.0
	learnPause    = 40
	restocksDaily = 2
	restockPause  = 2400
	stockEvery    = 100
	jobEvery      = 40
	jobSide       = 4
	dayLength     = 24000
	sometime      = -1 // day of a villager that was just loaded
	refusal       = 40 // ticks that it shakes its head
)

// levelXP is how much experience a villager needs for the level after each one.
var levelXP = [mostLevels]int32{10, 70, 150, 250, 1 << 30}

// workplaces are the blocks that make villagers take up a job.
var workplaces = map[key.Key]key.Key{
	"minecraft:barrel": "minecraft:fisherman", "minecraft:blast_furnace": "minecraft:armorer", "minecraft:brewing_stand": "minecraft:cleric",
	"minecraft:cartography_table": "minecraft:cartographer", "minecraft:cauldron": "minecraft:leatherworker", "minecraft:water_cauldron": "minecraft:leatherworker",
	"minecraft:lava_cauldron": "minecraft:leatherworker", "minecraft:powder_snow_cauldron": "minecraft:leatherworker", "minecraft:composter": "minecraft:farmer",
	"minecraft:fletching_table": "minecraft:fletcher", "minecraft:grindstone": "minecraft:weaponsmith", "minecraft:lectern": "minecraft:librarian",
	"minecraft:loom": "minecraft:shepherd", "minecraft:smithing_table": "minecraft:toolsmith", "minecraft:smoker": "minecraft:butcher", "minecraft:stonecutter": "minecraft:mason",
}

// readJobs finds the profession that each block leads to.
func (s *Entities) readJobs() {
	s.jobs = make([]registry.ID, len(s.data.Blocks))
	for i := range s.jobs {
		s.jobs[i] = registry.None
		if name, ok := workplaces[s.data.Blocks[i].Key]; ok {
			s.jobs[i] = s.data.ID(professions, name)
		}
	}
}

func (x *Villager) load(s *Entities, _ *entity.Entity, c *nbt.Compound) {
	about, _ := c.Compound("VillagerData")
	kind, _ := about.String("type")
	work, _ := about.String("profession")
	if x.Type = s.data.ID(villagerTypes, canonical(kind)); x.Type == registry.None {
		x.Type = max(s.data.ID(villagerTypes, "minecraft:plains"), 0)
	}
	if x.Job = s.data.ID(professions, canonical(work)); x.Job == registry.None {
		x.Job = max(s.data.ID(professions, "minecraft:none"), 0)
	}
	x.Trader.Level, x.Trader.XP = min(max(number(about, "level", 1), 1), mostLevels), number(c, "Xp", 0)
	x.restocks, x.day = int(number(c, "RestocksToday", 0)), sometime
	x.loadClaims(c)
	x.gossip.load(c)
	x.slumber.load(c)
	x.lookout.load(c)
	x.settled, _ = c.Bool(deadSettled)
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

// takesOver ends a trade, which nobody can go on with: its window belongs to the old one.
func (x *Villager) save(s *Entities, c *nbt.Compound) {
	about := nbt.NewCompound().Put("type", string(s.data.Reg[villagerTypes].Key(x.Type))).Put("profession", string(s.data.Reg[professions].Key(x.Job))).
		Put("level", x.Trader.Level)
	c.Put("VillagerData", about).Put("Xp", x.Trader.XP).Put("RestocksToday", int32(x.restocks))
	x.saveClaims(c)
	x.gossip.save(c)
	x.slumber.save(c)
	x.lookout.save(c)
	note(c, deadSettled, switched(x.settled), !x.settled)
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

// goesOn takes over from its former state who trades with it, and when it works.
func (x *Villager) goesOn(was *Villager) {
	x.customer, x.wait, x.day, x.restock = was.customer, was.wait, was.day, was.restock
	x.village, x.talked, x.buyer = was.village, was.talked, was.buyer
	x.Trader.ID, x.Trader.Traded = was.Trader.ID, was.Trader.Traded
}

// renewed changes the former state in place, because windows show its offers.
func (x *Villager) renewed(was nature) nature {
	if old, ok := was.(*Villager); ok {
		x.goesOn(old)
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

// Trade opens the offers of an entity for a player. It is false when it has none, or somebody else trades with it.
func (s *Entities) Trade(p *Player, e *entity.Entity) bool {
	x := villagerIn(e)
	return x != nil && len(s.Trader(e).Offers) > 0 && s.trade(p, e, e.Logic.(*Mob), x)
}

func (x *Villager) show(s *Entities, e *entity.Entity) {
	e.Set(s.known.villager, [3]int32{int32(x.Type), int32(x.Job), x.Trader.Level})
	if x.settled {
		s.mark(e, "Villager", "DATA_VILLAGER_DATA_FINALIZED", true)
	}
	x.rest(s, e)
}

const eggsKnowBiomes = 775 // protocol from which on villagers out of eggs look like others

// settleIn makes a new villager look like those of its biome.
func (x *Villager) settleIn(s *Entities, biome registry.ID, why Reason) {
	name := ""
	if r := s.data.Reg[biomes]; r != nil && biome != registry.None && (why != Hatched && why != Dispensed || s.data.Version.Protocol >= eggsKnowBiomes) {
		name = string(r.Key(biome))
	}
	style := "plains"
	for _, known := range [...][2]string{
		{"desert", "desert"}, {"badlands", "desert"}, {"jungle", "jungle"}, {"savanna", "savanna"}, {"swamp", "swamp"}, {"cherry", "plains"},
		{"snowy", "snow"}, {"frozen", "snow"}, {"ice_", "snow"}, {"grove", "snow"}, {"jagged", "snow"}, {"taiga", "taiga"}, {"windswept", "taiga"},
	} {
		if strings.Contains(name, known[0]) {
			style = known[1]
			break
		}
	}
	x.Type, x.Job = max(s.data.ID(villagerTypes, key.MC(style)), 0), max(s.data.ID(professions, noJob), 0)
	x.Trader.Level = 1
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
	if o := s.byBody[x.customer]; m.Baby() || o != nil && s.Serves(o, e) {
		return false
	}
	s.env.Count.Once(p.Entity, "minecraft:talked_to_villager")
	if !x.stocked {
		s.stock(e, x, 1)
	}
	if s.env.Vain != nil {
		x.Trader.Offers = slices.DeleteFunc(x.Trader.Offers, func(o item.Offer) bool { return s.env.Vain(o.Result) })
	}
	if len(x.Trader.Offers) == 0 {
		e.SetInt(s.known.unhappy, refusal)
		m.mind.pout = refusal
		s.call(e, "no")
		return true
	}
	x.Trader.ID = int32(e.ID)
	x.Trader.Traded = func(o *item.Offer, gives bool) { s.traded(e, x, o, gives) }
	if s.env.Shops == nil {
		return false
	}
	s.haggle(x, p.UUID)
	if x.customer = p.ID; !s.env.Shops.Open(p, e, &x.Trader) {
		s.EndTrade(p, e)
		return false
	}
	return true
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
	before := x.Trader.XP
	x.Trader.XP += o.XP
	points := 3 + s.rand.Int32N(4)
	if need := levelXP[x.Trader.Level-1]; x.Trader.Villager && before < need && x.Trader.XP >= need {
		points += 5
	}
	if gives {
		at := e.Body.Pos
		at.Y += 0.5
		s.Award(s.Level(e), at, points)
	}
	s.call(e, "yes")
}

// works is what villagers do besides their goals: they learn, fill up their stock and look for a job.
func works(t *thought) {
	x, m := t.m.Nature.(*Villager), &t.m.mind
	if m.pout > 0 {
		if m.pout--; m.pout == 0 {
			t.plan(deed{do: cheersUp})
		}
	}
	if x.customer != 0 && !t.there(x.customer) {
		x.customer, x.wait = 0, learnPause
		t.w.s.haggled(x)
	}
	if x.customer == 0 && x.wait > 0 {
		if x.wait--; x.wait == 0 && x.Trader.XP >= levelXP[x.Trader.Level-1] {
			t.plan(deed{do: rises})
		}
	}
	x.gossips(t)
	switch now := t.e.Age + int32(t.e.ID); {
	case now%stockEvery == 0 && x.stocked && x.customer == 0:
		t.plan(deed{do: fillsUp})
	case now%jobEvery == 0 && t.seeksWork(x):
		if at, ok := t.workplace(x); ok {
			t.plan(deed{do: takesJob, at: middle(at)})
		}
	}
}

// there reports whether a customer can still trade. Spectators keep the window that they had open.
func (t *thought) there(id entity.ID) bool {
	e := t.w.room.ents.ByID(id)
	return alive(e) && !LivingOf(e).Dead()
}

func cheersUp(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { e.SetInt(s.known.unhappy, 0) }

func rises(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Villager)
	if x.customer != 0 || x.Trader.Level >= mostLevels {
		return
	}
	x.Trader.Level++
	s.stock(e, x, x.Trader.Level)
	x.show(s, e)
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.happy})
}

// fillsUp brings sold out offers back, at most twice a day.
func fillsUp(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x, now := m.Nature.(*Villager), int64(e.Age)
	if s.env.Sky != nil {
		now = s.DayTime(s.Level(e), Days)
	}
	if day := now / dayLength; day != x.day {
		if x.day != sometime {
			x.restocks = 0
		}
		x.day, x.restock = day, now-restockPause
	}
	if x.customer != 0 || x.restocks >= restocksDaily || now < x.restock+restockPause {
		return
	}
	used := false
	for i := range x.Trader.Offers {
		used = used || x.Trader.Offers[i].Uses > 0
	}
	if !used {
		return
	}
	for i := range x.Trader.Offers {
		if !alive(e) || i >= len(x.Trader.Offers) {
			return // somebody who was asked about the last one has removed it, or its offers
		}
		o := x.Trader.Offers[i]
		if o.Demand += o.Uses - (o.MaxUses - o.Uses); s.roomOf(e).set.KindTraders {
			o.Demand = max(o.Demand, 0)
		}
		if used := o.Uses > 0; used && !s.env.Listener.Offering(e, &o, true) {
			continue
		}
		o.Uses = 0
		if i < len(x.Trader.Offers) {
			x.Trader.Offers[i] = o
		}
	}
	x.restocks, x.restock = x.restocks+1, now
	job := s.data.Reg[professions].Key(x.Job)
	_, name, _ := strings.Cut(string(job), ":")
	s.call(e, "work_"+name)
}

// workplace finds a block around that makes a job.
func (t *thought) workplace(x *Villager) (geom.BlockPos, bool) {
	here, asked, taken := blockAt(t.b.Pos), false, []geom.BlockPos(nil)
	for dy := int32(-1); dy <= 1; dy++ {
		for dx := int32(-jobSide); dx <= jobSide; dx++ {
			for dz := int32(-jobSide); dz <= jobSide; dz++ {
				p := geom.BlockPos{X: here.X + dx, Y: here.Y + dy, Z: here.Z + dz}
				if state, _ := t.w.room.Blocks.Get(p); !t.w.s.employs(state, x) {
					continue
				}
				if !asked {
					asked, taken = true, t.w.room.taken(t.e, claimWork)
				}
				if !slices.Contains(taken, p) {
					return p, true
				}
			}
		}
	}
	return here, false
}

func takesJob(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, at, r := m.Nature.(*Villager), blockAt(d.at), s.roomOf(e)
	state, _ := r.Blocks.Get(at)
	if !s.employs(state, x) || s.resting(r.Level) || x.raided(e) || slices.Contains(r.taken(e, claimWork), at) {
		return
	}
	job := s.jobs[s.data.States[state].Block]
	hires := job != x.Job
	if hires && !s.env.Listener.Hiring(e, &job) {
		return
	}
	if x.claims[claimWork] = (Spot{r.Dim.Key, at}); hires {
		s.SetJob(e, job, 1)
	}
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.happy})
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
