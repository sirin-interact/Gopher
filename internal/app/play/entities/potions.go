package entities

import (
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	potions = "minecraft:potion"

	waterTint    = 0x385DC6
	splashSide   = 4.0
	splashUp     = 2.0
	splashReach  = 16.0 // squared
	leastSplash  = 20   // ticks, a shorter rest of an effect does not count
	markedFor    = 200  // ticks
	dippedShare  = 0.125
	cloudShare   = 0.25
	cloudRadius  = 3.0
	cloudLasts   = 600
	cloudWaits   = 10
	cloudShrinks = 0.5 // blocks for everybody it touches
	cloudPause   = 20  // ticks until it touches somebody again
	cloudEvery   = 5
	cloudLeast   = 0.5
	cloudHeight  = 0.5
	cloudWidest  = 32.0
	bareSkin     = 1 // damage of water to those who cannot stand it
)

// potionIn returns the effects of a potion or a dipped arrow, and its color. scale is for those of its kind when the item names none for all of them.
func (s *Entities) potionIn(st item.Stack, scale float64) (list []Effect, tint int32) {
	return s.brewed(s.part(st, potionPart), s.scaleOf(st, scale), s.scaleOf(st, 1))
}

// Tint is the color of a potion or a dipped arrow. Any goroutine.
func (s *Entities) Tint(st item.Stack) int32 {
	_, tint := s.potionIn(st, 1)
	return tint
}

func (s *Entities) scaleOf(st item.Stack, usual float64) float64 {
	if own, ok := s.part(st, scalePart).(float32); ok {
		return float64(own)
	}
	return usual
}

// brewed is potionIn for the saved contents of a potion. scale changes how long the effects of its kind last, own the custom ones.
func (s *Entities) brewed(contents any, scale, own float64) (list []Effect, tint int32) {
	name, _ := contents.(string)
	c, _ := contents.(*nbt.Compound)
	if c != nil {
		name, _ = c.String("potion")
	}
	if id := s.data.ID(potions, key.Full(name)); id >= 0 && int(id) < len(s.data.Potions) {
		for _, x := range s.data.Potions[id] {
			e := Effect{ID: x.Effect, Level: x.Level, Ticks: x.Ticks}
			if !s.data.Effects[x.Effect].Instant {
				e.Ticks = shareOf(x.Ticks, scale)
			}
			for bit, on := range [...]bool{x.Ambient, x.Visible, x.Icon} {
				if on {
					e.Flags |= 1 << bit
				}
			}
			list = append(list, e)
		}
	}
	for saved := range compounds(first(c.List("custom_effects"))) {
		if x, ok := s.ReadEffect(saved); ok {
			if x.Ticks > 0 && !s.data.Effects[x.ID].Instant {
				x.Ticks = shareOf(x.Ticks, own)
			}
			list = append(list, x)
		}
	}
	if tint, ok := c.Int32("custom_color"); ok {
		return list, tint
	}
	return list, s.mixed(list)
}

func shareOf(ticks int32, share float64) int32 { return max(int32(float64(ticks)*share), 1) }

// mixed returns the color of several effects together.
func (s *Entities) mixed(list []Effect) int32 {
	var r, g, b, n int32
	for _, x := range list {
		if x.Flags&Visible == 0 {
			continue
		}
		c, w := s.data.Effects[x.ID].Color, x.Level+1
		r, g, b, n = r+w*(c>>16&0xFF), g+w*(c>>8&0xFF), b+w*(c&0xFF), n+w
	}
	tint := int32(waterTint)
	if n > 0 {
		tint = r/n<<16 | g/n<<8 | b/n
	}
	return int32(uint32(swirl) | uint32(tint))
}

// drink gives a being the effects of a potion.
func (s *Entities) drink(e *entity.Entity, list []Effect, why Dose) {
	for _, x := range list {
		if !alive(e) || LivingOf(e).Dead() {
			return
		}
		s.dose(e, x, 1, Source{Type: registry.None}, why)
	}
}

