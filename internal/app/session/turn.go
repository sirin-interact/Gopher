package session

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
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

// hear returns what arrived since the last tick.
func (p *Player) hear() []in.Message {
	list := p.inbox.take()
	if len(list) > 0 {
		p.viewer.Awake()
	}
	return list
}

// turn handles what arrived since the last tick.
func (p *Player) turn() {
	if p.parts() {
		return
	}
	if p.proof.flooded {
		p.proof.flooded = false // a plugin may let the player stay
		if p.fault("multiplayer.disconnect.too_many_pending_chats"); p.parts() {
			return
		}
	}
	list := p.rest
	if !p.begun {
		p.walk.begin(p)
		list = p.hear()
	}
	p.begun, p.rest = false, nil
	for _, m := range list {
		if p.handle(m); p.parts() {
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
	p.talk.cool()
	set := p.s.Settings()
	if p.sleeps(set) {
		p.active = p.s.now // a plugin may let the player stay
		if p.Kick(translate("multiplayer.disconnect.idling")); p.gone {
			return
		}
	}
	if p.saves(set) {
		p.s.saves.put(p.profile.ID, p.s.opt.Game.Save(p.body))
	}
}

func (t *talk) cool() {
	for _, heat := range [...]*int{&t.chatHeat, &t.orderHeat, &t.tabHeat, &t.recipeHeat} {
		*heat = max(0, *heat-1)
	}
}

// sleeps reports whether a player has done nothing for too long.
func (p *Player) sleeps(set *Settings) bool {
	limit := uint64(set.IdleTimeout.Seconds() * ticksPerSecond)
	return limit > 0 && p.s.now-p.active > limit
}

// saves reports whether it is time for that.
func (p *Player) saves(set *Settings) bool {
	return set.Autosave > 0 && (p.s.now+uint64(p.body.ID))%set.Autosave == 0
}

func (p *Player) handle(m in.Message) {
	switch m := m.(type) {
	case *in.Move:
		p.move(*m)
		return
	case in.Move:
		p.move(m)
		return
	case in.TickEnd:
		if p.walk.steps = 0; !p.s.tickEnds {
			return
		}
		if p.s.events.ClientTick(p); !p.gone {
			p.pass(m)
		}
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
	case in.ChatSession:
		p.secure(&m.Session)
		return
	case in.ChatSeen:
		p.passes(m.Passed)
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
		p.command(m)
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

// Sends returns how many chunks away the player gets what it sees. Those behind that stay loaded.
func (p *Player) Sends() int32 { return min(int32(p.settings.ViewDistance), p.sent()) }

// SetSends sends a player fewer chunks than the others, 0 for as many.
func (p *Player) SetSends(chunks int32) {
	if p.gone || p.sends == chunks {
		return
	}
	p.sends = chunks
	p.reach(false)
}

func (p *Player) sent() int32 {
	view := p.reaches().view
	return min(view, cmp.Or(p.sends, p.s.sends[p.level], view))
}

// Simulation returns how many chunks around the player are alive.
func (p *Player) Simulation() int32 { return p.reaches().simulation }

// SetSimulation keeps more or fewer chunks around a player alive than around the others, 0 for the same as them.
func (p *Player) SetSimulation(chunks int32) {
	if p.gone || p.own.simulation == chunks {
		return
	}
	p.own.simulation = chunks
	p.reach(false)
}

// alive is how many chunks around the player run when that is not as in its level, otherwise 0. What its client wants to see does not
// matter.
func (p *Player) alive() int32 {
	if p.own == (reach{}) && p.s.most == 0 {
		return 0
	}
	all, _ := p.Runs()
	return all
}

// Runs returns how many chunks around the player run, whatever its client wants to see, and in how many of them mobs appear: not in
// the outermost ones that it sees.
func (p *Player) Runs() (all, spawn int32) {
	now := p.reaches()
	return min(now.view, now.simulation), min(now.view-1, now.simulation)
}

func (p *Player) reaches() reach {
	view, simulation := p.s.Reach(p.level)
	now := reach{cmp.Or(p.own.view, view), cmp.Or(p.own.simulation, simulation)}
	if most := p.s.most; most > 0 {
		now = reach{min(now.view, most), min(now.simulation, most)}
	}
	return now
}

// reach tells the client how far it sees when that is news, or all of it when the client has just learned about the level.
func (p *Player) reach(all bool) {
	now := p.reaches()
	now.view = p.sent()
	if now.view != p.told.view && !all {
		p.viewer.Send(&out.ViewDistance{Chunks: now.view})
	}
	if now.simulation != p.told.simulation && !all {
		p.viewer.Send(&out.SimulationDistance{Chunks: now.simulation})
	}
	p.told = now
	p.look()
	p.viewer.SetAlive(p.alive())
}

func (p *Player) look() {
	p.viewer.SetView(p.Sends())
	p.viewer.SetLoaded(p.View())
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
	p.look()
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

func (p *Player) command(m in.RunCommand) {
	said, line := &signed.Message{}, m.Line
	if m.Signed != nil {
		seen, ok := p.sees(m.Signed.Seen)
		if !ok {
			return
		}
		said.Time, said.Salt, said.Seen = m.Signed.Time, m.Signed.Salt, seen
		if len(m.Signed.Signatures) > 0 {
			said.Signature = m.Signed.Signatures[0]
		}
	}
	most := p.s.Settings().CommandLines
	if slices.ContainsFunc(p.s.Settings().Unlimited, func(start string) bool { return strings.HasPrefix("/"+line, start) }) {
		most = 0
	}
	if !p.typed(line, &p.talk.orderHeat, most) {
		return
	}
	run := func(proof *signed.Message) { p.order(line, &word{proof: proof, signable: speaks(line)}) }
	switch {
	case said.Signature != nil:
		p.prove(said, line, run)
	case p.proof.waiting > 0:
		p.after(func() error { return nil }, func(error) { run(nil) })
	default:
		run(nil)
	}
}

// Order runs a command as if the player had typed it.
func (p *Player) Order(line string) { p.order(line, nil) }

func (p *Player) order(line string, w *word) {
	if p.gone {
		return
	}
	if p.s.Settings().LogCommands {
		p.s.log.Infof("%s issued server command: /%s", p.profile.Name, shortened(line))
	}
	before, typed := p.proof.word, line
	defer func() { p.proof.word = before }()
	p.proof.word = nil
	if p.s.events.Command(p, &line) && !p.gone {
		if line == typed {
			p.proof.word = w
		}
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

// complete answers the newest request for suggestions, at most one in a tick.
func (p *Player) complete() {
	m := p.talk.wanted
	if m == nil || p.talk.completing {
		return
	}
	p.talk.wanted = nil
	if p.s.Settings().NoTab || text.Units(m.Line) > longestCompletion && p.op < commandBlockLevel {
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
	line := text.Units(m.Line)
	word := text.Units(m.Line[:strings.LastIndexByte(m.Line, ' ')+1])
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
	slices.SortStableFunc(reply.List, func(a, b out.Suggestion) int {
		return strings.Compare(strings.ToLower(a.Text), strings.ToLower(b.Text))
	})
	reply.Length = int32(line) - reply.Start
	if !p.gone && p.s.events.Suggesting(p, m.Line, &reply) && !p.gone {
		p.viewer.Send(&reply)
	}
}
