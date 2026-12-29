package session

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

const (
	ticksPerSecond    = 20
	chatHidden        = 2 // in.Settings.ChatMode
	chatSystemOnly    = 1
	heatPerLine       = 20 // it cools down by one per tick
	mostLines         = 10 // at once
	longestCompletion = 256
	commandBlockLevel = 2
)

// talk is the state of what a player types.
type talk struct {
	chatHeat   int
	orderHeat  int
	tabHeat    int
	recipeHeat int
	wanted     *in.Suggest // the newest request without an answer
	completing bool        // plugins are at work on one
}

// turn handles what arrived since the last tick.
func (p *Player) turn() {
	p.walk.begin(p)
	for _, m := range p.inbox.take() {
		if p.handle(m); p.gone {
			return
		}
	}
	p.complete()
	if hat := p.hat(); hat != p.tab.hat {
		p.tab.hat = hat
		p.tabChanged(tabHat)
	}
	if p.walk.end(p); p.gone {
		return
	}
	for _, heat := range []*int{&p.talk.chatHeat, &p.talk.orderHeat, &p.talk.tabHeat, &p.talk.recipeHeat} {
		*heat = max(0, *heat-1)
	}
	set, now := p.s.Settings(), p.s.now
	if limit := uint64(set.IdleTimeout.Seconds() * ticksPerSecond); limit > 0 && now-p.active > limit {
		p.active = now // a plugin may let the player stay
		if p.Kick(translate("multiplayer.disconnect.idling")); p.gone {
			return
		}
	}
	if set.Autosave > 0 && (now+uint64(p.body.ID))%set.Autosave == 0 {
		p.s.saves.put(p.profile.ID, p.s.opt.Game.Save(p.body))
	}
}

func (p *Player) handle(m in.Message) {
	switch m := m.(type) {
	case in.Move:
		if m.HasRot && m.Rot != p.body.Body.Rot || m.HasPos && m.Pos != p.body.Body.Pos {
			p.active = p.s.now
		}
		p.move(m)
		return
	case in.TickEnd:
		p.walk.steps = 0
		p.pass(m)
		return
	case in.TeleportDone:
		p.confirm(m)
		return
	case in.Loaded:
		if !p.walk.loaded {
			p.walk.loaded = true
			p.s.events.Shown(p, false)
		}
		return
	case in.BatchDone:
		p.viewer.Answered(m.ChunksPerTick)
		return
	case in.Settings:
		p.configure(m)
		return
	case in.Suggest:
		if !p.floods(&p.talk.tabHeat, p.s.Settings().Tabs) {
			p.talk.wanted = &m
		}
		return
	case in.Payload:
		p.channels.hear(m)
		p.pass(m)
		return
	case in.Pong, in.ResourcePack, in.CookieReply, in.Reconfigured:
		p.pass(m)
		return
	}
	p.active = p.s.now
	switch m := m.(type) {
	case in.Chat:
		p.chat(m)
	case in.RunCommand:
		p.command(m.Line)
	case in.Dig:
		if m.Action <= in.FinishDig {
			p.change(m, m.Seq)
		} else {
			p.interact(m)
		}
	case in.UseOn:
		p.change(m, m.Seq)
	case in.Recipe:
		if !p.floods(&p.talk.recipeHeat, p.s.Settings().Recipes) {
			p.pass(m)
		}
	case in.Use:
		p.change(m, m.Seq)
	case in.Attack, in.Interact, in.Swing, in.Command:
		p.interact(m)
	case in.VehicleMove:
		if !finite(m.Pos.X, m.Pos.Y, m.Pos.Z, float64(m.Rot.Yaw), float64(m.Rot.Pitch)) {
			p.fault("multiplayer.disconnect.invalid_vehicle_movement")
		} else if p.walk.pending == 0 {
			p.interact(m)
		}
	default:
		p.pass(m)
	}
}

// interact passes on what a client can do only when it shows the world.
func (p *Player) interact(m in.Message) {
	if p.walk.loaded {
		p.pass(m)
	}
}

// change is for what a client shows at once, although the server may decide otherwise. It keeps that until it gets a confirmation.
func (p *Player) change(m in.Message, sequence int32) {
	if sequence < 0 {
		p.fault("disconnect.packetError")
		return
	}
	if !p.walk.loaded {
		return
	}
	if p.pass(m); !p.gone {
		p.viewer.Acknowledge(sequence)
	}
}

func (p *Player) pass(m in.Message) {
	if f := p.s.handlers[reflect.TypeOf(m)]; f != nil {
		f(p, m)
	}
}

// View returns how many chunks away the player sees the world.
func (p *Player) View() int32 {
	return min(int32(p.settings.ViewDistance), p.reaches().view)
}

// SetView lets a player see more or less of the world than the others, 0 for the same as them.
func (p *Player) SetView(chunks int32) {
	if p.gone || p.own.view == chunks {
		return
	}
	p.own.view = chunks
	p.reach(false)
}

