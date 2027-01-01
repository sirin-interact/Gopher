package server

import (
	"context"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/text"
)

var restartMessage = text.Plain("The server is restarting its plugins. Please join again in a moment.")

// maxLosses within limits.lossWindow stop the server for good.
const maxLosses = 3

// hostLost is called once per loss, in the middle of whatever fired the event or the heartbeat. What plugins had of the players goes back at
// once, because in the rest of the tick players may close a window or leave.
func (s *Server) hostLost() {
	s.pluginsLost()
	s.engine.Detour(s.replaceHost)
}

// replaceHost runs between ticks, so the world stands still until it returns.
func (s *Server) replaceHost() {
	if s.Stopping() {
		return
	}
	s.watching.Store(false)
	started := s.opt.Clock.Now()
	s.log.Errorf("The plugin host is gone. Saving the world")
	s.host.Kill()
	if err := s.await(context.Background(), s.saveAll().wait); err != nil {
		s.log.Errorf("Not everything could be saved: %v", err)
	}
	if s.givesUp(started) {
		s.stopFailed(ExitCrashed)
		return
	}
	s.game.Players.Accept(false)
	s.game.Players.Disconnect(restartMessage)

	s.log.Infof("Starting a new plugin host")
	s.guard.state.Store(hostRestarting)
	limit := time.AfterFunc(s.limits.restart, func() {
		s.log.Errorf("The plugins did not start within %v. Ending the plugin host", s.limits.restart)
		s.host.Kill()
	})
	err := s.bringUp(s.starting, func() error { s.game.Worlds.Announce(); return nil })
	limit.Stop()
	if s.Stopping() {
		return
	}
	if err != nil {
		s.log.Errorf("The plugin host could not be restarted: %v", err)
		s.stopFailed(ExitCrashed)
		return
	}
	s.guard.state.Store(hostUp)
	s.game.Players.Accept(true)
	s.watching.Store(true)
	s.log.Infof("The plugins are back after %.3f seconds", (s.opt.Clock.Now() - started).Seconds())
}

func (s *Server) pluginsLost() {
	if s.game != nil && s.game.Lost != nil {
		s.attempt("give the players back what the plugins had", s.game.Lost)
	}
}

func (s *Server) givesUp(now time.Duration) bool {
	recent := s.losses[:0]
	for _, at := range s.losses {
		if now-at < s.limits.lossWindow {
			recent = append(recent, at)
		}
	}
	s.losses = append(recent, now)
	if len(s.losses) >= maxLosses {
		s.log.Errorf("The plugin host was lost %d times within %v. Stopping the server", len(s.losses), s.limits.lossWindow)
		return true
	}
	return s.opt.StopWhenHostLost
}
