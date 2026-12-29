package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/platform/proc"
)

// restart stops the server and brings it back: with the script of the settings, or without one in the same console.
func (s *site) restart() {
	s.returns.Store(true)
	s.server.Stop(server.Restart)
}

// comeBack leaves the script behind when this process ends, if there is one.
func (s *site) comeBack() {
	about, err := os.Stat(s.settings.RestartScript)
	if err != nil || about.IsDir() {
		s.terminal.again = true
		return
	}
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

// startAgain runs the program with the same arguments in the place of this one. That may be a newer program by now.
func startAgain(args []string, problems io.Writer) int {
	path, err := os.Executable()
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
