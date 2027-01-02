package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// hooks are what only some species do in a way of their own. Each may be nil or zero.
type hooks struct {
	// On a worker.
	spawns func(w *worker, d dice, at geom.BlockPos) bool // in place of the rule of its class
	moves  func(t *thought, g gait) bool                  // in place of stride; the drift is in t.drift
	legs   func(t *thought, speed float64) float64        // the speed that is left to one that wades while it is on land
	airs   func(t *thought) bool                          // true when it has breathed in its own way
	falls  func(t *thought)                               // after a fall
	moved  func(t *thought)                               // after each move, also of a dead body
	spares func(t *thought, o *entity.Entity) bool        // whom it never hunts
	picks  func(t *thought)                               // whom it hunts, in every tick before its goals
	stays  func(m *Mob) bool
	keeps  func(m *Mob, at geom.Vec3) bool // whether it is at home at a place, it goes nowhere else by itself
	tolls  func(m *Mob) *path.Costs        // in place of costs, for those that take other ways at times

	// On the tick goroutine.
	born    func(s *Entities, e *entity.Entity, m *Mob, b *birth)
	lands   func(s *Entities, e *entity.Entity, m *Mob) // what has to wait until a new one is in a level
	uses    func(s *Entities, c *click) (done, swings bool)
	shears  func(s *Entities, e *entity.Entity, m *Mob, by *Shears) bool // asks Listener.Shearing itself
	begets  func(s *Entities, a, b *entity.Entity) registry.ID           // type of their child, None for no child
	lays    func(s *Entities, mother *entity.Entity)                     // instead of a child
	grows   func(s *Entities, e *entity.Entity, m *Mob)                  // when a child has grown up
	either  bool                                                         // both can be the mother
	bears   func(s *Entities, child, a, b *entity.Entity)
	ducks   func(s *Entities, e *entity.Entity, m *Mob, src *Source) bool // true: it is gone before the hit, also before one that comes too soon to hurt
	wards   func(s *Entities, e *entity.Entity, m *Mob, h *Hit) bool      // true: the hit does nothing
	armors  func(m *Mob, h *Hit)                                          // takes a share of what listeners have left
	wounded func(s *Entities, e *entity.Entity, m *Mob, h *Hit)
	resists func(s *Entities, e *entity.Entity, src *Source) float32                             // the share of a hit that it lets through
	recoils func(s *Entities, e *entity.Entity, m *Mob, h *Hit)                                  // when a hit is over, also one that comes too soon after another to hurt
	dodges  func(s *Entities, e *entity.Entity, m *Mob, shot *entity.Entity, x *Projectile) bool // true: it is not hit, and the shot flies on
	blow    func(s *Entities, e *entity.Entity, m *Mob, victim *entity.Entity) float32           // damage of a hit
	aids    func(s *Entities, e, o, by *entity.Entity) bool                                      // whether o comes when e calls for help against by

	darts func(s *Entities, m *Mob, arrow item.Stack) (item.Stack, int32) // what it makes of an arrow for its bow, and how long that burns
	pays  func(s *Entities, m *Mob) int32                                 // experience, also of babies; nil or usually: as others of its age

	wears func(m *Mob, slot uint8) bool  // what may be put on it of things that are for its kind
	robed robes                          // when a dispenser does that
	mild  func(m *Mob) bool              // others do not run from it now
	pairs func(a, b *entity.Entity) bool // who can have children, nil: those of one type
	scale func(m *Mob) float32
	sound func(m *Mob, sound string) (name key.Key, volume, pitch float32) // "" is silence
	balks func(s *Entities, e *entity.Entity, m *Mob) bool                 // takes no lead now
	cries func(s *Entities, e *entity.Entity, m *Mob)                      // when a hit makes it cry

	strokes func(m *Mob) key.Key // its sound while it swims, nil for none

	roams  medium
	cruise float64   // blocks per tick at a pace of 1, for each point of its speed, of those that roam freely
	turns  float32   // degrees that its body turns in a tick, 0 for as many as it likes
	wings  *wings    // nil for those that glide at the same speed from the start
	cube   *cube     // nil for all but cubes that are no slimes
	drifts bool      // currents carry it although it roams freely
	strict bool      // in the water it keeps to the places of its way, and swims in its moves hook
	nudges bool      // it swims up to the very one who holds food
	halts  bool      // it comes no closer to its victim than it has to
	lifts  bool      // its ways in the water end above the ground
	tamely bool      // strict only while it is after somebody in the water, else it walks there like on land
	slack  bool      // it gets to these places also from a little farther away, and goes up or down before it goes to a side
	airy   bool      // its ways in the water may end right above it
	tires  bool      // before 26.4 it gives a way up after a while
	flings bool      // its hit throws others in a way of its own
	choosy bool      // picks things up in its own way, or not at all
	alert  bool      // reconsiders its goals in every tick
	ghasts bool      // hunts ghasts, too
	rush   float64   // the pace of one with a spear who rides on it, 0 for 1
	hurry  float64   // how much faster its babies are, as a share
	soft   float32   // damage of a fall that it does not feel
	nods   float32   // degrees per tick by which its head gets level again, of those that look straight up and down
	eases  bool      // lifts its head by so many degrees per tick when plugins want it to, and not only so far
	rides  *riding   // nil: nobody rides it by hand
	dreads key.Key   // tag of the damage it runs from, "" for the usual one
	wares  []key.Key // sets of offers of one that trades without a job
	reload [2]int32  // ticks between two shots with a bow, and in hard worlds
	light  bool      // walks on powder snow
	skims  bool      // walks on lava
	sleek  bool      // water hardly slows it down
	shade  uint8     // slot of the gear that keeps the sun off, 0 for the head
	flock  int32     // most of them that appear at once, 0 for the usual
	school int32     // most of them that swim together
	gentle bool      // appears in peaceful worlds, too
	roves  bool      // strolls however far away all players are
	wilful bool      // goes its own way under mobs
	lurks  bool      // never appears by itself
	loner  bool      // takes no seat in boats and carts
	shuns  bool      // takes no seat in carts
	eludes bool      // nobody pushes it, and it pushes nobody
	alike  bool      // all of them see equally far and are right-handed
	ghosts bool      // pushes nobody, but other mobs push it and themselves apart
	keen   bool      // sees invisible players like others
	clings bool      // never vanishes once a player has touched it
	fussy  bool      // a mount that eats no grass by itself
	stiff  bool      // a mount that neither rears nor shows that it eats
	exempt bool      // fills no limit while stays holds, unlike most
	mute   bool      // makes no sound when it is fed
	even   bool      // eats at a steady pitch
	stunts bool      // its young ones stay as old as they are
	shrill bool      // small ones eat at a higher pitch
	smacks bool      // its meal is heard twice, and goes along with it
	fooled key.Key   // a head whose wearers it notices only from half as far
	likes  key.Key   // tag of the weapons that it picks up in place of all others
	helped []key.Key // others that come, too, when it calls its own kind for help
}

