package entities

import (
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	cureLeast  = 3600 // ticks
	cureSpread = 2400
	cureReach  = 4   // blocks to the west, the north and below, one less to the other sides
	cureMost   = 14  // blocks that help
	cureOdds   = 100 // one tick of so many in which they do
	cureHelps  = 0.3 // chance of each to save a tick
	cureDizzy  = 200 // ticks

	cureDose Dose = "CONVERSION"

	deadSettled = "VillagerDataFinalized"
)

// deadOdds is the chance that a villager killed by a zombie becomes one, by difficulty.
var deadOdds = [...]float64{peaceful: 0, easy: 0, normal: 0.5, hard: 1}

// deadVillager is what only zombie villagers have: all of a villager, which it cannot sell.
type deadVillager struct {
	Villager
	Left int32       // ticks until it is cured, or -1
	By   entity.UUID // the player who cures it

	loose   bool // nobody has told its job, so clients do not hear of the one that it drew
	settled bool // its job is final, which newer clients want to know
	lance
}

func zombieVillager(zombie *species, remedies *[]registry.State) *species {
	k := zombie.like("zombie_villager")
	k.nature = func() nature {
		return &deadVillager{Villager: Villager{Trader: container.Trader{Level: 1, Villager: true}}, Left: -1, settled: true}
	}
	k.uses, k.spawns, k.act = cureBegins, inTheDark, cureGoesOn(remedies)
	k.stays = func(m *Mob) bool {
		x := m.Nature.(*deadVillager)
		return x.Left >= 0 || x.Trader.XP > 0
	}
	k.born = func(s *Entities, e *entity.Entity, m *Mob, b *birth) {
		x := m.Nature.(*deadVillager)
		x.settleIn(s, b.biome, b.why)
		x.draws(s)
		x.loose, x.settled = s.settlesJobs(), true
		x.show(s, e)
		zombieGains(s, e, m, b)
	}
	return k
}

func (*deadVillager) shop() *Villager { return nil }

func (x *deadVillager) draws(s *Entities) {
	x.Job = registry.ID(s.rand.IntN(len(s.data.Reg[professions].Keys)))
}

func (x *deadVillager) load(s *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.loadTrade(s, c)
	x.gossip.load(c)
	_, told := c.Compound("VillagerData")
	if !told {
		x.draws(s)
	}
	settled, _ := c.Bool(deadSettled)
	x.loose, x.settled = s.settlesJobs() && !told, told || settled
	x.Left = number(c, "ConversionTime", -1)
	id, _ := c.Get("ConversionPlayer")
	x.By, _ = entity.ReadUUID(id)
}

func (x *deadVillager) save(s *Entities, c *nbt.Compound) {
	x.saveTrade(s, c)
	x.gossip.save(c)
	c.Delete("RestocksToday") // only those that sell have it
	if len(x.rumors) == 0 {
		c.Delete("Gossips")
	}
	if x.faded == 0 { // it has none of its own
		c.Delete("LastGossipDecay")
	}
	note(c, "ConversionTime", x.Left, x.Left < 0)
	if x.Left >= 0 && x.By != (entity.UUID{}) {
		c.Put("ConversionPlayer", uuidInts(x.By))
	}
	if s.settlesJobs() {
		note(c, deadSettled, switched(x.settled), false)
	}
}

// settlesJobs reports whether zombie villagers of this version remember if their job is settled.
func (s *Entities) settlesJobs() bool {
	return s.Types.Slot("ZombieVillager", "DATA_VILLAGER_DATA_FINALIZED") != entity.NoSlot
}

// settlesJob keeps clients from hearing of a job that nobody has told when something else about a zombie villager is rewritten.
func settlesJob(s *Entities, e *entity.Entity, was, now nature) {
	old, ok := was.(*deadVillager)
	if x, _ := now.(*deadVillager); ok && x != nil && old.loose && x.Job == old.Job {
		x.loose, x.settled = true, old.settled
		x.show(s, e)
	}
}

