package session

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	doorstepSize = 64              // clients that wait between the two states, where they hear nothing
	doorstepTime = 2 * time.Second // after which a client that does not answer makes room for others
	lostAfter    = time.Minute
	mostChannels = 128
	longestName  = 256 // of a channel
	mostTold     = 32  // things that plugins hear of one visitor before others have their turn
)

// Visitor is somebody whose client is being configured. Any goroutine may use it.
type Visitor struct {
	port.Guest
	s        *Service
	again    bool
	released chan struct{}
	release  func() // closes released
	depart   func(joined bool)

	mu       sync.Mutex
	player   port.Player
	attempt  port.LoginAttempt
	channels channels
	told     []func() // for the tick goroutine
	telling  bool

	// for the goroutine that prepares, and then for the one that joins
	bring  func(*Place)
	loan   *loan
	expire func()
	lost   *time.Timer
}

var _ port.Visit = (*Visitor)(nil)

func (s *Service) Receive(g port.Guest, again bool) port.Visit {
	v := &Visitor{Guest: g, s: s, again: again, released: make(chan struct{}), expire: func() {}}
	v.release = sync.OnceFunc(func() { close(v.released) })
	var once sync.Once
	v.depart = func(joined bool) {
		once.Do(func() { v.tell(func() { s.events.Departed(v, joined) }) })
	}
	s.visiting.Lock()
	defer s.visiting.Unlock()
	s.visitors[v] = struct{}{}
	return v
}

// sendAway ends the connections of all visitors.
func (s *Service) sendAway(reason text.Text) {
	s.visiting.Lock()
	defer s.visiting.Unlock()
	for v := range s.visitors {
		v.Close(reason)
	}
}

// tell runs f on the tick goroutine, after all that came before.
func (v *Visitor) tell(f func()) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.told = append(v.told, f)
	if !v.telling {
		v.telling = true
		v.s.opt.Loop.Post(v.pass)
	}
}

// pass does not hold up the tick for a client that sends thousands of messages.
func (v *Visitor) pass() {
	for range mostTold {
		v.mu.Lock()
		if len(v.told) == 0 {
			v.telling, v.told = false, nil
			v.mu.Unlock()
			return
		}
		f := v.told[0]
		v.told[0], v.told = nil, v.told[1:]
		v.mu.Unlock()
		f()
	}
	v.s.opt.Loop.Post(v.pass)
}

// Player is what is known of him by now.
func (v *Visitor) Player() port.Player {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.player
}

func (v *Visitor) Attempt() port.LoginAttempt {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.attempt
}

// Channels are those of plugins that the client listens to.
func (v *Visitor) Channels() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.channels)
}

// Again reports whether he comes from the game. Then he stays until somebody releases him.
func (v *Visitor) Again() bool { return v.again }

func (v *Visitor) Release() { v.release() }

// Prepare lets plugins deal with a player and gets everything ready for him, while his client still answers keep-alives.
func (v *Visitor) Prepare(ctx context.Context, who port.Player) error {
	given, admitted := v.s.passes.find(who.Profile.ID, v.Remote())
	if !admitted {
		return refusal("the player was not admitted", "multiplayer.disconnect.generic")
	}
	err := v.prepare(ctx, who, given)
	if err != nil && !v.s.gate.stillOpen(given.opening) {
		return v.s.closed()
	}
	return err
}

// Rules lets plugins decide what a player has to agree to.
func (v *Visitor) Rules(ctx context.Context, who port.Player, usual string) string {
	given, admitted := v.s.passes.find(who.Profile.ID, v.Remote())
	if !admitted {
		return usual
	}
	v.meet(who, given)
	return v.s.events.Binding(v, usual, func(f func()) error { return v.s.opt.Loop.Ask(ctx, f) })
}

func (v *Visitor) meet(who port.Player, given pass) port.LoginAttempt {
	attempt := port.LoginAttempt{Profile: who.Profile, Remote: v.Remote(), Host: given.host, Transferred: given.moved}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.player, v.attempt = who, attempt
	for _, name := range given.channels {
		v.channels.add(name)
	}
	return attempt
}

