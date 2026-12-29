package cmds

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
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

func (c *Commands) addPlace() {
	if c.env.Templates == nil {
		return
	}
	run := c.inLevel(c.placeTemplate)
	arg := func(name string, t command.Type, more ...*command.Node) *command.Node {
		return command.Arg(name, t).Do(run).Then(more...)
	}
	place := builtin("place", command.Gamemaster).Then(command.Word("template").Then(
		arg("template", command.Named(c.env.Templates.Names), arg("pos", command.BlockPos(), arg("rotation", command.TemplateTurns(), arg("mirror", command.TemplateMirrors(),
			arg("integrity", command.Float(0, 1), arg("seed", command.Int(), command.Word("strict").Do(run)))))))))
	c.add(place)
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