func (x *deadVillager) show(s *Entities, e *entity.Entity) {
	if slot := s.Types.Slot("ZombieVillager", "DATA_VILLAGER_DATA"); x.loose {
		e.Meta[slot] = nil
	} else {
		e.Set(slot, [3]int32{int32(x.Type), int32(x.Job), x.Trader.Level})
	}
	s.mark(e, "ZombieVillager", "DATA_VILLAGER_DATA_FINALIZED", x.settled)
	e.Switch(s.Types.Slot("ZombieVillager", "DATA_CONVERTING_ID"), x.Left >= 0)
}

// inherits lets a cured villager go on with its job.
func (x *Villager) inherits(_ *Entities, from *Mob) {
	if o, ok := from.Nature.(*deadVillager); ok {
		x.cureTakes(&o.Villager)
	}
}

func (x *deadVillager) inherits(_ *Entities, from *Mob) {
	if o, ok := from.Nature.(*Villager); ok {
		x.cureTakes(o)
	}
}

func (x *deadVillager) rereads(_ *Entities, fresh nature) {
	f := fresh.(*deadVillager)
	f.lance = x.lance
	*x = *f
}

func (x *Villager) cureTakes(o *Villager) {
	*x = Villager{
		Type: o.Type, Job: o.Job, Trader: o.Trader, stocked: o.stocked, unread: o.unread, gossip: gossip{rumors: o.rumors},
		stock: stocks{restocks: o.stock.restocks, day: sometime},
	}
	x.Trader.Traded, x.Trader.Changed = nil, nil
}

// deadInfects makes a villager that a zombie has killed one, too. It is a wounded hook.
func deadInfects(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	if !m.Dead() || h.By == nil || !s.Types.Info(h.By.Type).Is("Zombie") {
		return
	}
	odds := s.roomOf(e).set.Infection
	if odds < 0 {
		odds = deadOdds[min(s.env.Rules.Difficulty(s.Level(e)), hard)]
	}
	if s.rand.Float64() >= odds {
		return
	}
	if hand, _ := s.totemOf(e, &m.Living); hand != NoTotem {
		return
	}
	fresh := h.fresh
	if s.tells(e, &m.Living, h); !alive(e) || !m.Dead() {
		return
	}
	cry := s.lastCry(e)
	m.Health = 1 // only what lives turns into something else
	to := s.undeadBecomes(e, m, s.Types.ID("minecraft:zombie_villager"), Turned, "")
	switch {
	case to != nil:
		if to.Logic.(*Mob).Baby() {
			s.SetGrowth(to, forever)
		}
		if quiet, _ := to.Meta[s.known.silent].(bool); !quiet {
			s.happen(s.Level(to), blockAt(h.By.Body.Pos), "SOUND_ZOMBIE_INFECTED", 0)
		}
		if fresh {
			s.cryOut(e, cry)
		}
	case m.Dead(): // by somebody who was asked. A second death would leave everything twice
		if m.Health = 1; alive(e) {
			s.exit(e, entity.Killed)
		}
	case alive(e):
		m.Health = 0
	}
}

// --- the cure -----------------------------------------------------------------------------------------------------------

// cureBegins is what a golden apple does to a weak zombie villager.
func cureBegins(s *Entities, c *click) (done, swings bool) {
	x, ok := c.m.Nature.(*deadVillager)
	if !ok || !s.isItem(c.st, "minecraft:golden_apple") {
		return false, false
	}
	weakness := s.data.ID(effectTypes, "minecraft:weakness")
	if c.m.Effect(weakness) == 0 || !s.takeOne(c) {
		return true, false
	}
	x.Left, x.By = cureLeast+s.rand.Int32N(cureSpread+1), c.p.UUID
	x.show(s, c.e)
	s.emit(c.e, "ZOMBIE_CONVERTING")
	s.waves(c.p, c.slot)
	s.RemoveEffect(c.e, weakness, cureDose)
	s.AddEffect(c.e, Effect{ID: s.data.ID(effectTypes, "minecraft:strength"), Ticks: x.Left, Flags: Visible | Icon}, cureDose, nil)
	return true, true
}

