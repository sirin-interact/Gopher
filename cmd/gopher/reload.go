package main

import (
	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/app/game"
)

// watchSettings makes reload take over what differs from the settings that count now.
func (s *site) watchSettings(g *game.Game, files *archive, now *game.Options) {
	s.adopt = func(c *config.Config, noted bool) error {
		next, err := s.rules(files, c, now.Permissions)
		if err != nil {
			return err
		}
		g.Reconfigure(now, &next, noted)
		*now = next
		s.current.Store(c)
		s.returning.Store(&comeback{c.RestartScript, c.RestartOnCrash})
		return nil
	}
}

// reload reads the settings in the background. What does not depend on them alone stays as it is until the next start.
func (s *site) reload(done func(error)) {
	go func() {
		changes := s.keeper.Changes()
		unsaved := s.keeper.Settle() // the file has to know what commands have changed
		c, err := config.Load(configFiles(s.line, s.terminal.version, s.log))
		s.server.Engine().Post(func() {
			if s.keeper.Changes() != changes {
				s.reload(done) // what was read is out of date
				return
			}
			if err == nil {
				err = s.adopt(c, unsaved == nil)
			}
			done(err)
		})
	}()
}
