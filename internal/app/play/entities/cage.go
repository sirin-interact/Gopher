package entities

import (
	"cmp"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/cage"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Caged is what a spawner tries to let out: a saved entity, the rules for its place when it has own ones, how far away it may
// appear, and how many of its kind are enough.
type Caged struct {
	Being, Rules *nbt.Compound
	Gear         *nbt.Compound // the loot table it wears something of
	Reach, Crowd int32
	Why          Reason
	Refused      bool // set when a plugin did not want it
}

// Uncage lets one being out of a spawner. It returns nil when the place it tried is no good, or when there are enough.
func (s *Entities) Uncage(l *tick.Level, at geom.BlockPos, c *Caged) (e *entity.Entity, crowded bool) {
	name, _ := c.Being.String("id")
	kind, r := s.Types.ID(key.Full(name)), s.rooms[l.Index]
	if kind == registry.None || kind == s.known.player || r == nil {
		return nil, true
	}
	spread := func(v int32) float64 { return float64(v) + 0.5 + (s.rand.Float64()-s.rand.Float64())*float64(c.Reach) }
	spot := geom.Vec3{X: spread(at.X), Y: float64(at.Y + s.rand.Int32N(3) - 1), Z: spread(at.Z)}
	if own, ok := vector(c.Being, "Pos"); ok {
		spot = own
	}
	if c.Why == FromCage {
		if ok, _ := s.env.Listener.Planning(l, spot, kind, c.Why, &at); !ok {
			c.Refused = true
			return nil, false
		}
	}
	if !s.welcomes(r, kind, blockAt(spot), c.Rules) || !r.space.Free(s.cagedSize(kind).At(spot), entity.Stance{}) {
		return nil, false
	}
	near := int32(0)
	reach := float64(c.Reach)
	around := geom.AABB{
		Min: geom.Vec3{X: float64(at.X) - reach, Y: float64(at.Y) - reach, Z: float64(at.Z) - reach},
		Max: geom.Vec3{X: float64(at.X) + 1 + reach, Y: float64(at.Y) + 1 + reach, Z: float64(at.Z) + 1 + reach},
	}
	l.Ents.InBox(around, func(o *entity.Entity) bool {
		if o.Type == kind {
			near++
		}
		return near < c.Crowd
	})
	if near >= c.Crowd {
		return nil, true
	}
	if s.isMob(kind) && c.Being.Len() == 1 {
		e = s.newMob(kind, spot)
		s.finish(e, l, c.Why)
	} else {
		data := c.Being.Clone()
		data.Put("Pos", nbt.NewList(nbt.Double, spot.X, spot.Y, spot.Z)).Put("Rotation", nbt.NewList(nbt.Float, s.rand.Float32()*360, float32(0)))
		data.Delete("UUID")
		var err error
		if e, err = s.Load(data); err != nil {
			return nil, true
		}
	}
	if c.Why == FromCage {
		if !r.vacant(e.Body.Size.At(e.Body.Pos)) {
			return nil, false
		}
		e.Extra.Put(savedReason, string(c.Why)).PutBool("Paper.FromMobSpawner", true)
		if r.set.DullCaged {
			dull(e)
		}
	}
	c.Refused = true
	e.Dim = l.Dim.Key
	if m, ok := e.Logic.(*Mob); ok {
		s.outfit(e, m, cmp.Or(c.Gear, s.kit))
	}
	if !s.env.Listener.Releasing(e, l, at) || !alive(e) || l.Ents.ByID(e.ID) != nil {
		return nil, false
	}
	if LivingOf(e) == nil {
		if s.Enter(e, l) != nil || !alive(e) {
			return nil, false
		}
	} else if !s.appear(e, l, c.Why) {
		return nil, false
	}
	c.Refused = false
	if c.Why != FromCage {
		s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.poof})
	} else if _, ok := e.Logic.(*Mob); ok {
		s.emit(e, "SILVERFISH_MERGE_ANIM") // the same number tells clients of what comes out of a spawner
	}
	return e, false
}

// anyLight are the monsters that spawners let out in the light too.
var anyLight = map[string]bool{"MagmaCube": true, "Slime": true}

const pestLight = 11 // most light in which spawners let silverfish, endermites and blazes out

