package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	childhood  = 24000 // ticks
	recovery   = 6000  // ticks until an animal can breed again
	inLove     = 600   // ticks
	mealShare  = 10    // of the rest of its childhood that a meal saves
	grassMeal  = 60    // seconds of its childhood that grass saves
	perSecond  = 20
	birthWorth = 7
)

// SetGrowth makes a being younger or older. Below 0 it is a baby.
func (s *Entities) SetGrowth(e *entity.Entity, ticks int32) {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return
	}
	was, size := m.Baby(), e.Body.Size
	if m.Growth = ticks; was == m.Baby() {
		return
	}
	if s.resize(e, m); !was {
		return
	}
	s.spreads(e, m, size)
	s.outgrows(e)
	if m.kind != nil && m.kind.grows != nil {
		m.kind.grows(s, e, m)
	}
}

// outgrows lets a being that has grown up get off a boat that is too small for it. Hoglins stay.
func (s *Entities) outgrows(e *entity.Entity) {
	r := s.roomOf(e)
	if r == nil || e.Vehicle == 0 || s.Types.Info(e.Type).Is("Hoglin") {
		return
	}
	if on := r.ents.ByID(e.Vehicle); on != nil && e.Body.Size.Width > on.Body.Size.Width {
		if _, floats := on.Logic.(*Boat); floats {
			s.Dismount(e)
		}
	}
}

// girth returns how wide a being is that stands, also when it lies dead.
func (s *Entities) girth(e *entity.Entity, m *Mob) float64 {
	size, eyes := s.built(e, s.known.standing, m.Baby())
	if x, ok := m.Nature.(*Slime); ok {
		size.Width *= float32(x.Size)
	}
	size, _ = m.scaled(size, eyes)
	return float64(size.Width)
}

// resize follows a change of the age or size of a being.
func (s *Entities) resize(e *entity.Entity, m *Mob) {
	size, eyes := s.built(e, e.Body.Pose, m.Baby())
	if !s.prone(e, e.Body.Pose) {
		if x, ok := m.Nature.(*Slime); ok {
			size, eyes = entity.Size{Width: size.Width * float32(x.Size), Height: size.Height * float32(x.Size)}, eyes*float32(x.Size)
		}
		size, eyes = m.scaled(size, eyes)
	}
	m.eyes = eyes
	edit(e, func(b *entity.Body) { b.Size = size })
	if slot := s.babies[e.Type]; m.Baby() || int(slot) < len(e.Meta) && e.Meta[slot] != nil {
		e.Set(slot, m.Baby())
	}
	s.hurries(m, s.roomOf(e))
	if r := s.roomOf(e); r != nil && r.ents.ByID(e.ID) == e {
		r.ents.Moved(e)
	}
}

// locked reports whether a being stays as old as it is.
func (s *Entities) locked(e *entity.Entity) bool {
	slot := s.locks[e.Type]
	if slot == entity.NoSlot {
		return false
	}
	on, _ := e.Meta[slot].(bool)
	return on
}

func growsUp(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if m.Growth == -1 {
		s.SetGrowth(e, 0)
	}
}

// ages lets a baby grow by some seconds at once.
func (s *Entities) ages(e *entity.Entity, m *Mob, seconds int32) {
	if s.locked(e) {
		return
	}
	s.SetGrowth(e, min(m.Growth+seconds*perSecond, 0))
}

// Breed makes an animal look for a partner.
func (s *Entities) Breed(e *entity.Entity) bool { return s.court(e, nil) }

// court is Breed by a player with a meal.
func (s *Entities) court(e *entity.Entity, costs *price) bool {
	m, ok := e.Logic.(*Mob)
	if !ok || !alive(e) || m.Dead() || m.kind == nil || !m.kind.breeds && !m.kind.woos || m.Growth != 0 || m.Love > 0 {
		return false
	}
	var p *Player
	if costs != nil {
		p = costs.by
	}
	ticks := int32(inLove)
	if !s.env.Listener.Courting(e, p, &ticks) || !alive(e) || !costs.paid() {
		return false
	}
	m = e.Logic.(*Mob) // which may have been rewritten
	m.Love, m.fed, m.meal = ticks, 0, item.Stack{}
	if costs != nil {
		m.fed, m.meal = p.ID, costs.item
		s.waves(p, costs.slot)
	}
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.hearts})
	return true
}

