package cmds

import (
	"net/netip"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Sender gets the answers of a command.
type Sender interface {
	command.Source
	Name() text.Text
	Send(text.Text)
}

// Player is someone in the game.
type Player interface {
	Sender
	Login() string // the name of the account
	Body() *entity.Entity
	Mode() uint8
	Level() int32 // of experience
	Addr() netip.Addr
}

// Source is who runs a command, and where. It is made for one line and not kept.
type Source struct {
	Sender                // who typed the line: gets the answers and lends the rights
	Player Player         // nil when no player runs the line
	Body   *entity.Entity // nil for the console
	Level  *tick.Level    // nil while no world is loaded
	Pos    geom.Vec3
	Rot    geom.Rot
	Quiet  bool // operators are not told what the source did
	Sullen bool // the sender hears only of failures

	// Outside runs a command of a plugin for the sender. known is false when there is none. It is nil without plugins.
	Outside func(line string) (known bool, err error)

	Machine  bool   // it is a command block or its minecart
	Unlogged bool   // nor is the log
	Tally    *int32 // counts how often the command at the end of the line has worked, may be nil

	typist Player           // who typed the line, nil when no player did
	name   func() text.Text // of the entity that runs the line, nil for the sender
	eyes   bool             // directions start at the eyes
	eye    float64          // height of the eyes, only right with eyes
	mute   bool             // nobody is told anything
	forked bool             // one of any number that run the line, so that failures are not told
	gives  bool             // the function returns what the line comes to
	wants  []func(ok bool, result int)
	frame  *frame // the function the line is in
	trace  *trace // gets the answers, nil for the sender
}

// Name is who runs the line.
func (s *Source) Name() text.Text {
	if s.name != nil {
		return s.name()
	}
	return s.Sender.Name()
}

func (s *Source) Send(t text.Text) {
	switch {
	case s.mute:
	case s.trace != nil:
		s.trace.message(t)
	case !s.Sullen:
		s.Sender.Send(t)
	}
}

// now returns the source with the body its player has by now, because a respawn changes it.
func (s *Source) now() *Source {
	if s.Player != nil {
		s.Body = s.Player.Body()
	}
	return s
}

// become makes e run the rest of the line. Its rights and answers stay with who typed it.
func (c *Commands) become(s *Source, e *entity.Entity) {
	s.Body, s.Player, s.name, s.eye = e, nil, func() text.Text { return c.nameOf(e) }, c.eye(e)
	if p, ok := c.env.Players.Of(e); ok {
		s.Player = p
	}
}

// PlayerSource makes the source of a line that p typed.
func PlayerSource(p Player, l *tick.Level) *Source {
	b := p.Body()
	return &Source{Sender: p, Player: p, typist: p, Body: b, Level: l, Pos: b.Body.Pos, Rot: b.Body.Rot}
}

// ConsoleSource makes the source of a line from the console. quiet keeps operators from reading along.
func (c *Commands) ConsoleSource(quiet bool) *Source {
	s := &Source{Sender: c.Console(), Quiet: quiet || c.env.Discreet}
	if levels := c.env.Levels(); len(levels) > 0 {
		s.Level = levels[0]
		if c.env.Spawns != nil {
			at := c.env.Spawns.WorldSpawn(s.Level)
			s.Pos = geom.Vec3{X: float64(at.X), Y: float64(at.Y), Z: float64(at.Z)}
		}
	}
	return s
}

// EntitySource makes the source of what the server itself lets an entity run.
func (c *Commands) EntitySource(e *entity.Entity, l *tick.Level) *Source {
	s := c.ConsoleSource(true)
	s.Level, s.Pos, s.Rot = l, e.Body.Pos, e.Body.Rot
	c.become(s, e)
	return s
}

// Console returns who answers go to that nobody else reads. Any goroutine may send to it.
func (c *Commands) Console() Sender { return console{c} }

// console prints answers as plain text.
type console struct{ cmds *Commands }

func (console) May(int, string) bool { return true }
func (console) Name() text.Text      { return text.Plain("Server") }
func (c console) Send(t text.Text)   { c.cmds.env.Print(c.cmds.env.Lang.Coded(t)) }

// eye is how high the eyes of an entity are in its present pose, 0 for the console.
func (c *Commands) eye(e *entity.Entity) float64 {
	if e == nil {
		return 0
	}
	baby := slices.ContainsFunc(c.types.Info(e.Type).Fields, func(f registry.MetaField) bool {
		return f.Name == "DATA_BABY_ID" && int(f.Index) < len(e.Meta) && e.Meta[f.Index] == true
	})
	size, eye := c.types.Size(e.Type, e.Body.Pose, baby)
	if size.Height > 0 { // slimes are larger than their type, and stands that only mark a place have no size
		eye *= e.Body.Size.Height / size.Height
	}
	return float64(eye)
}

func (s *Source) origin() command.Origin {
	o := command.Origin{Pos: s.Pos, Rot: s.Rot}
	if s.eyes {
		o.Eye = s.eye
	}
	return o
}

func (s *Source) isConsole() bool {
	_, ok := s.Sender.(console)
	return ok
}

const (
	feedbackRule       = "minecraft:send_command_feedback"
	logRule            = "minecraft:log_admin_commands"
	feedbackPermission = "minecraft.admin.command_feedback"
)

// answer replies to the source only.
func (c *Commands) answer(src *Source, key string, args ...any) {
	if !src.mute && (src.trace != nil || src.typist == nil && !src.Machine || c.rule(src, feedbackRule)) {
		c.send(src, command.Translate(key, args...))
	}
}

// send tells the source something, which is work.
func (c *Commands) send(src *Source, t text.Text) {
	if !src.mute {
		src.Send(t)
		c.heard(t, 1)
	}
}

// heard counts the work to send a text to a number of readers.
func (c *Commands) heard(t text.Text, readers int) {
	if c.running { // some answers come later
		c.work((1 + command.Size(t.Value)/copiedPerWork) * readers)
	}
}

// report replies to the source and tells operators and the console what was done.
func (c *Commands) report(src *Source, key string, args ...any) {
	c.answer(src, key, args...)
	if src.Quiet || src.mute {
		return
	}
	note := styled(command.Translate("chat.type.admin", src.Name(), command.Translate(key, args...)), "gray", true)
	readers := 1 // the log
	if c.rule(src, feedbackRule) {
		for _, p := range c.env.Players.Online() {
			if p != src.typist && p.May(command.Moderator, feedbackPermission) {
				p.Send(note)
				readers++
			}
		}
	}
	c.heard(note, readers)
	if !src.isConsole() && !src.Unlogged && c.rule(src, logRule) {
		c.env.Print(c.env.Lang.Plain(note))
	}
}

// rule reads a switch of the world the source is in. Rules are on as long as there is nothing to ask.
func (c *Commands) rule(src *Source, name key.Key) bool {
	return c.env.Rules == nil || src.Level == nil || c.env.Rules.Rule(src.Level, name) != 0
}