// dose gives somebody a share of an effect. Nobody is immune to those that work at once.
func (s *Entities) dose(e *entity.Entity, x Effect, share float64, by Source, why Dose) {
	if !s.isEffect(x.ID) {
		return
	}
	if f := s.remedies[x.ID].atOnce; f != nil && s.data.Effects[x.ID].Instant {
		if l := LivingOf(e); l != nil && !l.Dead() && s.aches(e, &x) {
			f(s, e, l, x.Level+1, share, by)
		}
		return
	}
	if x.Ticks != Endless {
		if x.Ticks = int32(share*float64(x.Ticks) + 0.5); share < 1 && x.Ticks <= leastSplash {
			return
		}
	}
	giver := by.By
	if giver == nil || why == ByCloud {
		giver = by.Direct
	}
	s.AddEffect(e, x, why, giver)
}

// Splash is how much of a potion reaches a being, from 0 to 1.
type Splash struct {
	Entity *entity.Entity
	Share  float64
}

// feelsPotions reports whether potions do anything to a living being. Armor stands are made of wood.
func feelsPotions(e *entity.Entity) bool {
	_, wood := e.Logic.(*Stand)
	return !wood
}

// gapBetween returns the squared distance between two boxes.
func gapBetween(a, b geom.AABB) float64 {
	d := geom.Vec3{X: max(a.Min.X-b.Max.X, b.Min.X-a.Max.X, 0), Y: max(a.Min.Y-b.Max.Y, b.Min.Y-a.Max.Y, 0), Z: max(a.Min.Z-b.Max.Z, b.Min.Z-a.Max.Z, 0)}
	return d.Squared()
}

// reached finds who is near to a bottle that breaks. How much of it somebody gets depends on how far the two boxes are apart.
func (s *Entities) reached(r *room, e, victim *entity.Entity) (wet []Splash) {
	margin := hitMargin(e.Age - 1) // it is a tick older than when it hit
	reach := entity.Grow(e.Body.Box(), margin, margin, margin)
	r.ents.InBox(entity.Grow(e.Body.Box(), splashSide, splashUp, splashSide), func(o *entity.Entity) bool {
		far := gapBetween(reach, o.Body.Box())
		if l := LivingOf(o); l == nil || l.Dead() || far >= splashReach || !hittable(o) || !feelsPotions(o) {
			return true
		}
		share := 1 - math.Sqrt(far)/math.Sqrt(splashReach)
		if o == victim {
			share = 1
		}
		wet = append(wet, Splash{o, share})
		return true
	})
	return wet
}

// soaks is what a bottle does besides its effects. Water does it all, unless it has effects of its own.
type soaks struct{ fires, burning, sore, parched bool }

func (s *Entities) soaks(st item.Stack, effects []Effect) soaks {
	id := s.potionOf(st)
	if id < 0 || int(id) >= len(s.data.Potions) || len(effects) > len(s.data.Potions[id]) {
		return soaks{}
	}
	can := func(tag key.Key) bool {
		if s.data.Knows(potions, tag) {
			return s.data.Tagged(potions, tag, id)
		}
		return id == s.data.ID(potions, "minecraft:water")
	}
	return soaks{can("minecraft:douses_fire"), can("minecraft:extinguishes_entities"), can("minecraft:hurts_water_sensitive_entities"), can("minecraft:rehydrates_axolotls")}
}

