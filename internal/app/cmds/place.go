package cmds

import (
	"errors"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/structure"
)

// Templates are the structures by name.
type Templates interface {
	Names() []key.Key
	// Template calls done on the tick goroutine, maybe later, and with nil when there is no such structure.
	Template(name key.Key, done func(*structure.Structure))
	// Lay puts a structure down. What does not fit into this tick follows in the next ones.
	Lay(l *tick.Level, s *structure.Structure, how structure.Order)
}

// Painter has the game itself put something into a world, which takes a while.
type Painter interface {
	// Paint calls done on the tick goroutine once it is there, or why not: ErrNoRoom, ErrUnsaved or something else.
	Paint(l *tick.Level, what port.Painting, done func(error))
}

// ErrNoRoom means that the game does not want to put something there.
var ErrNoRoom = errors.New("the game finds no way to do it")

func (c *Commands) addPlace() {
	place := builtin("place", command.Gamemaster)
	if c.env.Painter != nil {
		c.addPainting(place)
	}
	if c.env.Templates != nil {
		run := c.inLevel(c.placeTemplate)
		arg := func(name string, t command.Type, more ...*command.Node) *command.Node {
			return command.Arg(name, t).Do(run).Then(more...)
		}
		place.Then(command.Word("template").Then(
			arg("template", command.Named(c.env.Templates.Names), arg("pos", command.BlockPos(), arg("rotation", command.TemplateTurns(), arg("mirror", command.TemplateMirrors(),
				arg("integrity", command.Float(0, 1), arg("seed", command.Int(), command.Word("strict").Do(run)))))))))
	}
	if len(place.Children) > 0 {
		c.add(place)
	}
}

func (c *Commands) addPainting(place *command.Node) {
	d := c.env.Data
	// Since 26.4 structures and pools are entries of a registry.
	others := "resource_key"
	if !command.HasType(d, "resource_key") {
		others = "resource"
	}
	files := func(folder string) func() []key.Key { return func() []key.Key { return c.fileNames(folder, ".json") } }
	unknown := func(key string) string {
		if !c.env.Lang.Has(key) {
			return ""
		}
		return key
	}
	features := command.Filed("resource_key", "minecraft:worldgen/configured_feature", unknown("commands.place.feature.invalid"), files("worldgen/configured_feature"))
	if command.HasType(d, "feature") { // since 26.3
		features = c.writtenFeatures()
	}
	feature := c.inLevel(func(src *Source, line *command.Context) (int, error) {
		what := port.Painting{Kind: port.Feature}
		switch v := command.Value[any](line, "feature").(type) {
		case key.Key:
			what.Name = v
		case *nbt.Compound:
			what.Written = v
		}
		return c.paint(src, line, "pos", "feature", what)
	})
	structure := c.inLevel(func(src *Source, line *command.Context) (int, error) {
		return c.paint(src, line, "pos", "structure", port.Painting{Kind: port.Structure, Name: command.Value[key.Key](line, "structure")})
	})
	jigsaw := c.inLevel(func(src *Source, line *command.Context) (int, error) {
		return c.paint(src, line, "position", "jigsaw", port.Painting{Kind: port.Jigsaw, Name: command.Value[key.Key](line, "pool"),
			Target: command.Value[key.Key](line, "target"), Depth: command.Value[int32](line, "max_depth")})
	})
	place.Then(
		command.Word("feature").Then(command.Arg("feature", features).Do(feature).Then(
			command.Arg("pos", command.BlockPos()).Do(feature))),
		command.Word("jigsaw").Then(command.Arg("pool", command.Filed(others, "minecraft:worldgen/template_pool", unknown("commands.place.jigsaw.invalid"), files("worldgen/template_pool"))).Then(
			command.Arg("target", command.Key()).Then(command.Arg("max_depth", command.Int(1, 20)).Do(jigsaw).Then(command.Arg("position", command.BlockPos()).Do(jigsaw))))),
		command.Word("structure").Then(command.Arg("structure", command.Filed(others, "minecraft:worldgen/structure", unknown("commands.place.structure.invalid"), files("worldgen/structure"))).Do(structure).Then(
			command.Arg("pos", command.BlockPos()).Do(structure))))
}