// birth is what a new being may depend on.
type birth struct {
	level *tick.Level
	biome registry.ID
	hard  float32 // from 0 to 1
	why   Reason
	lot   float64 // from 0 to 1, the same for all that appear together, or alone
}

const alone = -1

// click is a player who uses its hand on a being.
type click struct {
	p    *Player
	e    *entity.Entity
	m    *Mob
	slot int
	st   item.Stack
	Touch
}

// still reports whether a being is what it was before somebody was asked.
func (s *Entities) still(r *room, e *entity.Entity, m *Mob) bool {
	return s.in(r, e) && e.Logic == m && !m.Dead()
}

func (t *thought) moves(g gait, d *drift) bool {
	k := t.m.kind
	// float ends at the surface, so a hop onto the shore is for stride.
	if k.moves == nil && (!t.free() || k.roams == wades && t.b.Vel.Y == hopOut) {
		return t.stride(g, d)
	}
	t.drift = *d // d itself has to stay off the heap
	var ok bool
	if k.wings != nil && k.moves == nil {
		return t.soar(g)
	}
	if k.moves != nil {
		ok = k.moves(t, g)
	} else {
		ok = t.float(g)
	}
	*d = t.drift
	return ok
}

func (t *thought) spares(o *entity.Entity) bool {
	f := t.m.kind.spares
	return f != nil && f(t, o)
}