// givesBirth ends the courtship of two animals.
func givesBirth(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	x, ok := o.Logic.(*Mob)
	if !ok || x.Dead() || m.Growth != 0 || !x.ready() {
		return
	}
	var child *entity.Entity
	points := 1 + s.rand.Int32N(birthWorth)
	feeder := s.roomOf(e).ents.ByID(m.fed)
	if feeder == nil {
		feeder = s.roomOf(e).ents.ByID(x.fed)
	}
	mother, father, lays := e, o, m.kind.lays
	if lays != nil {
		if m.kind.either && s.rand.IntN(2) == 0 {
			mother, father = o, e
		}
		laid := s.env.Listener.Fertilizing(mother, father, feeder, m.meal, &points)
		if m, x = e.Logic.(*Mob), o.Logic.(*Mob); !laid || !alive(e) || !alive(o) {
			m.Love, x.Love = 0, 0
			return
		}
	} else if child = s.child(e, o); child != nil {
		child.Dim = e.Dim
		born := s.env.Listener.Breeding(child, e, o, feeder, m.meal, &points)
		if m, x = e.Logic.(*Mob), o.Logic.(*Mob); !born || !alive(e) || !alive(o) { // which may have been rewritten
			m.Love, x.Love = 0, 0
			return
		}
	}
	m.Growth, x.Growth, m.Love, x.Love = recovery, recovery, 0, 0
	if lays != nil {
		lays(s, mother)
	}
	if child != nil && (!alive(child) || !s.appear(child, s.Level(e), Bred)) || !alive(e) {
		return
	}
	if child == nil { // otherwise Breeding has told and counted it
		s.env.Count.Once(feeder, "minecraft:animals_bred")
		s.env.Feats.Tell(feeder, feat.Feat{Kind: "minecraft:bred_animals", Entity: e, Partner: o})
	}
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.hearts})
	if level := s.Level(e); level != nil && s.rule(level, "minecraft:mob_drops") {
		s.awardWhole(level, e.Body.Pos, points)
	}
}

// inherit gives a child the looks of one of its parents, and sheep a mix of their colors.
func (s *Entities) inherit(child, a, b *entity.Entity) {
	from := a
	if s.rand.IntN(2) == 0 {
		from = b
	}
	for _, name := range heritable {
		if v, ok := from.Extra.Get(name); ok {
			child.Extra.Put(name, v)
		}
	}
	x, ok := child.Logic.(*Mob).Nature.(*Sheep)
	if !ok {
		return
	}
	one, two := a.Logic.(*Mob).Nature.(*Sheep).Color, b.Logic.(*Mob).Nature.(*Sheep).Color
	x.Color = one
	if s.rand.IntN(2) == 0 {
		x.Color = two
	}
	if color, ok := s.mixedDye(one, two); ok {
		x.Color = color
	}
}

// mixes are the pairs of dyes that make a new color.
var mixes = [...][3]string{
	{"RED", "YELLOW", "ORANGE"}, {"BLUE", "WHITE", "LIGHT_BLUE"}, {"BLUE", "GREEN", "CYAN"}, {"BLACK", "WHITE", "GRAY"}, {"GRAY", "WHITE", "LIGHT_GRAY"},
	{"GREEN", "WHITE", "LIME"}, {"RED", "WHITE", "PINK"}, {"PURPLE", "PINK", "MAGENTA"}, {"RED", "BLUE", "PURPLE"},
}

// mixedDye returns the color that two others make together, and false when they do not mix.
func (s *Entities) mixedDye(a, b uint8) (uint8, bool) {
	names := s.data.Enums["DyeColor"]
	if max(int(a), int(b)) >= len(names) {
		return 0, false
	}
	for _, m := range mixes {
		if m[0] == names[a] && m[1] == names[b] || m[0] == names[b] && m[1] == names[a] {
			return uint8(max(slices.Index(names, m[2]), 0)), true
		}
	}
	return 0, false
}

