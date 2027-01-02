package plugapi

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// orders are fields of entity.setMeta that nobody keeps: they make something happen. They report false for a value that does not fit.
var orders = map[string]func(a *API, e *entity.Entity, v any) (bool, error){
	"active": func(a *API, e *entity.Entity, _ any) (bool, error) {
		s := a.game.Sessions.Of(e.ID)
		if s != nil {
			s.Wake()
		}
		return s != nil, nil
	},
	"post_effects": func(a *API, e *entity.Entity, v any) (bool, error) {
		list, _ := v.(*nbt.List)
		names := make([]key.Key, 0, list.Len())
		for i := range list.Len() {
			if name, ok := list.Items[i].(string); ok {
				names = append(names, key.Key(name))
			}
		}
		if a.game.PostEffects == nil {
			return false, ErrUnsupported
		}
		_, isPlayer := e.Logic.(*entities.Player)
		if isPlayer {
			a.game.PostEffects(e, names)
		}
		return isPlayer, nil
	},
	"turn": func(a *API, e *entity.Entity, v any) (bool, error) { // also for other threads, unlike a teleport
		look, ok := readFloats(v, 2)
		if ok {
			a.game.Entities.Look(e, geom.Rot{Yaw: look[0], Pitch: look[1]})
		}
		return ok, nil
	},
	"effect":  (*API).playEffect,
	"swing":   (*API).swing,
	"explode": (*API).blowUp,
	"respawn": (*API).setHome,
	"place":   (*API).put,
	"still": func(_ *API, e *entity.Entity, v any) (bool, error) {
		on, ok := nbt.AsInt64(v)
		if _, isPlayer := e.Logic.(*entities.Player); isPlayer || !ok {
			return false, nil
		}
		e.Still = on != 0
		return true, nil
	},
	"healthScale": func(_ *API, e *entity.Entity, v any) (bool, error) {
		scale, ok := nbt.AsFloat64(v)
		p, isPlayer := e.Logic.(*entities.Player)
		if ok = ok && isPlayer && scale >= 0 && scale <= math.MaxFloat32; ok {
			p.HealthScale = float32(scale)
		}
		return ok, nil
	},
	"target_location": (*API).pointEye,
	"sendViewDistance": func(a *API, e *entity.Entity, v any) (bool, error) {
		n, ok := sendable(v)
		if s := a.sessionOf(e); ok && s != nil {
			s.SetSends(n)
		}
		return ok, nil
	},
	"sleepingIgnored": func(_ *API, e *entity.Entity, v any) (bool, error) {
		n, ok := nbt.AsInt64(v)
		if p, isPlayer := e.Logic.(*entities.Player); isPlayer && ok {
			p.Sleepless = n != 0
		}
		return ok, nil
	},
}

// pointEye takes the place that an eye of ender flies to, and whether its time begins again.
func (a *API) pointEye(e *entity.Entity, v any) (bool, error) {
	c, _ := v.(*nbt.Compound)
	list, _ := c.List("Pos")
	fresh, _ := c.Bool("fresh")
	if list.Len() != 3 {
		return false, nil
	}
	var at [3]float64
	for i := range at {
		at[i], _ = nbt.AsFloat64(list.Items[i])
	}
	return finite(at[:]...) && a.game.Entities.PointEye(e, geom.Vec3{X: at[0], Y: at[1], Z: at[2]}, fresh), nil
}

// told are fields of entity.meta that players or their clients say about themselves.
var told = map[string]func(p *entities.Player, s *session.Player, a *API) any{
	"locale":             func(_ *entities.Player, s *session.Player, _ *API) any { return s.Settings().Locale },
	"idle":               func(_ *entities.Player, s *session.Player, _ *API) any { return int64(s.Idle()) },
	"transferred":        func(_ *entities.Player, s *session.Player, _ *API) any { return truth(s.Transferred()) },
	"brand":              func(_ *entities.Player, s *session.Player, _ *API) any { return s.Brand() },
	"mods":               func(_ *entities.Player, s *session.Player, _ *API) any { return modsForm(s.Mods()) },
	balancer:             func(_ *entities.Player, s *session.Player, _ *API) any { return balancerOf(s.Link()) },
	"host":               func(_ *entities.Player, s *session.Player, _ *API) any { return s.Host() },
	"sendViewDistance":   func(_ *entities.Player, s *session.Player, _ *API) any { return s.Sends() },
	"clientViewDistance": func(_ *entities.Player, s *session.Player, _ *API) any { return int32(s.Settings().ViewDistance) },
	"anvilText": func(p *entities.Player, _ *session.Player, a *API) any {
		return a.game.Screen(p).Window().Name()
	},
}

// undone tells whether a field means something that the game does not do yet, so that it must not end up in a file.
func undone(name string) bool { return strings.HasPrefix(name, cooldownField) }

const (
	cooldownField = "cooldown:"
	chanceField   = "drop_chances:" // with the number of the slot behind it
	partField     = "component:"    // with its name behind it
)

// chanceOf returns the chance that a mob drops a piece of its equipment. Everybody else drops all of it.
func chanceOf(e *entity.Entity, slot string) any {
	n, err := strconv.Atoi(slot)
	if _, ok := e.Logic.(*entities.Mob); !ok || err != nil || n < 0 || n >= gearSlots {
		return float32(1)
	}
	return entities.DropChance(e, uint8(n))
}

