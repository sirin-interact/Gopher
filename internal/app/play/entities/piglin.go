package entities

import (
	"iter"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	piglinSpears    = 0.1 // of those that would have a sword
	piglinBabySpeed = 0.2
	piglinWorth     = 5 // whatever it wears

	piglinHungry  = 200 // ticks from one porkchop to the next
	piglinGoldFor = 200 // ticks that it goes after gold, and that it ignores it when it does not get there
	piglinShoots  = 8.0
	piglinBlind   = 10 // ticks without seeing its target until it stops to load
	piglinTooNear = 5.0
	piglinBacks   = 0.75

	piglinIngot  key.Key = "minecraft:gold_ingot"
	piglinNugget key.Key = "minecraft:gold_nugget"
	piglinHead   key.Key = "minecraft:piglin_head"
)

// Piglin is what only piglins have. All that is not saved starts again when it is loaded.
type Piglin struct {
	netherExile
	piglinGrudge
	netherFlight
	lance
	CannotHunt bool
	view       piglinView
	admires    int32 // ticks that it still looks at what it holds
	refuses    int32 // ticks without a barter
	weary      int32 // ticks until it may hunt again
	sated      int32 // ticks until it eats again
	ignores    int32 // ticks in which it goes after no gold
	feasts     int32 // ticks that it still celebrates
	dances     bool  // while it does
	party      geom.Vec3
	quarry     entity.ID // whom it hunted in the last tick
	strives    int32     // ticks that it has gone after some gold
	rides      int32     // ticks that it stays on a young hoglin
	rests      int32     // ticks until it rides again
	lingers    bool      // it has put off its first hunt, as groups did before 26.1
}

func piglins(lore *netherLore) *species {
	k := monster("piglin", []goal{
		netherHolds(1), piglinHates(2, piglinTempted), huntsAny(3, 2*huntOdds, &lore.withers, nil), piglinHuntsPlayers(4, piglinSpurns, piglinTempted), piglinHuntsHoglin(5),
	}, []goal{
		opensDoors(0), piglinAdmires(1), netherFlees(2, 1), piglinFires(4), piglinFights(4), charges(4, false),
		piglinWantsGold(5), netherShuns(6, 1, 8, 4, &lore.piglinDreads, nil), piglinFeasts(8), piglinRides(9), netherRoams(10, 0.6),
	})
	k.costs[path.WoodenDoor] = 0
	k.nature = func() nature { return &Piglin{} }
	k.act = func(t *thought) { livesAsPiglin(t, lore) }
	k.hooks = hooks{
		spawns: netherGround(netherLamps), born: piglinBorn, hurry: piglinBabySpeed, wilful: true, uses: piglinUses, wounded: piglinWounded,
		spares: func(t *thought, _ *entity.Entity) bool {
			x := t.m.Nature.(*Piglin)
			return t.m.Baby() || x.runs > 0 || x.admires > 0
		},
		pays:   func(*Entities, *Mob) int32 { return piglinWorth },
		sound:  netherVoice("piglin", piglinMood, "ambient", "angry", "retreat", "hurt", "death", "celebrate", "jealous", "admiring_item", "converted_to_zombified"),
		fooled: piglinHead,
	}
	return k
}

// piglinFights is fights for one with neither a crossbow nor a spear. It stands still as soon as it reaches its target.
func piglinFights(rank int8) goal {
	g := fights(rank, 1, func(t *thought) bool { return !t.holds(crossbow) && !t.hasLance() })
	run := g.run
	g.run = func(t *thought) {
		if run(t); t.prey() != nil && t.reaches(t.prey()) {
			t.halt()
		}
	}
	return g
}

func (x *Piglin) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.netherExile.load(c)
	x.CannotHunt, _ = c.Bool("CannotHunt")
	for name, ticks := range x.memories() {
		*ticks = number(farmMemory(c, name), "ttl", 0)
	}
}

