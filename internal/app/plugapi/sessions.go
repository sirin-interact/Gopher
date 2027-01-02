package plugapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Sessions returns what tells the plugins about players. Hand it to the session service.
func (a *API) Sessions() session.Events { return crowd{a} }

type crowd struct{ *API }

// knownChannels tells the host what a client has registered before the game, for which there is no event.
const knownChannels = "gopher:channels"

// shown turns a message that nobody sees into none at all.
func shown(t *text.Text) *text.Text {
	if t.Value == nil {
		return nil
	}
	return t
}

func put(to, from *text.Text) {
	if from == nil {
		*to = text.Text{}
	} else {
		*to = *from
	}
}

func (c crowd) Ping(ctx context.Context, q port.StatusQuery, r *port.StatusReply) {
	if !c.bus.Wants(event.KindServerListPing) {
		return
	}
	e := event.ServerListPing{Address: q.Remote.String(), Host: q.Host, Motd: r.MOTD, Max: int32(r.Max), Online: int32(r.Online), Icon: r.Icon,
		Version: r.VersionName, Protocol: c.data.Version.Protocol, Hidden: r.Hidden, Client: q.Protocol}
	for _, p := range r.Sample {
		e.Sample = append(e.Sample, profileOf(p))
	}
	if c.bus.FireAsync(ctx, &e) != nil {
		return
	}
	r.MOTD, r.Max, r.Online, r.Icon, r.VersionName, r.Protocol, r.Hidden = e.Motd, int(e.Max), int(e.Online), e.Icon, e.Version, e.Protocol, e.Hidden
	r.Sample = r.Sample[:0]
	for _, p := range e.Sample {
		r.Sample = append(r.Sample, profileFrom(p))
	}
}

const queryLimit = 3 * time.Second // for the plugins

// Query lets the plugins have a say in what a monitoring program learns. They are only named with listed.
func (a *API) Query(ctx context.Context, from string, full, listed bool, motd text.Text, x *port.Census) {
	ctx, cancel := context.WithTimeout(ctx, queryLimit)
	defer cancel()
	e := event.ServerQuery{Address: from, Full: full, Listed: listed, Motd: motd, Line: x.MOTD, Version: x.Version, Map: x.Map,
		Online: int32(x.Online), Max: int32(x.Max), Host: x.Host, Port: int32(x.Port), Names: x.Names, Software: x.Software}
	if a.bus.FireAsync(ctx, &e) != nil {
		return
	}
	*x = port.Census{MOTD: e.Line, Version: e.Version, Map: e.Map, Online: int(e.Online), Max: int(e.Max), Host: e.Host, Port: uint16(e.Port), Names: e.Names, Software: e.Software, Plugins: e.Plugins}
}

func (c crowd) Greeter() func(context.Context, *port.Greeting) (bool, error) {
	if !c.bus.Wants(event.KindPlayerHandshake) {
		return nil
	}
	return c.greet
}

func (c crowd) greet(ctx context.Context, g *port.Greeting) (heard bool, err error) {
	e := event.PlayerHandshake{Original: g.Host, From: g.Remote.Addr().String(), Forwarded: g.Forwarded}
	if err := c.bus.FireAsync(ctx, &e); err != nil || e.Cancelled {
		return false, err
	}
	if e.Refusal != nil {
		g.Refusal = *e.Refusal
		return true, nil
	}
	if e.Host != "" {
		g.Host = e.Host
	}
	if e.Address != "" {
		addr, err := netip.ParseAddr(e.Address)
		if err != nil {
			return false, fmt.Errorf("address of a plugin: %w", err)
		}
		g.Remote = netip.AddrPortFrom(addr.Unmap(), g.Remote.Port())
	}
	if e.ID != nil {
		g.Known = &port.Profile{ID: *e.ID}
		if e.Props != "" {
			if err := json.Unmarshal([]byte(e.Props), &g.Known.Properties); err != nil {
				return false, fmt.Errorf("properties of a plugin: %w", err)
			}
		}
	}
	return true, nil
}

func (c crowd) PreLogin(ctx context.Context, a port.LoginAttempt, v *port.Admission) error {
	if !c.bus.Wants(event.KindAsyncPlayerPreLogin) {
		return nil
	}
	id, leave := c.visitors.knock(caller{a.Cookie, port.BalancerOf(ctx)})
	defer leave()
	e := event.AsyncPlayerPreLogin{Profile: profileOf(v.Profile), Address: a.Remote.String(), Host: a.Host, Transferred: a.Transferred, ID: id}
	if err := c.bus.FireAsync(ctx, &e); err != nil {
		return err
	}
	v.Profile = profileFrom(e.Profile)
	if e.Result != uint8(AdmissionAllowed) {
		v.OK, v.Reason = false, e.Kick
	}
	return nil
}

