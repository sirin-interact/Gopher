package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Llama is what only llamas know. Others read who walks before and behind it, so only deeds change that.
type Llama struct {
	Steed
	ahead, behind entity.ID // in a caravan
	bidden        bool      // a plugin has it follow ahead, also without a lead
	spits         int32     // age from which on it can spit again
	wronged       entity.ID // who has hurt it or its trader, until it spits
	hated         entity.ID // whom it spits at or walks to
	saw           int32     // ticks for which it has seen that one
	noticed       int32     // age of its trader then
}

type caravaner interface{ llama() *Llama }

func (x *Llama) llama() *Llama { return x }

// CaravanOf returns whom a llama follows in a caravan and who follows it, 0 for nobody.
func CaravanOf(e *entity.Entity) (ahead, behind entity.ID) {
	if m, ok := e.Logic.(*Mob); ok {
		if x, ok := m.Nature.(caravaner); ok {
			return x.llama().ahead, x.llama().behind
		}
	}
	return 0, 0
}

// TraderLlama is a llama that came with a trader and leaves with it.
type TraderLlama struct {
	Llama
	Trader entity.UUID
	Leaves int32 // ticks
}

const (
	llamaGains     = 0.03 // share of children that are stronger
	spitEvery      = 40   // ticks, also before the first
	spitReach      = 20.0
	llamaUp        = 4     // blocks up and down that it looks for foes of its trader
	spitWolves     = 4.0   // blocks in which it looks for wolves
	spitSight      = 5     // ticks for which it has to see somebody before it stops to spit
	traderLlamaFor = 47999 // ticks that one stays
	llamaHeels     = 2     // pace at which it follows its lead

	caravanMost  = 10
	caravanSide  = 9.0 // blocks in which a llama looks for one to follow
	caravanUp    = 4.0
	caravanLooks = 10 // one of so many looks, two ticks apart

	// Start values.
	spitSpeed    = 1.5
	spitAhead    = 0.5 // blocks before the body where it starts
	spitSpread   = 10
	caravanPace  = 2.1
	caravanNear  = 2.0 // blocks
	caravanFar   = 26.0
	caravanHurry = 8.0 // blocks from which on it runs faster
)

// llamaFoes are the classes besides illagers that the llamas of a trader spit at.
var llamaFoes = [...]string{"Zombie", "Husk", "Drowned", "ZombieVillager", "Frostbite"}

func llamaKind(flees goal, wolves *[]registry.ID) *species {
	k := mountable(animal("llama", 2, 1.25, 1, "minecraft:llama_tempt_items"), &riding{holds: func(*Entities, *Player, *entity.Entity, *Mob) bool { return false }})
	k.goals = []goal{
		staysAfloat(0), steedBucks(1, steedHurry), flees, llamaFollows(2), llamaSpits(3, 1.25), breeds(4, 1), tempted(5, 1.25), followsParent(6, 1), stroll(7, 0.7),
		watches(8, 6), glances(9),
	}
	k.hunts, k.heels = []goal{llamaStrikesBack(1), llamaHuntsWolves(2, wolves)}, llamaHeels
	k.nature, k.act = func() nature { return &Llama{} }, llamaLives
	k.born, k.begets, k.bears, k.pairs = llamaBorn, llamaBegets, llamaBears, llamaPairs
	k.uses = steedUses(steedWays{meals: llamaMeals[:], among: "minecraft:llama_food", wild: true, stays: llamaStays})
	k.sound, k.spawns = mountSound("llama", "", horseLoud), onBlocks("minecraft:animals_spawnable_on")
	k.fussy, k.stiff = true, true
	return k
}

// llamaPanics makes one run that has nobody to spit at.
func llamaPanics(rank int8, pace float64) goal {
	return petWhen(mountPanics(rank, pace), func(t *thought) bool { return t.prey() == nil && !t.pursues("ranged_attack") })
}

func traderLlamaKind(wolves, foes *[]registry.ID) *species {
	k := llamaKind(mountPanics(1, 2), wolves) // it runs first, and spits after that
	k.hunts = []goal{llamaStrikesBack(1), llamaGuards(1), llamaHuntsWolves(2, wolves), huntsUp(2, huntOdds, llamaUp, foes, nil)}
	k.nature, k.act, k.spawns = func() nature { return &TraderLlama{Leaves: traderLlamaFor} }, traderLlamaLives, nil
	return k
}

func (x *TraderLlama) load(s *Entities, e *entity.Entity, c *nbt.Compound) {
	x.Llama.load(s, e, c)
	x.Leaves = number(c, "DespawnDelay", traderLlamaFor)
}

func (x *TraderLlama) save(s *Entities, c *nbt.Compound) {
	x.Llama.save(s, c)
	c.Put("DespawnDelay", x.Leaves)
}

