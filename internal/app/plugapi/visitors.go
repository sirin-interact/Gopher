package plugapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// visitors have numbers below that of nobody. Any goroutine may use them.
type visitors struct {
	mu   sync.Mutex
	last int32
	by   map[int32]*session.Visitor
	ids  map[*session.Visitor]int32
	new  map[int32]caller // those whose login goes on
}

type caller struct {
	jar      func(key.Key) ([]byte, error)
	balancer netip.AddrPort
}

func (l *visitors) meet(v *session.Visitor) int32 {
	l.mu.Lock()
	defer l.mu.Unlock()
	if id, known := l.ids[v]; known {
		return id
	}
	if l.by == nil {
		l.by, l.ids = map[int32]*session.Visitor{}, map[*session.Visitor]int32{}
	}
	id := l.number()
	l.by[id], l.ids[v] = v, id
	return id
}

func (l *visitors) number() int32 {
	if l.last >= nobody || l.last == math.MinInt32 {
		l.last = nobody
	}
	l.last--
	return l.last
}

// knock gives a number to somebody who logs in. leave ends its use.
func (l *visitors) knock(c caller) (id int32, leave func()) {
	l.mu.Lock()
	id = l.number()
	l.mu.Unlock()
	return id, l.enter(id, c)
}

func (l *visitors) enter(id int32, c caller) (leave func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.new == nil {
		l.new = map[int32]caller{}
	}
	l.new[id] = c
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.new, id)
	}
}

func (l *visitors) caller(id int32) (c caller, known bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c, known = l.new[id]
	return c, known
}

// about is entity.meta for those who are no beings yet. Whoever is about to join has the number of nobody.
func (l *visitors) about(id int32, what string) any {
	if id > nobody || what != "mods" && what != balancer {
		return nil
	}
	if v := l.find(id); v != nil {
		if what == balancer {
			return balancerOf(v.Guest)
		}
		return modsForm(v.Player().Mods)
	}
	if c, logsIn := l.caller(id); logsIn && what == balancer {
		return addressForm(c.balancer)
	}
	return nil
}

const balancer = "balancer"

// balancerOf tells through which proxy a link or a guest comes, "" for none.
func balancerOf(who any) string {
	if b, ok := who.(port.Balanced); ok {
		return addressForm(b.Balancer())
	}
	return ""
}

func addressForm(a netip.AddrPort) string {
	if !a.IsValid() {
		return ""
	}
	return a.String()
}

func (l *visitors) find(id int32) *session.Visitor {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.by[id]
}

func (l *visitors) idOf(v *session.Visitor) (id int32, known bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	id, known = l.ids[v]
	return id, known
}

func (l *visitors) part(v *session.Visitor) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.by, l.ids[v])
	delete(l.ids, v)
}

func (a *API) guestOf(v *session.Visitor) event.Guest {
	about, now := v.Attempt(), v.Player()
	g := event.Guest{ID: a.visitors.meet(v), Profile: profileOf(about.Profile), Address: about.Remote.String(), Host: about.Host, Transferred: about.Transferred,
		Locale: now.Settings.Locale, Left: now.Settings.LeftHanded, View: int32(now.Settings.ViewDistance), Channels: v.Channels()}
	if now.Brand != "" {
		g.Brand = &now.Brand
	}
	return g
}

func (c crowd) Configuring(ctx context.Context, v *session.Visitor) error {
	if !c.bus.Wants(event.KindGuestArrival) {
		v.Release() // nobody else would
		return nil
	}
	return c.bus.FireAsync(ctx, &event.GuestArrival{Who: c.guestOf(v), Again: v.Again()})
}

func (c crowd) Binding(v *session.Visitor, usual string, ask func(func()) error) string {
	if !c.bus.Wants(event.KindRulesSend) {
		return usual
	}
	x := event.RulesSend{Who: c.guestOf(v)}
	if rules := usual; rules != "" {
		x.Rules = &rules
	}
	if ask(func() { c.bus.Fire(&x) }) != nil {
		return usual
	}
	if x.Rules == nil {
		return ""
	}
	return *x.Rules
}

func (c crowd) Arriving(ctx context.Context, v *session.Visitor, fresh bool, find func() (session.Place, error)) (func(*session.Place), text.Text, error) {
	if !c.bus.Wants(event.KindPlayerConfigured) {
		return nil, text.Text{}, nil
	}
	place, err := find()
	if err != nil || place.Level == nil {
		return nil, text.Text{}, err
	}
	x := event.PlayerConfigured{Who: c.guestOf(v), Fresh: fresh, At: at(int32(place.Level.Index), place.Pos, place.Rot)}
	before := x.At
	if err := c.bus.FireAsync(ctx, &x); err != nil {
		return nil, text.Text{}, err
	}
	if x.Kick != nil {
		return nil, *x.Kick, nil
	}
	if x.At == before {
		return nil, text.Text{}, nil
	}
	return func(to *session.Place) { c.begin(x.Who.Profile.Name, to, x.At) }, text.Text{}, nil
}

