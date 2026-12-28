package cmds

import (
	"net/netip"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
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
	Sender
	Player Player         // nil when no player typed the line
	Body   *entity.Entity // nil for the console
	Level  *tick.Level    // nil while no world is loaded
	Pos    geom.Vec3
	Rot    geom.Rot
	Quiet  bool // operators are not told what the source did

	Machine  bool // it is a command block or its minecart
	Unlogged bool // nor is the log
}

// PlayerSource makes the source of a line that p typed.
func PlayerSource(p Player, l *tick.Level) *Source {
	b := p.Body()
	return &Source{Sender: p, Player: p, Body: b, Level: l, Pos: b.Body.Pos, Rot: b.Body.Rot}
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

// Console returns who answers go to that nobody else reads. Any goroutine may send to it.
func (c *Commands) Console() Sender { return console{c} }

// console prints answers as plain text.
type console struct{ cmds *Commands }

func (console) May(int, string) bool { return true }
func (console) Name() text.Text      { return text.Plain("Server") }
func (c console) Send(t text.Text)   { c.cmds.env.Print(c.cmds.env.Lang.Plain(t)) }

func (s *Source) origin() command.Origin { return command.Origin{Pos: s.Pos, Rot: s.Rot} }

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
	if src.Player == nil && !src.Machine || c.rule(src, feedbackRule) {
		src.Send(command.Translate(key, args...))
	}
}

// report replies to the source and tells operators and the console what was done.
func (c *Commands) report(src *Source, key string, args ...any) {
	c.answer(src, key, args...)
	if src.Quiet {
		return
	}
	note := styled(command.Translate("chat.type.admin", src.Name(), command.Translate(key, args...)), "gray", true)
	if c.rule(src, feedbackRule) {
		for _, p := range c.env.Players.Online() {
			if p != src.Player && p.May(command.Moderator, feedbackPermission) {
				p.Send(note)
			}
		}
	}
	if !src.isConsole() && !src.Unlogged && c.rule(src, logRule) {
		c.env.Print(c.env.Lang.Plain(note))
	}
}

// rule reads a switch of the world the source is in. Rules are on as long as there is nothing to ask.
func (c *Commands) rule(src *Source, name key.Key) bool {
	return c.env.Rules == nil || src.Level == nil || c.env.Rules.Rule(src.Level, name) != 0
}
