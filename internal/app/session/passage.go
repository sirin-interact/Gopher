package session

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
)

// passage lets players come and go one at a time. Plugins can take milliseconds for each of them, so all other work of the
// engine gets its turn in between. Nobody goes when that would delay the next tick, except now and then somebody who would never go.
type passage struct {
	out     []func()
	in      []*arrival
	entered int           // arrivals since the last tick
	passed  int           // players for whom there was time since the last tick
	saved   time.Duration // for the one who waits, as long as there is time for nobody
	held    bool          // that is enough, so one gets through anyway
	posted  bool          // the engine will come for the next one
	cost    time.Duration // of one of them, on average of late
}

const (
	mostCost   = tick.Period / 2 // or somebody expensive would never find enough time
	savedATick = tick.Period / 4 // somebody cheap gets through in every tick, and a tick that is late can be made up for after somebody expensive
)

func (w *passage) tick() {
	if w.saved += savedATick; w.passed > 0 || len(w.out)+len(w.in) == 0 {
		w.saved = 0
	}
	w.held = w.saved > 0 && w.saved >= w.cost
	w.entered, w.passed = 0, 0
}

// fits reports whether there is time for one more before the next tick.
func (s *Service) fits() bool { return s.opt.Left == nil || s.opt.Left() >= s.passage.cost }

func (w *passage) learn(cost time.Duration) {
	cost = min(cost, mostCost)
	if w.cost == 0 {
		w.cost = cost
	}
	w.cost += (cost - w.cost) / 4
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
	s.passage.out = append(s.passage.out, func() { s.leave(p, why, nil) })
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
	if s.fits() {
		w.passed++
	} else if !w.held {
		return // the next tick comes back to this
	}
	w.held, w.saved = false, 0
	start := s.opt.Now()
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
	w.learn(s.opt.Now() - start)
	s.next()
}

// turnAway refuses everybody who waits to enter.
func (s *Service) turnAway() {
	for _, a := range s.passage.in {
		a.finish(func() error { return s.closed() })
	}
	s.passage.in = nil
}
