package entities

import (
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Crystal is the logic of end crystals. Their beam and whether they show a base are only in their metadata.
type Crystal struct {
	broken bool
	burns  func(*tick.Tick)
}

const (
	crystalClass = "EndCrystal"
	crystalPower = 6
	crystalRoom  = 2.0 // blocks above its ground that have to be free of others
	theEnd       = "minecraft:the_end"
)

func (s *Entities) loadCrystal(e *entity.Entity) {
	e.Logic = &Crystal{}
	s.dressUp(e)
}

func (x *Crystal) save(s *Entities, e *entity.Entity, c *nbt.Compound) {
	bottom, said := e.Meta[s.Types.Slot(crystalClass, "DATA_SHOW_BOTTOM")].(bool)
	c.PutBool("ShowBottom", bottom || !said)
	if at, _ := e.Meta[s.Types.Slot(crystalClass, "DATA_BEAM_TARGET")].(*geom.BlockPos); at != nil {
		c.Put("beam_target", []int32{at.X, at.Y, at.Z})
	} else {
		c.Delete("beam_target")
	}
}

func (x *Crystal) bind(s *Entities, l *tick.Level, id entity.ID) {
	x.burns = func(*tick.Tick) {
		if e := l.Ents.ByID(id); alive(e) && s.feeling != nil {
			s.feeling.Kindle(l, blockAt(e.Body.Pos), e)
		}
	}
}

// act keeps a fire burning inside of the crystals of the End.
func (x *Crystal) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	if w.room.Dim.Key != theEnd {
		return dst
	}
	if state, ok := w.room.Blocks.Get(blockAt(e.Body.Pos)); ok && w.s.data.States[state].Flags&registry.Air != 0 {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: x.burns})
	}
	return dst
}

func (*Crystal) settle(*Entities, *entity.Entity) {}

// hurtCrystal lets a crystal explode, or only vanish when another explosion hits it.
func (s *Entities) hurtCrystal(e *entity.Entity, x *Crystal, src Source, amount float32) bool {
	about := s.hurtOf(src.Type)
	by, _ := s.playerOf(src.By)
	if lasts, _ := e.Extra.Bool("Invulnerable"); lasts && !about.ignoresInvulnerable && (by == nil || !by.Abilities.Instabuild) {
		return false
	}
	if x.broken || about.fire && s.Types.Info(e.Type).FireImmune || src.By != nil && s.Types.Info(src.By.Type).Class == "EnderDragon" {
		return false
	}
	h := Hit{Source: src, Amount: amount}
	if !s.env.Listener.Hurting(e, &h) || !alive(e) || x.broken {
		return false
	}
	if about.blast {
		s.exit(e, entity.Killed)
		return true
	}
	power, fire := float32(crystalPower), false
	if !s.env.Listener.Priming(e, &power, &fire) || !alive(e) || x.broken {
		return false
	}
	if x.broken = true; s.env.Blasts != nil {
		s.env.Blasts.Explode(s.Level(e), Blast{At: e.Body.Pos, Power: power, Fire: fire, Source: e, By: src.By})
	}
	if alive(e) {
		s.exit(e, entity.Killed)
	}
	return true
}

// putCrystal lets a player put a crystal on obsidian or bedrock, whichever side it clicks.
func (s *Entities) putCrystal(p *Player, slot int, off bool, kind registry.ID, st item.Stack, on geom.BlockPos, side geom.Face) bool {
	r, at := s.roomOf(p.Entity), beside(on, geom.Up)
	state, _ := r.Blocks.Get(on)
	if name := s.data.BlockOf(state).Key; name != "minecraft:obsidian" && name != "minecraft:bedrock" || !p.Abilities.MayBuild {
		return false
	}
	may := func() bool {
		above, ok := r.Blocks.Get(at)
		free := ok && s.data.States[above].Flags&registry.Air != 0
		low := geom.Vec3{X: float64(at.X), Y: float64(at.Y), Z: float64(at.Z)}
		r.ents.InBox(geom.AABB{Min: low, Max: plus(low, geom.Vec3{X: 1, Y: crystalRoom, Z: 1})}, func(o *entity.Entity) bool {
			p, isPlayer := o.Logic.(*Player)
			free = free && isPlayer && p.Mode == Spectator
			return free
		})
		return free && s.in(r, p.Entity) && !p.Dead() && p.Inventory.Get(slot) == st
	}
	if !may() {
		return false
	}
	e := s.unpack(s.roomOf(p.Entity), kind, st, middle(at), nbt.NewCompound().PutBool("ShowBottom", false))
	if e == nil {
		return false
	}
	if e.Dim = r.Dim.Key; !s.env.Listener.Setting(p, e, on, side, off) || !alive(e) || !may() {
		return false
	}
	if !s.bring(p, e, r.Level, ByDefault) {
		return false
	}
	s.noise(e, noise.Place)
	p.use(slot, st)
	return true
}