// Simulation returns how many chunks around the player are alive.
func (p *Player) Simulation() int32 { return p.reaches().simulation }

// SetSimulation keeps more or fewer chunks around a player alive than around the others, 0 for the same as them.
func (p *Player) SetSimulation(chunks int32) {
	if p.gone || p.own.simulation == chunks {
		return
	}
	p.own.simulation = chunks
	p.viewer.SetAlive(chunks)
	p.reach(false)
}

func (p *Player) reaches() reach {
	view, simulation := p.s.Reach(p.level)
	return reach{cmp.Or(p.own.view, view), cmp.Or(p.own.simulation, simulation)}
}

// reach tells the client how far it sees when that is news, or all of it when the client has just learned about the level.
func (p *Player) reach(all bool) {
	now := p.reaches()
	if now.view != p.told.view && !all {
		p.viewer.Send(&out.ViewDistance{Chunks: now.view})
	}
	if now.simulation != p.told.simulation && !all {
		p.viewer.Send(&out.SimulationDistance{Chunks: now.simulation})
	}
	p.told = now
	p.viewer.SetView(p.View())
}

func (p *Player) configure(m in.Settings) {
	if m != p.settings {
		if p.s.events.Adjusting(p, m); p.gone {
			return
		}
	}
	p.settings = m
	p.unlisted.Store(!m.Listed)
	p.viewer.SetReading(p.reading())
	p.viewer.SetView(p.View())
	p.s.opt.Game.Configure(p.body, m)
	p.pass(m)
}

// legal reports whether a line has only characters that somebody can type.
func legal(line string) bool {
	return !strings.ContainsFunc(line, func(r rune) bool { return r < ' ' || r == 0x7F || r == '§' })
}

// floods ends the session of a client that asks for too much.
func (p *Player) floods(heat *int, limit Spam) bool {
	if *heat += limit.Step; limit.Most > 0 && *heat > limit.Most && p.op == 0 {
		p.Kick(translate("disconnect.spam"))
	}
	return p.gone
}

// typed checks a line and ends the session of those who type too much.
func (p *Player) typed(line string, heat *int, most int) bool {
	if !legal(line) {
		p.fault("multiplayer.disconnect.illegal_characters")
		return false
	}
	if *heat += heatPerLine; most > 0 && *heat > most*heatPerLine && p.op == 0 {
		p.Kick(translate("disconnect.spam"))
	}
	return !p.gone
}

func (p *Player) command(line string) {
	most := p.s.Settings().CommandLines
	if slices.ContainsFunc(p.s.Settings().Unlimited, func(start string) bool { return strings.HasPrefix("/"+line, start) }) {
		most = 0
	}
	if p.typed(line, &p.talk.orderHeat, most) {
		p.Order(line)
	}
}

// Order runs a command as if the player had typed it.
func (p *Player) Order(line string) {
	if p.gone {
		return
	}
	if p.s.Settings().LogCommands {
		p.s.log.Infof("%s issued server command: /%s", p.profile.Name, shortened(line))
	}
	if p.s.events.Command(p, &line) && !p.gone {
		p.s.opt.Commands.Run(p, line)
	}
}

const longestLogged = 1024 // bytes of a command

// shortened keeps commands of any length from filling the disk.
func shortened(line string) string {
	if len(line) <= longestLogged {
		return line
	}
	return fmt.Sprintf("%s... (%d bytes)", strings.ToValidUTF8(line[:longestLogged], ""), len(line))
}

