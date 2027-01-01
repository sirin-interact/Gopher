package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// ByEffect is the reason of beings that come out of somebody with an effect.
const ByEffect Reason = "POTION_EFFECT"

const (
	infestOdds   = 0.1
	oozes        = 2 // slimes
	oozeSize     = 2
	oozeReach    = 2.0 // blocks around in which too many slimes keep others away
	webTries     = 15
	gustLeast    = 3.0 // blocks
	gustMore     = 2.0
	turtleBreath = 10 * perSecond

	turtleHelmet key.Key = "minecraft:turtle_helmet"
)

// infests lets silverfish crawl out of somebody who is hurt.
func infests(s *Entities, e *entity.Entity, _ *Living) {
	kind := s.Types.ID("minecraft:silverfish")
	if kind == registry.None || s.rand.Float64() > infestOdds {
		return
	}
	at := e.Body.Pos
	at.Y += float64(e.Body.Size.Height) / 2
	for range 1 + s.rand.IntN(2) {
		if !alive(e) {
			return
		}
		way := geom.Rot{Yaw: e.Body.Rot.Yaw + (s.rand.Float32()-0.5)*180, Pitch: e.Body.Rot.Pitch}.Direction()
		fish := s.newMob(kind, at)
		s.finish(fish, s.Level(e), ByEffect)
		edit(fish, func(b *entity.Body) { b.Vel = geom.Vec3{X: way.X * 0.3, Y: way.Y * 0.3 * 1.5, Z: way.Z * 0.3} })
		if s.appear(fish, s.Level(e), ByEffect) {
			s.play(fish, "minecraft:entity.silverfish.hurt", 1, 1, true)
		}
	}
}

// oozesOut leaves slimes where somebody died, unless there are too many already.
func oozesOut(s *Entities, e *entity.Entity, _ *Living) {
	kind, l := s.Types.ID("minecraft:slime"), s.Level(e)
	if kind == registry.None {
		return
	}
	count := int32(oozes)
	if most := s.env.Rules.Rule(l, "minecraft:max_entity_cramming"); most > 0 {
		near := int32(0)
		l.Ents.InBox(entity.Grow(e.Body.Box(), oozeReach, oozeReach, oozeReach), func(o *entity.Entity) bool {
			if o.Type == kind && o != e {
				near++
			}
			return true
		})
		count = min(max(most-near, 0), oozes)
	}
	at := e.Body.Pos
	at.Y += 0.5
	for range count {
		slime := s.newMob(kind, at)
		if x, ok := slime.Logic.(*Mob).Nature.(*Slime); ok {
			x.become(s, slime, oozeSize)
			s.SetHealth(slime, float32(slime.Logic.(*Mob).Value(s.known.maxHealth)))
		}
		s.appear(slime, l, ByEffect)
	}
}

// weavesWebs leaves some cobwebs around the place where somebody died.
func weavesWebs(s *Entities, e *entity.Entity, _ *Living) {
	r, web := s.roomOf(e), s.plainState("minecraft:cobweb")
	if web == 0 || !isPlayer(e) && !s.rule(r.Level, "minecraft:mob_griefing") {
		return
	}
	middle, left := blockAt(e.Body.Pos), 2+s.rand.IntN(2)
	for range webTries {
		if left == 0 {
			return
		}
		at := geom.BlockPos{X: middle.X + s.rand.Int32N(3) - 1, Y: middle.Y + s.rand.Int32N(3) - 1, Z: middle.Z + s.rand.Int32N(3) - 1}
		state, ok := r.Blocks.Get(at)
		below, _ := r.Blocks.Get(beside(at, geom.Down))
		if !ok || state == web || s.data.States[state].Flags&registry.Replaceable == 0 || s.data.States[below].Sturdy>>(3*uint(geom.Up)+uint(block.Full))&1 == 0 {
			continue
		}
		if s.env.Listener.Changing(e, at, web) && s.env.Ground != nil && s.env.Ground.Change(r.Level, at, web) {
			left--
			s.happen(r.Level, at, "ANIMATION_SPAWN_COBWEB", 0)
		}
	}
}

// blowsUp lets a gust burst out of somebody who died.
func blowsUp(s *Entities, e *entity.Entity, _ *Living) {
	if s.env.Blasts == nil {
		return
	}
	at := e.Body.Pos
	at.Y += float64(e.Body.Size.Height) / 2
	s.env.Blasts.Explode(s.Level(e), Blast{
		At: at, Power: gustLeast + s.rand.Float32()*gustMore, Spares: true, Push: 1, Works: true, Walls: s.windproof(), Source: e, Sound: &out.Tone{Name: breezeBurst},
	})
}

// farewell lets the effects of somebody work who has died.
func (s *Entities) farewell(e *entity.Entity, l *Living) {
	for _, x := range l.Effects() {
		if f := s.remedies[x.ID].dies; f != nil && alive(e) {
			f(s, e, l)
		}
	}
}

// smarts lets the effects of somebody work who is hurt.
func (s *Entities) smarts(e *entity.Entity, l *Living) {
	if len(l.ailments) == 0 {
		return
	}
	for _, x := range l.Effects() {
		if f := s.remedies[x.ID].struck; f != nil && alive(e) {
			f(s, e, l)
		}
	}
}

// breatheAhead fills the turtle shell on the head of a player who is not under water.
func (s *Entities) breatheAhead(p *Player) {
	if s.isItem(p.Gear[Head], turtleHelmet) && !p.fluids.EyesWet && s.isEffect(s.known.gills) {
		if x := p.ailment(s.known.gills); x == nil || x.Level == 0 && x.Ticks != Endless && x.Ticks < turtleBreath {
			s.AddEffect(p.Entity, Effect{ID: s.known.gills, Ticks: turtleBreath, Flags: Icon}, "TURTLE_HELMET", nil)
		}
	}
}

// announces lets everybody hear an effect that begins with a sound.
func (s *Entities) announces(e *entity.Entity, id registry.ID) {
	if sound := s.data.Effects[id].Sound; sound > 0 {
		s.play(e, s.data.Reg[sounds].Key(sound), 1, 1, true)
	}
}
