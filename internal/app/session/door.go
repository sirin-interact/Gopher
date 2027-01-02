package session

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// gate tells whether logins are welcome. Its number changes with every closing, so that nobody slips in who was admitted before.
type gate struct{ state atomic.Uint64 }

func (g *gate) set(open bool) {
	if number, isOpen := g.opening(); open != isOpen {
		g.state.Store(number + 1)
	}
}

// opening returns a number that is valid until the gate closes.
func (g *gate) opening() (number uint64, open bool) {
	number = g.state.Load()
	return number, number&1 != 0
}

func (g *gate) stillOpen(number uint64) bool { return g.state.Load() == number }

const (
	manyPasses = 8192 // before old ones are thrown away
	oldPass    = time.Minute
)

type passKey struct {
	id     [16]byte
	remote netip.AddrPort
}

type pass struct {
	opening uint64
	forced  bool // a plugin let the player in against the lists
	host    string
	moved   bool // by another server
	at      time.Duration
	visitor *Visitor // when everything is ready for him

	channels channels // from the game, when he comes back to the configuration
}

// passes remembers who was admitted and which players are about to join.
type passes struct {
	now func() time.Duration

	mu      sync.Mutex
	list    map[passKey]pass
	limit   int
	joining map[[16]byte]bool
}

func (p *passes) give(id [16]byte, remote netip.AddrPort, given pass) {
	given.at = p.now()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.list == nil {
		p.list = map[passKey]pass{}
	}
	if len(p.list) >= max(p.limit, manyPasses) {
		for k, old := range p.list {
			if old.opening != given.opening || given.at-old.at > oldPass {
				delete(p.list, k)
			}
		}
		p.limit = 2 * len(p.list)
	}
	p.list[passKey{id, remote}] = given
}

func (p *passes) find(id [16]byte, remote netip.AddrPort) (given pass, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	given, ok = p.list[passKey{id, remote}]
	return given, ok
}

func (p *passes) drop(id [16]byte, remote netip.AddrPort) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.list, passKey{id, remote})
}

// use takes a pass back, also together with an error. Until done is called nobody else can join with the same id.
func (p *passes) use(id [16]byte, remote netip.AddrPort) (pass, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	k := passKey{id, remote}
	given, ok := p.list[k]
	if !ok {
		return pass{}, refusal("the player was not admitted", "multiplayer.disconnect.generic")
	}
	delete(p.list, k)
	if p.joining[id] {
		return given, refusal("the player joins on another connection", "multiplayer.disconnect.duplicate_login")
	}
	if p.joining == nil {
		p.joining = map[[16]byte]bool{}
	}
	p.joining[id] = true
	return given, nil
}

func (p *passes) done(id [16]byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.joining, id)
}

const (
	sampleSize = 12
	pingLimit  = 3 * time.Second // for plugins, after which the usual answer has to do
)