// --- sheep --------------------------------------------------------------------------------------------------------------

// Sheep is what only sheep have. Color is an index into the dye colors.
type Sheep struct {
	Color   uint8
	Sheared bool
}

const (
	woolBits = 15
	shornBit = 16
)

func (x *Sheep) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Color = uint8(number(c, "Color", 0)) & woolBits
	x.Sheared, _ = c.Bool("Sheared")
}

func (x *Sheep) save(_ *Entities, c *nbt.Compound) {
	c.Put("Color", int8(x.Color)).PutBool("Sheared", x.Sheared)
}

func (x *Sheep) rereads(_ *Entities, fresh nature) { *x = *fresh.(*Sheep) }

func (x *Sheep) look() int8 {
	wool := x.Color
	if x.Sheared {
		wool |= shornBit
	}
	return int8(wool)
}

func (x *Sheep) show(s *Entities, e *entity.Entity) { e.Set(s.known.wool, x.look()) }

// bites eats the grass at the feet of a sheep.
func bites(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	r := s.roomOf(e)
	at, left, ok := s.grass(r, e.Body.Pos)
	if !ok {
		return
	}
	s.noise(e, noise.Eat)
	if s.rule(r.Level, "minecraft:mob_griefing") {
		eaten, _ := r.Blocks.Get(at)
		if !s.change(e, at, left) {
			return
		}
		if s.happen(r.Level, at, "PARTICLES_AND_SOUND_DESTROY_BLOCK", int32(eaten)); !s.in(r, e) {
			return
		}
	}
	if x, ok := m.Nature.(*Sheep); ok && (!x.Sheared || s.env.Listener.Regrowing(e)) && s.in(r, e) {
		x.Sheared = false
		x.show(s, e)
	}
	if m.Baby() {
		s.ages(e, m, grassMeal)
	}
}

// change lets a being replace a block, unless somebody objects.
func (s *Entities) change(e *entity.Entity, at geom.BlockPos, to registry.State) bool {
	r := s.roomOf(e)
	was, ok := r.Blocks.Get(at)
	if !ok || !s.env.Listener.Changing(e, at, to) || !s.in(r, e) {
		return false
	}
	if now, _ := r.Blocks.Get(at); now != was {
		return false
	}
	if s.env.Ground != nil {
		return s.env.Ground.Change(r.Level, at, to)
	}
	_, ok = r.Blocks.Set(at, to)
	return ok
}

// Shear takes the wool of a sheep. It returns false when there is none.
func (s *Entities) Shear(e *entity.Entity, by *Shears) bool {
	m, ok := e.Logic.(*Mob)
	if !ok || !alive(e) || s.leaves(e) {
		return false
	}
	if m.kind != nil && m.kind.shears != nil {
		return !m.Dead() && m.kind.shears(s, e, m, by)
	}
	x, ok := m.Nature.(*Sheep)
	if !ok || x.Sheared || m.Baby() || m.Dead() {
		return false
	}
	by.Drops = s.roll(e, "minecraft:shearing/sheep", Occasion{Tool: by.Tool})
	if !s.env.Listener.Shearing(e, by) || !alive(e) {
		return false
	}
	m = e.Logic.(*Mob) // which may have been rewritten
	if x = m.Nature.(*Sheep); x.Sheared || m.Dead() {
		return false
	}
	s.clipped(e, by, woolShorn)
	s.noise(e, noise.Shear)
	x.Sheared = true
	x.show(s, e)
	up := e.Body.Pos
	up.Y++
	for _, st := range by.Drops {
		spread := func() float64 { return (s.rand.Float64() - s.rand.Float64()) * 0.1 }
		s.shed(e, s.Level(e), up, geom.Vec3{X: spread(), Y: s.rand.Float64() * 0.05, Z: spread()}, st)
	}
	return true
}