// cureHelped reports whether a block makes a cure faster.
func (s *Entities) cureHelped(b *registry.Block, id registry.ID) bool {
	const named = "minecraft:speeds_up_zombie_villager_curing"
	if s.data.Knows(blocks, named) {
		return s.data.Tagged(blocks, named, id)
	}
	return b.Class == "BedBlock" || b.Key == "minecraft:iron_bars"
}

// cureGoesOn counts down to the end of a cure.
func cureGoesOn(remedies *[]registry.State) func(*thought) {
	return func(t *thought) {
		zombieActs(t)
		x, d := t.m.Nature.(*deadVillager), &t.m.mind.dice
		if x.Left < 0 {
			return
		}
		ticks := int32(1)
		if d.below(cureOdds) == 0 {
			for range t.w.room.cureHelpers(blockAt(t.b.Pos), *remedies) {
				if d.share() < cureHelps {
					ticks++
				}
			}
		}
		if x.Left = max(x.Left-ticks, 0); x.Left == 0 {
			t.plan(deed{do: cureEnds}) // in every tick until it is done, a refused target may cut the list
		}
	}
}

// cureHelpers counts the blocks around a place that help with a cure, up to the most that do.
func (r *room) cureHelpers(at geom.BlockPos, remedies []registry.State) (n int32) {
	around := cells{
		geom.BlockPos{X: at.X - cureReach, Y: at.Y - cureReach, Z: at.Z - cureReach}, geom.BlockPos{X: at.X + cureReach - 1, Y: at.Y + cureReach - 1, Z: at.Z + cureReach - 1},
	}
	for p := range around.all() {
		if state, ok := r.Blocks.Get(p); ok && isOne(remedies, state) {
			if n++; n == cureMost {
				break
			}
		}
	}
	return n
}

// cureEnds makes a zombie villager a villager again.
func cureEnds(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*deadVillager)
	to := s.undeadBecomes(e, m, s.Types.ID("minecraft:villager"), Cured, "SOUND_ZOMBIE_CONVERTED")
	if to == nil {
		x.Left = turnsAgain
		return
	}
	m = to.Logic.(*Mob)
	if !alive(to) || m.Dead() {
		return // what it had lies there already
	}
	if v, ok := m.Nature.(*Villager); ok {
		if s.data.Version.Protocol == cureSwapsLooks {
			v.Type = s.clothesOf(s.roomOf(to).Biome(blockAt(to.Body.Pos)))
		}
		v.settled = v.settled || s.settlesJobs()
		v.show(s, to)
	}
	if m.Growth < -childhood {
		s.SetGrowth(to, -childhood)
	}
	s.cureUndresses(to)
	s.AddEffect(to, Effect{ID: s.data.ID(effectTypes, "minecraft:nausea"), Ticks: cureDizzy, Flags: Visible | Icon}, cureDose, nil)
	if p, ok := s.playerOf(s.roomOf(to).ents.ByUUID(x.By)); ok { // nobody is thankful to who is not there
		if v, ok := m.Nature.(*Villager); ok {
			v.notes(x.By, hasCured, 20)
			v.notes(x.By, hasHelped, 25)
		}
		s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:cured_zombie_villager", Entity: to, Partner: e})
	}
}

// cureUndresses lets a being drop what it has found. What it came with is gone, and what is cursed it keeps without wearing it.
func (s *Entities) cureUndresses(e *entity.Entity) {
	m := e.Logic.(*Mob)
	var found []item.Stack
	kept := nbt.NewList(nbt.CompoundKind)
	s.dress(e, &m.Living, func(slot uint8) item.Stack {
		st := m.Gear[slot]
		if st.Count > 0 && s.env.Spells.Binds(st) {
			kept.Append(s.env.Items.Encode(st))
		} else if st.Count > 0 && DropChance(e, slot) > 1 {
			found = append(found, st)
		}
		return item.Stack{}
	})
	if kept.Len() > 0 {
		e.Extra.Put(savedBag, kept)
	}
	for _, st := range found {
		s.shedAfter(e, s.Level(e), e.Body.Pos, s.hopping(), st, pickedAfter)
	}
}