// splashes breaks a thrown potion over everybody around.
func splashes(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
	r, by, at := s.roomOf(e), s.shooterOf(e, x), e.Body.Pos
	list, tint := s.potionIn(x.Item, 1)
	src := Source{Type: s.Damage(indirectMagic).Type, By: by, Direct: e}
	atOnce := false
	for _, x := range list {
		atOnce = atOnce || s.data.Effects[x.ID].Instant
	}
	event := "PARTICLES_SPELL_POTION_SPLASH"
	if atOnce {
		event = "PARTICLES_INSTANT_POTION_SPLASH"
	}
	if s.douse(r, e, x, src, s.soaks(x.Item, list)) {
		if wet := s.reached(r, e, victim); s.env.Listener.Splashing(e, wet) {
			s.doser = e
			for _, w := range wet {
				for _, x := range list {
					if s.in(r, w.Entity) && w.Share > 0 {
						s.dose(w.Entity, x, w.Share, src, BySplash)
					}
				}
			}
			s.doser = nil
		}
	}
	s.happen(r.Level, blockAt(at), event, tint)
	s.happen(r.Level, blockAt(at), strings.Replace(event, "PARTICLES", "SOUND", 1), 0) // versions that lack it play the sound themselves
}

// happen shows an event of the game to everybody around.
func (s *Entities) happen(l *tick.Level, at geom.BlockPos, name string, data int32) {
	const heard = 64
	if x, ok := s.data.LevelEvents[name]; ok {
		s.env.Audience.Near(l, middle(at), heard, nil, &out.WorldEvent{Code: x, Pos: at, Data: data})
	}
}

var hatesWater = []string{"EnderMan", "Enderman", "Blaze", "Strider", "SnowGolem"}

// dampen puts out the fire where a bottle breaks.
func (s *Entities) dampen(r *room, e *entity.Entity, x *Projectile) {
	if len(x.deeds) == 0 || x.deeds[len(x.deeds)-1].other != 0 || s.feeling == nil {
		return
	}
	hit := x.deeds[len(x.deeds)-1].hit
	at := beside(hit.Block, hit.Face)
	for _, p := range [...]geom.BlockPos{at, hit.Block, beside(at, geom.North), beside(at, geom.South), beside(at, geom.West), beside(at, geom.East)} {
		s.feeling.Douse(r.Level, p, e)
	}
}

// douse lets a bottle do what it does besides its effects, unless listeners refuse. Up to 26.2 they hear of water alone, which has put out the
// fire before. It reports whether the effects follow.
func (s *Entities) douse(r *room, bottle *entity.Entity, x *Projectile, src Source, soak soaks) bool {
	every := s.data.Version.Data >= version263
	if !every && soak == (soaks{}) {
		return true
	}
	if !every && soak.fires {
		s.dampen(r, bottle, x)
	}
	var d Drench
	if soak != (soaks{}) {
		r.ents.InBox(entity.Grow(bottle.Body.Box(), splashSide, splashUp, splashSide), func(o *entity.Entity) bool {
			l := LivingOf(o)
			if l == nil || l.Dead() || !hittable(o) || between(o.Body.Pos, bottle.Body.Pos) >= splashReach {
				return true
			}
			if soak.sore && slices.Contains(hatesWater, s.Types.Info(o.Type).Class) {
				d.Hurts = append(d.Hurts, o)
			}
			if soak.burning && l.Fire > 0 {
				d.Quenches = append(d.Quenches, o)
			}
			if m, ok := o.Logic.(*Mob); ok && soak.parched {
				if _, ok := m.Nature.(*Axolotl); ok {
					d.Wets = append(d.Wets, o)
				}
			}
			return true
		})
	}
	if !s.env.Listener.Drenching(bottle, &d) {
		return every
	}
	if every && soak.fires {
		s.dampen(r, bottle, x)
	}
	for _, o := range d.Hurts {
		if s.in(r, o) {
			s.Hurt(o, src, bareSkin)
		}
	}
	for _, o := range d.Quenches {
		if l := LivingOf(o); s.in(r, o) && l != nil {
			l.Fire = min(l.Fire, 0)
		}
	}
	s.axolotlsDrink(r, d.Wets)
	return every
}

// poisons is what a dipped arrow does.
func poisons(s *Entities, x *Projectile, victim, by *entity.Entity) {
	list, _ := s.potionIn(x.Item, dippedShare)
	for _, e := range list {
		s.AddEffect(victim, e, ByArrow, by)
	}
}