// welcomes reports whether a spawner may put a type at a place. Beings need no ground there.
func (s *Entities) welcomes(r *room, kind registry.ID, at geom.BlockPos, rules *nbt.Compound) bool {
	c := r.Blocks.Column(at.Chunk())
	if c == nil {
		return false
	}
	info := &s.data.Entities[kind]
	hostile := !s.data.Categories[info.Category].Friendly
	if hostile && s.env.Rules.Difficulty(r.Level) == peaceful {
		return false
	}
	if rules != nil {
		return lightFits(rules, "block_light_limit", c.LightAt(world.Glow, at.X, at.Y, at.Z)) && lightFits(rules, "sky_light_limit", c.LightAt(world.Sky, at.X, at.Y, at.Z))
	}
	switch {
	case info.Class == "Silverfish" || info.Class == "Endermite" || info.Class == "Blaze":
		below, _ := r.Blocks.Get(geom.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z})
		x, ok := s.kinds[kind].nature().(*Silverfish)
		return r.brightness(at) <= pestLight || ok && x.homes.infested[below] != 0
	case anyLight[info.Class]:
	case info.Is("Monster"):
		w := worker{s: s, room: r}
		d := dice(s.rand.Uint64())
		return w.gloomy(&d, at)
	case info.Is("Animal"):
		w := worker{s: s, room: r}
		return w.greets(at, "minecraft:animals_spawnable_on")
	}
	return true
}

// lightFits reports whether a light level is in a range of a document, which may be a single number or a pair. Without it only
// darkness is.
func lightFits(rules *nbt.Compound, name string, light uint8) bool {
	least, most := int32(0), int32(0)
	if n, ok := rules.Int32(name); ok {
		least, most = n, n
	} else if span, ok := rules.Compound(name); ok {
		least, most = number(span, "min_inclusive", 0), number(span, "max_inclusive", 15)
	} else if pair, ok := rules.List(name); ok && pair.Len() == 2 {
		low, _ := nbt.AsFloat64(pair.Items[0])
		high, _ := nbt.AsFloat64(pair.Items[1])
		least, most = int32(low), int32(high)
	}
	return int32(light) >= least && int32(light) <= most
}

// runCage lets the spawner in a minecart do its work.
func (s *Entities) runCage(l *tick.Level, e *entity.Entity, x *Cart) {
	c, at := x.cage, blockAt(e.Body.Pos)
	if !s.watched(l, e.Body.Pos, float64(c.Players)) || !s.rule(l, "minecraft:spawner_blocks_work") {
		return
	}
	c.Run(1, s.rand, func(in cage.Inmate) cage.Birth {
		what := Caged{Being: in.Being, Rules: in.Rules, Gear: in.Gear, Reach: c.Reach, Crowd: c.Crowd, Why: FromCage}
		born, crowded := s.Uncage(l, at, &what)
		switch {
		case !alive(e) || s.Level(e) != l || x.cage != c:
			return cage.Gone
		case what.Refused:
			return cage.Refused
		case crowded:
			return cage.Crowded
		case born == nil:
			return cage.NoRoom
		}
		s.happen(l, at, "PARTICLES_MOBBLOCK_SPAWN", 0)
		return cage.Born
	}, func() { s.emit(e, "JUMP") }) // the same number tells clients that a cart starts to wait again
}

// watched reports whether a player is within some blocks of a place.
func (s *Entities) watched(l *tick.Level, at geom.Vec3, blocks float64) bool {
	for _, p := range s.rooms[l.Index].players {
		if p.Mode != Spectator && between(p.Body.Pos, at) < blocks*blocks {
			return true
		}
	}
	return false
}

// Outfitted lets a spawner that do begins put something of a loot table on.
func (s *Entities) Outfitted(gear *nbt.Compound, do func()) {
	s.kit = gear
	do()
	s.kit = nil
}

// outfit puts on what a loot table gives, over what a mob has already. How likely it is to leave that is written next to the table.
func (s *Entities) outfit(e *entity.Entity, m *Mob, gear *nbt.Compound) {
	table, _ := gear.String("loot_table")
	if table == "" {
		return
	}
	each, all := gear.Float64("slot_drop_chances")
	some, _ := gear.Compound("slot_drop_chances")
	wears := m.Gear
	for _, st := range s.roll(e, key.Full(table), Occasion{}) {
		slot := s.slotFor(e, st, 0)
		wears[slot] = st
		if own, ok := some.Float64(gearNames[slot]); ok || all {
			SetDropChance(e, slot, float32(max(own, each)))
		}
	}
	m.dressed = false // it wears that from the start, so nobody hears it
	s.dress(e, &m.Living, func(slot uint8) item.Stack { return wears[slot] })
}
