package entities

import (
	"iter"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	piglinSpears    = 0.1 // of those that would have a sword
	piglinBabySpeed = 0.2
	piglinWorth     = 5 // whatever it wears

	piglinHungry   = 200 // ticks from one porkchop to the next
	piglinLinger   = 3   // ticks until it notices that it does not get there
	piglinGoldFor  = 200 // ticks that it goes after gold, and that it ignores it when it does not get there
	piglinShoots   = 8.0
	piglinBlind    = 10 // ticks without seeing its target until it stops to load
	piglinTooNear  = 5.0
	piglinBacks    = 0.75
	piglinBackPace = 0.25
	piglinSteps    = 5 // ticks that it walks on once it is near enough to shoot

	piglinIngot  key.Key = "minecraft:gold_ingot"
	piglinNugget key.Key = "minecraft:gold_nugget"
	piglinHead   key.Key = "minecraft:piglin_head"

	// What plugins have given to one piglin: for these it barters as for ingots, and those it picks up as it does with gold.
	savedGoods  = "Gopher.Barters"
	savedCharms = "Gopher.Interests"
)

// Piglin is what only piglins have. All that is not saved starts again when it is loaded.
type Piglin struct {
	netherExile
	netherBrain
	piglinGrudge
	netherFlight
	lance
	CannotHunt bool
	goods      []registry.ID
	charms     []registry.ID
	view       piglinView
	gold       entity.ID // the closest that it saw in its last look, 0 for none
	admires    int32     // ticks that it still looks at what it holds, or cares for nothing but the gold that it sees
	paid       bool      // in this tick
	leaves     int32     // ticks until it walks away after that, or after a fright
	refuses    int32     // ticks without a barter
	again      int32     // ticks in which it takes one more ingot all the same
	weary      int32     // ticks until it may hunt again
	sated      int32     // ticks until it eats again
	ignores    int32     // ticks in which it goes after no gold
	feasts     int32     // ticks that it still celebrates
	arrives    bool      // at the place of the feast
	dances     bool      // while it does
	performs   int32     // ticks that it dances because a plugin wants it
	party      geom.Vec3
	quarry     entity.ID // whom it hunted in the last tick
	bare       entity.ID // the player without gold whom it saw in its last look, 0 for none
	strives    int32     // ticks that it has gone after some gold
	rides      int32     // ticks that it stays on a young hoglin
	rests      int32     // ticks until it rides again
	steps      int32     // ticks that it still walks on towards whom it shoots at
}

func piglins(lore *netherLore) *species {
	k := monster("piglin", netherTold(), []goal{
		opensDoors(0), piglinAdmires(0), netherFlees(piglinFlight, 1), piglinFires(2), netherClosesIn(2, piglinPause, func(t *thought) bool {
			return !t.holds(crossbow) && !t.hasLance()
		}), charges(2, false), piglinWantsGold(3), netherShuns(4, func(t *thought) (geom.BlockPos, bool) {
			v := &t.m.Nature.(*Piglin).view
			return v.dread, v.dreads && !t.walking()
		}), piglinFeasts(5), piglinRides(6), netherRoams(piglinStrolls, 0.6), netherWatches(8, true),
	})
	k.costs[path.WoodenDoor], k.costs[path.Fire] = 0, -1
	k.nature = func() nature { return &Piglin{} }
	k.act = func(t *thought) { livesAsPiglin(t, lore) }
	k.hooks = hooks{
		spawns: netherGround(netherLamps), born: piglinBorn, hurry: piglinBabySpeed, wilful: true, choosy: true, uses: piglinUses, wounded: piglinWounded,
		spares: func(t *thought, _ *entity.Entity) bool { return t.m.Baby() || t.m.Nature.(*Piglin).runs > 0 },
		picks:  func(t *thought) { piglinPicks(t, lore) },
		pays:   func(*Entities, *Mob) int32 { return piglinWorth },
		sound:  netherVoice("piglin", piglinMood, "ambient", "angry", "retreat", "hurt", "death", "celebrate", "jealous", "admiring_item", "converted_to_zombified"),
		fooled: piglinHead,
	}
	return k
}

func (x *Piglin) load(s *Entities, e *entity.Entity, c *nbt.Compound) {
	x.netherExile.load(c)
	x.CannotHunt, _ = c.Bool("CannotHunt")
	x.goods, x.charms = s.itemsIn(c, savedGoods), s.itemsIn(c, savedCharms)
	x.piglinGrudge.load(c)
	piglinTakes(e)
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
	x.piglinGrudge.save(c)
	for name, ticks := range x.memories() {
		var memory *nbt.Compound
		if *ticks > 0 {
			memory = nbt.NewCompound().PutBool("value", true).Put("ttl", int64(*ticks))
		}
		farmRemembers(c, name, memory)
	}
	note(c, "CannotHunt", switched(x.CannotHunt), !x.CannotHunt)
}