func (x *TraderLlama) rereads(s *Entities, fresh nature) {
	x.Llama.rereads(s, fresh)
	x.Leaves = fresh.(*TraderLlama).Leaves
}

// belongsTo tells a llama which trader it has come with.
func (x *TraderLlama) belongsTo(trader entity.UUID) { x.Trader = trader }

// --- birth --------------------------------------------------------------------------------------------------------------

func llamaBorn(s *Entities, e *entity.Entity, _ *Mob, b *birth) { s.farmGroup(e, b, 1, farmBabies) }

// llamaPairs keeps those in a caravan from having children.
func llamaPairs(a, b *entity.Entity) bool { return llamaAlone(a) && llamaAlone(b) }

func llamaAlone(e *entity.Entity) bool {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return false
	}
	x, ok := m.Nature.(caravaner)
	return ok && x.llama().ahead == 0 && x.llama().behind == 0
}

func llamaBegets(s *Entities, a, b *entity.Entity) registry.ID {
	if a.Type == b.Type {
		return a.Type
	}
	return s.Types.ID("minecraft:llama")
}

func llamaBears(s *Entities, child, a, b *entity.Entity) {
	s.steedTakesAfter(child, a, b)
	from := a
	if s.rand.IntN(2) == 0 {
		from = b
	}
	strength := 1 + s.rand.Int32N(min(max(number(a.Extra, "Strength", 1), number(b.Extra, "Strength", 1), 1), mostLlama))
	if s.rand.Float64() < llamaGains {
		strength++
	}
	child.Extra.Put("Variant", number(from.Extra, "Variant", 0)).Put("Strength", min(strength, mostLlama))
	m := child.Logic.(*Mob)
	if _, ok := m.Nature.(*TraderLlama); ok && s.modernMounts(child) {
		m.Stays = true // or it would leave like one that a trader has brought
	}
}

// --- spit ---------------------------------------------------------------------------------------------------------------

func llamaSpit() *flight {
	return &flight{gravity: 0.06, drag: float64(float32(0.99)), wetDrag: float64(float32(0.99)), harm: "minecraft:spit", lands: llamaHits, aloof: true, piercing: true, late: true, course: course{dries: llamaSpitDries}}
}

func llamaHits(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
	if victim != nil && s.shooterOf(e, x) != nil {
		s.ballHurts(e, x, victim, 1)
	}
}

// llamaSpitDries ends spit in fluids, and where it touches no air: in cobwebs, plants or torches.
func llamaSpitDries(w *worker, e *entity.Entity, x *Projectile) bool {
	if x.wet {
		return true
	}
	for p := range cellsIn(e.Body.Box()).all() {
		if state, _ := w.room.Blocks.Get(p); w.s.data.States[state].Flags&registry.Air != 0 {
			return false
		}
	}
	return true
}

// llamaStrikesBack is strikesBack for a llama, which has to know whom it may forget after it has spat.
func llamaStrikesBack(rank int8) goal {
	g := strikesBack(rank, false)
	begins := g.begin
	g.begin = func(t *thought) bool {
		if !begins(t) {
			return false
		}
		t.m.Nature.(caravaner).llama().wronged = t.m.mind.target
		return true
	}
	return g
}

// llamaSpits keeps a llama in the reach of its target and spits. Who has hurt it gets off with one, unless it is on a lead.
func llamaSpits(rank int8, pace float64) goal {
	hates := func(t *thought) *entity.Entity {
		x, o := t.m.Nature.(caravaner).llama(), t.prey()
		if o != nil {
			x.hated = o.ID
		} else if t.walking() {
			o = t.fair(t.w.room.ents.ByID(x.hated)) // it goes to the end of its way to somebody whom it has forgotten
		}
		return o
	}
	return goal{name: "ranged_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if t.prey() == nil {
			return false
		}
		x := t.m.Nature.(caravaner).llama()
		x.spits, x.saw = max(x.spits, t.e.Age+spitEvery), 0
		return true
	}, stay: func(t *thought) bool { return hates(t) != nil }, run: func(t *thought) {
		o, x := hates(t), t.m.Nature.(caravaner).llama()
		if o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		if x.saw++; !t.sees(o) {
			x.saw = 0
		}
		if between(o.Body.Pos, t.b.Pos) > spitReach*spitReach || x.saw < spitSight {
			if t.b.OnGround || t.m.fluids.Water > 0 || t.m.fluids.Lava > 0 { // one that has just appeared would wait after its first try
				t.chase(o, pace, 0) // and spits on its way
			}
		} else {
			t.halt()
		}
		if x.saw == 0 || t.e.Age < x.spits {
			return
		}
		x.spits = t.e.Age + spitEvery
		t.plan(deed{do: llamaShoots, other: o.ID})
		if o.ID == x.wronged {
			if x.wronged = 0; t.w.room.leadOf(t.e) == nil {
				t.aimed = false
				gives(t)
			}
		}
	}, end: halts}
}