// reload returns the ticks between two shots with a bow.
func (t *thought) reload() int32 {
	usual, top := t.m.kind.reload[0], t.m.kind.reload[1]
	if usual == 0 {
		usual, top = bowPause, bowPauseTop
	}
	if t.w.room.difficulty == hard {
		return top
	}
	return usual
}

func (m *Mob) scaled(size entity.Size, eyes float32) (entity.Size, float32) {
	if m.kind == nil || m.kind.scale == nil {
		return size, eyes
	}
	f := m.kind.scale(m)
	return entity.Size{Width: size.Width * f, Height: size.Height * f}, eyes * f
}

// couple reports whether two beings can have children.
func couple(m *Mob, e, o *entity.Entity) bool {
	if m.kind.pairs != nil {
		return m.kind.pairs(e, o)
	}
	return o.Type == e.Type
}

func (s *Entities) born(e *entity.Entity, m *Mob, b *birth) {
	if m.kind != nil && m.kind.born != nil {
		m.kind.born(s, e, m, b)
	}
}

func (s *Entities) useOn(c *click) (done, swings bool) {
	if s.staysYoung(c) {
		return true, true
	}
	if c.m.kind == nil || c.m.kind.uses == nil {
		return false, false
	}
	return c.m.kind.uses(s, c)
}

// child returns what two beings bring into the world, or nil.
func (s *Entities) child(a, b *entity.Entity) *entity.Entity {
	k, kind := a.Logic.(*Mob).kind, a.Type
	if k.begets != nil {
		if kind = k.begets(s, a, b); kind == registry.None {
			return nil
		}
	}
	child := s.newMob(kind, a.Body.Pos)
	s.SetGrowth(child, -childhood)
	s.inherit(child, a, b)
	s.bears(child, a, b)
	s.present(child, child.Logic.(*Mob))
	return child
}

func (s *Entities) ducks(e *entity.Entity, src *Source) bool {
	m, ok := e.Logic.(*Mob)
	return ok && m.kind != nil && m.kind.ducks != nil && m.kind.ducks(s, e, m, src)
}

func (s *Entities) wards(e *entity.Entity, h *Hit) bool {
	m, ok := e.Logic.(*Mob)
	if !ok || m.kind == nil {
		return false
	}
	if m.kind.soft > 0 && s.hurtOf(h.Type).fall {
		if h.Amount -= m.kind.soft; h.Amount <= 0 {
			return true
		}
	}
	return m.kind.wards != nil && m.kind.wards(s, e, m, h)
}

func armored(e *entity.Entity, h *Hit) {
	if m, ok := e.Logic.(*Mob); ok && m.kind != nil && m.kind.armors != nil {
		m.kind.armors(m, h)
	}
}

func (s *Entities) wounded(e *entity.Entity, h *Hit) {
	if m, ok := e.Logic.(*Mob); ok && m.kind != nil && m.kind.wounded != nil {
		m.kind.wounded(s, e, m, h)
	}
}

// shrugs is called for a hit that comes too soon after another one to hurt.
func (s *Entities) shrugs(e *entity.Entity, l *Living, h *Hit) {
	if h.vain = true; l.Shrugs != nil {
		l.Shrugs(h)
	}
	s.recoils(e, h)
}

