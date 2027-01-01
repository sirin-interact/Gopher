package session

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// Join brings an admitted player into the game. It runs on the goroutine of the connection.
func (s *Service) Join(ctx context.Context, link port.Link, who port.Player) (_ port.Inbox, err error) {
	defer func() { s.mourn(who.Profile.Name, link.Remote(), err) }()
	id := who.Profile.ID
	given, err := s.passes.use(id, link.Remote())
	if v := given.visitor; v != nil {
		v.enters()
		defer func() {
			v.expire()
			v.depart(err == nil || errors.Is(err, errGone)) // he has been in the game, if only for a moment
		}()
	}
	if err != nil {
		return nil, err
	}
	defer s.passes.done(id)
	if err := s.awaitEnd(ctx, id); err != nil {
		return nil, err
	}
	data, bring, err := s.belongings(ctx, who.Profile, given.visitor)
	if err != nil {
		return nil, err
	}
	defer func() { s.saves.giveBack(data) }()
	names := given.channels
	if given.visitor != nil {
		names = given.visitor.Channels()
	}
	given.visitor, given.channels = nil, nil
	p := &Player{s: s, link: link, profile: who.Profile, brand: who.Brand, mods: who.Mods, settings: who.Settings, given: given, bring: bring, channels: names}
	p.ctx, p.cancel = context.WithCancel(context.WithoutCancel(ctx))
	p.unlisted.Store(!who.Settings.Listed)
	for {
		err := s.arrive(ctx, func() error {
			// Only now, because a plugin can take something out of the inventory of somebody who still waits here.
			saved, ok := s.saves.use(data)
			if !ok {
				return errStale
			}
			return s.enter(p, saved, given.opening)
		})
		if errors.Is(err, errStale) {
			var newer *loan
			if newer, _, err = s.borrow(ctx, who.Profile); err == nil {
				data = newer
				continue
			}
		}
		if err != nil {
			p.cancel()
			return nil, err
		}
		return p, nil
	}
}

// mourn tells of somebody who was let in but does not get into the game, unless the log knows it already.
func (s *Service) mourn(name string, remote netip.AddrPort, err error) {
	if err == nil || errors.Is(err, errGone) || errors.Is(err, errRefused) {
		return
	}
	why := err.Error()
	if known := (interface{ Reason() text.Text })(nil); errors.As(err, &known) {
		why = s.opt.Plain(known.Reason())
	} else if errors.Is(err, context.Canceled) {
		why = s.opt.Plain(s.closed().message)
	}
	s.log.Infof("%s lost connection: %s", s.nameFor(name, remote), why)
}

var errStale = errors.New("there is newer data of the player")

// belongings returns what was made ready for a visitor. Others and those who took too long have to wait for the disk.
func (s *Service) belongings(ctx context.Context, who port.Profile, v *Visitor) (data *loan, bring func(*Place), err error) {
	if v != nil {
		if bring = v.bring; v.loan != nil {
			if data, ok := s.saves.renew(v.loan); ok {
				return data, bring, nil
			}
		}
	}
	data, _, err = s.borrow(ctx, who)
	return data, bring, err
}

