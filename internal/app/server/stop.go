package server

import (
	"cmp"
	"context"
	"errors"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

var closedMessage = text.Text{Value: nbt.NewCompound().Put("translate", "multiplayer.disconnect.server_shutdown")}

func (s *Server) farewell() text.Text {
	switch {
	case s.returns.Load() && s.opt.Restarted.Value != nil:
		return s.opt.Restarted
	case s.opt.Closed.Value != nil:
		return s.opt.Closed
	}
	return closedMessage
}

// shutdown saves before the plugins get their time to shut down, because the process may be cut off, and once more after it.
func (s *Server) shutdown() {
	s.stopping.Store(true)
	g := s.game
	if g == nil {
		s.closeHost()
		return
	}
	g.Players.Accept(false)
	if !s.loaded {
		s.noLand()
	}
	first := s.saveAll()
	if !s.disablePlugins(s.limits.disable) {
		s.pluginsLost()
	}
	s.closeHost()
	s.noLand()
	g.Players.Disconnect(s.farewell())
	if s.stopServe != nil {
		s.stopServe()
	}
	defer s.reassure(s.limits.saveWord, func() {
		if g.Waits != nil {
			if what := g.Waits(); what != "" {
				s.log.Infof("Still waiting for %s. Please do not end the server", what)
				return
			}
		}
		s.log.Infof("Still saving. The disk takes its time, please do not end the server")
	})()
	if err := s.await(context.Background(), first.wait); err != nil {
		s.log.Warnf("The first save failed, everything depends on the second one: %v", err)
	}
	errs := []error{s.await(context.Background(), s.save(g.Players.Save, g.Worlds.Save).wait)}
	for _, step := range s.closeLevel() {
		errs = append(errs, step())
	}
	if err := errors.Join(errs...); err != nil {
		s.log.Errorf("Not everything could be saved: %v", err)
		s.fail(ExitFailed)
		return
	}
	if s.worldsOpen {
		s.log.Infof("Everything is saved")
	}
}

// noLand may be called more than once.
func (s *Server) noLand() {
	if s.game.NoLand != nil {
		s.game.NoLand()
	}
}

// reassure tells the operator now and then that the server has not hung, until the returned function is called.
func (s *Server) reassure(every time.Duration, tell func()) (stop func()) {
	ticker, quit := time.NewTicker(every), make(chan struct{})
	go func() {
		for {
			select {
			case <-ticker.C:
				tell()
			case <-quit:
				return
			}
		}
	}()
	return func() {
		ticker.Stop()
		close(quit)
	}
}

func (s *Server) closeLevel() (steps []func() error) {
	if s.worldsOpen {
		steps = append(steps, s.game.Worlds.Close, func() error { return s.game.Levels.Save(s.level) })
	}
	if s.level != nil {
		steps = append(steps, s.game.Levels.Close)
	}
	return steps
}

// disablePlugins gives up, and kills the host, when the limit is reached or a second signal arrives. It is false when plugins had no chance to
// save what they know.
func (s *Server) disablePlugins(limit time.Duration) bool {
	if !s.loaded || s.guard.state.Load() == hostLost { // nothing is left that they know
		return true
	}
	inHandler := s.host.Health().Baton
	if !s.host.Alive() || inHandler || s.patience.Err() != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(s.patience, limit)
	defer cancel()
	defer context.AfterFunc(ctx, s.host.Kill)()
	defer s.reassure(s.limits.pluginWord, func() {
		s.log.Infof("Still waiting for the plugins to finish: %s. Pressing Ctrl+C twice ends them at once", cmp.Or(s.host.Health().Where, "unknown"))
	})()
	err := s.host.Disable(ctx)
	if err != nil {
		s.log.Errorf("Not all plugins were disabled: %v", err)
	}
	return err == nil
}

func (s *Server) closeHost() {
	ctx, cancel := context.WithTimeout(s.patience, s.limits.closeHost)
	defer cancel()
	if err := s.host.Close(ctx); err != nil {
		s.log.Warnf("The plugin host did not stop by itself: %v", err)
	}
	s.guard.state.Store(hostClosed)
}

// writes collects the results of background saves.
type writes struct {
	open sync.WaitGroup
	mu   sync.Mutex
	errs []error
}

func (w *writes) add(save func(done func(error))) {
	w.open.Add(1)
	var once sync.Once
	save(func(err error) {
		once.Do(func() {
			w.mu.Lock()
			w.errs = append(w.errs, err)
			w.mu.Unlock()
			w.open.Done()
		})
	})
}

func (w *writes) wait() error {
	w.open.Wait()
	w.mu.Lock()
	defer w.mu.Unlock()
	return errors.Join(w.errs...)
}

func (s *Server) save(parts ...func(done func(error))) *writes {
	w := &writes{}
	if s.worldsOpen {
		for _, part := range parts {
			w.add(part)
		}
	}
	return w
}

// saveAll begins with what cannot be replaced, because the process may be cut off. The others go on while the level is written.
func (s *Server) saveAll() *writes {
	return s.save(s.game.Players.Save, s.game.Worlds.Save, s.saveLevel)
}

func (s *Server) saveLevel(done func(error)) {
	done(s.await(context.Background(), func() error { return s.game.Levels.Save(s.level) }))
}

// await runs f on another goroutine while plugin threads are still served.
// When ctx ends first, f is left alone and must not share anything with the caller.
func (s *Server) await(ctx context.Context, f func() error) error {
	done := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		defer close(done)
		result <- work.Protected(f)
	}()
	if err := s.engine.Wait(ctx, done); err != nil {
		return err
	}
	return <-result
}
