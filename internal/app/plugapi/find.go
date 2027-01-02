package plugapi

import (
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	nobody  int32 = -1
	console int32 = -2
	noWorld int32 = -1
	noShelf int32 = -1
	noMenu  int32 = -1
	noFace  uint8 = 255
)

// noBlock stands for a missing position.
var noBlock = geom.BlockPos{Y: math.MinInt32}

// level finds a world by its number, on any goroutine.
func (a *API) level(w int32) (*tick.Level, error) {
	levels := *a.levels.Load()
	if w < 0 || int(w) >= len(levels) || levels[w] == nil {
		return nil, ErrGone
	}
	return levels[w], nil
}

// levelNamed returns the open level of a dimension, or nil.
func (a *API) levelNamed(name key.Key) *tick.Level {
	for _, l := range *a.levels.Load() {
		if l != nil && l.Dim.Key == name {
			return l
		}
	}
	return nil
}

// open reports whether nobody has closed a level.
func (a *API) open(l *tick.Level) bool {
	if l == nil {
		return false
	}
	now, err := a.level(int32(l.Index))
	return err == nil && now == l
}

func (a *API) entity(id int32) (*entity.Entity, error) {
	if e := a.find(entity.ID(id)); e != nil {
		return e, nil
	}
	a.sayGoodbyeTo(entity.ID(id))
	return nil, ErrGone
}

// look is entity for ops that need nobody in the world: they also know somebody who is about to join.
func (a *API) look(id int32) (*entity.Entity, error) {
	if s := a.joining(entity.ID(id)); s != nil {
		return s.Body(), nil
	}
	return a.entity(id)
}

func (a *API) joining(id entity.ID) *session.Player {
	if p := a.expected; p != nil && p.id == int32(id) {
		return p.Player
	}
	return nil
}

// find returns nil for who is gone. It also finds players who are dead or about to enter the world, and what is about to appear.
func (a *API) find(id entity.ID) *entity.Entity {
	if s := a.game.Sessions.Of(id); s != nil {
		return s.Body()
	}
	for _, l := range *a.levels.Load() {
		if l == nil || l.Ents == nil {
			continue
		}
		if e := l.Ents.ByID(id); e != nil {
			return e
		}
	}
	for _, list := range [...][]*entity.Entity{a.unborn, a.arriving} {
		for _, e := range list {
			if e.ID == id {
				return e
			}
		}
	}
	return nil
}

func (a *API) player(id int32) (*entities.Player, *session.Player, error) {
	s := a.game.Sessions.Of(entity.ID(id))
	if s == nil {
		return nil, nil, ErrGone
	}
	return bodyOf(s), s, nil
}

func bodyOf(s *session.Player) *entities.Player { return s.Body().Logic.(*entities.Player) }

// being finds an entity of a type that has health.
func (a *API) being(id int32) (*entity.Entity, error) {
	e, err := a.entity(id)
	if err == nil && !a.known.kinds[e.Type].living {
		return nil, fmt.Errorf("%w: %s does not live", ErrArgument, a.data.Entities[e.Type].Key)
	}
	return e, err
}

// living finds an entity whose health and equipment the game keeps.
func (a *API) living(id int32) (*entity.Entity, *entities.Living, error) {
	e, err := a.being(id)
	if err != nil {
		return nil, nil, err
	}
	l := entities.LivingOf(e)
	if l == nil {
		return nil, nil, fmt.Errorf("%w: %s only stands there", ErrUnsupported, a.data.Entities[e.Type].Key)
	}
	return e, l, nil
}

// optional finds an entity that may be nobody.
func (a *API) optional(id int32) (*entity.Entity, error) {
	if id == nobody {
		return nil, nil
	}
	return a.entity(id)
}

// idOf returns the number of an entity for plugins, who are told from now on when it goes.
func idOf(e *entity.Entity) int32 {
	if e == nil {
		return nobody
	}
	e.Seen = true
	return int32(e.ID)
}

// partedOf is idOf for an event about somebody who may be gone already. Until the tick ends plugins can still learn who that was.
func (a *API) partedOf(e *entity.Entity) int32 {
	if e != nil && e.Removed != entity.Alive {
		a.parted = append(a.parted, e)
	}
	return idOf(e)
}

func (a *API) worldOf(e *entity.Entity) int32 {
	l := a.game.Entities.Level(e)
	if s := a.game.Sessions.Of(e.ID); s != nil {
		l = s.Level()
	} else if s := a.joining(e.ID); s != nil {
		l = s.Level()
	}
	if l == nil {
		return noWorld
	}
	return int32(l.Index)
}

func at(w int32, p geom.Vec3, r geom.Rot) Loc {
	return Loc{W: w, X: p.X, Y: p.Y, Z: p.Z, Yaw: r.Yaw, Pitch: r.Pitch}
}

func (a *API) locOf(e *entity.Entity) Loc {
	rot := e.Body.Rot
	if entities.LivingOf(e) != nil && playerIn(e) == nil { // where it looks, as its body may stand another way
		rot.Yaw = e.Body.HeadYaw
	}
	return at(a.worldOf(e), e.Body.Pos, rot)
}

// place turns a location into one of the game. Numbers that are none are refused.
func (a *API) place(l Loc) (*tick.Level, geom.Vec3, geom.Rot, error) {
	level, err := a.level(l.W)
	if err != nil {
		return nil, geom.Vec3{}, geom.Rot{}, err
	}
	p, r := position(l)
	if !finite(p.X, p.Y, p.Z, float64(r.Yaw), float64(r.Pitch)) {
		return nil, geom.Vec3{}, geom.Rot{}, ErrArgument
	}
	return level, p, r, nil
}

func position(l Loc) (geom.Vec3, geom.Rot) {
	return geom.Vec3{X: l.X, Y: l.Y, Z: l.Z}, geom.Rot{Yaw: l.Yaw, Pitch: l.Pitch}
}

// floored returns the whole number below v, as far as there is one. What is no number becomes 0.
func floored(v float64) int32 {
	if math.IsNaN(v) {
		return 0
	}
	return int32(min(max(math.Floor(v), math.MinInt32), math.MaxInt32))
}

func blockAt(p geom.Vec3) geom.BlockPos {
	return geom.BlockPos{X: floored(p.X), Y: floored(p.Y), Z: floored(p.Z)}
}

func (a *API) infoOf(e *entity.Entity) EntityInfo {
	return EntityInfo{
		ID: idOf(e), UUID: e.UUID, Type: int32(e.Type), At: a.locOf(e), Vel: a.game.Entities.SpeedOf(e), Flags: a.flagsOf(e),
		Name: meta[*text.Text](e, a.known.name),
	}
}

func profileOf(p port.Profile) Profile {
	r := Profile{ID: p.ID, Name: p.Name}
	for _, x := range p.Properties {
		prop := Prop{Name: x.Name, Value: x.Value}
		if x.Signature != "" {
			prop.Sig = &x.Signature
		}
		r.Props = append(r.Props, prop)
	}
	return r
}

func (a *API) playerInfo(s *session.Player) PlayerInfo {
	first, last := visits(bodyOf(s))
	return PlayerInfo{
		Base: a.infoOf(s.Body()), Name: s.Login(), Profile: profileOf(s.Profile()), Locale: s.Settings().Locale, Mode: s.Mode(),
		Address: s.Link().Remote().String(), First: first, Last: last,
	}
}