// enter puts a player into the world and tells the client about it, in the order the game expects.
func (s *Service) enter(p *Player, saved *nbt.Compound, opening uint64) error {
	if !s.gate.stillOpen(opening) {
		return s.closed()
	}
	if !p.given.forced {
		// others may have come or been banned while the client was being configured
		login, verdict := port.LoginAttempt{Profile: p.profile, Remote: p.link.Remote()}, port.Admission{OK: true, Profile: p.profile}
		if s.judge(login, &verdict); !verdict.OK {
			s.turnedAway(login, verdict.Reason)
			return &ending{verdict.Reason, errRefused}
		}
	}
	a, err := s.opt.Game.Create(p.profile, saved)
	if err != nil {
		s.log.Errorf("%s cannot join: %v", p.profile.Name, err)
		return refusal("the player data cannot be used", "multiplayer.disconnect.invalid_player_data")
	}
	set := s.Settings()
	p.entering = true
	p.body, p.level, p.mode, p.previous = a.Body, a.At.Level, a.Mode, a.Previous
	if p.bring != nil {
		p.bring(&a.At)
	}
	p.level, p.body.Body.Pos, p.body.Body.Rot = a.At.Level, a.At.Pos, a.At.Rot // plugins may ask from now on
	if a.Force != nil {
		a.Mode = a.Force(p)
	}
	s.events.Settling(p, &a.At)
	p.body, p.level, p.mode, p.previous = a.Body, a.At.Level, a.Mode, a.Previous
	p.refresh()
	s.opt.Game.Configure(p.body, p.settings)
	p.active = s.now
	p.viewer = s.opt.Publisher.Add(p.link, p.body, p.View())
	p.viewer.SetSpectator(p.mode == spectator)
	p.viewer.SetReading(p.reading())
	if s.checksChat() {
		p.viewer.SetAccepts(p.accepts)
	}
	s.players = append(s.players, p)
	s.enterLevel(p, p.level)
	s.byBody[p.body.ID], s.byID[p.profile.ID] = p, p
	p.trackSession(int32(p.body.ID))
	s.list()

	login := s.opt.Worlds.Login(p.level)
	p.proof.asked, p.proof.since = s.Enforced(), s.now
	login.Entity, login.Online, login.SecureChat = int32(p.body.ID), set.Online, p.proof.asked
	p.reach(true)
	login.MaxPlayers, login.View, login.Simulation = int32(set.Max), p.told.view, p.told.simulation
	p.death = a.Death
	p.personal(&login.Spawn)
	login.Spawn.PortalCooldown = a.PortalCooldown
	p.viewer.Send(&login)
	p.viewer.Send(&out.ServerInfo{MOTD: set.MOTD, Icon: set.Icon})
	for _, f := range s.greetings() {
		p.viewer.Queue(f)
	}
	p.sendRights()
	former := s.lastName(p)
	s.opt.Game.Join(p.body, a.At)
	p.arrive(p.body.Body, 0)
	p.entering = false
	if part := p.parting; part != nil {
		p.parting = nil
		part()
		return p.verdict()
	}

	at := p.body.Body.Pos
	s.log.Infof("%s logged in with entity id %d at ([%s]%v, %v, %v)", s.nameFor(p.profile.Name, p.link.Remote()), p.body.ID, s.opt.WorldName(p.level), at.X, at.Y, at.Z)
	message := coloured("yellow", "multiplayer.player.joined", s.opt.NameOf(p))
	if former != "" && !strings.EqualFold(former, p.profile.Name) {
		message = coloured("yellow", "multiplayer.player.joined.renamed", s.opt.NameOf(p), text.Plain(former))
	}
	s.events.Joined(p, &message)
	if p.gone {
		return p.verdict()
	}
	if s.opt.Events != nil {
		// Packet listeners build their view of the player in Joined. Send the
		// current values, including any changes made by a join handler.
		p.sendMetadata()
	}
	p.tab.ready, p.tab.hat = true, p.hat()
	p.joinList()
	if message.Value != nil {
		s.Broadcast(message)
	}
	return nil
}

// verdict is what the connection hears about somebody who has left before the end of its login.
func (p *Player) verdict() error {
	if p.returns {
		return nil
	}
	return errGone
}

// lastName asks the store, if it knows, under which name somebody was here the last time.
func (s *Service) lastName(p *Player) string {
	if known, ok := s.opt.Store.(interface{ LastName(id [16]byte) string }); ok {
		return known.LastName(p.profile.ID)
	}
	return ""
}

// greetings are the messages that everybody gets after the login.
func (s *Service) greetings() []*buf.Frame {
	if s.static == nil {
		for _, m := range s.opt.Static {
			if f := s.opt.Publisher.Frame(m); f != nil {
				s.static = append(s.static, f)
			}
		}
	}
	return s.static
}

func (p *Player) personal(spawn *out.Spawn) {
	spawn.Mode, spawn.Previous, spawn.Death = p.mode, p.previous, p.death
}

// Died tells where the player has died last, which its compass shows.
func (p *Player) Died(at out.Death) { p.death = &at }

func (p *Player) sendRights() {
	if rank := p.s.ranks[min(max(p.op, 0), len(p.s.ranks)-1)]; rank != (registry.EntityEvent{}) {
		p.viewer.Send(&out.EntityStatus{ID: int32(p.body.ID), Code: rank})
	}
	if p.s.Settings().NoTab {
		return
	}
	if tree := p.s.opt.Commands.Tree(p); tree != nil {
		p.viewer.Send(tree)
	}
}

// arrive tells the client what it needs in a new level before chunks can follow. The client adds the relative numbers of its place to
// those of the old body.
func (p *Player) arrive(old entity.Body, relative int32) {
	p.viewer.Enter(p.level)
	p.settle(old, relative)
}

// settle gives a new player object of the client its place and everything that belongs to it.
func (p *Player) settle(old entity.Body, relative int32) {
	own := p.s.opt.Game.Own(p.body, nil)
	if p.gone {
		return // a plugin has heard of a window that closes
	}
	for _, m := range own {
		p.viewer.Send(m)
	}
	if !p.entering || p.s.opt.Events == nil {
		p.sendMetadata()
	}
	p.walk.reset(p)
	p.placeFrom(old, p.body.Body.Pos, p.body.Body.Rot, relative)
	for _, m := range p.s.opt.Worlds.Scene(p.level, nil) {
		p.viewer.Send(m)
	}
	p.viewer.Send(&out.Event{Code: waitForChunks})
}