func marks(s *Entities, _ *Projectile, victim, by *entity.Entity) {
	s.AddEffect(victim, Effect{ID: s.data.ID(effectTypes, "minecraft:glowing"), Ticks: markedFor, Flags: Visible | Icon}, ByArrow, by)
}

// --- clouds -------------------------------------------------------------------------------------------------------------

// Cloud is the logic of the cloud that a lingering potion leaves.
type Cloud struct {
	Owner         entity.UUID
	Radius        float64
	OnUse, Fades  float64 // change of the radius for everybody it touches, and for every tick
	Waits, Pauses int32   // ticks until it touches anybody, and somebody again
	Lasts         int32   // Endless when it stays
	Spends        int32   // change of Lasts for everybody it touches

	contents any // of the potion, as they are saved
	scale    float64

	list    []Effect
	tint    int32
	shooter entity.ID
	touched map[entity.ID]int32 // age at which somebody can be touched again
	work    func(*tick.Tick)
}

// lingers leaves a cloud where a potion breaks.
func lingers(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
	c := &Cloud{Radius: cloudRadius, OnUse: -cloudShrinks, Fades: -cloudRadius / cloudLasts, Waits: cloudWaits, Pauses: cloudPause, Lasts: cloudLasts}
	c.fill(s, s.part(x.Item, potionPart), s.scaleOf(x.Item, cloudShare))
	r, by := s.roomOf(e), s.shooterOf(e, x)
	at := e.Body.Pos
	s.happen(r.Level, blockAt(at), "PARTICLES_SPELL_POTION_SPLASH", c.tint)
	if victim != nil && s.data.Version.Data >= version263 {
		at = victim.Body.Pos
	}
	goesOn := s.douse(r, e, x, Source{Type: s.Damage(indirectMagic).Type, By: by, Direct: e}, s.soaks(x.Item, c.list))
	kind := s.Types.ID("minecraft:area_effect_cloud")
	if !goesOn || kind == registry.None {
		return
	}
	cloud := s.Types.New(s.NewID(), s.newUUID(), kind)
	cloud.Extra = nbt.NewCompound()
	cloud.Body.Pos = at
	if by != nil {
		c.shooter, c.Owner = by.ID, by.UUID
	}
	cloud.Logic = c
	c.show(s, cloud)
	cloud.Dim = r.Level.Dim.Key
	bare := false // whether it stays without effects
	if s.env.Listener.Lingering(e, cloud, victim, &bare) && (bare || len(c.list) > 0) && alive(cloud) && s.welcome(cloud, r.Level, ByDefault) {
		s.enter(cloud, r.Level)
	}
}

// leavesCloud leaves the effects of a creeper behind that explodes.
func (s *Entities) leavesCloud(e *entity.Entity, m *Mob) {
	r, kind := s.roomOf(e), s.Types.ID("minecraft:area_effect_cloud")
	if len(m.ailments) == 0 || r.set.NoClouds || kind == registry.None {
		return
	}
	list := nbt.NewList(nbt.CompoundKind)
	for i := range m.ailments {
		list.Append(s.saveEffect(&ailment{Effect: m.ailments[i].Effect}).Put("id", string(s.data.Reg[effectTypes].Key(m.ailments[i].ID))))
	}
	c := &Cloud{Radius: creeperCloud, OnUse: -cloudShrinks, Fades: -creeperCloud / creeperLasts, Waits: cloudWaits, Pauses: cloudPause, Lasts: creeperLasts}
	c.fill(s, nbt.NewCompound().Put("custom_effects", list), cloudShare)
	cloud := s.Types.New(s.NewID(), s.newUUID(), kind)
	cloud.Extra, cloud.Logic, cloud.Dim = nbt.NewCompound(), c, r.Level.Dim.Key
	cloud.Body.Pos = e.Body.Pos
	c.show(s, cloud)
	s.appear(cloud, r.Level, FromBlast)
}

// FromBlast is the reason of clouds that creepers leave.
const FromBlast Reason = "EXPLOSION"

const (
	creeperCloud = 2.5
	creeperLasts = 300
)