func units(s string) (n int) {
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// complete answers the newest request for suggestions, at most one in a tick.
func (p *Player) complete() {
	m := p.talk.wanted
	if m == nil || p.talk.completing {
		return
	}
	p.talk.wanted = nil
	if p.s.Settings().NoTab || units(m.Line) > longestCompletion && p.op < commandBlockLevel {
		return
	}
	if p.s.opt.Events == nil {
		p.suggest(m, nil)
		return
	}
	p.talk.completing = true
	p.errands.add(func() {
		var c Completion
		if err := p.s.events.Completing(p.ctx, p, m.Line, &c); err != nil {
			c = Completion{Done: true}
		}
		p.s.opt.Loop.Post(func() {
			if p.talk.completing = false; !p.gone {
				p.suggest(m, &c)
			}
		})
	})
}

func (p *Player) suggest(m *in.Suggest, c *Completion) {
	line := units(m.Line)
	word := units(m.Line[:strings.LastIndexByte(m.Line, ' ')+1])
	reply := out.Suggestions{ID: m.ID, Start: int32(word)}
	if c == nil || !c.Done {
		var start int
		start, reply.List = p.s.opt.Commands.Suggest(p, m.Line)
		reply.Start = int32(start)
	}
	if c != nil && (c.Done || int(reply.Start) == word || len(reply.List) == 0) {
		reply.Start = int32(word)
		for i, s := range c.List {
			reply.List = append(reply.List, out.Suggestion{Text: s, Tip: c.Tip(i)})
		}
	}
	reply.Length = int32(line) - reply.Start
	if p.s.events.Suggesting(p, m.Line, &reply) && !p.gone {
		p.viewer.Send(&reply)
	}
}

// chat takes a line that everybody should read.
func (p *Player) chat(m in.Chat) {
	if p.settings.ChatMode == chatHidden {
		p.viewer.Send(&out.SystemChat{Text: coloured("red", "chat.disabled.options")})
		return
	}
	if p.typed(m.Text, &p.talk.chatHeat, p.s.Settings().ChatLines) {
		p.speak(m)
	}
}

// Speak sends a line to the chat as if the player had typed it.
func (p *Player) Speak(line string) {
	if !p.gone {
		p.speak(in.Chat{Text: line, Time: time.Now().UnixMilli()})
	}
}

func (p *Player) speak(m in.Chat) {
	line := strings.Join(strings.Fields(m.Text), " ")
	if line == "" {
		return
	}
	said := &Said{Content: text.Plain(line), To: p.s.Players()}
	if p.s.opt.Events == nil {
		p.say(m, line, said)
		return
	}
	p.errands.add(func() {
		if err := p.s.events.Chatting(p.ctx, p, said); err != nil || said.Cancelled {
			return
		}
		p.s.opt.Loop.Post(func() { p.say(m, line, said) })
	})
}

// longestChat is what clients accept from another player, in UTF-16 units.
const longestChat = 256

func (p *Player) say(m in.Chat, line string, said *Said) {
	message := &out.PlayerChat{Sender: p.profile.ID, Content: line, Time: m.Time, Salt: m.Salt, Name: p.Name(),
		Type: p.s.opt.Data.ID("minecraft:chat_type", "minecraft:chat")}
	if shown, plain := said.Content.Value.(string); !plain || shown != line {
		message.Shown = &said.Content
	}
	if said.Line == nil && units(line) > longestChat {
		words := p.s.inWords(message)
		said.Line = &words
	}
	if said.Line != nil {
		p.s.log.Infof("%s", p.s.opt.Plain(*said.Line))
		p.s.toEach(said.To, &out.SystemChat{Text: *said.Line})
		return
	}
	p.s.log.Infof("<%s> %s", p.profile.Name, p.s.opt.Plain(said.Content))
	p.s.Chat(message, said.To)
}

func (p *Player) reading() publish.Reading {
	return publish.Reading(min(p.settings.ChatMode, chatHidden))
}

// all reports whether a list is that of everybody who is in the game now.
func (s *Service) all(list []*Player) bool {
	now := s.Players()
	return len(list) == len(now) && (len(list) == 0 || &list[0] == &now[0])
}

func (s *Service) toEach(to []*Player, m out.Message) {
	if s.all(to) {
		s.opt.Publisher.Readers(m)
		return
	}
	f := s.opt.Publisher.Frame(m)
	if f == nil {
		return
	}
	defer f.Release()
	for _, p := range to {
		if !p.gone && p.settings.ChatMode != chatHidden {
			p.viewer.Queue(f)
		}
	}
}

// Chat sends a message of a player to those who want to read any. Clients count these messages, so there is no other way.
// They refuse them from somebody who is not on their list, and get the same words as a system message then.
func (s *Service) Chat(m *out.PlayerChat, to []*Player) {
	sender := s.byID[m.Sender]
	if s.all(to) {
		var known entity.UUID
		if sender != nil && sender.tab.ready {
			known = sender.profile.ID
		}
		s.opt.Publisher.Chat(known, m, &out.SystemChat{Text: s.inWords(m)})
		return
	}
	f := s.opt.Publisher.Frame(m)
	if f == nil {
		return
	}
	defer f.Release()
	var words *buf.Frame
	defer func() {
		if words != nil {
			words.Release()
		}
	}()
	for _, p := range to {
		switch {
		case p.gone || p.settings.ChatMode >= chatSystemOnly:
		case sender != nil && sender.listedFor(p):
			p.viewer.QueueChat(f)
		default:
			if words == nil {
				words = s.opt.Publisher.Frame(&out.SystemChat{Text: s.inWords(m)})
			}
			if words != nil {
				p.viewer.Queue(words)
			}
		}
	}
}

// inWords returns what a client makes of a chat message.
func (s *Service) inWords(m *out.PlayerChat) text.Text {
	content := text.Plain(m.Content)
	if m.Shown != nil {
		content = *m.Shown
	}
	switch s.opt.Data.Reg["minecraft:chat_type"].Key(m.Type) {
	case "minecraft:emote_command":
		return translate("chat.type.emote", m.Name, content)
	case "minecraft:say_command":
		return translate("chat.type.announcement", m.Name, content)
	case "minecraft:msg_command_incoming":
		return coloured("gray", "commands.message.display.incoming", m.Name, content)
	}
	return translate("chat.type.text", m.Name, content)
}
