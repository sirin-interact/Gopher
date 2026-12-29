package main

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/platform/proc"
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

// comeBack runs the script after a restart, and after the end of a server that had begun and then crashed or hung.
func (s *site) comeBack(code int) {
	if !s.returns.Load() {
		if about, err := os.Stat(s.settings.RestartScript); code != server.ExitCrashed || !s.running.Load() || !s.settings.RestartOnCrash || err != nil || about.IsDir() {
			return
		}
	}
	if s.left.CompareAndSwap(false, true) {
		s.startAgain()
	}
}

// startAgain leaves the script behind when this process ends.
func (s *site) startAgain() {
	path, err := filepath.Abs(s.settings.RestartScript)
	if err == nil {
		if runtime.GOOS == "windows" {
			err = proc.Leave("cmd", "/c", "start", "Minecraft server", path)
		} else {
			err = proc.Leave("sh", path)
		}
	}
	if err != nil {
		s.log.Errorf("%s does not start: %v", s.settings.RestartScript, err)
		return
	}
	s.log.Infof("Started %s", s.settings.RestartScript)
}