func llamaShoots(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	at := e.Body.Pos
	at.Y += float64(s.eye(e)) - mouthGap
	way := geom.Vec3{X: o.Body.Pos.X - at.X, Y: o.Body.Pos.Y + float64(o.Body.Size.Height)/3 - at.Y, Z: o.Body.Pos.Z - at.Z}
	if far := math.Hypot(way.X, way.Z); far > 0 {
		way.Y += far * 0.2
		ahead := (spitAhead + float64(e.Body.Size.Width)/2) / far
		at.X, at.Z = at.X+way.X*ahead, at.Z+way.Z*ahead
	}
	if s.Shoot(s.Level(e), Shot{Kind: s.Types.ID("minecraft:llama_spit"), By: e, At: at, Way: way, Force: spitSpeed, Spread: spitSpread}) != nil {
		s.play(e, "minecraft:entity.llama.spit", 1, s.voice(), true)
	}
}

// llamaHuntsWolves lets llamas hunt wolves that belong to nobody, as long as they are close.
func llamaHuntsWolves(rank int8, wolves *[]registry.ID) goal {
	near := func(t *thought, o *entity.Entity) bool { return between(o.Body.Pos, t.b.Pos) <= spitWolves*spitWolves }
	g := huntsAny(rank, huntOdds, wolves, func(t *thought, o *entity.Entity, m *Mob) bool {
		x, ok := m.Nature.(pet)
		return near(t, o) && (!ok || !x.pet().owned())
	})
	g.name = "llama_attack_wolf"
	stay := g.stay
	g.stay = func(t *thought) bool {
		o := t.prey()
		return o != nil && near(t, o) && stay(t)
	}
	return g
}

// llamaGuards makes a llama hunt whoever hurts the trader that leads it.
func llamaGuards(rank int8) goal {
	return goal{name: "trader_llama_defend_wandering_trader", rank: rank, uses: aims, begin: func(t *thought) bool {
		trader := t.w.s.llamaTrader(t.w.room, t.e, t.m)
		if trader == nil {
			return false
		}
		l, x := LivingOf(trader), t.m.Nature.(caravaner).llama()
		if l.attacker == 0 || l.blamedAt == x.noticed || trader.Age-l.blamedAt > blameTicks {
			return false
		}
		o := t.chooses(t.w.room.ents.ByID(l.attacker))
		if o == nil || !t.mayAnswer(o) {
			return false
		}
		x.noticed, x.wronged = l.blamedAt, o.ID
		t.aim(o, ForOwner)
		return true
	}, stay: func(t *thought) bool {
		o, reach := t.prey(), t.sight()
		return o != nil && between(o.Body.Pos, t.b.Pos) <= reach*reach && (o.ID != t.m.Nature.(caravaner).llama().wronged || t.w.room.leadOf(t.e) != nil)
	}, end: gives}
}

// --- traders ------------------------------------------------------------------------------------------------------------

// llamaTrader returns the trader that holds the lead of its llama, or nil. Workers call it, too.
func (s *Entities) llamaTrader(r *room, e *entity.Entity, m *Mob) *entity.Entity {
	x, ok := m.Nature.(*TraderLlama)
	if !ok || len(r.leads) == 0 {
		return nil
	}
	l := r.leads[e.ID]
	if l == nil || l.holder == nil || l.holder.UUID != x.Trader && s.data.Entities[l.holder.Type].Class != "WanderingTrader" || LivingOf(l.holder) == nil {
		return nil
	}
	return l.holder
}

// llamaStays keeps players off the llamas of a trader.
func llamaStays(s *Entities, e *entity.Entity, m *Mob, _ *Player) bool {
	return !steedOf(m).tame() && s.llamaTrader(s.roomOf(e), e, m) != nil
}

// traderLlamaLives counts how long the llama of a trader stays while nobody else has it.
func traderLlamaLives(t *thought) {
	llamaLives(t)
	x := t.m.Nature.(*TraderLlama)
	if x.tame() || len(t.e.Riders) == 1 && t.player(t.e.Riders[0]) != nil || t.w.s.modernMounts(t.e) && (t.m.Stays || x.Bred) {
		return
	}
	trader := t.w.s.llamaTrader(t.w.room, t.e, t.m)
	if trader == nil && t.w.room.leadOf(t.e) != nil {
		return
	}
	if x.Leaves--; trader != nil {
		t.plan(deed{do: llamaAsksTrader, other: trader.ID})
	} else if x.Leaves <= 0 {
		t.plan(deed{do: traderLlamaGoes})
	}
}

// parting is the Nature of a trader that knows how long it stays.
type parting interface{ leavesIn() int32 }