func profileFrom(p Profile) port.Profile {
	r := port.Profile{ID: p.ID, Name: p.Name}
	for _, x := range p.Props {
		q := out.Property{Name: x.Name, Value: x.Value}
		if x.Sig != nil {
			q.Signature = *x.Sig
		}
		r.Properties = append(r.Properties, q)
	}
	return r
}

// verdict finds out in the words of the plugin API why the access lists refused somebody.
func (c crowd) verdict(v *port.Admission) Admission {
	set := c.game.Sessions.Settings()
	key := translationOf(v.Reason)
	switch {
	case v.OK:
		return AdmissionAllowed
	case v.Reason.Value != nil && v.Reason == set.Full, key == "multiplayer.disconnect.server_full":
		return AdmissionKickFull
	case v.Reason.Value != nil && v.Reason == set.NotWhitelisted, key == "multiplayer.disconnect.not_whitelisted":
		return AdmissionKickWhitelist
	case key == "multiplayer.disconnect.banned.reason", key == "multiplayer.disconnect.banned", key == "multiplayer.disconnect.banned_ip.reason":
		return AdmissionKickBanned
	}
	return AdmissionKickOther
}

func translationOf(t text.Text) string {
	c, _ := t.Value.(*nbt.Compound)
	key, _ := c.String("translate")
	return key
}

// Login asks before the player has an entity, so its number is nobody.
func (c crowd) Login(ctx context.Context, a port.LoginAttempt, v *port.Admission) {
	if !c.bus.Wants(event.KindPlayerLogin) {
		return
	}
	e := event.PlayerLogin{
		Info: PlayerInfo{Base: EntityInfo{ID: nobody, UUID: v.Profile.ID, Type: int32(c.data.ID("minecraft:entity_type", "minecraft:player")), At: Loc{W: noWorld}},
			Name: v.Profile.Name, Profile: profileOf(v.Profile), Address: a.Remote.String()},
		Host: a.Host, Result: uint8(c.verdict(v)), Kick: v.Reason,
	}
	defer c.visitors.enter(nobody, caller{balancer: port.BalancerOf(ctx)})()
	c.bus.Fire(&e)
	if v.OK = e.Result == uint8(AdmissionAllowed); !v.OK {
		v.Reason = e.Kick
	}
}

func (c crowd) Joined(p *session.Player, message *text.Text) {
	id := c.meet(p).id
	if list := p.Channels(); len(list) > 0 && c.bus.Wants(event.KindPluginMessage) {
		c.bus.Fire(&event.PluginMessage{P: id, Channel: knownChannels, Data: []byte(strings.Join(list, "\x00"))})
	}
	if c.bus.Wants(event.KindPlayerJoin) {
		e := event.PlayerJoin{P: id, Message: shown(message)}
		c.bus.Fire(&e)
		put(message, e.Message)
	}
	if body := p.Body(); c.bus.Wants(event.KindEntityEnters) && body.Removed == entity.Alive {
		c.entering(body, p.Level())
	}
}

// Left closes the window first, because afterwards the player is nobody any more to the plugins. As on Paper, the own inventory
// closes behind the quit.
func (c crowd) Left(p *session.Player, message *text.Text) {
	x, screen := c.meet(p), c.game.Screen(bodyOf(p))
	screen.Leave()
	noteVisit(bodyOf(p), x.login, time.Now())
	if x.leave != nil {
		*message = *x.leave
	}
	if !x.kicked {
		c.lost(p, x.id, message)
	}
	if c.bus.Wants(event.KindPlayerQuit) {
		reason := QuitReasonDisconnected
		switch fate := translationOf(p.Fate()); {
		case fate == "disconnect.timeout":
			reason = QuitReasonTimedOut
		case fate == "disconnect.packetError", p.Cut():
			reason = QuitReasonErroneousState
		}
		if x.kicked {
			reason = QuitReasonKicked
		}
		e := event.PlayerQuit{P: x.id, Message: shown(message), Reason: uint8(reason)}
		c.bus.Fire(&e)
		put(message, e.Message)
	}
	if w := screen.Window(); w.ID() == 0 && x.opening == nil { // or plugins are just hearing about another one
		windows{c.API, bodyOf(p)}.Closed(w, container.Unloaded)
	}
	x.leavesWorld = true
	if body := p.Body(); body.Removed == entity.Alive {
		beings{API: c.API}.Going(body, p.Level(), entities.LeftBehind)
	}
	c.part(x)
}