func (p *Player) sendMetadata() {
	if fields := fieldsOf(p.body); len(fields) > 0 {
		p.viewer.Send(&out.EntityData{ID: int32(p.body.ID), Type: p.body.Type, Fields: fields})
	}
}

func fieldsOf(e *entity.Entity) (fields []out.Field) {
	for i, v := range e.Meta {
		if v != nil {
			fields = append(fields, out.Field{Index: uint8(i), Value: v})
		}
	}
	return fields
}

// Parts of the old state that a client keeps in out.Respawn.
const (
	KeepAttributes uint8 = 1
	KeepMetadata   uint8 = 2
)

// Respawn takes the player out of its level and puts it into another one, or again into the same.
// The caller changes the entity, except for its place, before it calls.
func (p *Player) Respawn(to Place, keep uint8) {
	if p.gone {
		return
	}
	p.s.opt.Game.Free(p.body)
	p.viewer.Leave()
	old, from := p.body.Body, p.level
	// A listener may move the player again or kick it before Move returns.
	p.publishWorld(-1)
	p.s.leaveLevel(p)
	p.s.enterLevel(p, to.Level)
	there := p.s.opt.Game.Move(p.body, to)
	if p.gone {
		return // whoever heard of it has kicked the player
	}
	if p.level != there || there != to.Level { // or has sent it elsewhere
		to.Relative = 0
		p.viewer.Leave()
		if p.level != there {
			p.s.leaveLevel(p)
			p.s.enterLevel(p, there)
		}
	}
	p.publishWorld(int32(p.level.Index))
	if p.spawn(keep) {
		p.arrive(old, to.Relative)
	}
	if p.level != from && !p.gone {
		p.s.events.Changed(p, from)
	}
}

// spawn lets the client make a new object for its player. It returns false when a plugin that hears of the commands sends the player away.
func (p *Player) spawn(keep uint8) bool {
	spawn := p.s.opt.Worlds.Login(p.level).Spawn
	p.personal(&spawn)
	p.viewer.Send(&out.Respawn{Spawn: spawn, Keep: keep})
	p.reach(false)
	p.sendRights()
	return !p.gone
}

// Reconfigure sends the client back to the configuration state. The session ends, and the player joins again when the client is done.
func (p *Player) Reconfigure() {
	opening, open := p.s.gate.opening()
	if p.gone || p.leaving || p.parting != nil || !open || p.waits(p.Reconfigure) {
		return
	}
	p.inbox.pause()
	p.returns = true
	p.s.leave(p, "Reconfiguring", nil)
	given := p.given
	given.opening, given.channels = opening, p.channels
	p.s.passes.give(p.profile.ID, p.link.Remote(), given)
	if f := p.s.opt.Publisher.Frame(&out.Reconfigure{}); f != nil {
		p.viewer.Queue(f)
		p.s.opt.Publisher.Flush(p.link)
		f.Release()
	}
}

// leave ends a session. The player is still online and in the world while plugins hear about it. They may use a connection that is
// open, so hangUp, which may be nil, has to wait for them.
func (s *Service) leave(p *Player, why string, hangUp func()) {
	if p.gone || p.leaving {
		return
	}
	p.leaving = true
	s.log.Infof("%s lost connection: %s", p.profile.Name, why)
	message := coloured("yellow", "multiplayer.player.left", s.opt.NameOf(p))
	release := p.keep()
	s.events.Left(p, &message)
	release()
	if hangUp != nil {
		hangUp()
	}
	p.remove()
	p.inbox.close(errGone)
	p.cancel()
	p.tell(&out.PlayerInfoRemove{IDs: [][16]byte{p.profile.ID}})
	if message.Value != nil {
		s.Broadcast(message)
	}
}

func (p *Player) remove() {
	s := p.s
	p.gone = true
	s.saves.put(p.profile.ID, s.opt.Game.Save(p.body))
	s.opt.Game.Free(p.body)
	s.opt.Game.Leave(p.body)
	s.opt.Publisher.Remove(p.viewer)
	s.players = slices.DeleteFunc(s.players, func(o *Player) bool { return o == p })
	s.leaveLevel(p)
	p.trackSession(0)
	delete(s.byBody, p.body.ID)
	delete(s.byID, p.profile.ID)
	s.list()
	p.dropBatch()
}