const (
	breathReach = 2   // blocks around a player from which it fills a bottle
	breathTaken = 0.5 // blocks of the radius that are gone then
)

// bottleBreath fills a bottle with the breath of a dragon.
func (s *Entities) bottleBreath(p *Player, slot int, st item.Stack) bool {
	r := s.roomOf(p.Entity)
	breath := s.data.ID(itemTypes, "minecraft:dragon_breath")
	var cloud *entity.Entity
	r.ents.InBox(entity.Grow(p.Body.Box(), breathReach, breathReach, breathReach), func(e *entity.Entity) bool {
		if c, ok := e.Logic.(*Cloud); ok && alive(e) {
			if by := r.ents.ByUUID(c.Owner); by != nil && s.Types.Info(by.Type).Class == "EnderDragon" {
				cloud = e
			}
		}
		return cloud == nil
	})
	if cloud == nil || breath == registry.None {
		return false
	}
	c := cloud.Logic.(*Cloud)
	c.Radius -= breathTaken
	c.show(s, cloud)
	s.sound(r.Level, p.Body.Pos, "minecraft:item.bottle.fill_dragonbreath", sourceNeutral, 1, 1)
	full := item.Stack{Item: breath, Count: 1}
	switch {
	case p.Abilities.Instabuild:
		p.Inventory.Give(full, p.Held)
	case st.Count == 1:
		p.Inventory.Set(slot, full)
	default:
		p.Inventory.Set(slot, st.WithCount(st.Count-1))
		if left := p.Inventory.Give(full, p.Held); left.Count > 0 {
			s.Throw(p, left)
		}
	}
	return true
}

func (c *Cloud) fill(s *Entities, contents any, scale float64) {
	c.contents, c.scale, c.touched = contents, scale, map[entity.ID]int32{}
	c.list, c.tint = s.brewed(contents, scale, scale)
}

func (c *Cloud) bind(s *Entities, l *tick.Level, id entity.ID) {
	c.work = func(*tick.Tick) { s.haunt(l, id) }
}

func (c *Cloud) show(s *Entities, e *entity.Entity) {
	const class = "AreaEffectCloud"
	if slot := s.Types.Of(e.Type, class, "DATA_RADIUS"); slot != entity.NoSlot && (e.Meta[slot] != nil || c.Radius != cloudRadius) {
		e.SetFloat(slot, float32(c.Radius))
	}
	if slot := s.Types.Of(e.Type, class, "DATA_WAITING"); slot != entity.NoSlot && e.Age > 0 {
		e.Set(slot, e.Age < c.Waits)
	}
	if slot := s.Types.Of(e.Type, class, "DATA_PARTICLE"); slot != entity.NoSlot && e.Meta[slot] == nil {
		e.Set(slot, nbt.NewCompound().Put("type", swirlOption).Put("color", int32(uint32(swirl)|uint32(c.tint)&0xFFFFFF)))
	}
	size := entity.Size{Width: float32(c.Radius * 2), Height: cloudHeight}
	if e.Body.Size != size {
		edit(e, func(b *entity.Body) { b.Size = size })
	}
}

func (c *Cloud) act(_ *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	e.Next = e.Body
	dst = append(dst, moved(e))
	age := e.Age + 1 // with this tick
	if c.Lasts != Endless && int64(age) >= int64(c.Waits)+int64(c.Lasts) || c.Radius < cloudLeast {
		return append(dst, removeLater(e.ID, Despawned))
	}
	if age >= c.Waits {
		c.Radius = min(c.Radius+c.Fades, cloudWidest)
		if age%cloudEvery == 0 {
			dst = append(dst, tick.Intent{Kind: tick.Custom, Do: c.work})
		}
	}
	return dst
}

func (c *Cloud) settle(s *Entities, e *entity.Entity) { c.show(s, e) }