// Heard passes on what somebody says whom the plugins know.
func (c crowd) Heard(v *session.Visitor, m in.Message) {
	id, known := c.visitors.idOf(v)
	if !known {
		return
	}
	switch m := m.(type) {
	case in.ClickAction:
		c.bus.Fire(&event.GuestClick{ID: id, Key: string(m.ID), Data: m.Data})
	case in.Payload:
		c.bus.Fire(&event.GuestMessage{ID: id, Channel: string(m.Channel), Data: m.Data})
	case in.ResourcePack:
		c.bus.Fire(&event.GuestPack{ID: id, Pack: m.ID, Status: m.Status})
	case in.CookieReply:
		c.baked(id, m)
	case in.Settings:
		c.bus.Fire(&event.GuestSettings{ID: id, Locale: m.Locale, Left: m.LeftHanded, View: int32(m.ViewDistance)})
	}
}

func (c crowd) Departed(v *session.Visitor, joined bool) {
	_, known := c.visitors.idOf(v)
	if !known && (joined || v.Player().Profile.Name == "" || !c.bus.Wants(event.KindGuestGone)) {
		return
	}
	c.bus.Fire(&event.GuestGone{Who: c.guestOf(v), Joined: joined})
	c.visitors.part(v)
}

// Baked passes on what a client has kept for this server or another one.
func (a *API) Baked(p *entities.Player, m in.CookieReply) { a.baked(idOf(p.Entity), m) }

func (a *API) baked(who int32, m in.CookieReply) {
	e := event.CookieAnswer{Who: who, Key: string(m.Key)}
	if m.Data != nil {
		e.Data = &m.Data
	}
	a.bus.Fire(&e)
}

// guest sends m to somebody who is not in the game yet.
func (v voice) guest(id int32, m out.Message) error {
	g := v.api.visitors.find(id)
	if g == nil {
		return ErrGone
	}
	err := g.Send(m)
	switch {
	case errors.Is(err, port.ErrOver):
		return ErrGone
	case err != nil:
		return fmt.Errorf("%w: %w", ErrArgument, err)
	}
	return nil
}

// either sends m to a player or to a guest.
func (v voice) either(who int32, m out.Message) error {
	if who < nobody {
		return v.guest(who, m)
	}
	return v.one(who, m)
}

func (v voice) GuestDialog(id int32, d any) error {
	m, err := v.api.dialog(d)
	if err != nil {
		return err
	}
	return v.guest(id, m)
}

func (v voice) GuestPack(id int32, pack [16]byte, url, sha1 string, forced bool, prompt *text.Text) error {
	m, err := packOf(pack, url, sha1, forced, prompt)
	if err != nil {
		return err
	}
	return v.guest(id, m)
}

func (v voice) GuestPayload(id int32, channel string, data []byte) error {
	return v.guest(id, &out.Payload{Channel: key.Key(channel), Data: data})
}

func (v voice) GuestClose(id int32, why text.Text) error {
	g := v.api.visitors.find(id)
	if g == nil {
		return ErrGone
	}
	g.Close(why)
	return nil
}

func (v voice) GuestClearChat(id int32) error { return v.guest(id, &out.ClearChat{}) }

func (v voice) GuestRelease(id int32) error {
	g := v.api.visitors.find(id)
	if g == nil {
		return ErrGone
	}
	g.Release()
	return nil
}

func (v voice) WhoStoreCookie(who int32, name string, data []byte) error {
	return v.either(who, &out.StoreCookie{Key: key.Key(name), Data: data})
}

func (v voice) WhoAskCookie(who int32, name string) error {
	if c, known := v.api.visitors.caller(who); known && c.jar != nil {
		go func() {
			if data, err := c.jar(key.Key(name)); err == nil {
				v.api.later(func() { v.api.baked(who, in.CookieReply{Key: key.Key(name), Data: data}) })
			}
		}()
		return nil
	}
	return v.either(who, &out.AskCookie{Key: key.Key(name)})
}

func (v voice) WhoTransfer(who int32, host string, port int32) error {
	return v.either(who, &out.Transfer{Host: host, Port: port})
}

// webKinds are the links that the game has a name for.
const webKinds = 10

func linksOf(links []WebLink) ([]out.Link, error) {
	list := make([]out.Link, len(links))
	for i, l := range links {
		if l.Title == nil && l.Kind >= webKinds {
			return nil, fmt.Errorf("%w: no link of the kind %d", ErrArgument, l.Kind)
		}
		list[i] = out.Link{Kind: int32(l.Kind), Title: l.Title, URL: l.Url}
	}
	return list, nil
}