func (c crowd) Changed(p *session.Player, from *tick.Level) {
	if c.bus.Wants(event.KindPlayerChangedWorld) {
		c.bus.Fire(&event.PlayerChangedWorld{P: idOf(p.Body()), From: int32(from.Index)})
	}
}

// WithSelf is what Paper says to those who hit or click themselves. It is no text of the game.
var WithSelf = text.Plain("Cannot interact with self!")

// kickCauses names the reasons of the server by the message that players get.
var kickCauses = map[string]KickCause{
	"multiplayer.disconnect.idling": KickCauseIdling, "multiplayer.disconnect.invalid_entity_attacked": KickCauseInvalidEntityAttacked,
	"disconnect.spam": KickCauseSpam, "multiplayer.disconnect.flying": KickCauseFlyingPlayer,
	"multiplayer.disconnect.kicked": KickCauseKickCommand, "multiplayer.disconnect.banned": KickCauseBanned,
	"multiplayer.disconnect.banned.reason": KickCauseBanned, "multiplayer.disconnect.banned_ip.reason": KickCauseIpBanned,
	"multiplayer.disconnect.ip_banned": KickCauseIpBanned, "multiplayer.disconnect.not_whitelisted": KickCauseWhitelist,
	"multiplayer.disconnect.duplicate_login": KickCauseDuplicateLogin, "multiplayer.disconnect.illegal_characters": KickCauseIllegalCharacters,
	"multiplayer.disconnect.invalid_player_movement": KickCauseInvalidPlayerMovement, "multiplayer.disconnect.invalid_vehicle_movement": KickCauseInvalidVehicleMovement,
	"multiplayer.disconnect.chat_validation_failed": KickCauseChatValidationFailed, "multiplayer.disconnect.too_many_pending_chats": KickCauseTooManyPendingChats,
	"multiplayer.disconnect.invalid_public_key_signature": KickCauseInvalidPublicKeySignature, "disconnect.timeout": KickCauseTimeout,
}

func (c crowd) causeOf(p *session.Player, reason text.Text) KickCause {
	set := c.game.Sessions.Settings()
	cause, known := kickCauses[translationOf(reason)]
	switch {
	case c.byPlugin > 0:
		return KickCausePlugin
	case reason.Value != nil && (reason == set.Flying || reason == set.FlyingVehicle):
		cause = KickCauseFlyingPlayer
	case reason == WithSelf:
		return KickCauseSelfInteraction
	case !known && p.Fate().Value == nil && !strings.Contains(translationOf(reason), "disconnect."): // the words of an operator
		return KickCauseKickCommand
	case !known:
		return KickCauseUnknown
	}
	if cause == KickCauseFlyingPlayer && p.Body().Vehicle != 0 {
		return KickCauseFlyingVehicle
	}
	return cause
}

// lost tells of a connection that the server has ended by itself. It is over already, so nobody can keep the player.
func (c crowd) lost(p *session.Player, id int32, message *text.Text) {
	why := p.Fate()
	if why.Value == nil || translationOf(why) == "multiplayer.disconnect.server_shutdown" || !c.bus.Wants(event.KindPlayerKick) {
		return
	}
	e := event.PlayerKick{P: id, Reason: why, Leave: *message, Cause: uint8(c.causeOf(p, why))}
	c.bus.Fire(&e)
	*message = e.Leave
}

func (c crowd) Kicking(p *session.Player, reason *text.Text) bool {
	x := c.meet(p)
	if !c.bus.Wants(event.KindPlayerKick) {
		x.kicked = true
		return true
	}
	leave := text.Text{Value: nbt.NewCompound().Put("translate", "multiplayer.player.left").Put("color", "yellow").
		Put("with", nbt.NewList(nbt.String, p.Login()))}
	usual := leave
	e := event.PlayerKick{P: x.id, Reason: *reason, Leave: leave, Cause: uint8(c.causeOf(p, *reason))}
	c.bus.Fire(&e)
	if e.Cancelled {
		return false
	}
	*reason, x.kicked = e.Reason, true
	if e.Leave != usual {
		x.leave = &e.Leave
	}
	return true
}

func (c crowd) Follows() bool { return c.bus.Wants(event.KindPlayerMove) }

func (c crowd) ClientTicks() bool { return c.bus.Wants(event.KindClientTick) }

func (c crowd) ClientTick(p *session.Player) {
	if c.ClientTicks() {
		x := c.clientTicks.Take()
		defer c.clientTicks.Give(x)
		x.P = idOf(p.Body())
		c.bus.Fire(x)
	}
}