// haunt lets a cloud touch those who are in it.
func (s *Entities) haunt(l *tick.Level, id entity.ID) {
	e := l.Ents.ByID(id)
	if e == nil {
		return
	}
	c, ok := e.Logic.(*Cloud)
	if !ok {
		return
	}
	if len(c.list) == 0 { // it touches nobody
		clear(c.touched)
		return
	}
	for id, until := range c.touched {
		if e.Age >= until {
			delete(c.touched, id)
		}
	}
	r := s.roomOf(e)
	var near []*entity.Entity
	some := false // who is in its box. Plugins hear of them even when it touches nobody
	wide := c.Radius
	r.ents.InBox(e.Body.Box(), func(o *entity.Entity) bool {
		if LivingOf(o) == nil || !hittable(o) {
			return true
		}
		if some = true; !feelsPotions(o) {
			return true
		}
		if _, was := c.touched[o.ID]; was {
			return true
		}
		if x, z := o.Body.Pos.X-e.Body.Pos.X, o.Body.Pos.Z-e.Body.Pos.Z; wide >= cloudLeast && x*x+z*z <= wide*wide {
			near, wide = append(near, o), wide+c.OnUse // too small for the next one, maybe
		}
		return true
	})
	if !some {
		return
	}
	by := r.owner(&c.shooter, c.Owner)
	s.doser = e
	defer func() { s.doser = nil }()
	for _, o := range s.env.Listener.Clouding(e, near) {
		if !s.in(r, o) || !s.in(r, e) || c.Radius < cloudLeast {
			return
		}
		c.touched[o.ID] = e.Age + c.Pauses
		for _, x := range c.list {
			if s.in(r, o) {
				s.dose(o, x, instantShare(s, x), Source{Type: s.Damage(indirectMagic).Type, By: by, Direct: e}, ByCloud)
			}
		}
		c.Radius = min(c.Radius+c.OnUse, cloudWidest)
		if c.Spends != 0 && c.Lasts != Endless {
			if c.Lasts += c.Spends; c.Lasts <= 0 {
				s.exit(e, entity.Discarded)
				return
			}
		}
	}
}

// instantShare is how much of an effect a cloud gives: half of those that work at once.
func instantShare(s *Entities, x Effect) float64 {
	if s.data.Effects[x.ID].Instant {
		return 0.5
	}
	return 1
}

func (c *Cloud) save(s *Entities, e *entity.Entity, into *nbt.Compound) {
	into.Put("Age", e.Age).Put("Duration", c.Lasts).Put("Radius", float32(c.Radius)).Put("WaitTime", c.Waits).Put("ReapplicationDelay", c.Pauses).
		Put("RadiusOnUse", float32(c.OnUse)).Put("RadiusPerTick", float32(c.Fades)).Put("potion_duration_scale", float32(c.scale))
	if c.Owner != (entity.UUID{}) {
		into.Put("Owner", uuidInts(c.Owner))
	}
	if c.contents != nil {
		into.Put("potion_contents", c.contents)
	}
	note(into, "DurationOnUse", c.Spends, c.Spends == 0)
}

func (s *Entities) loadCloud(e *entity.Entity, saved *nbt.Compound) {
	limited := func(name string, usual, least float64) float64 {
		return min(max(decimal(saved, name, usual), least), cloudWidest)
	}
	c := &Cloud{Radius: limited("Radius", cloudRadius, 0), OnUse: limited("RadiusOnUse", 0, -cloudWidest), Fades: limited("RadiusPerTick", 0, -cloudWidest)}
	c.Waits, c.Pauses, c.Lasts = number(saved, "WaitTime", cloudWaits), number(saved, "ReapplicationDelay", cloudPause), number(saved, "Duration", Endless)
	c.Spends = number(saved, "DurationOnUse", 0)
	c.Owner, _ = entity.ReadUUID(first(saved.Get("Owner")))
	contents, _ := saved.Get("potion_contents")
	c.fill(s, contents, decimal(saved, "potion_duration_scale", 1))
	e.Age, e.Logic = number(saved, "Age", 0), c
	s.dressUp(e)
	c.show(s, e)
}
