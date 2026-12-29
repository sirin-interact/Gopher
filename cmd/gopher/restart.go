package main

import (
	"fmt"
	"io"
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

// restart stops the server and brings it back: with the script of the settings, or without one in the same console.
func (s *site) restart() {
	s.returns.Store(true)
	s.server.Stop(server.Restart)
}

// comeBack runs the script after a restart, and after the end of a server that had begun and then crashed or hung.
func (s *site) comeBack(code int) {
	how, asked := s.returning.Load(), s.returns.Load() && !s.ends.Load()
	about, err := os.Stat(how.script)
	switch found := err == nil && !about.IsDir(); {
	case asked && !found:
		s.again.Store(true)
		return
	case !asked && (!found || code != server.ExitCrashed || !s.running.Load() || !how.onCrash):
		return
	}
	if s.left.CompareAndSwap(false, true) {
		runScript(how.script, s.log)
	}
}

// runScript leaves the script behind when this process ends.
func runScript(script string, logger log.Logger) {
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

// program is where this program was when it began. Once an update has moved it away, Linux would name its new place.
var program, errProgram = os.Executable()

// startAgain runs the program with the same arguments in the place of this one. That may be a newer program by now.
func startAgain(args []string, problems io.Writer) int {
	path, err := program, errProgram
	code := exitFailed
	if err == nil {
		code, err = proc.Replace(path, args)
	}
	if err != nil {
		fmt.Fprintf(problems, "gopher: could not start again: %v\n", err)
		return exitFailed
	}
	return code
}
