package cmds

import (
	"math"
	"math/rand/v2"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Rule describes a game rule. Switches use 0 and 1.
type Rule struct {
	Name     key.Key
	Switch   bool
	Min, Max int32
	Default  int32
}

type Rules interface {
	Rules() []Rule // in the order of the registry
	Rule(l *tick.Level, name key.Key) int32
	SetRule(l *tick.Level, name key.Key, value int32)
}

type Sky uint8

const (
	Clear Sky = iota
	Rain
	Thunder
)

type Weather interface {
	SetWeather(l *tick.Level, sky Sky, ticks int32)
}

// Difficulty is a number from 0, peaceful, to 3, hard.
type Difficulty interface {
	Difficulty(*tick.Level) uint8
	SetDifficulty(*tick.Level, uint8)
}

type Spawns interface {
	WorldSpawn(*tick.Level) geom.BlockPos
	SetWorldSpawn(l *tick.Level, at geom.BlockPos, look geom.Rot)
	SetSpawn(p Player, l *tick.Level, at geom.BlockPos, look geom.Rot)
}

func (c *Commands) addWorld() {
	if c.env.Rules != nil {
		c.addRules()
	}
	if c.env.Weather != nil {
		weather := builtin("weather", command.Gamemaster)
		for sky, name := range skies {
			run := c.inLevel(func(src *Source, line *command.Context) (int, error) { return c.weather(src, line, Sky(sky)) })
			weather.Then(command.Word(name).Do(run).Then(command.Arg("duration", command.Time(1)).Do(run)))
		}
		c.add(weather)
	}
	if c.env.Difficulty != nil {
		difficulty := builtin("difficulty", command.Gamemaster).Do(c.inLevel(func(src *Source, _ *command.Context) (int, error) {
			now := c.env.Difficulty.Difficulty(src.Level)
			c.answer(src, "commands.difficulty.query", difficultyName(now))
			return int(now), nil
		}))
		for value, name := range difficulties {
			difficulty.Then(command.Word(name).Do(c.inLevel(func(src *Source, _ *command.Context) (int, error) {
				return c.difficulty(src, uint8(value))
			})))
		}
		c.add(difficulty)
	}
	if c.env.Spawns != nil {
		c.addSpawns()
	}
	if c.env.Seed != nil {
		c.add(builtin("seed", command.Gamemaster).Do(c.inLevel(c.seed)))
	}
}

// inLevel is do for commands that ask about or change a level.
func (c *Commands) inLevel(run func(*Source, *command.Context) (int, error)) command.Run {
	return c.do(func(src *Source, line *command.Context) (int, error) {
		if src.Level == nil {
			return 0, command.Fail("argument.pos.unloaded")
		}
		return run(src, line)
	})
}

func (c *Commands) addRules() {
	node := builtin("gamerule", command.Gamemaster)
	for _, r := range c.env.Rules.Rules() {
		value := command.Int(r.Min, r.Max)
		switch {
		case r.Switch:
			value = command.Bool()
		case r.Max == math.MaxInt32:
			value = command.Int(r.Min)
		}
		query := c.inLevel(func(src *Source, _ *command.Context) (int, error) {
			now := c.env.Rules.Rule(src.Level, r.Name)
			c.answer(src, "commands.gamerule.query", short(r.Name), r.show(now))
			return int(now), nil
		})
		set := c.inLevel(func(src *Source, line *command.Context) (int, error) { return c.setRule(src, line, r) })
		for _, name := range [...]string{short(r.Name), string(r.Name)} {
			node.Then(command.Word(name).Do(query).Then(command.Arg("value", value).Do(set)))
		}
	}
	c.add(node)
}

// Changes hears of what a source changes in a level.
type Changes interface {
	// Ruling returns the value that a game rule gets, or false when it stays as it is.
	Ruling(src *Source, l *tick.Level, r Rule, value int32) (int32, bool)
	Hardening(src *Source, l *tick.Level, difficulty uint8)
}

// short leaves the default namespace out.
func short(k key.Key) string { return strings.TrimPrefix(string(k), vanillaSpace) }

func (r *Rule) show(value int32) string {
	if r.Switch {
		return strconv.FormatBool(value != 0)
	}
	return strconv.Itoa(int(value))
}

func (c *Commands) setRule(src *Source, line *command.Context, r Rule) (int, error) {
	value, whole := command.Optional[int32](line, "value")
	if on, ok := command.Optional[bool](line, "value"); !whole && ok && on {
		value = 1
	}
	if c.env.Rules.Rule(src.Level, r.Name) == value {
		if err := c.unchanged("commands.gamerule.not_set", short(r.Name), r.show(value)); err != nil {
			return 0, err
		}
	}
	if c.env.Changes != nil {
		now, ok := c.env.Changes.Ruling(src, src.Level, r, value)
		if !ok {
			return 0, nil
		}
		value = now
	}
	c.env.Rules.SetRule(src.Level, r.Name, value)
	c.report(src, "commands.gamerule.set", short(r.Name), r.show(value))
	return int(value), nil
}

var skies = [...]string{"clear", "rain", "thunder"}

// skyTicks is how long the weather lasts when no duration was given: at least the first number, less than the sum.
var skyTicks = [...][2]int32{{12000, 168001}, {12000, 12001}, {3600, 12001}}

func (c *Commands) weather(src *Source, line *command.Context, sky Sky) (int, error) {
	ticks, given := command.Optional[int32](line, "duration")
	result := int(ticks)
	if !given {
		ticks, result = skyTicks[sky][0]+rand.Int32N(skyTicks[sky][1]), -1
	}
	c.env.Weather.SetWeather(src.Level, sky, ticks)
	c.report(src, "commands.weather.set."+skies[sky])
	return result, nil
}

var difficulties = [...]string{"peaceful", "easy", "normal", "hard"}

func difficultyName(d uint8) text.Text {
	return command.Translate("options.difficulty." + difficulties[min(int(d), len(difficulties)-1)])
}

// namesDifficulties is the protocol from which on also a failure shows the name of a difficulty, and no longer its id.
const namesDifficulties = 776

func (c *Commands) difficulty(src *Source, value uint8) (int, error) {
	if c.env.Difficulty.Difficulty(src.Level) == value {
		if c.env.Data.Version.Protocol < namesDifficulties {
			return 0, command.Fail("commands.difficulty.failure", difficulties[value])
		}
		return 0, command.Fail("commands.difficulty.failure", difficultyName(value))
	}
	if c.env.Changes != nil {
		c.env.Changes.Hardening(src, src.Level, value)
	}
	c.env.Difficulty.SetDifficulty(src.Level, value)
	c.report(src, "commands.difficulty.success", difficultyName(value))
	return 0, nil
}

func (c *Commands) addSpawns() {
	world, own := c.inLevel(c.setWorldSpawn), c.inLevel(c.setSpawn)
	c.add(
		builtin("setworldspawn", command.Gamemaster).Do(world).Then(
			command.Arg("pos", command.BlockPos()).Do(world).Then(
				command.Arg("rotation", command.Rotations()).Do(world))),
		builtin("spawnpoint", command.Gamemaster).Do(own).Then(
			command.Arg("targets", command.Players(c.env.Data)).Do(own).Then(
				command.Arg("pos", command.BlockPos()).Do(own).Then(
					command.Arg("rotation", command.Rotations()).Do(own)))))
}

// spawnPlace reads where a spawn point should be and where players look there.
func spawnPlace(src *Source, line *command.Context) (geom.BlockPos, geom.Rot, error) {
	at := src.Pos
	if p, ok := command.Optional[command.Position](line, "pos"); ok {
		at = p.Resolve(src.origin())
	}
	if !inBounds(at) {
		return geom.BlockPos{}, geom.Rot{}, command.Fail("argument.pos.outofbounds")
	}
	var look geom.Rot
	if r, ok := command.Optional[command.Rotation](line, "rotation"); ok {
		look = r.Resolve(src.Rot)
	}
	look.Yaw = float32(wrapDegrees(float64(look.Yaw)))
	look.Pitch = min(max(look.Pitch, -90), 90)
	return command.BlockAt(at), look, nil
}

func (c *Commands) setWorldSpawn(src *Source, line *command.Context) (int, error) {
	at, look, err := spawnPlace(src, line)
	if err != nil {
		return 0, err
	}
	c.env.Spawns.SetWorldSpawn(src.Level, at, look)
	c.report(src, "commands.setworldspawn.success", at.X, at.Y, at.Z, look.Yaw, look.Pitch, src.Level.Dim.Key)
	return 1, nil
}

func (c *Commands) setSpawn(src *Source, line *command.Context) (int, error) {
	targets, err := c.playersOrSelf(src, line, "targets")
	if err != nil {
		return 0, err
	}
	at, look, err := spawnPlace(src, line)
	if err != nil {
		return 0, err
	}
	for p := range playing(targets) {
		c.env.Spawns.SetSpawn(p, src.Level, at, look)
	}
	key, who := c.about(src, "commands.spawnpoint.success", bodies(targets))
	c.report(src, key, at.X, at.Y, at.Z, look.Yaw, look.Pitch, src.Level.Dim.Key, who)
	return len(targets), nil
}

func (c *Commands) seed(src *Source, _ *command.Context) (int, error) {
	seed := strconv.FormatInt(c.env.Seed(src.Level), 10)
	copied := nbt.NewCompound().Put("text", seed).Put("color", "green").Put("insertion", seed).
		Put("click_event", nbt.NewCompound().Put("action", "copy_to_clipboard").Put("value", seed)).
		Put("hover_event", nbt.NewCompound().Put("action", "show_text").Put("value", command.Translate("chat.copy.click").Value))
	c.answer(src, "commands.seed.success", command.Translate("chat.square_brackets", text.Text{Value: copied}))
	return int(c.env.Seed(src.Level)), nil
}
