package main

import (
	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/app/game"
)

// watchSettings makes reload take over what differs from the settings that count now.
func (s *site) watchSettings(g *game.Game, files *archive, now *game.Options) {
	s.adopt = func(c *config.Config) error {
		next, err := s.rules(files, c)
		if err != nil {
			return err
		}
		g.Reconfigure(now, &next)
		*now = next
		s.current.Store(c)
		s.returning.Store(&comeback{c.RestartScript, c.RestartOnCrash})
		return nil
	}
}

// reload reads the settings in the background. What does not depend on them alone stays as it is until the next start.
func (s *site) reload(done func(error)) {
	go func() {
		c, err := config.Load(configFiles(s.line, s.terminal.version, s.log))
		s.server.Engine().Post(func() {
			if err == nil {
				err = s.adopt(c)
			}
			done(err)
		})
	}()
}