func (x *Piglin) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Piglin)
	x.piglinGrudge.takes(&f.piglinGrudge)
	x.netherExile, x.CannotHunt, x.goods, x.charms = f.netherExile, f.CannotHunt, f.goods, f.charms
	x.admires, x.refuses, x.weary = f.admires, f.refuses, f.weary
}

// itemsIn reads a list of names of items. It leaves out those that there are not.
func (s *Entities) itemsIn(c *nbt.Compound, name string) (all []registry.ID) {
	list, _ := c.List(name)
	for i := range list.Len() {
		word, _ := list.Items[i].(string)
		if id := s.data.ID(itemTypes, key.Key(word)); id > 0 {
			all = append(all, id)
		}
	}
	return all
}

// bartersFor reports whether something is worth as much to a piglin as an ingot.
func (x *Piglin) bartersFor(s *Entities, st item.Stack) bool {
	return s.isItem(st, piglinIngot) || st.Count > 0 && slices.Contains(x.goods, st.Item)
}

// loves reports whether a piglin wants something for itself.
func (x *Piglin) loves(s *Entities, st item.Stack) bool {
	return s.piglinLoves(st) || st.Count > 0 && (slices.Contains(x.goods, st.Item) || slices.Contains(x.charms, st.Item))
}

func (x *Piglin) show(s *Entities, e *entity.Entity) {
	x.showOf(s, e, "AbstractPiglin")
	e.Switch(s.Types.Of(e.Type, "Piglin", "DATA_IS_DANCING"), x.dances && x.feasts > 0 || x.performs > 0)
}

// LetDance lets a piglin dance for some ticks, whatever else it does. With 0 it stops, also at a feast.
func (s *Entities) LetDance(e *entity.Entity, ticks int32) bool {
	x, ok := natureIn[*Piglin](e)
	if ok {
		x.performs, x.dances = max(ticks, 0), x.dances && ticks > 0
		x.show(s, e)
	}
	return ok
}

func piglinBorn(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	piglinTakes(e)
	if s.isItem(m.Gear[MainHand], "minecraft:golden_sword") && s.rand.Float64() < piglinSpears {
		m.Gear[MainHand] = s.one("minecraft:golden_spear")
	}
	s.charms(m, b.hard)
}

// piglinTakes lets a piglin or brute pick things up of which nobody has said that it may not.
func piglinTakes(e *entity.Entity) {
	if _, said := e.Extra.Get(mayGather); !said {
		e.Extra.PutBool(mayGather, true)
	}
}

func (x *Piglin) does(m *Mob) key.Key {
	switch {
	case x.admires > 0:
		return busyAdmiring
	case m.mind.target != 0:
		return busyFighting
	case x.runs > 0:
		return busyFleeing
	case x.feasts > 0:
		return busyFeasting
	}
	return ""
}

// piglinMood is what a piglin calls now and then. One that is busy keeps quiet.
func piglinMood(m *Mob) string {
	x := m.Nature.(*Piglin)
	switch {
	case x.does(m) != "":
		return ""
	case x.away > 0 || x.view.dreads:
		return "retreat"
	case x.view.envies:
		return "jealous"
	}
	return "ambient"
}

func livesAsPiglin(t *thought, lore *netherLore) {
	x := t.m.Nature.(*Piglin)
	x.strays(t, "minecraft:zombified_piglin")
	for _, ticks := range [...]*int32{&x.runs, &x.refuses, &x.again, &x.weary, &x.sated, &x.ignores, &x.feasts, &x.rests, &x.piglinGrudge.ticks} {
		*ticks = max(*ticks-1, 0)
	}
	if x.performs > 0 {
		if x.performs--; x.performs == 0 {
			t.plan(deed{do: showsItself})
		}
	}
	x.finishes(t)
	x.admires, x.paid = max(x.admires-1, 0), false
	if !x.keepsNot(t.w.s, t.m.Gear[OffHand]) {
		x.heedsGold(t)
	} else if x.admires == 0 {
		x.paid = true
		t.plan(deed{do: piglinPutsAway, other: t.netherWitness(netherSight)})
		if who := t.netherWitness(netherGazeReach); who != 0 {
			x.gaze, x.gazes = who, netherGazes+t.m.mind.dice.below(netherGazesMore)
		}
	}
	x.takesFright(t)
	x.setsOut(t)
	t.opened()
	x.stepsBack(t)
	x.staysOn(t)
	t.netherChanges()
	t.takesUp(piglinPicksUp, func(t *thought, st item.Stack) bool {
		return t.m.Nature.(*Piglin).picks(t.w.s, t.e, t.m, st, t.w.room.difficulty)
	})
}