func (v *Visitor) prepare(ctx context.Context, who port.Player, given pass) error {
	s, id, attempt := v.s, who.Profile.ID, v.meet(who, given)
	links, err := s.events.Linking(v, s.Settings().Links, func(f func()) error { return s.opt.Loop.Ask(ctx, f) })
	if err == nil && len(links) > 0 {
		err = v.Send(&out.Links{List: links})
	}
	if err != nil {
		return err
	}
	if err := s.events.Configuring(ctx, v); err != nil {
		return err
	}
	if v.again {
		select {
		case <-v.released:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err := s.awaitEnd(ctx, id); err != nil {
		return err
	}
	loan, saved, err := s.borrow(ctx, who.Profile)
	if err != nil {
		return err
	}
	v.loan = loan
	bring, reason, err := s.events.Arriving(ctx, v, !port.HasPlayed(saved), func() (at Place, err error) {
		err = s.opt.Loop.Ask(ctx, func() { at = s.opt.Game.Place(saved) })
		return at, err
	})
	if err != nil {
		return err
	}
	if reason.Value != nil {
		s.turnedAway(attempt, reason)
		return &ending{reason, errRefused}
	}
	if v.bring = bring; bring == nil {
		if err := s.approach(ctx, saved); err != nil {
			return err
		}
	}
	select {
	case s.doorstep <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	leave := sync.OnceFunc(func() {
		s.saves.giveBack(loan)
		<-s.doorstep
	})
	timer := time.AfterFunc(doorstepTime, leave)
	v.expire = func() { timer.Stop(); leave() }
	given.visitor = v
	s.passes.give(id, v.Remote(), given)
	return nil
}

// approach waits for the land where a player has been last. Plugins look at it when he joins, and everybody would have to wait for them.
func (s *Service) approach(ctx context.Context, saved *nbt.Compound) error {
	if !port.HasPlayed(saved) {
		return nil
	}
	there := make(chan struct{})
	err := s.opt.Loop.Ask(ctx, func() {
		if at := s.opt.Game.Place(saved); at.Level != nil {
			s.opt.Game.Approach(at, func() { close(there) })
		} else {
			close(there)
		}
	})
	if err != nil {
		return err
	}
	select {
	case <-there:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (v *Visitor) Hear(m in.Message) {
	v.mu.Lock()
	switch m := m.(type) {
	case in.Settings:
		v.player.Settings = m
	case in.Payload:
		v.channels.hear(m)
	}
	v.mu.Unlock()
	if v.s.opt.Events != nil {
		v.tell(func() { v.s.events.Heard(v, m) })
	}
}

// channels are those of plugins that a client listens to. They outlast the configuration, in both directions.
type channels []string

func (c *channels) add(name string) {
	if name != "" && len(name) <= longestName && len(*c) < mostChannels && !slices.Contains(*c, name) {
		*c = append(*c, strings.Clone(name))
	}
}

// hear takes note of the channels that a client names, with zeros in between.
func (c *channels) hear(m in.Payload) {
	on := m.Channel == "minecraft:register"
	if !on && m.Channel != "minecraft:unregister" {
		return
	}
	for name := range strings.SplitSeq(string(m.Data), "\x00") {
		if on {
			c.add(name)
		} else if i := slices.Index(*c, name); i >= 0 {
			*c = slices.Delete(*c, i, i+1)
		}
	}
}

func (v *Visitor) Over(err error) {
	v.s.visiting.Lock()
	delete(v.s.visitors, v)
	v.s.visiting.Unlock()
	if err == nil {
		v.lost = time.AfterFunc(lostAfter, func() { v.depart(false) }) // there may be no Join when the connection breaks now
		return
	}
	v.expire()
	if v.loan != nil {
		v.s.saves.giveBack(v.loan)
	}
	v.s.passes.drop(v.Attempt().Profile.ID, v.Remote())
	v.depart(false)
}

// enters is called by Join.
func (v *Visitor) enters() {
	if v.lost != nil {
		v.lost.Stop()
	}
}

const endPause = 10 * time.Millisecond

// awaitEnd waits until the former session of somebody who comes in again is over. A session that stays has begun since he was let in, so
// that another connection was quicker, and he is refused.
func (s *Service) awaitEnd(ctx context.Context, id [16]byte) error {
	for slices.ContainsFunc(s.Players(), func(p *Player) bool { return p.profile.ID == id }) {
		stays := false
		if err := s.opt.Loop.Ask(ctx, func() { stays = s.staying(id) != nil }); err != nil {
			return err
		}
		if stays {
			return refusal("the player is in the game on another connection", sameName)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(endPause):
		}
	}
	return nil
}

// borrow reads the data of a player.
func (s *Service) borrow(ctx context.Context, who port.Profile) (*loan, *nbt.Compound, error) {
	l, data, err := s.saves.lend(ctx, who.ID)
	if ctx.Err() != nil {
		s.saves.giveBack(l)
		return nil, nil, ctx.Err()
	}
	if err != nil {
		s.saves.giveBack(l)
		s.log.Errorf("The data of %s cannot be read, so the player cannot join: %v", who.Name, err)
		return nil, nil, refusal("the player data cannot be read", "multiplayer.disconnect.invalid_player_data")
	}
	return l, data, nil
}
