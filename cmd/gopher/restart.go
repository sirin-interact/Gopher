package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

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
	if !asked && (code != server.ExitCrashed || !s.running.Load() || !how.onCrash) {
		return
	}
	about, err := os.Stat(how.script)
	found := err == nil && !about.IsDir()
	if found {
		if reason := unfit(how.script); reason != "" {
			s.log.Infof("%s does not bring the server back, because %s", how.script, reason)
			found = false
		}
	}
	if !found {
		s.again.Store(asked)
		return
	}
	if s.left.CompareAndSwap(false, true) {
		runScript(how.script, s.log)
	}
}

// unfit tells why a script would not bring this server back.
func unfit(script string) string {
	if proc.TakesAllAlong() {
		return "it would end together with this service or container"
	}
	if f, err := os.Open(script); err == nil {
		defer f.Close()
		text, _ := io.ReadAll(io.LimitReader(f, longestScript))
		if startsAnother(string(text), filepath.Base(program)) {
			return "it starts another server"
		}
	}
	return ""
}

const longestScript = 1 << 20

// startsAnother recognises the script of the server that was here before: it starts a jar and says nothing about this program.
func startsAnother(script, own string) bool {
	jar := false
	own = strings.TrimSuffix(strings.ToLower(own), ".exe")
	for line := range strings.Lines(strings.ToLower(script)) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, "::") || strings.HasPrefix(line, "rem ") {
			continue
		}
		for command := range strings.FieldsFuncSeq(line, func(r rune) bool { return strings.ContainsRune("&|;", r) }) {
			if strings.HasPrefix(strings.TrimSpace(command), "cd ") { // the folder may have the name of the program
				continue
			}
			if strings.Contains(command, own) || strings.Contains(command, "gopher") {
				return false
			}
			jar = jar || strings.Contains(command, ".jar")
		}
	}
	return jar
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
