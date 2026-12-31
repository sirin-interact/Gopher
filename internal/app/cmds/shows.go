package cmds

import (
	"errors"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Display shows something to some players only.
type Display interface {
	Show(p Player, m out.Message)
	// ShowAll shows the same to several.
	ShowAll(to []Player, m out.Message)
}

const soundEvents = "minecraft:sound_event"

// sources are the kinds of sounds that players set the volume of, in the order of their numbers.
var sources = []string{"master", "music", "record", "weather", "block", "hostile", "neutral", "player", "ambient", "voice", "ui"}

func (c *Commands) addShows() {
	if c.env.Display == nil {
		return
	}
	d := c.env.Data
	targets := func() *command.Node { return command.Arg("targets", command.Players(d)) }
	c.add(builtin("tellraw", command.Gamemaster).Then(targets().Then(command.Arg("message", command.Component()).Do(c.do(c.tellRaw)))))

	line := func(name string, show func(*out.Title, text.Text)) *command.Node {
		return command.Word(name).Then(command.Arg("title", command.Component()).Do(c.titles("show."+name, func(l *command.Context) out.Message {
			m, said := &out.Title{}, command.Value[text.Text](l, "title")
			if show == nil {
				return &out.SystemChat{Text: said, ActionBar: true}
			}
			show(m, said)
			return m
		})))
	}
	fixed := func(name, answer string, m out.Title) *command.Node {
		return command.Word(name).Do(c.titles(answer, func(*command.Context) out.Message { return &m }))
	}
	c.add(builtin("title", command.Gamemaster).Then(targets().Then(
		fixed("clear", "cleared", out.Title{Clear: true}), fixed("reset", "reset", out.Title{Clear: true, Reset: true}),
		line("title", func(m *out.Title, t text.Text) { m.Title = &t }), line("subtitle", func(m *out.Title, t text.Text) { m.Subtitle = &t }),
		line("actionbar", nil),
		command.Word("times").Then(command.Arg("fadeIn", command.Time(0)).Then(command.Arg("stay", command.Time(0)).Then(
			command.Arg("fadeOut", command.Time(0)).Do(c.titles("times", func(l *command.Context) out.Message {
				return &out.Title{Times: true, In: command.Value[int32](l, "fadeIn"), Stay: command.Value[int32](l, "stay"), Out: command.Value[int32](l, "fadeOut")}
			}))))))))

	play := c.do(c.playSound)
	sound := command.Arg("sound", command.Key()).Hint(command.EntriesOf(d, soundEvents)).Do(play)
	for _, name := range sources {
		sound.Then(command.Word(name).Do(play).Then(targets().Do(play).Then(command.Arg("pos", command.Vec3()).Do(play).Then(
			command.Arg("volume", command.Float(0)).Do(play).Then(command.Arg("pitch", command.Float(0, 2)).Do(play).Then(
				command.Arg("minVolume", command.Float(0, 1)).Do(play)))))))
	}
	stop, whose := c.do(c.stopSound), targets()
	named := func() *command.Node {
		return command.Arg("sound", command.Key()).Hint(command.EntriesOf(d, soundEvents)).Do(stop)
	}
	for _, name := range sources {
		whose.Then(command.Word(name).Do(stop).Then(named()))
	}
	c.add(builtin("playsound", command.Gamemaster).Then(sound), builtin("stopsound", command.Gamemaster).Then(whose.Do(stop).Then(command.Word("*").Then(named()))))

	run := c.do(c.particle)
	viewers := func(name string) *command.Node {
		return command.Word(name).Do(run).Then(command.Arg("viewers", command.Players(d)).Do(run))
	}
	c.add(builtin("particle", command.Gamemaster).Then(command.Arg("name", command.Particles(d, c.checkParticle)).Do(run).Then(command.Arg("pos", command.Vec3()).Do(run).Then(
		command.Arg("delta", command.Offset()).Then(command.Arg("speed", command.Float(0)).Then(
			command.Arg("count", command.Int(0)).Do(run).Then(viewers("force"), viewers("normal"))))))))
}

func (c *Commands) tellRaw(src *Source, line *command.Context) (int, error) {
	targets, err := c.players(src, line, "targets")
	if err != nil {
		return 0, err
	}
	said := c.reading(src)
	for p := range playing(targets) {
		p.Send(said.text(command.Value[text.Text](line, "message"), p.Body()))
	}
	return len(targets), nil
}

// titles shows a message to the targets and answers with a message key below commands.title.
func (c *Commands) titles(answer string, message func(*command.Context) out.Message) command.Run {
	return c.do(func(src *Source, line *command.Context) (int, error) {
		targets, err := c.players(src, line, "targets")
		if err != nil {
			return 0, err
		}
		said := c.reading(src)
		for p := range playing(targets) {
			m := message(line)
			switch m := m.(type) {
			case *out.SystemChat:
				m.Text = said.text(m.Text, p.Body())
			case *out.Title:
				for _, t := range []*text.Text{m.Title, m.Subtitle} {
					if t != nil {
						*t = said.text(*t, p.Body())
					}
				}
			}
			c.env.Display.Show(p, m)
		}
		key, who := c.about(src, "commands.title."+answer, bodies(targets))
		c.report(src, key, who)
		return len(targets), nil
	})
}

const hearing = 16 // blocks from which a sound of volume 1 can be heard

func (c *Commands) playSound(src *Source, line *command.Context) (int, error) {
	targets, err := c.playersOrSelf(src, line, "targets")
	if err != nil {
		return 0, err
	}
	name := command.Value[key.Key](line, "sound")
	m := out.Sound{ID: c.id(soundEvents, name), Name: name, Range: -1, Entity: -1, Volume: 1, Pitch: 1, Source: uint8(max(sourceIn(line), 0))}
	m.At = src.Pos
	if p, ok := command.Optional[command.Position](line, "pos"); ok {
		m.At = p.Resolve(src.origin())
	}
	if v, ok := command.Optional[float32](line, "volume"); ok {
		m.Volume = v
	}
	if v, ok := command.Optional[float32](line, "pitch"); ok {
		m.Pitch = v
	}
	least, _ := command.Optional[float32](line, "minVolume")
	reach := hearing * float64(max(m.Volume, 1))
	var heard []Player
	for p := range playing(targets) {
		near, at := m, p.Body().Body.Pos
		d := geom.Vec3{X: m.At.X - at.X, Y: m.At.Y - at.Y, Z: m.At.Z - at.Z}
		if away := math.Sqrt(d.X*d.X + d.Y*d.Y + d.Z*d.Z); away > reach {
			if least <= 0 {
				continue
			}
			const beside = 2
			near.At, near.Volume = geom.Vec3{X: at.X + d.X/away*beside, Y: at.Y + d.Y/away*beside, Z: at.Z + d.Z/away*beside}, least
		}
		c.env.Display.Show(p, &near)
		heard = append(heard, p)
	}
	if len(heard) == 0 {
		return 0, command.Fail("commands.playsound.failed")
	}
	key, who := c.about(src, "commands.playsound.success", bodies(heard))
	c.report(src, key, name, who)
	return len(heard), nil
}

// sourceIn returns the number of the source that a line names, or -1.
func sourceIn(line *command.Context) int { return slices.IndexFunc(sources, line.Has) }

func (c *Commands) stopSound(src *Source, line *command.Context) (int, error) {
	targets, err := c.players(src, line, "targets")
	if err != nil {
		return 0, err
	}
	source := sourceIn(line)
	name, named := command.Optional[key.Key](line, "sound")
	for p := range playing(targets) {
		c.env.Display.Show(p, &out.StopSound{Source: int8(source), Name: name})
	}
	switch {
	case source >= 0 && named:
		c.report(src, "commands.stopsound.success.source.sound", name, sources[source])
	case source >= 0:
		c.report(src, "commands.stopsound.success.source.any", sources[source])
	case named:
		c.report(src, "commands.stopsound.success.sourceless.sound", name)
	default:
		c.report(src, "commands.stopsound.success.sourceless.any")
	}
	return len(targets), nil
}

const (
	particleReach = 32
	forcedReach   = 512
)

func (c *Commands) checkParticle(p command.Particle) error {
	if c.env.Check == nil {
		return nil
	}
	err := c.env.Check(&out.Particles{Type: p.ID, Options: p.Options})
	if inner := errors.Unwrap(err); inner != nil {
		return inner // without what the message is for
	}
	return err
}

func (c *Commands) particle(src *Source, line *command.Context) (int, error) {
	kind := command.Value[command.Particle](line, "name")
	m := &out.Particles{Type: kind.ID, Options: kind.Options, At: src.Pos, Force: line.Has("force")}
	if p, ok := command.Optional[command.Position](line, "pos"); ok {
		m.At = p.Resolve(src.origin())
	}
	if d, ok := command.Optional[command.Position](line, "delta"); ok {
		spread := d.Resolve(command.Origin{})
		m.Spread = [3]float32{float32(spread.X), float32(spread.Y), float32(spread.Z)}
		m.Speed, m.Count = command.Value[float32](line, "speed"), command.Value[int32](line, "count")
	}
	viewers := c.env.Players.Online()
	if _, ok := command.Optional[*command.Selector](line, "viewers"); ok {
		var err error
		if viewers, err = c.players(src, line, "viewers"); err != nil {
			return 0, err
		}
	}
	reach := float64(particleReach)
	var near []Player
	if m.Force {
		reach = forcedReach
	}
	for p := range playing(viewers) {
		at := p.Body().Body.Pos
		dx, dy, dz := m.At.X-at.X, m.At.Y-at.Y, m.At.Z-at.Z
		if src.Level != nil && p.Body().Dim == src.Level.Dim.Key && dx*dx+dy*dy+dz*dz < reach*reach {
			near = append(near, p)
		}
	}
	if len(near) == 0 {
		return 0, command.Fail("commands.particle.failed")
	}
	c.env.Display.ShowAll(near, m)
	c.report(src, "commands.particle.success", c.env.Data.Reg["minecraft:particle_type"].Key(registry.ID(kind.ID)))
	return len(near), nil
}
