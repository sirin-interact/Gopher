package server

import (
	"context"
	"fmt"
	"sync"

	"github.com/sirin-interact/gopher/internal/platform/work"
)

func (s *Server) start(ctx context.Context) error {
	if err := s.prepare(ctx); err != nil {
		return err
	}
	game, err := s.opt.Assemble(ctx, s)
	if err != nil {
		return err
	}
	s.game = game
	if err := s.await(context.Background(), func() (err error) {
		s.level, err = game.Levels.Open(ctx)
		return err
	}); err != nil {
		return fmt.Errorf("open the level: %w", err)
	}
	if err := s.bringUp(ctx, func() error {
		s.worldsOpen = true
		return game.Worlds.Open(ctx, s.level)
	}); err != nil {
		return err
	}
	if err := game.Listen(ctx); err != nil {
		return fmt.Errorf("open the port: %w", err)
	}
	game.Players.Accept(true)
	s.serve()
	s.log.Infof("Done (%.3fs)! For help, type \"help\"", (s.opt.Clock.Now() - s.opt.Started).Seconds())
	return nil
}

func (s *Server) prepare(ctx context.Context) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	return s.await(context.Background(), func() error {
		var jobs sync.WaitGroup
		for _, job := range s.opt.Prepare {
			jobs.Go(func() {
				if err := work.Protected(func() error { return job(ctx) }); err != nil {
					cancel(err)
				}
			})
		}
		jobs.Wait()
		return context.Cause(ctx)
	})
}

// bringUp starts the plugin host and enables the plugins around the opening of the worlds.
func (s *Server) bringUp(ctx context.Context, openWorlds func() error) error {
	for _, step := range []struct {
		name string
		run  func() error
	}{
		{"load the plugins", func() error {
			err := s.host.Load(ctx, s.game.Boot)
			s.loaded = err == nil
			return err
		}},
		{"enable the start-up plugins", func() error { return s.host.Enable(ctx, false) }},
		{"open the worlds", openWorlds},
		{"enable the plugins", func() error { return s.host.Enable(ctx, true) }},
	} {
		err := step.run()
		if err == nil {
			err = ctx.Err()
		}
		if err == nil && !s.host.Alive() {
			err = ErrHostLost
		}
		if err != nil {
			return fmt.Errorf("%s: %w", step.name, err)
		}
	}
	return nil
}

func (s *Server) serve() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		err := work.Protected(func() error { return s.game.Serve(ctx) })
		if ctx.Err() == nil {
			s.log.Errorf("The server no longer accepts connections: %v", err)
			s.fail(ExitFailed)
			s.Stop(networkFailed)
		}
	}()
	s.stopServe = func() {
		cancel()
		ctx, cancel := context.WithTimeout(context.Background(), s.limits.hangUp)
		defer cancel()
		if s.engine.Wait(ctx, done) != nil {
			s.log.Warnf("Some connections did not close in time")
		}
	}
}
