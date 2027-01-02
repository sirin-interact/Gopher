package entities

import (
	"cmp"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// loadMob gives a loaded being its logic and look.
func (s *Entities) loadMob(e *entity.Entity, c *nbt.Compound) {
	s.settleCoat(e.Type, c)
	m := s.newLogic(e)
	s.loadEffects(e, &m.Living, c)
	m.Gear = s.savedGear(c)
	m.Growth, m.Love = number(c, "Age", 0), number(c, "InLove", 0)
	if young, _ := c.Bool("IsBaby"); young {
		m.Growth = forever
	}
	m.Stays, _ = c.Bool("PersistenceRequired")
	m.Still, _ = c.Bool("NoAI")
	if aware, said := c.Bool(savedAware); said {
		m.Dull = !aware
	}
	if burns, said := c.Bool("Paper.ShouldBurnInDay"); said {
		m.shaded = !burns
	}
	m.InPeace = verdictIn(c, savedInPeace)
	if why, said := c.String(savedReason); said {
		m.wild = appears(Reason(why))
	}
	m.Invulnerable, _ = c.Bool("Invulnerable")
	if s.data.Version.Data >= immuneSince {
		m.immune = e.Age + number(c, savedImmune, 0)
	}
	m.Air, m.Fire, m.DeadFor = brief(c, "Air", fullAir), brief(c, "Fire", 0), brief(c, "DeathTime", 0)
	m.Fallen = decimal(c, "fall_distance", 0)
	loadWronged(e, &m.Living, c)
	s.loadDash(e, m, c)
	if m.Nature != nil {
		m.Nature.load(s, e, c)
	}
	m.Attributes.load(first(c.List("attributes"))) // after what the nature sets by itself
	s.jumpsAnew(m)
	if m.Baby() || m.kind != nil && m.kind.scale != nil {
		s.resize(e, m)
	}
	s.SetHealth(e, float32(decimal(c, "Health", m.Value(s.known.maxHealth))))
	s.SetAbsorption(e, float32(decimal(c, "AbsorptionAmount", 0)))
	s.present(e, m)
	e.Next = e.Body
}

func (s *Entities) savedGear(c *nbt.Compound) (gear [gearSlots]item.Stack) {
	worn, _ := c.Compound("equipment")
	for slot, name := range gearNames {
		if saved, ok := worn.Compound(name); ok {
			if st, err := s.env.Items.Decode(saved); err == nil && st.Count > 0 {
				gear[slot] = st
			}
		}
	}
	return gear
}

// note writes a value that is not the usual one, or that was in the file before.
func note(c *nbt.Compound, name string, v any, usual bool) {
	if _, known := c.Get(name); known || !usual {
		c.Put(name, v)
	}
}

// usualLooks are those of pets of which nobody has said how they look.
var usualLooks = map[key.Key][]struct {
	saved      string
	list, name key.Key
}{
	"minecraft:cat":  {{"variant", "minecraft:cat_variant", "minecraft:black"}, {"sound_variant", "minecraft:cat_sound_variant", "minecraft:classic"}},
	"minecraft:wolf": {{"variant", "minecraft:wolf_variant", "minecraft:pale"}, {"sound_variant", "minecraft:wolf_sound_variant", "minecraft:classic"}},
}

// usualLook returns what nobody has said about how a pet looks.
func (s *Entities) usualLook(kind registry.ID, name string) (string, bool) {
	for _, look := range usualLooks[s.data.Entities[kind].Key] {
		if look.saved == name && s.data.ID(look.list, look.name) != registry.None { // not every version has every look
			return string(look.name), true
		}
	}
	return "", false
}

// placeOnSeat puts a rider into the middle of what it rides, as the game says it, wherever the seat is.
func (s *Entities) placeOnSeat(e *entity.Entity, c *nbt.Compound) {
	if r := s.roomOf(e); r != nil && e.Vehicle != 0 {
		if v := r.ents.ByID(e.Vehicle); v != nil {
			c.Put("Pos", doubles(geom.Vec3{X: v.Body.Pos.X, Y: e.Body.Pos.Y, Z: v.Body.Pos.Z}))
		}
	}
}

// Describe is Save for those who ask for single values, also for ones that a file does without because they are as usual.
func (s *Entities) Describe(e *entity.Entity) *nbt.Compound {
	c := s.Save(e)
	usual := func(name string, v any) {
		if !c.Has(name) {
			c.Put(name, v)
		}
	}
	s.placeOnSeat(e, c)
	defer s.addUsual(e, c)
	usual("Air", int16(fullAir))
	usual("Fire", short(Fire(e)))
	usual("fall_distance", Fallen(e))
	usual("Invulnerable", int8(0))
	usual("PortalCooldown", int32(0))
	l := LivingOf(e)
	if l == nil {
		return c
	}
	c.Put("HurtTime", l.hurtTime())
	usual("Health", l.Health)
	usual("AbsorptionAmount", l.Absorption)
	usual("DeathTime", short(l.DeadFor))
	if _, ok := e.Logic.(*Mob); !ok {
		return c
	}
	for _, name := range []string{"PersistenceRequired", "CanPickUpLoot", "LeftHanded"} {
		usual(name, int8(0))
	}
	if s.Types.Info(e.Type).Is("Zombie") {
		usual(mayBreak, int8(0))
	}
	if s.aged(e.Type) {
		usual("Age", int32(0))
		usual("ForcedAge", int32(0))
		if s.locks[e.Type] != entity.NoSlot {
			usual(dandelionLock, int8(0))
		}
	} else if s.babies[e.Type] != entity.NoSlot && !s.Types.Info(e.Type).Is("AgeableMob") {
		usual("IsBaby", int8(0))
	}
	if x, ok := e.Logic.(*Mob).Nature.(interface{ usual(func(string, any)) }); ok {
		x.usual(usual)
	}
	for _, name := range s.turnTimes(e) {
		usual(name, int32(-1))
	}
	for _, name := range heritable {
		if v, ok := s.usualLook(e.Type, name); ok {
			usual(name, v)
		}
	}
	return c
}

// restore gives a being that is no mob the state that a file describes. Its gear comes later, for that shows.
func (s *Entities) restore(e *entity.Entity, l *Living, c *nbt.Compound) {
	l.Attributes.load(first(c.List("attributes")))
	s.loadEffects(e, l, c)
	l.Invulnerable, _ = c.Bool("Invulnerable")
	l.Air, l.Fire = brief(c, "Air", fullAir), brief(c, "Fire", 0)
	l.Fallen = decimal(c, "fall_distance", 0)
	loadWronged(e, l, c)
	s.SetHealth(e, float32(decimal(c, "Health", l.Value(s.known.maxHealth))))
	s.SetAbsorption(e, float32(decimal(c, "AbsorptionAmount", 0)))
}

// keep writes what restore reads, and the gear.
func (l *Living) keep(s *Entities, c *nbt.Compound) {
	c.Put("Health", l.Health)
	note(c, "AbsorptionAmount", l.Absorption, l.Absorption == 0)
	note(c, "Air", short(l.Air), l.Air == fullAir)
	note(c, "Fire", short(l.Fire), l.Fire == 0)
	note(c, "fall_distance", l.Fallen, l.Fallen == 0)
	note(c, "Invulnerable", switched(l.Invulnerable), !l.Invulnerable)
	if list := l.Attributes.save(); list.Len() > 0 {
		c.Put("attributes", list)
	} else {
		note(c, "attributes", list, true)
	}
	l.saveGear(s, c)
	s.saveEffects(l, c)
}

const redFor = 10 // ticks after a hit

// hurtTime is how long a being still looks hurt.
func (l *Living) hurtTime() int16 {
	return int16(min(max(l.pause-(l.MostPause()-redFor), 0), redFor))
}

func switched(on bool) int8 {
	if on {
		return 1
	}
	return 0
}

// save writes a being. What the file did not say, and what is as usual, stays unsaid.
func (m *Mob) save(s *Entities, e *entity.Entity, c *nbt.Compound) {
	most := float32(m.Value(s.known.maxHealth))
	note(c, "Health", m.Health, m.Health == most && m.kind == nil)
	note(c, "AbsorptionAmount", m.Absorption, m.Absorption == 0)
	note(c, "DeathTime", short(m.DeadFor), m.DeadFor == 0)
	note(c, "Air", short(m.Air), m.Air == fullAir)
	note(c, "Fire", short(m.Fire), m.Fire == 0)
	note(c, "fall_distance", m.Fallen, m.Fallen == 0)
	note(c, "Invulnerable", switched(m.Invulnerable), !m.Invulnerable)
	m.saveImmune(c, e.Age)
	s.saveWronged(e, &m.Living, c)
	note(c, "PersistenceRequired", switched(m.Stays), !m.Stays)
	note(c, "NoAI", switched(m.Still), !m.Still)
	note(c, savedAware, switched(!m.Dull), !m.Dull)
	if list := m.Attributes.save(); list.Len() > 0 {
		c.Put("attributes", list)
	} else {
		note(c, "attributes", list, true)
	}
	if info := s.Types.Info(e.Type); info.Is("AgeableMob") {
		note(c, "Age", max(m.Growth, -1<<30), m.Growth == 0)
		note(c, "InLove", m.Love, m.Love == 0)
	} else {
		note(c, "IsBaby", switched(m.Baby()), !m.Baby())
	}
	m.saveGear(s, c)
	m.saveBag(s, e, c)
	s.saveEffects(&m.Living, c)
	s.saveDash(e, m, c)
	if m.Nature != nil {
		m.Nature.save(s, c)
	}
}

// saveGear keeps what could not be read, unless something else is in its place now.
func (l *Living) saveGear(s *Entities, c *nbt.Compound) {
	before, _ := c.Compound("equipment")
	worn := nbt.NewCompound()
	for slot, name := range gearNames {
		saved, was := before.Compound(name)
		if st := l.Gear[slot]; st.Count > 0 {
			saved, was = s.env.Items.Encode(st), true
		} else if was {
			_, err := s.env.Items.Decode(saved)
			was = err != nil
		}
		if was {
			worn.Put(name, saved)
		}
	}
	if worn.Len() > 0 {
		c.Put("equipment", worn)
	} else {
		c.Delete("equipment")
	}
}

// --- passengers ---------------------------------------------------------------------------------------------------------

const (
	passengers   = "Passengers"
	deepestStack = 16 // riders on riders
)

// seat puts the saved passengers of an entity into its level.
func (s *Entities) seat(e *entity.Entity, depth int) {
	list, ok := e.Extra.List(passengers)
	if !ok || depth > deepestStack {
		return
	}
	left := nbt.NewList(nbt.CompoundKind)
	for c := range compounds(list) {
		if !c.Has("Pos") { // commands and plugins leave it out
			c = c.Clone().Put("Pos", doubles(e.Body.Pos))
		}
		rider, err := s.Load(c)
		if err != nil || s.roomOf(e).ents.ByUUID(rider.UUID) != nil {
			if err != nil {
				left.Append(c)
			}
			continue
		}
		rider.Stored = e.Stored
		s.admit(rider, s.Level(e))
		s.seat(rider, depth+1)
		// Otherwise the rider stays where it is, so that no animal of a world is lost. Whoever has heard of it may have moved it or the vehicle.
		if rider.Vehicle == 0 && s.rideable(rider, e) {
			s.mount(rider, e)
		}
	}
	if left.Len() > 0 {
		e.Extra.Put(passengers, left)
	} else {
		e.Extra.Delete(passengers)
	}
}

// savePassengers adds those who ride e to its saved form. Players have files of their own.
func (s *Entities) savePassengers(e *entity.Entity, c *nbt.Compound) {
	r := s.roomOf(e)
	if r == nil || len(e.Riders) == 0 {
		return
	}
	list := nbt.NewList(nbt.CompoundKind)
	for old := range compounds(first(c.List(passengers))) {
		list.Append(old)
	}
	for _, id := range e.Riders {
		if o := r.ents.ByID(id); o != nil && !isPlayer(o) && !Fleeting(o) {
			list.Append(s.Save(o))
		}
	}
	if list.Len() > 0 {
		c.Put(passengers, list)
	}
}

func isPlayer(e *entity.Entity) bool {
	_, ok := e.Logic.(*Player)
	return ok
}

// SaveChunk returns the entities of a chunk in the form of the region files, without the fleeting ones. Riders are part of what
// they ride, and what a player rides alone is in the file of the player. The column gets the places that are taken in it.
func (s *Entities) SaveChunk(l *tick.Level, p geom.ChunkPos) []*nbt.Compound {
	if c := l.Blocks.Column(p); c != nil {
		s.rooms[l.Index].places.Pack(c)
	}
	var list []*nbt.Compound
	var saved []*entity.Entity
	count := map[registry.ID]int32{}
	for _, e := range l.Ents.InChunk(p) {
		if hasEntry(l, e) && !Fleeting(e) && !carried(e) && s.keeper(s.rooms[l.Index], e) == nil && s.roomFor(l, e.Type, count) {
			list, saved = append(list, s.strayed(l, e, s.Save(e))), append(saved, e)
		}
	}
	s.File(l, p, saved)
	return list
}

// roomFor reports whether the file of a chunk takes another entity of a type, and counts it.
func (s *Entities) roomFor(l *tick.Level, kind registry.ID, count map[registry.ID]int32) bool {
	limit, limited := s.rooms[l.Index].saved[kind]
	if limited {
		count[kind]++
	}
	return !limited || count[kind] <= limit
}

// strayed takes the owner out of a saved pearl that does not come back with its player.
func (s *Entities) strayed(l *tick.Level, e *entity.Entity, c *nbt.Compound) *nbt.Compound {
	if s.rooms[l.Index].set.StrayPearls && s.Types.Info(e.Type).Class == pearlClass {
		c.Delete("Owner")
	}
	return c
}

const mostRounds = 8 // of beings that others put into a chunk while it goes

// UnloadChunk takes everything but the players out of the level, and returns what SaveChunk would. Whoever hears that something goes may still
// change it, or send away what has not gone yet. That is not in the result then.
func (s *Entities) UnloadChunk(l *tick.Level, p geom.ChunkPos) []*nbt.Compound {
	var list []*nbt.Compound
	var saved []*entity.Entity
	count := map[registry.ID]int32{}
	for range mostRounds {
		left := false
		for _, e := range slices.Clone(l.Ents.InChunk(p)) {
			if _, here := slices.BinarySearchFunc(l.Ents.InChunk(p), e.ID, func(o *entity.Entity, id entity.ID) int { return cmp.Compare(o.ID, id) }); !here || !hasEntry(l, e) {
				continue
			}
			left = true
			if c := s.unload(e, &saved); c != nil && s.roomFor(l, e.Type, count) {
				list = append(list, s.strayed(l, e, c))
			}
		}
		if !left {
			break
		}
	}
	s.File(l, p, saved)
	delete(s.files, lot{level: l.Index, at: p})
	if c := l.Blocks.Column(p); c != nil { // after all have gone, as somebody who hears of it may take a villager away for good
		s.rooms[l.Index].places.Pack(c)
	}
	s.rooms[l.Index].places.Leave(p)
	return list
}

// hasEntry reports whether an entity is saved on its own. Riders of players are, because players are not saved with chunks.
func hasEntry(l *tick.Level, e *entity.Entity) bool {
	if isPlayer(e) {
		return false
	}
	v := l.Ents.ByID(e.Vehicle)
	return v == nil || isPlayer(v)
}

// unload takes an entity and all that rides on it out of its level, adds them to saved, and returns what their file gets. That is nil for what
// does not last, and for what somebody sends elsewhere who hears of it.
func (s *Entities) unload(e *entity.Entity, saved *[]*entity.Entity) *nbt.Compound {
	r := s.roomOf(e)
	if !s.tellExit(e, r.Level, entity.Unloaded, PutAway) {
		return nil
	}
	n := len(s.going)
	s.going = append(s.going, departure{e.ID, entity.Unloaded}) // or it could go elsewhere while its riders are asked
	var riders []*nbt.Compound
	for _, id := range slices.Clone(e.Riders) {
		if o := r.ents.ByID(id); o != nil && o.Vehicle == e.ID && !isPlayer(o) {
			if c := s.unload(o, saved); c != nil {
				riders = append(riders, c)
			}
		}
	}
	s.going = s.going[:n]
	if !alive(e) {
		return nil
	}
	var c *nbt.Compound
	if !Fleeting(e) && !carried(e) {
		*saved = append(*saved, e)
		if c = s.Save(e); len(riders) > 0 {
			list := nbt.NewList(nbt.CompoundKind)
			for _, x := range slices.AppendSeq(riders, compounds(first(c.List(passengers)))) {
				list.Append(x)
			}
			c.Put(passengers, list)
		}
	}
	s.remove(e, entity.Unloaded)
	return c
}
