package manage

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
)

const (
	watchEvery    = 250 * time.Millisecond
	activityEvery = 30 * time.Second
	notification  = space + "notification/"
)

// census is everything that clients hear about when it changes. Commands, plugins and files change it as well as clients do, so
// it is looked at again and again while there are clients.
type census struct {
	players                       []player
	ops, allowed, bans, addresses []port.Access
	rules                         []Rule
	begun, done, visits           uint64
	heartbeat                     int
	state                         state
}

func (s *Server) look(ctx context.Context) (now *census, err error) {
	err = s.do(ctx, func(b Backend) error {
		now = &census{
			ops: b.Ops().All(), allowed: b.Allowed().All(), bans: b.Bans().All(), addresses: b.BannedAddresses().All(),
			rules: slices.Clone(b.Rules()), visits: b.Visits(), heartbeat: b.Properties().HeartbeatSeconds, state: s.state(b),
		}
		now.players = now.state.Players
		now.begun, now.done = b.Saves()
		return nil
	})
	return now, err
}

// changes appends a notice for everything that came or went.
func changes[T any](notices []notice, group string, before, now []T, id func(T) string, came, went func(T) any) []notice {
	known := make(map[string]bool, len(before))
	for _, x := range before {
		known[id(x)] = true
	}
	for _, x := range now {
		if key := id(x); known[key] {
			delete(known, key)
		} else {
			notices = append(notices, told(group+"/"+addedTo(group), came(x)))
		}
	}
	for _, x := range before {
		if known[id(x)] {
			notices = append(notices, told(group+"/"+removedFrom(group), went(x)))
		}
	}
	return notices
}

func addedTo(group string) string {
	if group == "players" {
		return "joined"
	}
	return "added"
}

func removedFrom(group string) string {
	if group == "players" {
		return "left"
	}
	return "removed"
}

func told(name string, params ...any) notice { return notice{rpcVersion, notification + name, params} }

func (c *census) since(before *census) (notices []notice) {
	entry := func(a port.Access) string { return a.ID }
	shown := func(a port.Access) any { return player{a.ID, a.Name} }
	if c.begun != before.begun {
		notices = append(notices, told("server/saving"))
	}
	if c.done != before.done {
		notices = append(notices, told("server/saved"))
	}
	itself := func(p player) any { return p }
	notices = changes(notices, "players", before.players, c.players, func(p player) string { return p.ID }, itself, itself)
	notices = changes(notices, "operators", before.ops, c.ops, entry, func(a port.Access) any { return operators.show(a) }, func(a port.Access) any { return operators.show(a) })
	notices = changes(notices, "allowlist", before.allowed, c.allowed, entry, shown, shown)
	notices = changes(notices, "bans", before.bans, c.bans, entry, func(a port.Access) any { return bans.show(a) }, shown)
	notices = changes(notices, "ip_bans", before.addresses, c.addresses, entry, func(a port.Access) any { return addressBans.show(a) }, func(a port.Access) any { return a.ID })
	for i, r := range c.rules {
		if i < len(before.rules) && r.Name == before.rules[i].Name && r.Value != before.rules[i].Value {
			notices = append(notices, told("gamerules/updated", r.shown()))
		}
	}
	return notices
}

// watch tells the clients what happens.
func (s *Server) watch(ctx context.Context) {
	tick := time.NewTicker(s.every)
	defer tick.Stop()
	var beat, active time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		s.mu.Lock()
		switch {
		case len(s.clients) == 0:
		case !closed(s.ready()):
			if at := time.Now(); s.Version.Protocol >= protocol26_2 && s.Heartbeat > 0 && at.Sub(beat) >= time.Duration(s.Heartbeat)*time.Second {
				beat = at
				s.tell([]notice{told("server/status", state{Version: s.Version})})
			}
		default:
			if now, err := s.look(ctx); err == nil {
				if s.last == nil { // they were there before the server
					s.last = now
				}
				notices := now.since(s.last)
				at := time.Now()
				if now.visits != s.last.visits && at.Sub(active) >= activityEvery {
					active, notices = at, append(notices, told("server/activity"))
				}
				if now.heartbeat > 0 && at.Sub(beat) >= time.Duration(now.heartbeat)*time.Second {
					beat, notices = at, append(notices, told("server/status", now.state))
				}
				s.last = now
				s.tell(notices)
			}
		}
		s.mu.Unlock()
	}
}

// Upgrading tells clients since 26.3 that the folders of a world change. The function that it returns tells how that ended.
func (s *Server) Upgrading() (end func(error)) {
	s.announce("world/upgrade_started")
	s.announce("world/upgrade_progress", 0.0)
	return func(err error) {
		if err != nil {
			s.announce("world/upgrade_failed", "The world upgrade failed during file fixing")
			return
		}
		s.announce("world/upgrade_finished")
	}
}

func (s *Server) announce(name string, params ...any) {
	if s.Version.Protocol < protocol26_3 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tell([]notice{told(name, params...)})
}

// tell needs the lock. A client that does not read for a long time loses its connection.
func (s *Server) tell(notices []notice) {
	for _, n := range notices {
		message := encode(n)
		for c := range s.clients {
			select {
			case c.outbox <- message:
			default:
				c.cancel()
			}
		}
	}
}

// farewell is the last thing that clients hear. stops is false when only the connections end, for there is no last save then.
func (s *Server) farewell(stops bool) {
	s.say("server/stopping")
	if stops && s.Final != nil {
		if s.say("server/saving"); s.Final() {
			s.say("server/saved")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.clients {
		c.cancel()
	}
}

// say tells all clients something and returns once they have it. One that does not read keeps nobody waiting for long.
func (s *Server) say(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	message := encode(told(name))
	var all sync.WaitGroup
	for c := range s.clients {
		all.Go(func() {
			_ = c.conn.SetWriteDeadline(time.Now().Add(endTimeout))
			_ = c.send(frameText, message, endTimeout)
		})
	}
	all.Wait()
}
