package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// charms are the enchantments that do something by themselves on what a being wears, such as Frost Walker and Soul Speed.
type charms struct {
	moves, ticks uint8         // slots with some that work where the being is, or in every tick
	fresh        uint8         // slots with something that has not been asked yet
	at           geom.BlockPos // where it was last, when known is set
	known        bool
	landed       bool
	works        [gearSlots][]loot.Active

	habits []*loot.Habits // of its own, which count for its body
	block  registry.ID    // in its body, that they are for
	settle bool           // they have not been asked yet
	kept   [][]loot.Active
}

// charm follows a change of what a being wears in a slot.
func (s *Entities) charm(l *Living, slot uint8, st item.Stack) {
	moves, ticks := false, false
	if st.Patch != nil {
		moves, ticks = s.env.Spells.Lives(gearNames[slot], st)
	}
	if l.charms == nil {
		if !moves && !ticks {
			return
		}
		l.charms = &charms{}
	}
	c, bit := l.charms, uint8(1)<<slot
	if (moves || ticks) && c.moves|c.ticks == 0 && len(c.habits) == 0 { // nobody has looked where the being is since it wore such a thing last
		c.known, c.landed = false, false
	}
	c.moves, c.ticks, c.fresh, c.works[slot] = c.moves&^bit, c.ticks&^bit, c.fresh&^bit, nil
	if slot == BodyArmor {
		clear(c.kept)
	}
	if moves {
		c.moves |= bit
		c.fresh |= bit
	}
	if ticks {
		c.ticks |= bit
	}
}

// dwell gives a being the habits of a block instead of those that it had.
func (l *Living) dwell(block registry.ID, habits []*loot.Habits) {
	if len(habits) == 0 && (l.charms == nil || len(l.charms.habits) == 0) {
		return
	}
	if l.charms == nil {
		l.charms = &charms{}
	}
	c := l.charms
	c.habits, c.block, c.settle, c.kept = habits, block, len(habits) > 0, make([][]loot.Active, len(habits))
}

// goOn lets what a being still wears work as before, when its data have been read anew. A function of an enchantment may have
// done that, so whoever is busy with the charms keeps hold of them.
func (l *Living) goOn(was *Living) {
	old, c := was.charms, l.charms
	if old == nil {
		return
	}
	if c == nil {
		c = &charms{}
	}
	if old.walks() || old.ticks != 0 { // otherwise nobody has looked where it is since
		c.at, c.known, c.landed = old.at, old.known, old.landed
	}
	for slot := range uint8(gearSlots) {
		if !item.Same(l.Gear[slot], was.Gear[slot]) {
			continue
		}
		bit := uint8(1) << slot
		c.works[slot], c.fresh = old.works[slot], c.fresh&^bit|old.fresh&bit
		if slot == BodyArmor {
			c.habits, c.block, c.settle, c.kept = old.habits, old.block, old.settle, old.kept
		}
		for i := range was.changed {
			for _, m := range was.changed[i].mods {
				if m.worn == slot+1 {
					l.modify(m)
				}
			}
		}
	}
	*old = *c
	l.charms = old
}

// due reports whether the enchantments of a being have something to do at a place.
func (c *charms) due(at geom.Vec3) bool {
	return c != nil && (c.ticks != 0 || c.fresh != 0 || c.settle || c.walks() && (c.landed || !c.known || c.at != blockAt(at)))
}

// stays keeps in mind where a being without any of them is, for those that it gets next.
func (c *charms) stays(at geom.Vec3) {
	if !c.walks() && c.ticks == 0 {
		c.known, c.landed, c.at = true, false, blockAt(at)
	}
}

// again lets them ask anew where the being is, which has just come to the ground.
func (c *charms) again() {
	if c != nil {
		c.landed = true
	}
}

// walks reports whether any of them work where the being is.
func (c *charms) walks() bool { return c != nil && (c.moves != 0 || len(c.habits) > 0) }

// enchants does so as a tick of a mob begins. Its body has moved since, but the block and the ground from before count.
func enchants(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	at, now := e.Body.Pos, e.Body.OnGround
	e.Body.OnGround = d.n > 0
	s.enchantAt(s.roomOf(e), e, &m.Living, blockAt(d.at))
	if e.Body.Pos == at { // or a function has put it on other ground
		e.Body.OnGround = now
	}
}

// enchantsLanding does so once more for a mob that comes to the ground.
func enchantsLanding(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if m.charms.again(); m.charms.walks() {
		s.enchant(s.roomOf(e), e, &m.Living)
	}
}

