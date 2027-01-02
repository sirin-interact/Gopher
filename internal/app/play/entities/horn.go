package entities

import (
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	instruments           = "minecraft:instrument"
	sourceRecords   uint8 = 2
	farthestHorn          = 1024.0 // blocks, whatever an item says
	reachOfOneBlock       = 16     // blocks that a sound with the volume 1 can be heard
)

// blow lets a player sound a horn. Its own client hears it without being told.
func (s *Entities) blow(p *Player, off bool, st item.Stack) bool {
	about := s.instrumentOf(st)
	sound, ok := soundOf(first(about.Get("sound_event")))
	if !ok {
		return false
	}
	ticks := s.toots(st)
	s.begin(p, using{what: blowsHorn, off: off, st: st, lasts: ticks})
	s.soundAlong(p.Entity, loot.Tone{Name: sound}, sourceRecords, float32(min(decimal(about, "range", 0), farthestHorn)/reachOfOneBlock), 1, p.Entity)
	s.noise(p.Entity, noise.Instrument)
	if points := number(about, "durability_damage", 0); points > 0 {
		s.blunt(p, p.slot(off), st, points)
	}
	s.SetCooldown(p, s.groupOf(st), ticks)
	return true
}

// instrumentOf returns what the registry or the item itself says about a horn.
func (s *Entities) instrumentOf(st item.Stack) *nbt.Compound {
	if name, ok := s.part(st, hornPart).(string); ok {
		r := s.data.Reg[instruments]
		if id := r.ID(key.Full(name)); id >= 0 && int(id) < len(r.Values) {
			return r.Values[id]
		}
	}
	return s.compoundPart(st, hornPart)
}

func (s *Entities) toots(st item.Stack) int32 {
	return int32(decimal(s.instrumentOf(st), "use_duration", 0) * perSecond)
}

// brush goes on brushing the block in front of a player. It is false when there is none.
func (s *Entities) brush(p *Player, u *using) bool {
	r, from, way := s.roomOf(p.Entity), p.Body.Pos, p.Body.Rot.Direction()
	from.Y += float64(s.eye(p.Entity))
	reach := p.Value(s.known.blockReach)
	hit, found := r.space.Trace(from, plus(from, geom.Vec3{X: way.X * reach, Y: way.Y * reach, Z: way.Z * reach}))
	if !found {
		return false
	}
	if u.ticks%brushEvery == brushEvery/2 && s.feeling != nil && s.feeling.Brush(r.Level, hit.Block, hit.Face, p.Entity, u.st) {
		s.blunt(p, p.slot(u.off), u.st, 1)
	}
	return true
}

// shake lets a player empty a bundle, one stack after the other.
func (s *Entities) shake(p *Player, off bool, st item.Stack) bool {
	if st.Count != 1 {
		return false
	}
	s.begin(p, using{what: empties, off: off, st: st, lasts: shaking})
	if s.shakeOut(p, off) {
		s.play(p.Entity, "minecraft:item.bundle.drop_contents", 0.8, 0.8+s.rand.Float32()*0.4, true)
	}
	return true
}

func (s *Entities) shakeOut(p *Player, off bool) bool {
	slot := p.slot(off)
	left, out, ok := s.env.Items.Unpack(p.Inventory.Get(slot))
	if !ok || p.gone() {
		return false
	}
	p.Inventory.Set(slot, left)
	p.using.st = left
	s.play(p.Entity, "minecraft:item.bundle.remove_one", 0.8, 0.8+s.rand.Float32()*0.4, true)
	s.Throw(p, out)
	return true
}
