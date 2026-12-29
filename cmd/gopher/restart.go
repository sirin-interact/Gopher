package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/sirin-interact/gopher/internal/app/server"
)

// restart stops the server and runs the script of the settings afterwards. Without the script it only stops, as on Paper.
func (s *site) restart() {
	script := s.settings.RestartScript
	if about, err := os.Stat(script); err != nil || about.IsDir() {
		s.log.Warnf("Startup script '%s' does not exist! Stopping server.", script)
		s.server.Stop(server.Command)
		return
	}
	s.returns.Store(true)
	s.server.Stop(server.Restart)
}

// startAgain leaves the script behind when this process ends.
func (s *site) startAgain() {
	path, err := filepath.Abs(s.settings.RestartScript)
	if err == nil {
		c := exec.Command("sh", path)
		if runtime.GOOS == "windows" {
			c = exec.Command("cmd", "/c", "start", "Minecraft server", path)
		}
		err = c.Start()
	}
	if err != nil {
		s.log.Errorf("%s does not start: %v", s.settings.RestartScript, err)
		return
	}
	s.log.Infof("Started %s", s.settings.RestartScript)
}