// enchant lets the enchantments of a being do what they do by themselves.
func (s *Entities) enchant(r *room, e *entity.Entity, l *Living) {
	if l.charms.due(e.Body.Pos) {
		s.enchantAt(r, e, l, blockAt(e.Body.Pos))
	}
}

func (s *Entities) enchantAt(r *room, e *entity.Entity, l *Living, at geom.BlockPos) {
	c := l.charms
	if c == nil || l.Dead() {
		return
	}
	came := c.landed || c.known && c.at != at || !c.known && e.Age <= 1 // who puts on its first such thing later has not moved
	fresh, settles := c.fresh, c.settle
	c.known, c.landed, c.at, c.fresh, c.settle = true, false, at, 0, false
	var few [4]loot.Deed
	for slot := range gearSlots {
		st, deeds := l.Gear[slot], few[:0]
		if came && fresh>>slot&1 != 0 { // once for the thing and once for the place
			deeds, c.works[slot] = s.env.Spells.Moved(deeds, gearNames[slot], st, s.context(e, Occasion{}), c.works[slot])
		}
		if (came || fresh>>slot&1 != 0) && c.moves>>slot&1 != 0 {
			deeds, c.works[slot] = s.env.Spells.Moved(deeds, gearNames[slot], st, s.context(e, Occasion{}), c.works[slot])
		}
		if c.ticks>>slot&1 != 0 {
			deeds = s.env.Spells.Ticked(deeds, gearNames[slot], st, s.context(e, Occasion{}))
		}
		for i := range deeds {
			if !s.in(r, e) || l.Dead() {
				return
			}
			s.enact(r, e, &deedOf{deeds[i], e, slot, st})
		}
	}
	for i := 0; i < len(c.habits) && (came || settles) && l.Gear[BodyArmor].Count > 0 && l.Gear[BodyArmor].Item == c.block; i++ {
		h, deeds := c.habits[i], few[:0]
		if came && settles {
			deeds, c.kept[i] = h.Moved(deeds, s.context(e, Occasion{}), c.kept[i])
		}
		deeds, c.kept[i] = h.Moved(deeds, s.context(e, Occasion{}), c.kept[i])
		for j := range deeds {
			if !s.in(r, e) || l.Dead() || i >= len(c.habits) || c.habits[i] != h {
				return
			}
			s.enact(r, e, &deedOf{deeds[j], e, BodyArmor, l.Gear[BodyArmor]})
		}
	}
}

// enact carries out something that an enchantment does to a being or a thing.
func (s *Entities) enact(r *room, to *entity.Entity, d *deedOf) {
	p, _ := to.Logic.(*Player)
	switch d.Kind {
	case loot.Ignites:
		s.IgniteBy(to, int32(d.Amount*perSecond), Spark{By: d.owner})
	case loot.Hurts:
		s.Hurt(to, Source{Type: d.Damage, By: d.owner}, d.Amount)
	case loot.Afflicts:
		s.AddEffect(to, Effect{ID: d.Effect, Level: d.Level, Ticks: int32(d.Amount * perSecond), Flags: Visible | Icon}, ByHit, d.owner)
	case loot.Summons, loot.Sounds:
		s.conjure(r.Level, to.Body.Pos, &d.Deed, d.st, to, d.owner)
	case loot.WearsOff:
		if p, ok := d.owner.Logic.(*Player); ok {
			slot := inventorySlots[d.gear]
			if d.gear == MainHand {
				slot = p.Held
			}
			if slot >= 0 {
				s.wearSlot(p, slot, d.gear, d.st, int32(d.Amount))
			}
		}
	case loot.Explodes:
		s.detonate(r, to, d)
	case loot.Pushes:
		s.SetVelocity(to, plus(s.flow(to), scaled(aside(to.Body.Rot, d.Way), d.Scale, float64(d.Amount))))
	case loot.Tires:
		if p != nil && !p.Abilities.Invulnerable {
			s.Tire(p, d.Amount, Enchanted)
		}
	case loot.Shows:
		s.shower(r, to, d.Particle, d.Spray)
	case loot.Builds:
		s.lay(r, to, d.Ground)
	case loot.Calls:
		if s.env.Call != nil {
			s.env.Call(to, d.Name)
		}
	case loot.Boosts:
		if l := LivingOf(to); l != nil {
			name := d.Boost.Key + key.Key("/"+gearNames[d.gear])
			if d.Ends {
				l.Unmodify(d.Boost.Attribute, name)
			} else {
				l.modify(modifier{Modifier: out.Modifier{Key: name, Amount: d.Boost.Amount, Op: d.Boost.Op}, id: d.Boost.Attribute, worn: d.gear + 1})
			}
		}
	}
}