const woolShorn = key.Key("minecraft:entity.sheep.shear")

// clipped is the sound of shears. That of a player follows the being, and that of a dispenser belongs to the blocks, and is heard
// for silent mobs, too. With the shears of a player that is known of sheep only.
func (s *Entities) clipped(e *entity.Entity, by *Shears, name key.Key) {
	quiet, _ := e.Meta[s.known.silent].(bool)
	switch {
	case by.By == nil && by.Tool.Count > 0:
		s.sound(s.Level(e), e.Body.Pos, name, sourceBlocks, 1, 1)
	case by.By == nil:
		s.play(e, name, 1, 1, true)
	case !quiet || name == woolShorn:
		s.env.Audience.Near(s.Level(e), e.Body.Pos, soundReach, nil, &out.Sound{
			ID: s.data.ID(sounds, name), Name: name, Range: -1, Source: sourcePlayers, Entity: int32(e.ID), Volume: 1, Pitch: 1, Seed: s.rand.Int64(),
		})
	}
}

// woolDyes are what colours sheep since 26.4.
const woolDyes key.Key = "minecraft:sheep_wool_dyes"

// dyeWool gives a sheep another color. costs is nil when no player pays for it.
func (s *Entities) dyeWool(e *entity.Entity, costs *price, color uint8) bool {
	m, ok := e.Logic.(*Mob)
	if !ok || !alive(e) || m.Dead() {
		return false
	}
	var p *Player
	if costs != nil {
		p = costs.by
	}
	x, ok := m.Nature.(*Sheep)
	if !ok || p != nil && x.Sheared || x.Color == color&woolBits || !s.env.Listener.Dyeing(e, p, &color) || !alive(e) || LivingOf(e).Dead() || !costs.paid() {
		return false
	}
	x = e.Logic.(*Mob).Nature.(*Sheep) // which may have been rewritten
	x.Color = color & woolBits
	x.show(s, e)
	return true
}

// --- chickens -----------------------------------------------------------------------------------------------------------

// Chicken is what only chickens have.
type Chicken struct {
	Egg    int32 // ticks until the next one
	Ridden bool  // came with a rider and vanishes like a monster
}

const (
	layEvery  = 6000
	flutter   = 0.6 // share of the speed of a fall that is left
	eggsTable = "minecraft:gameplay/chicken_lay"
)

func (x *Chicken) load(s *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Egg = number(c, "EggLayTime", layEvery+s.rand.Int32N(layEvery))
	x.Ridden, _ = c.Bool("IsChickenJockey")
}

func (x *Chicken) save(_ *Entities, c *nbt.Compound) {
	c.Put("EggLayTime", x.Egg).PutBool("IsChickenJockey", x.Ridden)
}

func (x *Chicken) rereads(_ *Entities, fresh nature) { *x = *fresh.(*Chicken) }

func (*Chicken) show(*Entities, *entity.Entity) {}

func broods(t *thought) {
	x := t.m.Nature.(*Chicken)
	if t.m.Baby() || x.Ridden {
		return
	}
	if x.Egg--; x.Egg <= 0 {
		x.Egg = layEvery + t.m.mind.dice.below(layEvery)
		t.plan(deed{do: lays})
	}
}

func lays(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.play(e, "minecraft:entity.chicken.egg", 1, s.voice(), true)
	for _, st := range s.roll(e, eggsTable, Occasion{}) {
		s.shed(e, s.Level(e), e.Body.Pos, s.hopping(), st)
	}
}

// --- what players do with animals ---------------------------------------------------------------------------------------

// Touch is a click of a player on an entity.
type Touch struct {
	Off     bool // with the off hand
	Sneaks  bool
	Precise bool
	At      geom.Vec3 // relative to the feet of the entity
}

