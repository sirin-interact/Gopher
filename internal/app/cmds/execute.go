package cmds

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func (c *Commands) addExecute() {
	d := c.env.Data
	x := builtin("execute", command.Gamemaster)
	turn := func(name string, t command.Type, change func(*Source, *command.Context) error) *command.Node {
		return command.Arg(name, t).Via(x, c.turn(change))
	}
	targets := func(change func(*Source, *entity.Entity)) *command.Node {
		return command.Arg("targets", command.Entities(d)).Via(x, c.each(func(s *Source, _ *command.Context, e *entity.Entity) { change(s, e) }))
	}
	x.Then(command.Word("run").To(c.root))
	c.addConditions(x)
	x.Then(
		command.Word("as").Then(targets(c.become)),
		command.Word("at").Then(targets(func(s *Source, e *entity.Entity) { s.Level, s.Pos, s.Rot = c.levelOf(e), e.Body.Pos, e.Body.Rot })),
		command.Word("align").Then(turn("axes", command.Swizzle(), align)),
		command.Word("anchored").Then(turn("anchor", command.Anchors(), func(s *Source, line *command.Context) error {
			s.eyes, s.eye = command.Value[uint8](line, "anchor") == 1, c.eye(s.Body)
			return nil
		})),
		command.Word("facing").Then(
			turn("pos", command.Vec3(), func(s *Source, line *command.Context) error {
				s.face(command.Value[command.Position](line, "pos").Resolve(s.origin()))
				return nil
			}),
			command.Word("entity").Then(command.Arg("targets", command.Entities(d)).Then(
				command.Arg("anchor", command.Anchors()).Via(x, c.each(func(s *Source, line *command.Context, e *entity.Entity) {
					at := e.Body.Pos
					if command.Value[uint8](line, "anchor") == 1 {
						at.Y += c.eye(e)
					}
					s.face(at)
				}))))),
		command.Word("in").Then(turn("dimension", command.Dimensions(c.dimensions), c.enter)),
		command.Word("positioned").Then(
			turn("pos", command.Vec3(), func(s *Source, line *command.Context) error {
				s.Pos, s.eyes = command.Value[command.Position](line, "pos").Resolve(s.origin()), false
				return nil
			}),
			command.Word("as").Then(targets(func(s *Source, e *entity.Entity) { s.Pos = e.Body.Pos })),
			command.Word("over").Then(turn("heightmap", command.Heightmaps(), over))),
		command.Word("rotated").Then(
			turn("rot", command.Rotations(), func(s *Source, line *command.Context) error {
				s.Rot = command.Value[command.Rotation](line, "rot").Resolve(s.Rot)
				return nil
			}),
			command.Word("as").Then(targets(func(s *Source, e *entity.Entity) { s.Rot = e.Body.Rot }))))
	x.Then(c.on(x))
	if c.env.Spawner != nil {
		x.Then(command.Word("summon").Then(command.Arg("entity", command.Entry(d, "minecraft:entity_type")).Hint(command.Summonable(d)).Via(x, c.turn(c.summonRunner))))
	}
	c.addStore(x)
	c.add(x)
}

// on leads to entities that have something to do with the one that runs the line.
func (c *Commands) on(x *command.Node) *command.Node {
	on, relations := command.Word("on"), []string{"passengers", "vehicle"}
	if c.env.Related != nil {
		relations = append(relations, "attacker", "controller", "leasher", "origin", "owner", "target")
	}
	for _, relation := range relations {
		on.Then(command.Word(relation).Via(x, c.fork(func(src *Source, _ *command.Context, next func(Source)) error {
			for _, e := range c.related(src.Body, relation) {
				s := *src
				c.become(&s, e)
				next(s)
			}
			return nil
		})))
	}
	return on
}

// each is a step for every entity the argument targets finds.
func (c *Commands) each(change func(s *Source, line *command.Context, e *entity.Entity)) command.Step {
	return c.fork(func(src *Source, line *command.Context, next func(Source)) error {
		for _, e := range c.search(src, command.Value[*command.Selector](line, "targets")).run(src) {
			s := *src
			change(&s, line, e)
			next(s)
		}
		return nil
	})
}

func align(s *Source, line *command.Context) error {
	axes := command.Value[command.Axes](line, "axes")
	for i, v := range [...]*float64{&s.Pos.X, &s.Pos.Y, &s.Pos.Z} {
		if axes>>i&1 != 0 {
			*v = math.Floor(*v)
		}
	}
	return nil
}

// face turns the source towards a point, as seen from its anchor.
func (s *Source) face(at geom.Vec3) {
	from := s.Pos
	from.Y += s.origin().Eye
	s.Rot = lookAt(from, at)
}

func (c *Commands) dimensions() []key.Key {
	var names []key.Key
	for _, l := range c.env.Levels() {
		names = append(names, l.Dim.Key)
	}
	return names
}

// enter goes to the place in another dimension that a portal would lead to.
func (c *Commands) enter(s *Source, line *command.Context) error {
	name, levels := command.Value[key.Key](line, "dimension"), c.env.Levels()
	i := slices.IndexFunc(levels, func(l *tick.Level) bool { return l.Dim.Key == name })
	if i < 0 {
		return command.Fail("argument.dimension.invalid", name)
	}
	if s.Level != nil {
		scale := coordinateScale(s.Level) / coordinateScale(levels[i])
		s.Pos.X *= scale
		s.Pos.Z *= scale
	}
	s.Level = levels[i]
	return nil
}

func coordinateScale(l *tick.Level) float64 {
	if l.Dim.Coord == 0 {
		return 1
	}
	return l.Dim.Coord
}

// heightmaps are the maps behind command.HeightmapNames.
var heightmaps = [...]uint8{world.WorldSurface, world.OceanFloor, world.MotionBlocking, world.MotionBlockingNoLeaves}

func over(s *Source, line *command.Context) error {
	at := geom.BlockPos{X: int32(command.Floor(s.Pos.X)), Z: int32(command.Floor(s.Pos.Z))}
	var column *world.Column
	if s.Level != nil {
		column = s.Level.Blocks.Column(at.Chunk())
	}
	if column == nil {
		return command.Fail("argument.pos.unloaded")
	}
	s.Pos.Y = float64(column.Height(heightmaps[command.Value[uint8](line, "heightmap")], at.X, at.Z))
	return nil
}

// related returns the entities a relation leads to from e, which may be nil.
func (c *Commands) related(e *entity.Entity, relation string) []*entity.Entity {
	if e == nil {
		return nil
	}
	var found []*entity.Entity
	near := func(ids ...entity.ID) {
		if l := c.levelOf(e); l != nil {
			for _, id := range ids {
				found = append(found, l.Ents.ByID(id))
			}
		}
	}
	switch relation {
	case "passengers":
		near(e.Riders...)
	case "vehicle":
		near(e.Vehicle)
	default:
		found = slices.Clone(c.env.Related(e, relation))
	}
	return slices.DeleteFunc(found, func(o *entity.Entity) bool { return o == nil || o.Removed != entity.Alive })
}

// summonRunner makes an entity that runs the rest of the line.
func (c *Commands) summonRunner(s *Source, line *command.Context) error {
	if !c.spend() {
		return errVoid
	}
	e, err := c.spawn(s, command.Value[registry.ID](line, "entity"), s.Pos, nil)
	if err == nil {
		c.become(s, e)
	}
	return err
}