// flow is how fast something is on its way. That of a player follows from what its client says.
func (s *Entities) flow(e *entity.Entity) geom.Vec3 {
	if p, ok := e.Logic.(*Player); ok {
		if p.went != (geom.Vec3{}) {
			return p.went
		}
		return p.pace
	}
	return e.Body.Vel
}

// aside turns a direction, in which Z is ahead, Y above and X to the left, the way somebody looks.
func aside(look geom.Rot, d geom.Vec3) geom.Vec3 {
	ahead, above := look.Direction(), geom.Rot{Yaw: look.Yaw, Pitch: look.Pitch - 90}.Direction()
	left := geom.Vec3{X: above.Y*ahead.Z - above.Z*ahead.Y, Y: above.Z*ahead.X - above.X*ahead.Z, Z: above.X*ahead.Y - above.Y*ahead.X}
	return geom.Vec3{X: ahead.X*d.Z + above.X*d.Y + left.X*d.X, Y: ahead.Y*d.Z + above.Y*d.Y + left.Y*d.X, Z: ahead.Z*d.Z + above.Z*d.Y + left.Z*d.X}
}

func scaled(v, by geom.Vec3, n float64) geom.Vec3 {
	return geom.Vec3{X: v.X * by.X * n, Y: v.Y * by.Y * n, Z: v.Z * by.Z * n}
}

// detonate is an explosion that an enchantment makes at a being.
func (s *Entities) detonate(r *room, to *entity.Entity, d *deedOf) {
	if s.env.Blasts == nil {
		return
	}
	about := d.Blast
	alone := about.Breaks == "" && !about.Works
	x := Blast{
		At: plus(to.Body.Pos, about.Offset), Power: about.Radius, Fire: about.Fire && !alone, Push: about.Push, Works: about.Works, Walls: about.Immune, Decay: about.Breaks,
		Spares: about.Breaks == "" || about.Breaks == "minecraft:mob_explosion_drop_decay" && !s.rule(r.Level, "minecraft:mob_griefing"),
		Small:  looksLike(about.Small, about.Pieces, alone), Large: looksLike(about.Large, about.Pieces, alone), Sound: &out.Tone{Name: about.Sound.Name, Range: about.Sound.Range}, By: d.owner,
	}
	if x.Push == 0 {
		x.Push = math.SmallestNonzeroFloat32 // or it would be a real explosion
	}
	if about.Damage != registry.None {
		x.Harm = s.data.Reg[damageTypes].Key(about.Damage)
	}
	if about.Own {
		x.Source = to
	}
	s.env.Blasts.Explode(r.Level, x)
}

func looksLike(x *loot.Particle, pieces []loot.Piece, alone bool) *out.Look {
	look := &out.Look{Type: registry.None, Alone: alone}
	if x != nil {
		look.Type, look.Options = x.Type, x.Options
	}
	for _, one := range pieces {
		look.Pieces = append(look.Pieces, out.Piece{Type: one.Type, Options: one.Options, Scaling: one.Scaling, Speed: one.Speed, Weight: one.Weight})
	}
	return look
}

// lay changes the blocks around the feet of a being.
func (s *Entities) lay(r *room, e *entity.Entity, g *loot.Ground) {
	// Since 26.4 a disk of a mob asks for this rule, and a single block does not.
	if _, mob := e.Logic.(*Mob); s.env.Ground == nil || mob && g.Disk && s.has("minecraft:frostbite") && !s.rule(r.Level, "minecraft:mob_griefing") {
		return
	}
	at := e.Body.Pos
	middle := blockAt(at)
	middle = geom.BlockPos{X: middle.X + g.Offset.X, Y: middle.Y + g.Offset.Y, Z: middle.Z + g.Offset.Z}
	var yard loot.World = yard{r, s}
	put := func(p geom.BlockPos) {
		if state, ok := g.At(s.rand, yard, p); ok {
			s.env.Ground.Form(r.Level, p, state, e, g.Event)
		}
	}
	if !g.Disk {
		put(middle)
		return
	}
	for dy := range max(2-g.Height, 1) {
		for dx := -g.Radius; dx <= g.Radius; dx++ {
			for dz := -g.Radius; dz <= g.Radius; dz++ {
				p := geom.BlockPos{X: middle.X + dx, Y: middle.Y - dy, Z: middle.Z + dz}
				if x, z := float64(p.X)+0.5-at.X, float64(p.Z)+0.5-at.Z; x*x+z*z < float64(g.Radius)*float64(g.Radius) && s.in(r, e) {
					put(p)
				}
			}
		}
	}
}