// Interact lets a player use what it holds on an entity. It returns whether the hand moves.
func (s *Entities) Interact(p *Player, e *entity.Entity, t Touch) bool {
	r := s.roomOf(p.Entity)
	if !alive(p.Entity) || !alive(e) || e == p.Entity || p.Dead() || s.quits(p) || s.leaves(e) || s.roomOf(e) != r || !s.Reaches(p, e) {
		return false
	}
	if p.Mode == Spectator {
		s.peep(p, e, t)
		return false
	}
	if s.cools(p, p.Inventory.Get(p.slot(t.Off))) && s.has("minecraft:frostbite") {
		return false
	}
	s.noteClick(p, e, "interaction")
	if !s.env.Listener.Touching(p, e, t) || !s.in(r, e) || !s.in(r, p.Entity) || !s.interact(p, e, t) {
		return false
	}
	if _, ok := e.Logic.(*Mob); ok && s.feeling != nil && s.feeling.Listens(r.Level) {
		s.feeling.Noise(r.Level, noise.Interact, e.Body.Pos, p.Entity, 0)
	}
	return true
}

func (s *Entities) interact(p *Player, e *entity.Entity, t Touch) bool {
	switch x := e.Logic.(type) {
	case *Hanging:
		return s.useFrame(p, e, x, t.Off)
	case *Knot:
		return s.useKnot(p, e, t)
	case *Cushion:
		return s.sitDown(p, e, t)
	case *Stand:
		if !x.Dead() && s.useStand(p, e, x, t) {
			return true
		}
	}
	m, ok := e.Logic.(*Mob)
	if ok && !m.Dead() && m.kind != nil && m.kind.clings {
		m.Stays = true
	}
	if l := LivingOf(e); (l == nil || !l.Dead()) && s.useLead(p, e, t) {
		return true
	}
	if !ok {
		slot := p.slot(t.Off)
		if st := p.Inventory.Get(slot); LivingOf(e) != nil && !isPlayer(e) && s.isItem(st, "minecraft:name_tag") {
			return !LivingOf(e).Dead() && s.christen(e, &price{p, slot, st})
		}
		return s.board(p, e, t)
	}
	if m.Dead() {
		return false
	}
	slot := p.slot(t.Off)
	st := p.Inventory.Get(slot)
	if !s.isItem(st, "minecraft:name_tag") {
		if done, swings := s.useOn(&click{p, e, m, slot, st, t}); done {
			return swings
		}
	}
	costs := &price{p, slot, st}
	switch {
	case st.Count <= 0:
	case s.isItem(st, "minecraft:name_tag"):
		return s.christen(e, costs)
	case s.scoopUp(p, e, m, t.Off, slot, st):
		return true
	case m.kind != nil && m.kind.eats(st):
		return s.feed(e, m, costs)
	case s.harness(p, e, m, slot, st):
		return true
	case s.isItem(st, "minecraft:shears") && !t.Sneaks && s.unharness(p, e, m, slot, st):
		return true
	case s.isItem(st, "minecraft:shears") && s.Shear(e, &Shears{By: p, Off: t.Off, Tool: st}):
		if s.Types.Info(e.Type).Is("Sheep") {
			s.waves(p, slot)
		}
		s.blunt(p, slot, st, 1)
		return true
	case s.data.Items[st.Item].Dye != registry.None && (!s.data.Knows(itemTypes, woolDyes) || s.data.Tagged(itemTypes, woolDyes, st.Item)):
		if s.dyeWool(e, costs, uint8(s.data.Items[st.Item].Dye)) {
			return true
		}
	case s.isItem(st, "minecraft:bucket") && s.Types.Info(e.Type).Is("AbstractCow") && !m.Baby():
		full, ok := s.milks(p, e, slot, t.Off, st)
		if !ok {
			return false
		}
		s.playExcept(e, "minecraft:entity.cow.milk", 1, 1, p.Entity) // whose client plays it by itself
		return s.swap(p, slot, full)
	case s.isItem(st, "minecraft:bowl") && s.Types.Info(e.Type).Is("MushroomCow") && !m.Baby():
		if stew := s.brew(e); stew.Count > 0 {
			return s.milk(p, e, slot, stew, "minecraft:entity.mooshroom.suspicious_milk")
		}
		return s.milk(p, e, slot, s.one("minecraft:mushroom_stew"), "minecraft:entity.mooshroom.milk")
	case s.data.Tagged(itemTypes, "minecraft:creeper_igniters", st.Item):
		if x, ok := m.Nature.(*Creeper); ok {
			r := s.roomOf(e)
			lights := s.env.Listener.Kindling(e)
			if !s.still(r, e, m) || p.gone() || p.Inventory.Get(slot) != st {
				return false
			}
			if lights {
				x.Lit, x.igniter = true, p.UUID
				x.show(s, e)
			}
			s.playExcept(e, "minecraft:item.flintandsteel.use", 1, s.rand.Float32()*0.4+0.8, p.Entity) // whose client plays it by itself
			if s.carries(st, "minecraft:max_damage") {
				s.blunt(p, slot, st, 1)
			} else {
				p.use(slot, st)
			}
			return true
		}
	case s.data.Hatches(st.Item) == e.Type && s.youngAge(e) != 0:
		if !s.hatchBeside(e, costs) {
			return false
		}
		s.waves(p, slot)
		return true
	}
	return s.interactWith(p, e, m, t)
}

