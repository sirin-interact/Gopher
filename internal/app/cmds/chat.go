package cmds

import (
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Line is a chat message a command sends.
type Line struct {
	Type    key.Key // an entry of minecraft:chat_type
	From    *Source
	Content string
	Shown   *text.Text // replaces Content for readers when the message named somebody with a selector
	Target  *text.Text // who the message goes to, for types that show it
}

// Chat delivers messages.
type Chat interface {
	// Everyone sends a line to all players and writes it to the log.
	Everyone(Line)
	Only(Player, Line)
}

func (c *Commands) addHelp() {
	c.add(builtin("help", command.Everyone).Do(c.do(c.help)).Then(
		command.Arg("command", command.Rest()).Do(c.do(c.helpAbout))))
}

func (c *Commands) help(src *Source, _ *command.Context) (int, error) {
	return c.printUsage(src, command.Usage(c.root, src))
}

func (c *Commands) helpAbout(src *Source, line *command.Context) (int, error) {
	about := command.Value[string](line, "command")
	usage, err := command.UsageOf(c.root, about, src)
	if err != nil {
		return 0, err
	}
	return c.printUsage(src, usage)
}

func (c *Commands) printUsage(src *Source, lines []string) (int, error) {
	for _, l := range lines {
		c.send(src, text.Plain("/"+l))
	}
	return len(lines), nil
}

func (c *Commands) addList() {
	c.add(builtin("list", command.Everyone).
		Do(c.do(func(src *Source, _ *command.Context) (int, error) {
			return c.list(src, Player.Name)
		})).
		Then(command.Word("uuids").Do(c.do(func(src *Source, _ *command.Context) (int, error) {
			return c.list(src, func(p Player) text.Text {
				return command.Translate("commands.list.nameAndId", p.Name(), entity.UUID(p.Body().UUID).String())
			})
		}))))
}

func (c *Commands) list(src *Source, show func(Player) text.Text) (int, error) {
	seen := c.visible(src)
	names := make([]text.Text, len(seen))
	for i, p := range seen {
		names[i] = show(p)
	}
	c.answer(src, "commands.list.players", len(seen), c.env.Players.Max(), joined(names))
	return len(seen), nil
}

// joined puts commas between texts.
func joined(names []text.Text) text.Text {
	if len(names) == 0 {
		return text.Plain("")
	}
	parts := names[:1:1]
	for _, n := range names[1:] {
		parts = append(parts, text.Plain(", "), n)
	}
	return command.Join(parts...)
}

func (c *Commands) addChat() {
	if c.env.Chat == nil {
		return
	}
	message := func(name string) *command.Node { return command.Arg(name, command.Messages(c.env.Data)) }
	everyone := func() int { return len(c.env.Players.Online()) + 1 } // the log reads it, too
	c.add(builtin("say", command.Gamemaster).Then(message("message").Do(c.do(func(src *Source, line *command.Context) (int, error) {
		c.env.Chat.Everyone(c.chatLine(src, line, "message", "minecraft:say_command", everyone()))
		return 1, nil
	}))))
	c.add(builtin("me", command.Everyone).Then(message("action").Do(c.do(func(src *Source, line *command.Context) (int, error) {
		c.env.Chat.Everyone(c.chatLine(src, line, "action", "minecraft:emote_command", everyone()))
		return 1, nil
	}))))
	msg := builtin("msg", command.Everyone).Then(
		command.Arg("targets", command.Players(c.env.Data)).Then(message("message").Do(c.do(c.whisper))))
	c.add(msg, shortcut("tell", msg), shortcut("w", msg))
	if c.env.Scoreboard != nil {
		team := builtin("teammsg", command.Everyone).Then(message("message").Do(c.do(c.tellTeam)))
		c.add(team, shortcut("tm", team))
	}
}

// tellTeam sends a message to everybody in the team of the source.
func (c *Commands) tellTeam(src *Source, line *command.Context) (int, error) {
	if src.Body == nil {
		return 0, command.Fail("permissions.requires.entity")
	}
	t := c.board().TeamOf(c.ownerName(src.Body))
	if t == nil {
		return 0, command.Fail("commands.teammsg.failed.noteam")
	}
	var readers []Player
	for _, p := range c.env.Players.Online() {
		if c.board().TeamOf(c.ownerName(p.Body())) == t {
			readers = append(readers, p)
		}
	}
	label := teamLabel(t)
	name := label.Value.(*nbt.Compound).Clone()
	name.Put("click_event", nbt.NewCompound().Put("action", "suggest_command").Put("command", "/teammsg "))
	name.Put("hover_event", nbt.NewCompound().Put("action", "show_text").Put("value", command.Translate("chat.type.team.hover").Value))
	said := c.chatLine(src, line, "message", "minecraft:team_msg_command_incoming", len(readers))
	said.Target = &text.Text{Value: name}
	for _, p := range readers {
		own := said
		if p == src.Player {
			own.Type = "minecraft:team_msg_command_outgoing"
		}
		c.env.Chat.Only(p, own)
	}
	return len(readers), nil
}

func (c *Commands) whisper(src *Source, line *command.Context) (int, error) {
	targets, err := c.players(src, line, "targets")
	if err != nil {
		return 0, err
	}
	said := c.chatLine(src, line, "message", "minecraft:msg_command_incoming", 2*len(targets)) // each is shown to the source, too
	for _, p := range targets {
		name := p.Name()
		if src.typist != nil && src.trace == nil && !src.mute {
			sent := said
			sent.Type, sent.Target = "minecraft:msg_command_outgoing", &name
			c.env.Chat.Only(src.typist, sent)
		} else {
			src.Send(styled(command.Translate("commands.message.display.outgoing", name, said.shown()), "gray", true))
		}
		c.env.Chat.Only(p, said)
	}
	return len(targets), nil
}

func (l *Line) shown() text.Text {
	if l.Shown != nil {
		return *l.Shown
	}
	return text.Plain(l.Content)
}

func (c *Commands) chatLine(src *Source, line *command.Context, name string, kind key.Key, readers int) Line {
	content, shown := c.message(src, line, name)
	if src.Player != src.typist { // a player only says what it typed
		by := *src
		by.Player = nil
		src = &by
	}
	l := Line{Type: kind, From: src, Content: content, Shown: shown}
	if c.env.Decorated != nil {
		if now := c.env.Decorated(src.typist, l.shown()); now != l.shown() {
			l.Shown = &now
		}
	}
	c.heard(command.Join(src.Name(), l.shown()), readers)
	return l
}

// mostNames is how many entities one message can name. Every player has to receive all of them.
const mostNames = 1000

// message returns a message as it was typed and, if it has selectors, with the names they stand for.
func (c *Commands) message(src *Source, line *command.Context, name string) (string, *text.Text) {
	m, _ := command.Optional[command.Message](line, name)
	if len(m.Selectors) == 0 {
		return m.Text, nil
	}
	var parts []text.Text
	at, left := 0, mostNames
	for _, s := range m.Selectors {
		var names []text.Text
		if left > 0 {
			found := c.search(src, s.Who).run(src)
			found = found[:min(len(found), left)]
			left -= len(found)
			for _, e := range found {
				names = append(names, c.nameOf(e))
			}
		}
		parts = append(parts, text.Plain(m.Text[at:s.Start]), joined(names))
		at = s.End
	}
	shown := command.Join(append(parts, text.Plain(m.Text[at:]))...)
	return m.Text, &shown
}