// coolDown keeps a player from using a group of items for some ticks.
func (a *API) coolDown(e *entity.Entity, group string, v any) (bool, error) {
	ticks, ok := nbt.AsInt64(v)
	p, isPlayer := e.Logic.(*entities.Player)
	if ok = ok && isPlayer && group != "" && ticks == int64(int32(ticks)); ok {
		a.game.Entities.SetCooldown(p, key.Key(group), int32(ticks))
	}
	return ok, nil
}

func (a *API) playEffect(e *entity.Entity, v any) (bool, error) {
	n, ok := nbt.AsInt64(v)
	if ok = ok && n == int64(int8(n)); ok {
		a.game.Publisher.Entity(e, &out.EntityStatus{ID: int32(e.ID), Code: registry.EntityEvent{Number: int8(n)}}, true)
	}
	return ok, nil
}

// swing moves the arm of a slot of equipment.
func (a *API) swing(e *entity.Entity, v any) (bool, error) {
	slot, ok := nbt.AsInt64(v)
	arms := [...]uint8{entities.MainHand: out.SwingMain, entities.OffHand: out.SwingOff}
	if ok = ok && slot >= 0 && slot < int64(len(arms)); ok {
		a.game.Publisher.Entity(e, &out.Animation{ID: int32(e.ID), Code: arms[slot]}, true)
	}
	return ok, nil
}

// put moves an entity within its world without a word to other plugins. v is x, y, z, yaw and pitch.
func (a *API) put(e *entity.Entity, v any) (bool, error) {
	list, ok := v.(*nbt.List)
	if _, isPlayer := e.Logic.(*entities.Player); isPlayer || !ok || list.Len() != 5 {
		return false, nil
	}
	var to [5]float64
	for i, x := range list.Items {
		if to[i], ok = nbt.AsFloat64(x); !ok || !finite(to[i]) {
			return false, nil
		}
	}
	l := a.game.Entities.Level(e)
	if l == nil {
		return false, ErrGone
	}
	_, p, r, err := a.place(Loc{W: int32(l.Index), X: to[0], Y: to[1], Z: to[2], Yaw: float32(to[3]), Pitch: float32(to[4])})
	if err == nil {
		a.game.Entities.Move(e, entities.Place{Level: l, Pos: p, Rot: r})
	}
	return true, err
}

const (
	savedRadius  = "ExplosionRadius"
	savedPowered = "powered"
	usualRadius  = 3
	supercharged = 2 // times as strong
)

// blowUp lets a creeper explode.
func (a *API) blowUp(e *entity.Entity, _ any) (bool, error) {
	l := a.game.Entities.Level(e)
	if a.game.Blocks == nil {
		return false, ErrUnsupported
	}
	if l == nil || l.Ents.ByID(e.ID) != e {
		return false, fmt.Errorf("%w: it is in no world", ErrState)
	}
	if a.game.Entities.BlowUp(e) {
		return true, nil
	}
	radius, ok := saved(e).Float64(savedRadius)
	if !ok {
		radius = usualRadius
	}
	if a.extra(e, savedPowered) {
		radius *= supercharged
	}
	if a.game.Blocks.Explode(l, e.Body.Pos, float32(radius), false, true, e, false); e.Removed != entity.Alive {
		return true, nil // whoever heard of it has taken it away
	}
	return true, a.main.EntityRemove(int32(e.ID))
}

// setHome changes where a player wakes up after its death. An empty compound takes the place away.
func (a *API) setHome(e *entity.Entity, v any) (bool, error) {
	p, isPlayer := e.Logic.(*entities.Player)
	c, ok := v.(*nbt.Compound)
	if !isPlayer || !ok {
		return false, nil
	}
	if c.Len() == 0 {
		a.game.Entities.SetHome(p, nil, entities.HomeByPlugin)
		return true, nil
	}
	dimension, _ := c.String("dimension")
	at, _ := c.Get("pos")
	pos, _ := at.([]int32)
	yaw, _ := c.Float64("yaw")
	pitch, _ := c.Float64("pitch")
	forced, _ := c.Bool("forced")
	if len(pos) != 3 || !finite(yaw, pitch) || a.levelNamed(key.Key(dimension)) == nil {
		return false, nil
	}
	a.game.Entities.SetHome(p, &entities.Home{Spot: entities.Spot{Dim: key.Key(dimension), Pos: geom.BlockPos{X: pos[0], Y: pos[1], Z: pos[2]}},
		Rot: geom.Rot{Yaw: float32(yaw), Pitch: float32(pitch)}, Forced: forced}, entities.HomeByPlugin)
	return true, nil
}

// savedState is the block of a falling block, which has a number for plugins and a name in files.
const savedState = "BlockState"

// stateOf reads a block state in one of the forms that files have.
func (a *API) stateOf(v any) (registry.State, bool) {
	c, _ := v.(*nbt.Compound)
	name, plain := v.(string)
	if !plain {
		if name, _ = c.String("Name"); name == "" {
			name, _ = c.String("id")
		}
	}
	id := a.data.ID("minecraft:block", key.Key(name))
	if id == registry.None {
		return 0, false
	}
	block := &a.data.Blocks[id]
	s := block.Default
	properties, ok := c.Compound("Properties")
	if !ok {
		properties, _ = c.Compound("properties")
	}
	for property, v := range properties.All() {
		if word, ok := v.(string); ok {
			s, _ = block.With(s, property, word)
		}
	}
	return s, true
}