// writtenFeatures are the names of features and what a line writes out. The value is a key.Key or an *nbt.Compound, which only the game can read.
func (c *Commands) writtenFeatures() command.Type {
	doc := c.written("feature", "", "worldgen/feature", func(v any, _ ...string) (any, error) {
		switch v := v.(type) {
		case key.Key:
			return v, nil
		case *nbt.Compound:
			if c.env.PaintsWritten {
				return v, nil
			}
			return nil, errors.New("only the names of features can be used here")
		}
		return nil, errors.New("Not a map: " + nbt.Sorted(v))
	})
	doc.Context = ""
	return command.Documents(doc)
}

// paint has the game put something down. The answer comes when it is there.
func (c *Commands) paint(src *Source, line *command.Context, place, kind string, what port.Painting) (int, error) {
	at, err := c.spot(src, line, place)
	if err != nil {
		return 0, err
	}
	what.At = at
	return c.awaits(src, line.Line, func(done func(ending)) {
		c.env.Painter.Paint(src.Level, what, func(err error) {
			done(func(src *Source) (int, error) {
				var wrong port.ErrWritten
				switch {
				case errors.As(err, &wrong):
					return 0, command.Fail("argument.resource_or_id.failed_to_parse", string(wrong))
				case errors.Is(err, port.ErrUnsaved):
					return 0, command.Fail("argument.pos.unloaded")
				case errors.Is(err, ErrNoRoom):
					return 0, command.Fail("commands.place." + kind + ".failed")
				case err != nil:
					return 0, err
				case what.Kind == port.Jigsaw:
					c.report(src, "commands.place.jigsaw.success", at.X, at.Y, at.Z)
				case what.Written != nil:
					c.report(src, "commands.place.feature.success.inline", at.X, at.Y, at.Z)
				default:
					c.report(src, "commands.place."+kind+".success", what.Name, at.X, at.Y, at.Z)
				}
				return 1, nil
			})
		})
	})
}

// spot is where something is placed: at a loaded position, or where the source is.
func (c *Commands) spot(src *Source, line *command.Context, name string) (geom.BlockPos, error) {
	if _, ok := command.Optional[command.Position](line, name); ok {
		return c.loaded(src, line, name)
	}
	return command.BlockAt(src.Pos), nil
}

func (c *Commands) placeTemplate(src *Source, line *command.Context) (int, error) {
	name := command.Value[key.Key](line, "template")
	at, err := c.spot(src, line, "pos")
	if err != nil {
		return 0, err
	}
	how := structure.Order{At: at, Integrity: 1, Strict: line.Has("strict"), Bodies: true}
	if v, ok := command.Optional[uint8](line, "rotation"); ok {
		how.Pose.Turn = structure.Turn(v)
	}
	if v, ok := command.Optional[uint8](line, "mirror"); ok {
		how.Pose.Mirror = structure.Mirror(v)
	}
	if v, ok := command.Optional[float32](line, "integrity"); ok {
		how.Integrity = v
	}
	if v, ok := command.Optional[int32](line, "seed"); ok {
		how.Seed = int64(v)
	}
	level := src.Level
	return c.awaits(src, line.Line, func(done func(ending)) {
		c.env.Templates.Template(name, func(s *structure.Structure) {
			done(func(src *Source) (int, error) {
				if s == nil {
					return 0, command.Fail("commands.place.template.invalid", name)
				}
				low, high := how.Pose.Box(s.Size)
				switch {
				case len(s.Cells)+len(s.Bodies) == 0:
					return 0, command.Fail("commands.place.template.failed")
				case !slices.Contains(c.env.Levels(), level) || !chunksLoaded(level, shifted(low, at), shifted(high, at)):
					return 0, command.Fail("argument.pos.unloaded")
				}
				c.env.Templates.Lay(level, s, how)
				c.report(src, "commands.place.template.success", name, at.X, at.Y, at.Z)
				return 1, nil
			})
		})
	})
}
