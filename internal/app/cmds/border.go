package cmds

import (
	"math"
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
)

// Border is the world border of a level.
type Border struct {
	X, Z      float64
	Size      float64 // now
	Target    float64 // the size it grows or shrinks to
	Ticks     int64   // until it has that size
	Damage    float64 // per second and block beyond the buffer
	Buffer    float64
	Warn      int32 // blocks
	WarnTicks int32
}

type Borders interface {
	Border(*tick.Level) Border
	SetBorder(*tick.Level, Border)
}

const (
	largestBorder  = 5.9999968e7
	farthestBorder = 2.9999984e7
)

func (c *Commands) addBorder() {
	if c.env.Borders == nil {
		return
	}
	size := func() *command.Node {
		run := c.onBorder(c.resize)
		return command.Arg("distance", command.Double(-largestBorder, largestBorder)).Do(run).Then(
			command.Arg("time", command.Time(0)).Do(run))
	}
	c.add(builtin("worldborder", command.Gamemaster).Then(
		command.Word("add").Then(size()),
		command.Word("set").Then(size()),
		command.Word("center").Then(command.Arg("pos", command.Vec2(c.env.Data)).Do(c.onBorder(c.center))),
		command.Word("damage").Then(
			command.Word("amount").Then(command.Arg("damagePerBlock", command.Float(0)).Do(c.onBorder(c.borderDamage))),
			command.Word("buffer").Then(command.Arg("distance", command.Float(0)).Do(c.onBorder(c.borderBuffer)))),
		command.Word("get").Do(c.onBorder(func(src *Source, _ *command.Context, b *Border) (int, error) {
			c.answer(src, "commands.worldborder.get", fixed(b.Size, 0))
			return int(math.Floor(b.Size + 0.5)), nil
		})),
		command.Word("warning").Then(
			command.Word("distance").Then(command.Arg("distance", command.Int(0)).Do(c.onBorder(c.borderWarning))),
			command.Word("time").Then(command.Arg("time", command.Time(0)).Do(c.onBorder(c.borderWarningTime))))))
}

// onBorder runs a command on the border of the level. A changed border is stored before the source reads about it.
func (c *Commands) onBorder(run func(*Source, *command.Context, *Border) (int, error)) command.Run {
	return c.inLevel(func(src *Source, line *command.Context) (int, error) {
		b := c.env.Borders.Border(src.Level)
		return run(src, line, &b)
	})
}

func (c *Commands) resize(src *Source, line *command.Context, b *Border) (int, error) {
	size := command.Value[float64](line, "distance")
	time, timed := command.Optional[int32](line, "time")
	ticks := int64(time)
	if line.Has("add") {
		size += b.Size
		if timed {
			ticks += b.Ticks
		}
	}
	old := b.Size
	switch {
	case size == old:
		return 0, command.Fail("commands.worldborder.set.failed.nochange")
	case size < 1:
		return 0, command.Fail("commands.worldborder.set.failed.small")
	case size > largestBorder:
		return 0, command.Fail("commands.worldborder.set.failed.big", largestBorder)
	}
	b.Target, b.Ticks = size, ticks
	if ticks == 0 {
		b.Size = size
	}
	c.env.Borders.SetBorder(src.Level, *b)
	switch {
	case ticks == 0:
		c.report(src, "commands.worldborder.set.immediate", fixed(size, 1))
	case size > old:
		c.report(src, "commands.worldborder.set.grow", fixed(size, 1), seconds(ticks))
	default:
		c.report(src, "commands.worldborder.set.shrink", fixed(size, 1), seconds(ticks))
	}
	return int(size - old), nil
}

func (c *Commands) center(src *Source, line *command.Context, b *Border) (int, error) {
	at := command.Value[command.Position](line, "pos").Resolve(src.origin())
	switch {
	case at.X == b.X && at.Z == b.Z:
		return 0, command.Fail("commands.worldborder.center.failed")
	case !(math.Abs(at.X) <= farthestBorder && math.Abs(at.Z) <= farthestBorder): // or no number
		return 0, command.Fail("commands.worldborder.set.failed.far", farthestBorder)
	}
	b.X, b.Z = at.X, at.Z
	c.env.Borders.SetBorder(src.Level, *b)
	c.report(src, "commands.worldborder.center.success", fixed(at.X, 2), fixed(at.Z, 2))
	return 0, nil
}

func (c *Commands) borderDamage(src *Source, line *command.Context, b *Border) (int, error) {
	damage := command.Value[float32](line, "damagePerBlock")
	if b.Damage == float64(damage) {
		return 0, command.Fail("commands.worldborder.damage.amount.failed")
	}
	b.Damage = float64(damage)
	c.env.Borders.SetBorder(src.Level, *b)
	c.report(src, "commands.worldborder.damage.amount.success", fixed(b.Damage, 2))
	return int(damage), nil
}

func (c *Commands) borderBuffer(src *Source, line *command.Context, b *Border) (int, error) {
	buffer := command.Value[float32](line, "distance")
	if b.Buffer == float64(buffer) {
		return 0, command.Fail("commands.worldborder.damage.buffer.failed")
	}
	b.Buffer = float64(buffer)
	c.env.Borders.SetBorder(src.Level, *b)
	c.report(src, "commands.worldborder.damage.buffer.success", fixed(b.Buffer, 2))
	return int(buffer), nil
}

func (c *Commands) borderWarning(src *Source, line *command.Context, b *Border) (int, error) {
	blocks := command.Value[int32](line, "distance")
	if b.Warn == blocks {
		return 0, command.Fail("commands.worldborder.warning.distance.failed")
	}
	b.Warn = blocks
	c.env.Borders.SetBorder(src.Level, *b)
	c.report(src, "commands.worldborder.warning.distance.success", blocks)
	return int(blocks), nil
}

func (c *Commands) borderWarningTime(src *Source, line *command.Context, b *Border) (int, error) {
	ticks := command.Value[int32](line, "time")
	if b.WarnTicks == ticks {
		return 0, command.Fail("commands.worldborder.warning.time.failed")
	}
	b.WarnTicks = ticks
	c.env.Borders.SetBorder(src.Level, *b)
	c.report(src, "commands.worldborder.warning.time.success", seconds(int64(ticks)))
	return int(ticks), nil
}

func seconds(ticks int64) string { return fixed(float64(ticks)/20, 2) }

// fixed rounds halves away from zero, as Java does.
func fixed(v float64, digits int) string {
	scale := math.Pow10(digits)
	return strconv.FormatFloat(math.Round(v*scale)/scale, 'f', digits, 64)
}
