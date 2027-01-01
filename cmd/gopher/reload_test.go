package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// TestReloadKnowsWhatCommandsHaveChanged has commands change a setting before server.properties is read and another one afterwards.
func TestReloadKnowsWhatCommandsHaveChanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.properties")
	if err := os.WriteFile(path, []byte("white-list=true\nplayer-idle-timeout=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	line := cli.Line{PropertiesFile: path}
	logger, _ := collect(t)
	c, err := config.Load(configFiles(line, newest(), logger))
	if err != nil {
		t.Fatal(err)
	}
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer arena.Close()
	pool := work.NewPool(1)
	defer pool.Close()
	s := &site{line: line, log: logger, terminal: &terminal{version: newest()}, keeper: c.Keeper(func(func()) {}, nil)} // it writes only when it is asked
	s.server = server.New(server.Options{Clock: tick.Clock{Now: clock.Now, Pause: runtime.Gosched}, Pool: pool, Slots: arena, Log: logger})
	var adopted []string
	s.adopt = func(c *config.Config, noted bool) error {
		adopted = append(adopted, fmt.Sprint(c.Whitelist, c.IdleTimeout, noted))
		return nil
	}
	s.keeper.Keep("white-list", "false")
	done := make(chan error, 1)
	s.reload(func(err error) { done <- err })
	engine := s.server.Engine()
	<-engine.Signal() // the file is read
	s.keeper.Keep("player-idle-timeout", "7")
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_ = engine.Run(ctx)
	}()
	select {
	case err = <-done:
	case <-time.After(patience):
		err = errors.New("no end")
	}
	cancel()
	<-ended
	if want := []string{"false 7m0s true"}; err != nil || !slices.Equal(adopted, want) {
		t.Errorf("got %q, %v, want %q", adopted, err, want)
	}
}
