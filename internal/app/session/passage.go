package session

import (
	"context"
	"sync/atomic"
)

// passage lets players come and go one at a time. Plugins can take milliseconds for each of them, so all other work of the
// engine gets its turn in between.
type passage struct {
	out     []func()
	in      []*arrival
	entered int  // arrivals since the last tick
	posted  bool // the engine will come for the next one
}

// arrival is a player who waits to enter.
type arrival struct {
	enter   func() error
	taken   atomic.Bool // by the tick goroutine or by a connection that gives up
	refused error
	over    chan struct{}
}

// arrive runs enter when it is the turn of this player. It returns only when enter has finished or will never run.
func (s *Service) arrive(ctx context.Context, enter func() error) error {
	a := &arrival{enter: enter, over: make(chan struct{})}
	if err := s.opt.Loop.Ask(ctx, func() { s.await(a) }); err != nil {
		return err
	}
	select {
	case <-a.over:
	case <-ctx.Done():
		if a.taken.CompareAndSwap(false, true) {
			return ctx.Err()
		}
		<-a.over
	}
	return a.refused
}

func (a *arrival) finish(f func() error) (first bool) {
	if !a.taken.CompareAndSwap(false, true) {
		return false
	}
	defer close(a.over)
	a.refused = f()
	return true
}

func (s *Service) await(a *arrival) {
	if _, open := s.gate.opening(); !open {
		a.finish(func() error { return s.closed() })
		return
	}
	s.passage.in = append(s.passage.in, a)
	s.next()
}

// depart lets the player leave after those who have lost the connection before.
func (s *Service) depart(p *Player, why string) {
	p.lost = true
	s.passage.out = append(s.passage.out, func() { s.leave(p, why) })
	s.next()
}

func (s *Service) mayEnter() bool {
	most := s.Settings().Joins
	return most <= 0 || s.passage.entered < most
}

func (s *Service) next() {
	w := &s.passage
	if !w.posted && (len(w.out) > 0 || len(w.in) > 0 && s.mayEnter()) {
		w.posted = true
		s.opt.Loop.Post(s.pass)
	}
}

// pass lets one player leave or, when nobody does, enter.
func (s *Service) pass() {
	w := &s.passage
	w.posted = false
	if len(w.out) > 0 {
		leave := w.out[0]
		w.out[0] = nil
		w.out = w.out[1:]
		leave()
	} else {
		for len(w.in) > 0 && s.mayEnter() {
			a := w.in[0]
			w.in[0] = nil
			w.in = w.in[1:]
			if a.finish(a.enter) {
				w.entered++
				break
			}
		}
	}
	s.next()
}

// turnAway refuses everybody who waits to enter.
func (s *Service) turnAway() {
	for _, a := range s.passage.in {
		a.finish(func() error { return s.closed() })
	}
	s.passage.in = nil
}
