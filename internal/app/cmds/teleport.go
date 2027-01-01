package cmds

import (
	"math"
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Mover moves entities at once, between levels if needed.
type Mover interface {
	// Teleport returns the entity at its new place, which is another one if it had to change the level,
	// or nil when it cannot go there or a plugin refused.
	Teleport(e *entity.Entity, to Place) *entity.Entity
}

// Place is where an entity goes, always in absolute numbers. Relative says which of them were given as offsets, so that
// clients can move on smoothly: 1 x, 2 y, 4 z, 8 yaw, 16 pitch and 32, 64, 128 for the speed along x, y and z.
type Place struct {
	Level    *tick.Level
	Pos      geom.Vec3
	Rot      geom.Rot
	Relative int32
}

const (
	relativeYaw   = 8
	relativePitch = 16
	relativeRise  = 64 // the speed along y
	// farthest is where positions stop to be valid, on both sides of the middle.
	farthest = 30_000_000
	highest  = 20_000_000
)

func (c *Commands) addTeleport() {
	if c.env.Mover == nil {
		return
	}
	d := c.env.Data
	place, somebody := c.do(c.teleportTo), c.do(c.teleportToEntity)
	location := func() *command.Node { return command.Arg("location", command.Vec3()).Do(place) }
	destination := func() *command.Node { return command.Arg("destination", command.Entity(d)).Do(somebody) }
	teleport := builtin("teleport", command.Gamemaster).Then(
		location(),
		destination(),
		command.Arg("targets", command.Entities(d)).Then(
			location().Then(
				command.Arg("rotation", command.Rotations()).Do(place),
				command.Word("facing").Then(
					command.Word("entity").Then(
						command.Arg("facingEntity", command.Entity(d)).Do(place).Then(
							command.Arg("facingAnchor", command.Anchors()).Do(place))),
					command.Arg("facingLocation", command.Vec3()).Do(place))),
			destination()))
	c.add(teleport, shortcut("tp", teleport))
}

func (c *Commands) teleportTo(src *Source, line *command.Context) (int, error) {
	targets, err := c.entitiesOrSelf(src, line, "targets")
	if err != nil {
		return 0, err
	}
	location := command.Value[command.Position](line, "location")
	pos := location.Resolve(src.origin())
	face, err := c.facing(src, line)
	if err != nil {
		return 0, err
	}
	turn, turned := command.Optional[command.Rotation](line, "rotation")
	moved, err := c.moveAll(targets, func(e *entity.Entity) Place {
		to := Place{Level: src.Level, Pos: pos, Rot: e.Body.Rot, Relative: relativeYaw | relativePitch}
		switch {
		case turned:
			to.Rot, to.Relative = turn.Resolve(src.Rot), relativeTurn(turn)
		case face != nil:
			to.Rot, to.Relative = lookAt(pos, *face), 0
		}
		to.Relative |= relativeMove(location)
		if src.Level != nil && e.Dim != src.Level.Dim.Key {
			to.Relative &^= 1 | 2 | 4 // the place itself is another one there
		}
		return to
	})
	if len(moved) == 0 {
		return 0, err
	}
	key, who := c.about(src, "commands.teleport.success.location", moved)
	c.report(src, key, who, sixDigits(pos.X), sixDigits(pos.Y), sixDigits(pos.Z))
	return len(moved), nil
}

func relativeTurn(r command.Rotation) int32 {
	var flags int32
	if r.Yaw.Relative {
		flags |= relativeYaw
	}
	if r.Pitch.Relative {
		flags |= relativePitch
	}
	return flags
}

// relativeMove also keeps the speed along the axes that were given as offsets.
func relativeMove(p command.Position) int32 {
	var flags int32
	for i, axis := range [...]command.Coordinate{p.X, p.Y, p.Z} {
		if axis.Relative {
			flags |= 1<<i | 32<<i
		}
	}
	return flags
}

// facing returns the point the entities have to look at, or nil.
func (c *Commands) facing(src *Source, line *command.Context) (*geom.Vec3, error) {
	if p, ok := command.Optional[command.Position](line, "facingLocation"); ok {
		at := p.Resolve(src.origin())
		return &at, nil
	}
	if _, ok := command.Optional[*command.Selector](line, "facingEntity"); !ok {
		return nil, nil
	}
	e, err := c.entity(src, line, "facingEntity")
	if err != nil {
		return nil, err
	}
	at := e.Body.Pos
	if anchor, _ := command.Optional[uint8](line, "facingAnchor"); anchor == 1 {
		at.Y += c.eye(e)
	}
	return &at, nil
}

func lookAt(from, to geom.Vec3) geom.Rot {
	x, y, z := to.X-from.X, to.Y-from.Y, to.Z-from.Z
	return geom.Rot{
		Yaw:   float32(wrapDegrees(math.Atan2(z, x)*180/math.Pi - 90)),
		Pitch: float32(wrapDegrees(-math.Atan2(y, math.Hypot(x, z)) * 180 / math.Pi)),
	}
}

func (c *Commands) teleportToEntity(src *Source, line *command.Context) (int, error) {
	targets, err := c.entitiesOrSelf(src, line, "targets")
	if err != nil {
		return 0, err
	}
	goal, err := c.entity(src, line, "destination")
	if err != nil {
		return 0, err
	}
	to := Place{Level: c.levelOf(goal), Pos: goal.Body.Pos, Rot: goal.Body.Rot}
	moved, err := c.moveAll(targets, func(*entity.Entity) Place { return to })
	if len(moved) == 0 {
		return 0, err
	}
	key, who := c.about(src, "commands.teleport.success.entity", moved)
	c.report(src, key, who, c.nameFor(src, goal))
	return len(moved), nil
}

func (c *Commands) levelOf(e *entity.Entity) *tick.Level { return c.levelNamed(e.Dim) }

// levelNamed returns the level of a dimension, or nil.
func (c *Commands) levelNamed(name key.Key) *tick.Level {
	for _, l := range c.env.Levels() {
		if l.Dim.Key == name {
			return l
		}
	}
	return nil
}

func inBounds(p geom.Vec3) bool {
	return p.X >= -farthest && p.X < farthest && p.Z >= -farthest && p.Z < farthest && p.Y >= -highest && p.Y < highest
}

const loadEffort = 1 << 14 // for a chunk that is read or made while everybody waits, 256 of them for a usual line

// reach counts the work to load the chunk where an entity is about to appear. Players do not wait for theirs.
func (c *Commands) reach(l *tick.Level, at geom.Vec3) bool {
	return l.Blocks.Column(command.BlockAt(at).Chunk()) != nil || c.work(loadEffort)
}

// moveAll returns the entities that arrived.
func (c *Commands) moveAll(targets []*entity.Entity, place func(*entity.Entity) Place) ([]*entity.Entity, error) {
	var moved []*entity.Entity
	for e := range c.present(targets) {
		to := place(e)
		if to.Level == nil || !inBounds(to.Pos) {
			return nil, command.Fail("commands.teleport.invalidPosition")
		}
		_, player := c.env.Players.Of(e)
		if !player && e.Removed != entity.Alive { // it goes nowhere, but the answer is the same
			moved = append(moved, e)
			continue
		} else if !player && !c.reach(to.Level, to.Pos) {
			return nil, errVoid
		}
		away, v := e.Dim != to.Level.Dim.Key, e.Body.Vel
		to.Rot = geom.Rot{Yaw: float32(wrapDegrees(float64(to.Rot.Yaw))), Pitch: float32(wrapDegrees(float64(to.Rot.Pitch)))}
		if arrived := c.env.Mover.Teleport(e, to); arrived != nil {
			switch {
			case player:
			case !away:
				arrived.Body.OnGround, arrived.Next.OnGround = true, true // wherever that is
			case to.Relative&relativeRise != 0: // it goes on upwards or falls on only in another world
				arrived.Body.Vel.Y, arrived.Next.Vel.Y = v.Y, v.Y
			}
			moved = append(moved, arrived)
		}
	}
	return moved, nil
}

func sixDigits(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }
