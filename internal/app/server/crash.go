package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

const maxDump = 64 << 20

var crashedMessage = text.Plain("The server has crashed.")

// crash saves what can still be saved. Every step may fail on its own, because the state that caused the panic is still there.
func (s *Server) crash(v any, stack []byte) int {
	s.stopping.Store(true)
	s.watching.Store(false)
	defer time.AfterFunc(s.limits.crash, func() {
		s.log.Errorf("Saving after the crash does not get on. Giving up")
		s.opt.Exit(ExitCrashed)
	}).Stop()
	s.log.Errorf("The server has crashed in %s: %v", s.engine.Where(), v)
	s.dump(fmt.Sprintf("%v\nin %s\n\n%s", v, s.engine.Where(), stack))

	saved := false
	s.attempt("disable the plugins", func() { saved = s.disablePlugins(s.limits.disableOnCrash) })
	s.attempt("stop the plugin host", s.closeHost)
	if g := s.game; g != nil {
		s.attempt("refuse logins", func() { g.Players.Accept(false) })
		if !saved {
			s.pluginsLost()
		}
		if s.worldsOpen {
			s.saveAfterCrash("save the players", g.Players.Save)
			s.saveAfterCrash("save the worlds", g.Worlds.Save)
		}
		s.attempt("disconnect the players", func() { g.Players.Disconnect(crashedMessage) })
		if s.worldsOpen { // once more, because what players take along or leave behind must not be in both places
			s.saveAfterCrash("save the players", g.Players.Save)
			s.saveAfterCrash("save the worlds", g.Worlds.Save)
		}
		if s.stopServe != nil {
			s.attempt("close the connections", s.stopServe)
		}
		for _, step := range s.closeLevel() {
			s.attemptErr("close the worlds", step)
		}
	}
	return ExitCrashed
}

func (s *Server) saveAfterCrash(what string, save func(done func(error))) {
	s.attemptErr(what, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), s.limits.saveOnCrash)
		defer cancel()
		var w writes
		w.add(save)
		return s.await(ctx, w.wait)
	})
}

func (s *Server) attempt(what string, f func()) {
	s.attemptErr(what, func() error { f(); return nil })
}

func (s *Server) attemptErr(what string, f func() error) {
	if err := work.Protected(f); err != nil {
		s.log.Errorf("Failed to %s: %v", what, err)
	}
}

// dump writes the stacks of all goroutines to a file of its own.
func (s *Server) dump(reason string) {
	stacks := make([]byte, 1<<20)
	n := runtime.Stack(stacks, true)
	for n == len(stacks) && n < maxDump {
		stacks = make([]byte, 2*n)
		n = runtime.Stack(stacks, true)
	}
	name := filepath.Join(s.opt.CrashDir, "crash-"+time.Now().Format("2006-01-02_15.04.05.000")+".txt")
	err := os.MkdirAll(s.opt.CrashDir, 0o755)
	if err == nil {
		err = os.WriteFile(name, append([]byte(reason+"\n\n"), stacks[:n]...), 0o644)
	}
	if err != nil {
		s.log.Errorf("Could not write the crash report: %v\n%s", err, reason)
		return
	}
	s.log.Errorf("Wrote a crash report to %s", name)
}
