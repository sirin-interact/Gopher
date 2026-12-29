package main

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/platform/log"
	"github.com/sirin-interact/gopher/internal/platform/proc"
)

// comeback is how the server starts again.
type comeback struct {
	script  string
	onCrash bool
}

// restart stops the server and runs the script of the settings afterwards. Without the script it only stops, as on Paper.
func (s *site) restart() {
	script := s.returning.Load().script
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
	how := s.returning.Load()
	if !s.returns.Load() {
		if about, err := os.Stat(how.script); code != server.ExitCrashed || !s.running.Load() || !how.onCrash || err != nil || about.IsDir() {
			return
		}
	}
	if s.left.CompareAndSwap(false, true) {
		startAgain(how.script, s.log)
	}
}

// startAgain leaves the script behind when this process ends.
func startAgain(script string, logger log.Logger) {
	path, err := filepath.Abs(script)
	if err == nil {
		if runtime.GOOS == "windows" {
			err = proc.Leave("cmd", "/c", "start", "Minecraft server", path)
		} else {
			err = proc.Leave("sh", path)
		}
	}
	if err != nil {
		logger.Errorf("%s does not start: %v", script, err)
		return
	}
	logger.Infof("Started %s", script)
}