func (s *Service) Status(ctx context.Context, q port.StatusQuery) port.StatusReply {
	set, players := s.Settings(), s.Players()
	r := port.StatusReply{Hidden: set.Hidden || q.Legacy && (set.NoLegacy || len(set.Doors) > 0), MOTD: set.MOTD, Online: len(players), Max: set.Max, Icon: set.Icon, VersionName: set.VersionName, Contact: set.Contact,
		EnforcesSecure: s.Enforced()}
	if r.Hidden {
		return r
	}
	if !set.Anonymous && set.Sample > 0 && len(players) > 0 {
		first := rand.IntN(len(players))
		for i := range min(set.Sample, len(players)) {
			p := players[(first+i)%len(players)]
			if p.unlisted.Load() {
				r.Sample = append(r.Sample, port.Profile{Name: "Anonymous Player"})
			} else {
				r.Sample = append(r.Sample, port.Profile{ID: p.profile.ID, Name: p.profile.Name})
			}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, pingLimit)
	defer cancel()
	s.events.Ping(ctx, q, &r)
	return r
}

func (s *Service) Greeter() func(context.Context, *port.Greeting) (bool, error) {
	return s.events.Greeter()
}

// Names lists the players for programs that ask for them, without those who want no mention.
func (s *Service) Names() (names []string) {
	if s.Settings().Anonymous {
		return nil
	}
	for _, p := range s.Players() {
		if !p.unlisted.Load() {
			names = append(names, p.profile.Name)
		}
	}
	return names
}

func deny(v *port.Admission, reason text.Text) { v.OK, v.Reason = false, reason }

var (
	errClosed  = errors.New("the server does not accept players")
	errRefused = errors.New("the player may not join any more")
)

func (s *Service) closed() *ending {
	return &ending{or(s.Settings().Closed, "multiplayer.disconnect.server_shutdown"), errClosed}
}

func (s *Service) Admit(ctx context.Context, a port.LoginAttempt) (port.Admission, error) {
	verdict := port.Admission{Profile: a.Profile, Reason: s.closed().message}
	opening, open := s.gate.opening()
	if !open {
		return verdict, nil
	}
	verdict.OK = true
	if err := s.events.PreLogin(ctx, a, &verdict); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			s.log.Warnf("%s cannot join, because a plugin did not finish its check of the login in time. It may wait for a service that does not answer", a.Profile.Name)
			return port.Admission{}, err
		}
		s.log.Warnf("%s cannot join, no plugin could check the login: %v", a.Profile.Name, err)
		deny(&verdict, s.closed().message)
	}
	if verdict.OK {
		s.log.Infof("UUID of player %s is %s", verdict.Profile.Name, entity.UUID(verdict.Profile.ID).String())
		a.Profile = verdict.Profile
		var kept *Player
		if err := s.opt.Loop.Ask(ctx, func() { kept = s.admit(ctx, a, &verdict, opening) }); err != nil {
			return port.Admission{}, err
		}
		if kept != nil {
			select {
			case <-kept.ctx.Done(): // he is out of the world, and his data is ready for the next session
			case <-ctx.Done():
				s.passes.drop(verdict.Profile.ID, a.Remote)
				return port.Admission{}, ctx.Err()
			}
		}
	}
	if !verdict.OK {
		s.turnedAway(a, verdict.Reason)
	}
	return verdict, nil
}

func (s *Service) turnedAway(a port.LoginAttempt, why text.Text) {
	s.log.Infof("%s was not let in: %s", s.nameFor(a.Profile.Name, a.Remote), s.opt.Plain(why))
}

// admit returns the former session of the player when a plugin keeps it. Then the next one has to wait for its end.
func (s *Service) admit(ctx context.Context, a port.LoginAttempt, v *port.Admission, opening uint64) (kept *Player) {
	if !s.gate.stillOpen(opening) {
		deny(v, s.closed().message)
		return nil
	}
	s.judge(a, v)
	refused := !v.OK
	s.events.Login(ctx, a, v)
	switch {
	case !v.OK:
	case !s.gate.stillOpen(opening):
		deny(v, s.closed().message)
	default:
		kept = s.evict(v.Profile.ID)
		s.passes.give(v.Profile.ID, a.Remote, pass{opening: opening, forced: refused, host: a.Host, moved: a.Transferred})
	}
	return kept
}

const sameName = "multiplayer.disconnect.duplicate_login"

// evict ends the session of somebody who logs in again. It returns the session when a plugin wants him to stay.
func (s *Service) evict(id [16]byte) (kept *Player) {
	if p := s.byID[id]; p != nil && !p.lost {
		p.Kick(translate(sameName))
	}
	return s.staying(id)
}

// staying returns the session of somebody who is in the game and not about to leave.
func (s *Service) staying(id [16]byte) *Player {
	if p := s.byID[id]; p != nil && p.lost {
		p.end(translate(sameName))
	}
	if p := s.byID[id]; p != nil && !p.leaving && p.parting == nil { // else he goes as soon as plugins have heard of it
		return p
	}
	return nil
}

// judge asks the access lists.
func (s *Service) judge(a port.LoginAttempt, v *port.Admission) {
	set, id, lists := s.Settings(), entity.UUID(v.Profile.ID).String(), &s.opt.Access
	if ban, ok := active(lists.Bans, id); ok {
		deny(v, banned(ban, "multiplayer.disconnect.banned"))
		return
	}
	if set.Whitelist && !listed(lists.Whitelist, id) && !listed(lists.Ops, id) {
		deny(v, or(set.NotWhitelisted, "multiplayer.disconnect.not_whitelisted"))
		return
	}
	if ban, ok := active(lists.AddressBans, port.AddressID(a.Remote.Addr())); ok {
		deny(v, banned(ban, "multiplayer.disconnect.banned_ip"))
		return
	}
	if len(s.players) < set.Max {
		return
	}
	staying := 0
	for _, p := range s.players {
		if !p.lost && p.profile.ID != v.Profile.ID {
			staying++
		}
	}
	if staying >= set.Max && !bypasses(lists.Ops, id) {
		deny(v, or(set.Full, "multiplayer.disconnect.server_full"))
	}
}