// memories returns the times that the game keeps in the brain of a piglin.
func (x *Piglin) memories() iter.Seq2[string, *int32] {
	return func(yield func(string, *int32) bool) {
		_ = yield("minecraft:admiring_item", &x.admires) && yield("minecraft:admiring_disabled", &x.refuses) && yield("minecraft:hunted_recently", &x.weary)
	}
}

func (x *Piglin) save(_ *Entities, c *nbt.Compound) {
	x.netherExile.save(c)
	for name, ticks := range x.memories() {
		var memory *nbt.Compound
		if *ticks > 0 {
			memory = nbt.NewCompound().PutBool("value", true).Put("ttl", int64(*ticks))
		}
		farmRemembers(c, name, memory)
	}
	note(c, "CannotHunt", switched(x.CannotHunt), !x.CannotHunt)
}

func (x *Piglin) show(s *Entities, e *entity.Entity) {
	x.showOf(s, e, "AbstractPiglin")
	s.mark(e, "Piglin", "DATA_IS_DANCING", x.dances && x.feasts > 0)
}

func piglinBorn(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	e.Extra.PutBool("CanPickUpLoot", true)
	m.Nature.(*Piglin).rests = s.rand.Int32N(piglinRidesRest)
	if s.isItem(m.Gear[MainHand], "minecraft:golden_sword") && s.rand.Float64() < piglinSpears {
		m.Gear[MainHand] = s.one("minecraft:golden_spear")
	}
	s.charms(m, b.hard)
}

func piglinMood(m *Mob) string {
	x := m.Nature.(*Piglin)
	switch {
	case x.runs > 0 || x.away > 0:
		return "retreat"
	case m.mind.target != 0:
		return "angry"
	case x.admires > 0:
		return "admiring_item"
	case x.feasts > 0:
		return "celebrate"
	case x.view.envies:
		return "jealous"
	}
	return "ambient"
}

func livesAsPiglin(t *thought, lore *netherLore) {
	x := t.m.Nature.(*Piglin)
	x.strays(t, lore.turns, "minecraft:zombified_piglin")
	for _, ticks := range [...]*int32{&x.runs, &x.refuses, &x.weary, &x.sated, &x.ignores, &x.feasts, &x.rests, &x.piglinGrudge.ticks} {
		*ticks = max(*ticks-1, 0)
	}
	if (t.e.Age+int32(t.e.ID))%piglinLooks == 0 {
		x.looksAround(t)
	}
	x.finishes(t)
	x.admires = max(x.admires-1, 0)
	if x.admires == 0 && t.w.s.piglinKeepsNot(t.m.Gear[OffHand]) {
		t.plan(deed{do: piglinPutsAway, other: t.netherWitness(netherSight)})
	}
	t.opened()
	t.netherGathers(piglinPicksUp, func(t *thought, st item.Stack) bool {
		return t.m.Nature.(*Piglin).picks(t.w.s, t.e, t.m, st, t.w.room.difficulty)
	})
	x.stepsBack(t)
	x.staysOn(t)
}

// piglinFires is firesCrossbow for those that soon stop to load without seeing their target.
func piglinFires(rank int8) goal {
	g := firesCrossbow(rank, 1, piglinShoots, 1, false)
	armed := g.stay
	g.stay = func(t *thought) bool {
		return armed(t) && (t.m.mind.strafe != loading || t.m.mind.sighted <= piglinBlind)
	}
	return g
}

// stepsBack keeps one with a crossbow away from its target, but never down a drop.
func (x *Piglin) stepsBack(t *thought) {
	o := t.prey()
	if o == nil || !t.holds(crossbow) || between(o.Body.Pos, t.b.Pos) >= piglinTooNear*piglinTooNear || !t.sees(o) {
		return
	}
	back := gait{ahead: -piglinBacks * t.m.power(&t.w.s.known).speed}
	if t.safe(&back) {
		t.m.mind.want = steering{sideways: true, pace: piglinBacks, ahead: -1}
	}
}