func (s *Entities) recoils(e *entity.Entity, h *Hit) {
	if m, ok := e.Logic.(*Mob); ok && m.kind != nil && m.kind.recoils != nil && alive(e) && !m.Dead() {
		m.kind.recoils(s, e, m, h)
	}
}

// hitsFor returns the damage of a blow of a being.
func (s *Entities) hitsFor(e *entity.Entity, m *Mob, victim *entity.Entity) float32 {
	if m.kind != nil && m.kind.blow != nil {
		return m.kind.blow(s, e, m, victim)
	}
	return float32(m.Value(s.known.attackDamage))
}

const usually = -1 // what pays returns to leave it to its kind

const (
	usualDread key.Key = "minecraft:panic_causes"
	everyDread key.Key = "*" // no tag: any damage
)

// dreaded reports whether a type of damage makes a being run.
func (s *Entities) dreaded(e *entity.Entity, harm registry.ID) bool {
	tag := usualDread
	if m, ok := e.Logic.(*Mob); ok && m.kind != nil && m.kind.dreads != "" {
		tag = m.kind.dreads
	}
	return tag == everyDread || s.data.Tagged(damageTypes, tag, harm)
}

// voiced makes a sound that only a species has. It returns false when there is none.
func (s *Entities) voiced(e *entity.Entity, m *Mob, sound string, pitch float32) bool {
	if m.kind.sound == nil {
		return false
	}
	if name, volume, lift := m.kind.sound(m, sound); name != "" {
		s.play(e, name, volume, pitch*lift, true)
	}
	return true
}

// poses is setPose for a being whose size depends on more than that. One that is in no level yet asks nobody.
func (s *Entities) poses(e *entity.Entity, m *Mob, pose uint8) {
	if e.Body.Pose == pose {
		return
	}
	if r := s.roomOf(e); r != nil && r.ents.ByID(e.ID) == e {
		s.setPose(e, pose)
	} else {
		edit(e, func(b *entity.Body) { b.Pose = pose })
		e.Set(s.known.pose, pose)
	}
	s.resize(e, m)
}

// mark sets a metadata field that not every version has.
func (s *Entities) mark(e *entity.Entity, class, field string, v any) {
	e.Set(s.Types.Of(e.Type, class, field), v)
}

// hint is mark for a field that clients know without being told while it is as usual.
func (s *Entities) hint(e *entity.Entity, class, field string, v, usual any) {
	if slot := s.Types.Of(e.Type, class, field); int(slot) < len(e.Meta) && (v != usual || e.Meta[slot] != nil) {
		e.Set(slot, v)
	}
}

// emit shows an event of the game that not every version has.
func (s *Entities) emit(e *entity.Entity, name string) {
	if code, ok := s.data.EntityEvents[name]; ok {
		s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: code})
	}
}

// apart reports whether a being and others go through each other.
func (m *Mob) apart() bool {
	return m.Aloof && len(m.excepted) == 0 || m.kind != nil && m.kind.eludes
}

// keeper is the Nature of a being that holds something besides its gear and its bag.
type keeper interface {
	contents(s *Entities, e *entity.Entity) []item.Stack
	empty()
}

// holdings returns what a being that dies or changes holds besides its gear. It keeps it until it unpacks.
func (s *Entities) holdings(e *entity.Entity, m *Mob) (list []item.Stack) {
	if x, ok := m.Nature.(keeper); ok {
		list = x.contents(s, e)
	}
	s.emptyBag(e, func(v Hold, slot int) { list = append(list, v.Get(slot)) })
	if s.chested(e) {
		list = append(list, s.one(mountChest))
	}
	return list
}

// unpacks takes from a being what has just been dropped.
func (s *Entities) unpacks(e *entity.Entity) {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return
	}
	if x, ok := m.Nature.(keeper); ok {
		x.empty()
	}
	s.emptyBag(e, func(v Hold, slot int) { v.Set(slot, item.Stack{}) })
	if s.chested(e) {
		e.Extra.Delete(savedChested)
		m.losesBag(e)
	}
}

