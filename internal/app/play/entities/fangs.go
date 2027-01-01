package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	fangsKind   key.Key = "minecraft:evoker_fangs"
	fangsBite           = 8  // ticks from the first sight of them
	fangsGone           = 22 // the same
	fangsReach          = 0.2
	fangsHurt           = 6
	fangsLatest         = 1 << 30
)

// Fangs is the logic of the jaws that evokers let grow out of the ground.
type Fangs struct {
	Owner  entity.UUID
	Warmup int32 // ticks until they show

	owner entity.ID
	bites bool // in this tick, or else they show
	work  func(*tick.Tick)
}

// growFangs puts fangs on the highest ground between two heights. It does nothing without any.
func (s *Entities) growFangs(by *entity.Entity, at geom.Vec3, low, high, angle float64, waits int32) {
	r, kind := s.roomOf(by), s.Types.ID(fangsKind)
	if kind == registry.None {
		return
	}
	d := r.Level.Dim
	p := blockAt(geom.Vec3{X: at.X, Y: min(high, float64(d.MinY+d.Height())), Z: at.Z})
	for bottom := max(int32(math.Floor(low)), d.MinY); ; p.Y-- {
		if p.Y < bottom {
			return
		}
		below, _ := r.Blocks.Get(geom.BlockPos{X: p.X, Y: p.Y - 1, Z: p.Z})
		if s.data.States[below].Sturdy>>(3*uint(geom.Up)+uint(block.Full))&1 != 0 {
			break
		}
	}
	at.Y = float64(p.Y)
	if here, _ := r.Blocks.Get(p); s.terrain.Top(here) > 0 { // also inside of a wall
		at.Y += float64(s.terrain.Top(here))
	}
	e := s.Types.New(s.NewID(), s.newUUID(), kind)
	e.Extra = nbt.NewCompound()
	SetFleeting(e, true)
	e.Body.Pos = at
	e.Body.Rot = turned(geom.Rot{Yaw: float32(angle * 180 / math.Pi)})
	e.Next, e.Dim = e.Body, r.Level.Dim.Key
	e.Logic = &Fangs{Owner: by.UUID, Warmup: waits, owner: by.ID}
	if s.welcome(e, r.Level, ByDefault) {
		s.enter(e, r.Level)
		s.noise(e, noise.Place)
	}
}

func (s *Entities) loadFangs(e *entity.Entity, c *nbt.Compound) {
	x := &Fangs{Warmup: min(max(number(c, "Warmup", 0), 0), fangsLatest)}
	x.Owner, _ = entity.ReadUUID(first(c.Get("Owner")))
	e.Logic = x
}

func (x *Fangs) save(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	c.Put("Warmup", x.Warmup)
	if x.Owner != (entity.UUID{}) {
		c.Put("Owner", uuidInts(x.Owner))
	}
}

func (x *Fangs) bind(s *Entities, l *tick.Level, id entity.ID) {
	x.work = func(*tick.Tick) { s.snap(l, id) }
}

func (x *Fangs) act(_ *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	e.Next = e.Body
	dst = append(dst, moved(e))
	switch shown := e.Age - x.Warmup; {
	case shown == 0, shown == fangsBite:
		x.bites = shown == fangsBite
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: x.work})
	case shown >= fangsGone:
		dst = append(dst, removeLater(e.ID, Dropped))
	}
	return dst
}

func (x *Fangs) settle(*Entities, *entity.Entity) {}

// snap shows fangs, or lets them bite everybody who is in them.
func (s *Entities) snap(l *tick.Level, id entity.ID) {
	e := l.Ents.ByID(id)
	if e == nil {
		return
	}
	x, ok := e.Logic.(*Fangs)
	if !ok {
		return
	}
	if !x.bites {
		s.emit(e, "START_ATTACKING")
		return
	}
	r := s.roomOf(e)
	by := r.owner(&x.owner, x.Owner)
	src := Source{Type: s.Damage(magic).Type, Direct: e}
	if by != nil {
		src.Type, src.By = s.Damage(indirectMagic).Type, by
	}
	illager := by != nil && s.data.Tagged(entityTypes, illagerFriends, by.Type)
	var near []*entity.Entity
	r.ents.InBox(entity.Grow(e.Body.Box(), fangsReach, 0, fangsReach), func(o *entity.Entity) bool {
		if LivingOf(o) != nil && hittable(o) && o != by && !(illager && s.illagerFriend(r, by, o)) {
			near = append(near, o)
		}
		return true
	})
	for _, o := range near {
		if s.in(r, o) && s.in(r, e) {
			s.Hurt(o, src, fangsHurt)
		}
	}
}