func webLinks(links []out.Link) []WebLink {
	list := make([]WebLink, len(links))
	for i, l := range links {
		list[i] = WebLink{Kind: uint8(l.Kind), Title: l.Title, Url: l.URL}
	}
	return list
}

func (v voice) WhoLinks(who int32, links []WebLink) error {
	list, err := linksOf(links)
	if err != nil {
		return err
	}
	return v.either(who, &out.Links{List: list})
}

func (v voice) ServerSetLinks(links []WebLink) error {
	list, err := linksOf(links)
	if err != nil {
		return err
	}
	change := func() { v.api.game.Sessions.Change(func(s *session.Settings) { s.Links = list }) }
	if v.distant {
		v.api.later(change)
	} else {
		change()
	}
	return nil
}

func (o ops) ServerLinks() ([]WebLink, error) {
	return webLinks(o.api.game.Sessions.Settings().Links), nil
}

func (c crowd) Linking(v *session.Visitor, links []out.Link, ask func(func()) error) ([]out.Link, error) {
	if !c.bus.Wants(event.KindLinksSend) {
		return links, nil
	}
	x := event.LinksSend{Who: c.guestOf(v), Links: webLinks(links)}
	if err := ask(func() { c.bus.Fire(&x) }); err != nil {
		return nil, err
	}
	if changed, err := linksOf(x.Links); err == nil {
		return changed, nil
	}
	return links, nil
}

func (v voice) WhoDetails(who int32, titles, texts []string) error {
	if len(titles) != len(texts) {
		return fmt.Errorf("%w: %d titles for %d texts", ErrArgument, len(titles), len(texts))
	}
	m := &out.ReportDetails{List: make([]out.Detail, len(titles))}
	for i := range titles {
		m.List[i] = out.Detail{Title: titles[i], Text: texts[i]}
	}
	return v.either(who, m)
}

func (o ops) PlayerReconfigure(id int32) error {
	p, s, err := o.api.player(id)
	if err != nil {
		return err
	}
	p.Settled(s.Reconfigure)
	return nil
}

// PlayerList sends only what the client shows, so whoever joins or comes into sight later is on the list again.
func (v voice) PlayerList(id int32, others []int32, on bool) error {
	const listed = 1 << 3
	m := &out.PlayerInfo{Mask: listed}
	for _, other := range others {
		if p := v.api.peers.find(other); p != nil {
			m.Entries = append(m.Entries, out.InfoEntry{ID: p.Profile().ID, Listed: on})
		}
	}
	if len(m.Entries) == 0 {
		return nil
	}
	return v.one(id, m)
}

func (v voice) PlayerWords(id int32, what uint8, words []string) error {
	if what > 2 {
		return fmt.Errorf("%w: nothing is done with words by the number %d", ErrArgument, what)
	}
	return v.one(id, &out.ChatWords{Op: what, List: words})
}

func (v voice) PlayerQuote(id int32, proof []byte, m text.Text, kind string, name text.Text, target *text.Text) error {
	p := v.api.peers.find(id)
	if p == nil {
		return ErrGone
	}
	chat := &out.PlayerChat{Shown: &m, Type: v.api.data.ID("minecraft:chat_type", key.Key(kind)), Name: name, Target: target}
	send := func() { p.Quote(proof, chat) }
	if v.distant {
		proof = bytes.Clone(proof)
		v.api.later(send)
	} else {
		send()
	}
	return nil
}

func (v voice) PlayerUnsay(id int32, proof []byte) error {
	if len(proof) != signed.Size {
		return fmt.Errorf("%w: a signature of %d bytes", ErrArgument, len(proof))
	}
	s := signed.Signature(proof)
	return v.one(id, &out.DeleteChat{Signature: &s})
}

func (o ops) PlayerSigned(id int32, words string) (*Proof, error) {
	p := o.api.peers.find(id)
	if p == nil {
		return nil, ErrGone
	}
	m := p.Signed(words)
	if m == nil {
		return nil, nil
	}
	return &Proof{Signature: m.Signature[:], Time: m.Time, Salt: m.Salt}, nil
}

func (v voice) PlayerHurt(id int32, yaw float32) error {
	return v.one(id, &out.HurtTilt{ID: id, Yaw: yaw})
}

func (v voice) PlayerLook(id int32, from uint8, at geom.Vec3, entity int32, to uint8) error {
	return v.one(id, &out.LookAt{FromEyes: from != 0, At: at, Entity: entity, ToEyes: to != 0})
}

// modsForm has the properties of each mod under its name.
func modsForm(mods []port.Mod) *nbt.Compound {
	all := nbt.NewCompound()
	for _, m := range mods {
		about := nbt.NewCompound()
		for _, p := range m.Properties {
			about.Put(string(p.Name), p.Value)
		}
		all.Put(string(m.Name), about)
	}
	return all
}