func (c crowd) Moving(p *session.Player, to *session.Place) bool {
	if !c.bus.Wants(event.KindPlayerMove) {
		return true
	}
	body := p.Body()
	e := c.moves.Take()
	defer c.moves.Give(e)
	e.P, e.From, e.Ground = idOf(body), at(int32(p.Level().Index), body.Body.Pos, body.Body.Rot), body.Body.OnGround
	e.To = at(int32(to.Level.Index), to.Pos, to.Rot)
	before := e.To
	c.bus.Fire(e)
	return (e.To == before || c.replace(to, e.To)) && !e.Cancelled // then it says where the player goes back to
}

// replace takes over where a plugin wants somebody to go. It reports false when there is no such place.
func (a *API) replace(to *session.Place, wish Loc) bool {
	l, pos, rot, err := a.place(wish)
	if err != nil {
		return false
	}
	to.Level, to.Pos, to.Rot = l, pos, rot
	return true
}

// Teleporting also refuses a world that somebody closes meanwhile.
func (c crowd) Teleporting(p *session.Player, to *session.Place, cause string) bool {
	return c.sending(p, to, cause) && c.open(to.Level)
}

func (c crowd) sending(p *session.Player, to *session.Place, cause string) bool {
	if !c.bus.Wants(event.KindPlayerTeleport) {
		return true
	}
	body := p.Body()
	e := event.PlayerTeleport{P: idOf(body), From: at(int32(p.Level().Index), body.Body.Pos, body.Body.Rot),
		To: at(int32(to.Level.Index), to.Pos, to.Rot), Cause: cause, Flags: uint32(to.Relative)}
	before := e.To
	c.bus.Fire(&e)
	if e.Cancelled {
		return false
	}
	return e.To == before || c.replace(to, e.To)
}

func (c crowd) Command(p *session.Player, line *string) bool {
	if !c.bus.Wants(event.KindPlayerCommandPreprocess) {
		return true
	}
	e := event.PlayerCommandPreprocess{P: idOf(p.Body()), Line: *line}
	c.bus.Fire(&e)
	*line = e.Line
	return !e.Cancelled
}

const theConsole = -1 // among those who do not see a line of the chat

func (c crowd) Chatting(ctx context.Context, p *session.Player, said *session.Said) error {
	if !c.bus.Wants(event.KindAsyncChat) {
		return nil
	}
	e := event.AsyncChat{P: int32(p.Body().ID), Message: said.Content, Viewers: make([]int32, len(said.To))}
	if m := said.Proof; m != nil {
		e.Signed, e.Proof, e.Time, e.Salt = true, m.Signature[:], m.Time, m.Salt
	}
	for i, to := range said.To {
		e.Viewers[i] = int32(to.Body().ID)
	}
	if err := c.bus.FireAsync(ctx, &e); err != nil {
		return err
	}
	said.Cancelled, said.Content, said.Line = e.Cancelled, e.Message, e.Line
	if len(e.Hidden) > 0 {
		said.Unlogged = slices.Contains(e.Hidden, theConsole)
		said.To = slices.DeleteFunc(slices.Clone(said.To), func(to *session.Player) bool { return slices.Contains(e.Hidden, int32(to.Body().ID)) })
	}
	return nil
}

func (c crowd) Completing(ctx context.Context, p *session.Player, line string, r *session.Completion) error {
	if !c.bus.Wants(event.KindAsyncTabComplete) {
		return nil
	}
	e := event.AsyncTabComplete{Sender: int32(p.Body().ID), Line: line}
	if err := c.bus.FireAsync(ctx, &e); err != nil {
		return err
	}
	if r.List, r.Tips, r.Done = e.List, e.Tips, e.Done; e.Cancelled {
		r.List, r.Done = nil, true
	}
	return nil
}

func (c crowd) Suggesting(p *session.Player, line string, words *out.Suggestions) bool {
	if !c.bus.Wants(event.KindWordsSend) {
		return true
	}
	e := event.WordsSend{P: idOf(p.Body()), Line: line, Start: words.Start, Length: words.Length, List: make([]string, len(words.List))}
	for i, s := range words.List {
		if e.List[i] = s.Text; s.Tip == nil {
			continue
		}
		if e.Tips == nil {
			e.Tips = slices.Repeat([]text.Text{text.Plain("")}, len(e.List))
		}
		e.Tips[i] = *s.Tip
	}
	c.bus.Fire(&e)
	now := session.Completion{List: e.List, Tips: e.Tips}
	words.Start, words.Length, words.List = e.Start, e.Length, make([]out.Suggestion, len(e.List))
	for i, s := range e.List {
		words.List[i] = out.Suggestion{Text: s, Tip: now.Tip(i)}
	}
	return !e.Cancelled
}