// heedsGold makes a piglin with empty hands care for nothing but the gold that it sees, unless somebody has hurt it. When it does not get
// there it ignores all gold for a while. It cannot make up its mind about gold that is too far away.
func (x *Piglin) heedsGold(t *thought) {
	o, near := x.sees(t)
	if o == nil || x.ignores > 0 || !near && (x.admires > 0 || t.m.mind.target != 0) {
		x.admires, x.strives = 0, 0
		return
	}
	if x.admires == 0 && x.own() && t.m.mind.target != 0 {
		return
	}
	if x.admires == 0 {
		x.admires = barterLooks
	}
	if x.strives++; x.strives > piglinGoldFor+piglinLinger {
		x.admires, x.strives, x.ignores = 0, 0, piglinGoldFor+1
	}
}

// sees returns the gold on the ground that a piglin saw in its last look, and whether it is near enough to go there.
func (x *Piglin) sees(t *thought) (gold *entity.Entity, near bool) {
	o := t.w.room.ents.ByID(x.gold)
	if _, ok := entityLogic[*Item](o); !ok {
		return nil, false
	}
	return o, between(o.Body.Pos, t.b.Pos) < piglinGold*piglinGold
}

// holds reports whether a piglin looks at something in its hand.
func (x *Piglin) holds(s *Entities, m *Mob) bool {
	return x.admires > 0 && x.keepsNot(s, m.Gear[OffHand])
}

// piglinFires is firesCrossbow for those that soon stop to load without seeing their target, and that walk on a bit when they begin to.
func piglinFires(rank int8) goal {
	g := firesCrossbow(rank, 1, piglinShoots, 1, false)
	armed := g.stay
	g.stay = func(t *thought) bool {
		return armed(t) && (t.m.mind.strafe != loading || t.m.mind.sighted <= piglinBlind)
	}
	run := g.run
	g.run = func(t *thought) {
		x, m := t.m.Nature.(*Piglin), &t.m.mind
		way, at, walked := m.way, m.at, t.walking()
		switch run(t); {
		case t.walking():
			x.steps = piglinSteps
		case walked && x.steps > 0:
			x.steps--
			m.way, m.at = way, at
		}
	}
	return g
}

// stepsBack keeps one with a crossbow away from its target. In front of a drop, or of a place beside something that burns, it takes a step
// forward.
func (x *Piglin) stepsBack(t *thought) {
	o := t.prey()
	if o == nil || !t.holds(crossbow) || between(o.Body.Pos, t.b.Pos) >= piglinTooNear*piglinTooNear || !t.sees(o) {
		return
	}
	speed := piglinBackPace * t.m.power(&t.w.s.known).speed
	t.m.mind.want, t.gait = steering{}, gait{ahead: 1, pace: float32(speed)}
	if t.w.paths.Kind(t.ahead(&gait{ahead: -piglinBacks * speed})) == path.Walkable {
		t.gait.ahead = -piglinBacks
	}
}

// netherWitness returns the closest player that a being sees up to some distance, or 0.
func (t *thought) netherWitness(reach float64) (id entity.ID) {
	most := reach * reach
	for _, g := range t.w.humans(reach) {
		if p := t.w.room.players[g.who]; between(g.at, t.b.Pos) < most && t.sees(p.Entity) {
			id, most = p.ID, between(g.at, t.b.Pos)
		}
	}
	return id
}

// --- things on the ground -----------------------------------------------------------------------------------------------

// picks reports whether a piglin picks something up now. It only reads.
func (x *Piglin) picks(s *Entities, e *entity.Entity, m *Mob, st item.Stack, difficulty uint8) bool {
	busy := !m.Baby() && (m.mind.target != 0 && !x.bartersFor(s, st) || x.does(m) == busyFleeing && !x.paid)
	return (!busy || s.piglinEats(st)) && x.takes(s, e, m, st, difficulty)
}

// takes reports whether a piglin wants something, whatever else it is up to.
func (x *Piglin) takes(s *Entities, e *entity.Entity, m *Mob, st item.Stack, difficulty uint8) bool {
	if may, _ := e.Extra.Bool(mayGather); !may || x.holds(s, m) {
		return false
	}
	switch {
	case s.piglinEats(st):
		return x.sated == 0
	case m.Baby() && s.data.Tagged(itemTypes, "minecraft:ignored_by_piglin_babies", st.Item):
		return false
	case !m.Baby() && x.bartersFor(s, st):
		return x.barters(s, m, difficulty)
	case x.loves(s, st):
		return x.refuses == 0 && m.room(s, st) > 0
	case s.isItem(st, piglinNugget):
		return m.room(s, st) > 0
	}
	return s.netherOutdoes(m, st, x.taste(m))
}