// shower lets a particle fly from a being.
func (s *Entities) shower(r *room, e *entity.Entity, kind *loot.Particle, x *loot.Spray) {
	b, v := &e.Body, s.flow(e)
	at := geom.Vec3{X: b.Pos.X + x.Offset[0], Y: b.Pos.Y + x.Offset[1], Z: b.Pos.Z + x.Offset[0]}
	if x.Inside[0] {
		wide := float64(b.Size.Width) * x.Scale[0]
		at.X, at.Z = at.X+(s.rand.Float64()-0.5)*wide, at.Z+(s.rand.Float64()-0.5)*wide
	}
	if x.Inside[1] {
		at.Y += (0.5 + (s.rand.Float64()-0.5)*x.Scale[1]) * float64(b.Size.Height)
	}
	flies := [3]float32{float32(x.Base[0] + v.X*x.Movement[0]), float32(x.Base[1] + v.Y*x.Movement[1]), float32(x.Base[2] + v.Z*x.Movement[0])}
	s.env.Audience.Near(r.Level, at, particleReach, nil, &out.Particles{Type: kind.Type, Options: kind.Options, At: at, Spread: flies, Speed: x.Speed})
}

// spellbound reports whether what a being wears keeps some damage away.
func (s *Entities) spellbound(e *entity.Entity, l *Living, src *Source) bool {
	for slot, st := range l.Gear {
		if st.Count > 0 && st.Patch != nil && s.env.Spells.Immune(gearNames[slot], st, s.hitContext(e, *src)) {
			return true
		}
	}
	return false
}

// yard is a level in which enchantments look for a place for blocks.
type yard struct {
	*room
	s *Entities
}

func (y yard) Stands(at geom.BlockPos, state registry.State) bool {
	b, ok := y.s.feeling.(interface {
		Stands(*tick.Level, geom.BlockPos, registry.State) bool
	})
	return ok && b.Stands(y.Level, at, state)
}

const (
	flatSea    = -63 // blocks, where clients draw the horizon of a flat world
	flatLayers = 384
)

func (y yard) Ends() (bottom, top, sea int32) {
	bottom, top, _ = y.Site.Ends()
	if sea = y.s.sea(y.Level); sea == flatSea {
		return 0, flatLayers, sea
	}
	return bottom, top, sea
}

// Unobstructed reports whether nobody stands in the way of a block.
func (r *room) Unobstructed(at geom.BlockPos) bool {
	low := at.Corner()
	return r.vacant(geom.AABB{Min: low, Max: plus(low, geom.Vec3{X: 1, Y: 1, Z: 1})})
}

// vacant reports whether nobody stands in a box.
func (r *room) vacant(box geom.AABB) bool {
	free := true
	r.ents.InBox(box, func(o *entity.Entity) bool {
		free = !hittable(o)
		return free
	})
	return free
}

// lunges lets the enchantments of a spear do their part after a stab.
func (s *Entities) lunges(p *Player, slot uint8, st item.Stack) {
	deeds := s.env.Spells.Stabbed(nil, gearNames[slot], st, s.context(p.Entity, Occasion{Tool: st}))
	tires := slices.ContainsFunc(deeds, func(d loot.Deed) bool { return d.Kind == loot.Tires })
	if tires && p.Food.Level <= tiredBelow && !p.Abilities.Instabuild {
		return
	}
	r := s.roomOf(p.Entity)
	if i := slices.IndexFunc(deeds, func(d loot.Deed) bool { return d.Kind == loot.Pushes }); i >= 0 {
		level := deeds[i].Level
		if !s.env.Listener.Lunging(p.Entity, &level) {
			return
		}
		for i := range deeds {
			if d := &deeds[i]; d.Kind == loot.Pushes && d.Level != level {
				d.Level, d.Amount = level, d.Strength.At(level)
			}
		}
	}
	for i := range deeds {
		if !s.in(r, p.Entity) || p.Dead() {
			return
		}
		s.enact(r, p.Entity, &deedOf{deeds[i], p.Entity, slot, st})
	}
}

const tiredBelow = 6 // points of food with which nobody can lunge

// burnsFor is how long a flame lasts on a being.
func (s *Entities) burnsFor(l *Living, ticks int32) int32 {
	if s.known.burning == registry.None {
		return ticks
	}
	return int32(min(math.Ceil(float64(ticks)*l.Value(s.known.burning)), math.MaxInt32))
}