// netherWitness returns the closest player that a being sees up to some distance, or 0.
func (t *thought) netherWitness(reach float64) (id entity.ID) {
	most := reach * reach
	for _, p := range t.w.room.players {
		if d := between(p.Body.Pos, t.b.Pos); d < most && p.Mode != Spectator && !p.Dead() && t.sees(p.Entity) {
			id, most = p.ID, d
		}
	}
	return id
}

// --- things on the ground -----------------------------------------------------------------------------------------------

// picks reports whether a piglin picks something up now. It only reads.
func (x *Piglin) picks(s *Entities, e *entity.Entity, m *Mob, st item.Stack, difficulty uint8) bool {
	busy := !m.Baby() && (m.mind.target != 0 || x.runs > 0)
	return (!busy || s.piglinEats(st)) && x.takes(s, e, m, st, difficulty)
}

// takes reports whether a piglin wants something, whatever else it is up to.
func (x *Piglin) takes(s *Entities, e *entity.Entity, m *Mob, st item.Stack, difficulty uint8) bool {
	if may, _ := e.Extra.Bool("CanPickUpLoot"); !may || x.admires > 0 {
		return false
	}
	switch {
	case s.piglinEats(st):
		return x.sated == 0
	case m.Baby() && s.data.Tagged(itemTypes, "minecraft:ignored_by_piglin_babies", st.Item):
		return false
	case !m.Baby() && s.isItem(st, piglinIngot):
		return x.barters(m, difficulty)
	case s.piglinLoves(st):
		return x.refuses == 0 && m.room(s, st) > 0
	case s.isItem(st, piglinNugget):
		return m.room(s, st) > 0
	}
	return s.netherOutdoes(m, st, piglinTasteOf(m))
}

func piglinPicksUp(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, o := m.Nature.(*Piglin), s.roomOf(e).ents.ByID(d.other)
	it, ok := entityLogic[*Item](o)
	s.Bag(e)
	if !ok || !alive(o) || !x.picks(s, e, m, it.Stack, s.env.Rules.Difficulty(s.Level(e))) {
		return
	}
	count, loved := int32(1), s.piglinLoves(it.Stack)
	if !loved && !s.piglinEats(it.Stack) && !s.netherOutdoes(m, it.Stack, piglinTasteOf(m)) {
		count = m.room(s, it.Stack)
	}
	got := s.grab(e, m, o, it, count)
	if got.Count <= 0 {
		x.ignores = piglinGoldFor // what it may not have does not tempt it
		return
	}
	m.Stays = true
	switch {
	case s.piglinEats(got):
		x.sated = piglinHungry
	case loved:
		piglinAdmiring(s, e, m, x, got)
	default:
		x.stows(s, e, m, got)
	}
}

// stows puts something on when it is better than what a piglin has, and otherwise into its bag. Babies hold whatever they
// love and put away what they held before. What finds no room falls down.
func (x *Piglin) stows(s *Entities, e *entity.Entity, m *Mob, st item.Stack) {
	if s.still(s.roomOf(e), e, m) {
		slot, _ := s.netherGearPlace(st)
		if s.netherOutdoes(m, st, piglinTasteOf(m)) {
			s.equip(e, m, slot, st)
			return
		}
		if m.Baby() && slot == MainHand && s.piglinLoves(st) {
			was := m.Gear[MainHand]
			s.rearm(e, m, MainHand, item.Stack{})
			s.equip(e, m, MainHand, st)
			st = was
		}
		st = stowed(s.Bag(e), st)
	}
	if st.Count > 0 {
		s.shedAfter(e, s.Level(e), s.mouth(e), s.scattered(), st, throwDelay)
	}
}

// stowed puts something into a bag, first to more of its kind, and returns what finds no room.
func stowed(bag Hold, st item.Stack) item.Stack {
	if bag == nil {
		return st
	}
	for _, empty := range [...]bool{false, true} {
		for i := 0; i < bag.Len() && st.Count > 0; i++ {
			if has := bag.Get(i); has.Count <= 0 == empty && (empty || item.Same(has, st)) {
				st = bag.Put(i, st)
			}
		}
	}
	return st
}