func piglinPicksUp(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, o := m.Nature.(*Piglin), s.roomOf(e).ents.ByID(d.other)
	it, ok := entityLogic[*Item](o)
	s.Bag(e)
	if !ok || !alive(o) || !x.picks(s, e, m, it.Stack, s.env.Rules.Difficulty(s.Level(e))) {
		return
	}
	count, loved := int32(1), x.loves(s, it.Stack)
	if !loved && !s.piglinEats(it.Stack) && !s.netherOutdoes(m, it.Stack, x.taste(m)) {
		count = m.room(s, it.Stack)
	}
	got := s.grab(e, m, o, it, count)
	if got.Count <= 0 {
		x.ignores = piglinGoldFor // what it may not have does not tempt it
		return
	}
	switch {
	case s.piglinEats(got):
		x.sated = piglinHungry
	case loved:
		if !x.paid && x.leaves == 0 { // or it walks away with it
			m.mind.way, m.mind.at, m.mind.since, m.mind.heels = m.mind.way[:0], 0, s.clock, false
		}
		piglinAdmiring(s, e, m, x, got)
	default:
		m.Stays = true
		x.stows(s, e, m, got, 0)
	}
}

// stows puts something on when it is better than what a piglin has, and otherwise into its bag. Armor that it has no use for
// goes into an empty hand. Babies hold whatever they love and do not wear: what they loved before goes into the bag, anything
// else they throw to who watches. What finds no room falls down. It reports whether it has put something away.
func (x *Piglin) stows(s *Entities, e *entity.Entity, m *Mob, st item.Stack, who entity.ID) (away bool) {
	if s.still(s.roomOf(e), e, m) {
		slot, wears := s.netherGearPlace(st)
		if s.netherOutdoes(m, st, x.taste(m)) {
			s.equip(e, m, slot, st)
			return false
		}
		switch was := m.Gear[MainHand]; {
		case !x.loves(s, st):
		case m.Baby():
			s.rearm(e, m, MainHand, item.Stack{})
			s.equip(e, m, MainHand, st)
			if !x.loves(s, was) {
				s.shed(e, s.Level(e), s.mouth(e), s.barterThrow(e, who), was)
				return false
			}
			st = was
		case wears && slot != MainHand && was.Count <= 0:
			s.equip(e, m, MainHand, st)
			return false
		}
		away = st.Count > 0
		st = stowed(s.Bag(e), st)
	}
	if st.Count > 0 {
		s.shedAfter(e, s.Level(e), s.mouth(e), s.scattered(), st, throwDelay)
	}
	return away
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
	switch {
	case was.Count <= 0:
		return true
	case s.env.Spells.Binds(was): // also in the hand
		return false
	}
	if a, b := taste(s, st), taste(s, was); a != b {
		return a > b
	}
	if a, b := s.netherGearWorth(st, slot), s.netherGearWorth(was, slot); a != b {
		return a > b
	}
	return s.finer(st, was)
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

// taste returns the taste of a piglin. Babies like all that they love the same.
func (x *Piglin) taste(m *Mob) func(*Entities, item.Stack) int {
	if m.Baby() {
		return func(s *Entities, st item.Stack) int { return int(switched(x.loves(s, st))) }
	}
	return piglinTaste
}

// keepsNot reports whether something in the other hand of a piglin does not belong there.
func (x *Piglin) keepsNot(s *Entities, st item.Stack) bool {
	if st.Count <= 0 {
		return false
	}
	slot, _ := s.netherGearPlace(st)
	return slot != OffHand || x.bartersFor(s, st)
}

// piglinWantsGold makes a piglin walk to gold that it sees.
func piglinWantsGold(rank int8) goal {
	wants := func(t *thought) *entity.Entity {
		x := t.m.Nature.(*Piglin)
		if o, near := x.sees(t); near && x.ignores == 0 && x.leaves < netherLag && !x.holds(t.w.s, t.m) && t.prey() == nil {
			return o
		}
		return nil
	}
	return goal{rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		return wants(t) != nil
	}, stay: func(t *thought) bool { return wants(t) != nil }, run: func(t *thought) {
		if o := wants(t); o != nil {
			t.lookAtEntity(o, headTurn)
			t.chase(o, 1, 0)
		}
	}, end: halts}
}