func (s *Entities) feed(e *entity.Entity, m *Mob, costs *price) bool {
	switch {
	case m.Growth == 0 && s.court(e, costs):
	case m.Baby() && !s.locked(e) && costs.paid():
		s.ages(e, m, -m.Growth/perSecond/mealShare)
		if m.thriving == 0 {
			m.thriving = thrives
		}
	default:
		return false
	}
	s.munches(e, m)
	return true
}

const (
	thrives    = 40  // ticks in which a baby shows that a meal did it good
	thrivesGap = 4   // ticks between two particles
	thrivesOn  = 777 // first protocol in which clients leave that to the server
)

// thrives shows how well a meal has done a baby.
func (t *thought) thrives() {
	if m := t.m; m.thriving > 0 {
		if m.thriving%thrivesGap == 0 && t.w.s.data.Version.Protocol >= thrivesOn {
			t.plan(deed{do: looksWell})
		}
		m.thriving--
	}
	if m := t.m; m.dusted > 0 {
		if m.dusted%dandelionGap == 0 {
			t.plan(deed{do: dandelionDusts})
		}
		m.dusted--
	}
}

func looksWell(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.sparkles(e, "minecraft:happy_villager")
}

// sparkles shows a particle somewhere around a being.
func (s *Entities) sparkles(e *entity.Entity, particle key.Key) {
	b := &e.Body
	wide, high := float64(b.Size.Width), float64(b.Size.Height)
	at := geom.Vec3{X: b.Pos.X + wide*(2*s.rand.Float64()-1), Y: b.Pos.Y + 0.5 + high*s.rand.Float64(), Z: b.Pos.Z + wide*(2*s.rand.Float64()-1)}
	s.env.Audience.Near(s.Level(e), at, particleReach, nil, &out.Particles{Type: s.data.ID(particleTypes, particle), At: at, Count: 1})
}

// milks returns what a player gets for its empty bucket, unless somebody objects.
func (s *Entities) milks(p *Player, e *entity.Entity, slot int, off bool, bucket item.Stack) (full item.Stack, ok bool) {
	r := s.roomOf(e)
	if full = s.one("minecraft:milk_bucket"); full.Count <= 0 || !s.env.Listener.Milking(p, e, bucket, &full, off) {
		return full, false
	}
	return full, s.in(r, e) && s.in(r, p.Entity) && !p.Dead() && p.Inventory.Get(slot) == bucket
}

func (s *Entities) milk(p *Player, e *entity.Entity, slot int, full item.Stack, sound key.Key) bool {
	if full.Count <= 0 {
		return false
	}
	s.play(e, sound, 1, 1, true)
	if p.Abilities.Instabuild {
		p.Inventory.Give(full, p.Held) // each time, unlike buckets
		return true
	}
	return s.swap(p, slot, full)
}