func llamaAsksTrader(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if o, ok := entityLogic[*Mob](s.roomOf(e).ents.ByID(d.other)); ok {
		if trader, ok := o.Nature.(parting); ok && trader.leavesIn() > 0 {
			m.Nature.(*TraderLlama).Leaves = trader.leavesIn() - 1
		}
	}
	if m.Nature.(*TraderLlama).Leaves <= 0 {
		traderLlamaGoes(s, e, m, d)
	}
}

// traderLlamaGoes takes a llama away, and its lead with it.
func traderLlamaGoes(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.Lead(e, nil)
	s.exitAs(e, entity.Discarded, Despawned)
}

// --- caravans -----------------------------------------------------------------------------------------------------------

// caravan returns the place of a llama behind the one on a lead, which is the first. It is 0 without a lead.
func (r *room) caravan(e *entity.Entity) (n int) {
	for n = 1; n <= caravanMost && e != nil; n++ {
		if len(r.leads) > 0 && r.leads[e.ID] != nil {
			return n
		}
		m, _ := e.Logic.(*Mob)
		if m == nil || m.Dead() {
			return 0
		}
		x, ok := m.Nature.(caravaner)
		if !ok || x.llama().ahead == 0 {
			return 0
		}
		e = r.ents.ByID(x.llama().ahead)
	}
	return 0
}

// llamaLives is steedLives for one that others may follow. It finds out by itself when nobody does any more.
func llamaLives(t *thought) {
	steedLives(t)
	if x := t.m.Nature.(caravaner).llama(); x.behind != 0 && t.w.room.follower(t.e, x) == nil {
		t.plan(deed{do: llamaWaits})
	}
}

func llamaWaits(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if x := m.Nature.(caravaner).llama(); s.roomOf(e).follower(e, x) == nil {
		x.behind = 0
	}
}

// follower returns who walks behind a llama, or nil.
func (r *room) follower(e *entity.Entity, x *Llama) *entity.Entity {
	if o, ok := entityLogic[*Mob](r.ents.ByID(x.behind)); ok && !o.Dead() {
		if y, ok := o.Nature.(caravaner); ok && y.llama().ahead == e.ID {
			return r.ents.ByID(x.behind)
		}
	}
	return nil
}

func (r *room) canFollow(e, o *entity.Entity) bool {
	m, ok := entityLogic[*Mob](o)
	if !ok || o == e || m.Dead() {
		return false
	}
	x, ok := m.Nature.(caravaner)
	n := 0
	if ok && r.follower(o, x.llama()) == nil {
		n = r.caravan(o)
	}
	return n > 0 && n < caravanMost
}

// llamaFollows makes llamas walk one behind the other when the first of them is on a lead.
func llamaFollows(rank int8) goal {
	follows := func(t *thought) bool {
		x := t.m.Nature.(caravaner).llama()
		if x.ahead == 0 {
			return false
		}
		o, _ := t.mob(x.ahead)
		if o != nil && t.w.room.leads[t.e.ID] == nil && len(t.e.Riders) == 0 && between(o.Body.Pos, t.b.Pos) < caravanFar*caravanFar && (x.bidden || t.w.room.caravan(t.e) > 0) {
			return true
		}
		t.plan(deed{do: llamaParts})
		return false
	}
	return goal{name: "llama_follow_caravan", rank: rank, uses: walks, begin: func(t *thought) bool {
		r := t.w.room
		if x := t.m.Nature.(caravaner).llama(); x.ahead != 0 {
			return follows(t)
		}
		if len(r.leads) == 0 || t.m.mind.dice.below(caravanLooks) != 0 || r.leads[t.e.ID] != nil || len(t.e.Riders) > 0 {
			return false
		}
		if o := t.closest(caravanSide, caravanUp, func(o *entity.Entity, _ *Mob) bool { return r.canFollow(t.e, o) }); o != nil {
			t.plan(deed{do: llamaJoins, other: o.ID})
		}
		return false
	}, stay: follows, run: func(t *thought) {
		o := t.w.room.ents.ByID(t.m.Nature.(caravaner).llama().ahead)
		far := math.Sqrt(between(o.Body.Pos, t.b.Pos))
		if far <= caravanNear+float64(t.b.Size.Width) {
			t.halt()
			return
		}
		t.lookAtEntity(o, headTurn)
		t.chase(o, caravanPace*max(far/caravanHurry, 1), 1)
	}, end: halts}
}

func llamaJoins(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r, x := s.roomOf(e), m.Nature.(caravaner).llama()
	if o := r.ents.ByID(d.other); x.ahead == 0 && r.canFollow(e, o) {
		x.ahead = o.ID
		o.Logic.(*Mob).Nature.(caravaner).llama().behind = e.ID
	}
}

func llamaParts(_ *Entities, _ *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(caravaner).llama()
	x.ahead, x.bidden = 0, false
}