// room returns how much of a stack the bag of a being can hold, as far as anybody has looked into it.
func (m *Mob) room(s *Entities, st item.Stack) int32 {
	if m.bag == nil {
		return 0
	}
	left, size := int32(0), s.env.Items.StackSize(st)
	for i := range m.bag.Len() {
		if has := m.bag.Get(i); has.Count <= 0 {
			return st.Count
		} else if has.Count < size && item.Same(has, st) {
			left += size - has.Count
		}
	}
	return min(left, st.Count)
}

// netherGearPlace returns where beings hold or wear something.
func (s *Entities) netherGearPlace(st item.Stack) (slot uint8, ok bool) {
	if part := s.compoundPart(st, wornPart); part != nil {
		name, _ := part.String("slot")
		for slot := OffHand; slot <= Head; slot++ {
			if gearNames[slot] == name {
				return slot, true
			}
		}
		return 0, false
	}
	return MainHand, true
}

// netherGearWorth returns how much something hurts or protects.
func (s *Entities) netherGearWorth(st item.Stack, slot uint8) (points float64) {
	for _, m := range s.modifiersOf(st) {
		if fits := m.id == s.known.attackDamage || slot != MainHand && (m.id == s.known.armor || m.id == s.known.toughness); fits && m.slots>>slot&1 != 0 {
			points += m.Amount
		}
	}
	return points
}

// netherOutdoes reports whether a being would put something on in place of what it has there. taste ranks things, more counts more.
func (s *Entities) netherOutdoes(m *Mob, st item.Stack, taste func(s *Entities, st item.Stack) int) bool {
	slot, ok := s.netherGearPlace(st)
	if !ok {
		return false
	}
	was := m.Gear[slot]
	if was.Count <= 0 {
		return true
	}
	if a, b := taste(s, st), taste(s, was); a != b {
		return a > b
	}
	return s.netherGearWorth(st, slot) > s.netherGearWorth(was, slot)
}

// piglinTaste puts weapons that piglins like best first, then gold.
func piglinTaste(s *Entities, st item.Stack) int {
	switch {
	case s.data.Tagged(itemTypes, "minecraft:piglin_preferred_weapons", st.Item):
		return 2
	case s.piglinLoves(st):
		return 1
	}
	return 0
}

// piglinTasteOf returns the taste of a piglin. Babies like all weapons of gold the same.
func piglinTasteOf(m *Mob) func(*Entities, item.Stack) int {
	if m.Baby() {
		return piglinYoungTaste
	}
	return piglinTaste
}

func piglinYoungTaste(s *Entities, st item.Stack) int { return int(switched(s.piglinLoves(st))) }

// piglinKeepsNot reports whether something in the other hand of a piglin does not belong there.
func (s *Entities) piglinKeepsNot(st item.Stack) bool {
	if st.Count <= 0 {
		return false
	}
	slot, _ := s.netherGearPlace(st)
	return slot != OffHand
}

// piglinWantsGold makes a piglin walk to gold that it sees.
func piglinWantsGold(rank int8) goal {
	wants := func(t *thought) *entity.Entity {
		x := t.m.Nature.(*Piglin)
		o := t.w.room.ents.ByID(x.view.gold)
		if o == nil || x.ignores > 0 || x.admires > 0 || t.prey() != nil || between(o.Body.Pos, t.b.Pos) > piglinGold*piglinGold {
			return nil
		}
		return o
	}
	return goal{rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		t.m.Nature.(*Piglin).strives, t.m.mind.retry = 0, 0
		return wants(t) != nil
	}, stay: func(t *thought) bool { return wants(t) != nil }, run: func(t *thought) {
		x, o := t.m.Nature.(*Piglin), wants(t)
		if o == nil {
			return
		}
		if x.strives += 2; x.strives >= piglinGoldFor {
			x.ignores = piglinGoldFor
			return
		}
		t.lookAtEntity(o, headTurn)
		t.chase(o, 1, 0)
	}, end: halts}
}