// brew takes the suspicious stew out of a mooshroom that has eaten a flower. It returns nothing for any other.
func (s *Entities) brew(e *entity.Entity) item.Stack {
	effects, _ := e.Extra.List(savedStew)
	if effects.Len() == 0 {
		return item.Stack{}
	}
	e.Extra.Delete(savedStew)
	stew, err := s.env.Items.Decode(nbt.NewCompound().Put("id", "minecraft:suspicious_stew").Put("count", int32(1)).
		Put("components", nbt.NewCompound().Put("minecraft:suspicious_stew_effects", effects)))
	if err != nil {
		return item.Stack{}
	}
	return stew
}

const savedStew = "stew_effects"

// swap uses up one item of a slot and gives the player another one for it.
func (s *Entities) swap(p *Player, slot int, made item.Stack) bool {
	st := p.Inventory.Get(slot)
	if p.Abilities.Instabuild {
		p.lacks(made)
		return true
	}
	if st.Count--; st.Count <= 0 {
		p.Inventory.Set(slot, made)
		return true
	}
	p.Inventory.Set(slot, st)
	if left := p.Inventory.Give(made, p.Held); left.Count > 0 {
		s.Throw(p, left)
	}
	return true
}

// lacks gives a player in creative something that is not in the inventory yet. What finds no room is gone.
func (p *Player) lacks(made item.Stack) {
	for i := range allSlots {
		if item.Same(p.Inventory.Get(i), made) {
			return
		}
	}
	p.Inventory.Give(made, p.Held)
}

// interactWith is what a click on a being does when the item in the hand does nothing.
func (s *Entities) interactWith(p *Player, e *entity.Entity, m *Mob, t Touch) bool {
	if x := shopOf(m); x != nil && !t.Off {
		if x.slumber.asleep {
			leavesBed(s, e, m, nil)
			return true
		}
		if !s.trade(p, e, m, x) {
			return false
		}
		if _, ok := m.Nature.(*Trader); ok && x.customer == p.ID && s.has("minecraft:cushion") { // up to 26.2 no arm moves
			s.waves(p, p.slot(false))
		}
		return true
	}
	if m.Gear[Saddle].Count > 0 && s.rodFor(e) != "" && len(e.Riders) == 0 && !t.Sneaks {
		return s.Mount(p.Entity, e)
	}
	return false
}

// christen gives a being the name on a name tag.
func (s *Entities) christen(e *entity.Entity, costs *price) bool {
	name, plain := s.component(costs.item, "minecraft:custom_name")
	if plain || name == nil {
		return false
	}
	x := Naming{Of: e, Name: &text.Text{Value: name}, Stays: true}
	if !s.env.Listener.Naming(costs.by, &x) || !alive(x.Of) || !costs.paid() {
		return false
	}
	x.Of.Replace(s.known.customName, x.Name)
	if m, ok := x.Of.Logic.(*Mob); ok && x.Stays {
		m.Stays = true
	}
	return true
}

// youngAge returns the age of a baby out of a spawn egg on one of its kind, or 0 for kinds that have none.
func (s *Entities) youngAge(e *entity.Entity) int32 {
	info := &s.data.Entities[e.Type]
	switch {
	case info.Is("Zombie"), info.Is("Piglin"), info.Is("Zoglin"):
		return forever
	case !info.Is("AgeableMob"), info.Class == "Parrot", info.Class == "Frog", info.Class == "CamelHusk", info.Class == "WanderingTrader", info.Class == "ZombieHorse" && !s.modernMounts(e):
		return 0
	}
	return -childhood
}

// hatchBeside makes a baby of the same kind out of a spawn egg.
func (s *Entities) hatchBeside(e *entity.Entity, costs *price) bool {
	child := s.newMob(e.Type, e.Body.Pos)
	l := s.Level(e)
	s.finish(child, l, Hatched)
	for _, name := range heritable {
		if v, ok := e.Extra.Get(name); ok {
			child.Extra.Put(name, v)
		}
	}
	s.SetGrowth(child, s.youngAge(e))
	s.bears(child, e, e)
	s.present(child, child.Logic.(*Mob))
	return s.bring(costs, child, l, Hatched)
}