// opened returns the bag of the one who thinks. It is nil until somebody has looked into it, which then happens at the end of the tick.
func (t *thought) opened() Hold {
	if t.m.bag == nil && t.w.s.env.Stores != nil {
		if n, _, _ := t.w.s.bagOf(t.e); n > 0 {
			t.plan(deed{do: opensBag})
		}
	}
	return t.m.bag
}

func opensBag(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.Bag(e) }

// shop is the part of a being that trades.
func (x *Villager) shop() *Villager { return x }

func shopOf(m *Mob) *Villager {
	if x, ok := m.Nature.(interface{ shop() *Villager }); ok {
		return x.shop()
	}
	return nil
}

func (m *Mob) wears(slot uint8) bool {
	return m.kind == nil || m.kind.wears == nil || m.kind.wears(m, slot)
}

// puts reports whether a player can put gear on a mob by hand. Those that must be tame for that have been asked before.
func (m *Mob) puts(slot uint8) bool {
	if m.Baby() {
		return slot == Saddle && m.kind != nil && m.kind.rides != nil && m.kind.rides.early
	}
	return isSteed(m) || m.wears(slot)
}

func (s *Entities) flock(kind registry.ID) int {
	if k := s.kinds[kind]; k != nil && k.flock > 0 {
		return int(k.flock)
	}
	return mostInGroup
}

// gentle reports whether any monster appears in peaceful worlds.
func (s *Entities) gentle() bool {
	return slices.ContainsFunc(s.kinds, func(k *species) bool { return k != nil && k.gentle })
}

func (s *Entities) bears(child, a, b *entity.Entity) {
	if k := a.Logic.(*Mob).kind; k != nil && k.bears != nil {
		k.bears(s, child, a, b)
	}
}

// harmless reports whether others need not run from a being that they fear.
func (m *Mob) harmless() bool { return m.kind != nil && m.kind.mild != nil && m.kind.mild(m) }

// walksOn returns what soft things carry a being because of its species.
func walksOn(e *entity.Entity) (snow, lava bool) {
	if m, ok := e.Logic.(*Mob); ok && m.kind != nil {
		return m.kind.light, m.kind.skims
	}
	return false, false
}

// munches is the sound of a being that is fed. Most of them make none.
func (s *Entities) munches(e *entity.Entity, m *Mob) {
	if m.kind.sound == nil || m.kind.mute {
		return
	}
	name, volume, pitch := m.kind.sound(m, "eat")
	if s.data.ID(sounds, name) == registry.None {
		return
	}
	if m.kind.shrill && m.Baby() {
		pitch += 0.5
	}
	if m.kind.smacks {
		for range 2 {
			s.farmTells(e, name, volume, pitch+s.voice()-1)
		}
		return
	}
	if !m.kind.even {
		pitch += s.voice() - 1
	}
	s.play(e, name, volume, pitch, true)
}

// litter makes a share of the beings that appear babies.
func (s *Entities) litter(e *entity.Entity, share float64) {
	if s.rand.Float64() < share {
		s.SetGrowth(e, -childhood)
	}
}

func (s *Entities) dodges(e, shot *entity.Entity, x *Projectile) bool {
	m, ok := e.Logic.(*Mob)
	return ok && m.kind != nil && m.kind.dodges != nil && m.kind.dodges(s, e, m, shot, x)
}

// hurries makes babies faster, small zombies as much as the owner of the level wants. r is nil for a being in no level.
func (s *Entities) hurries(m *Mob, r *room) {
	if m.kind == nil || m.kind.hurry == 0 {
		return
	}
	m.Unmodify(s.known.speed, babyKey)
	if m.Baby() {
		by := m.kind.hurry
		if by == babySpeed && r != nil {
			by = r.set.BabySpeed
		}
		m.Modify(s.known.speed, out.Modifier{Key: babyKey, Amount: by, Op: addBase}, true)
	}
}
