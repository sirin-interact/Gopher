package pluginhost

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
)

// TestKillDuringLoad ends a host that has not connected yet.
func TestKillDuringLoad(t *testing.T) {
	j, o := peerOptions(t, &core{})
	o.Main = "gopher.peer.Silent"
	o.StartTimeout = 10 * time.Second
	j.create(o)
	time.AfterFunc(500*time.Millisecond, j.Kill)
	start := time.Now()
	if err := j.Load(t.Context(), j.boot); !errors.Is(err, ErrLost) || time.Since(start) > 5*time.Second {
		t.Fatal(err, time.Since(start))
	}
}

// TestKillDuringClose ends a host that ignores the request to exit.
func TestKillDuringClose(t *testing.T) {
	j := startJVM(t, &core{})
	j.ask("deaf")
	time.AfterFunc(200*time.Millisecond, j.Kill)
	start := time.Now()
	if err := j.Close(t.Context()); err != nil || time.Since(start) > 2*time.Second {
		t.Fatal(err, time.Since(start))
	}
}

func TestEventsAreRefusedWithoutAHost(t *testing.T) {
	j := startJVM(t, &core{})
	if err := j.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	login := &event.AsyncPlayerPreLogin{}
	if err := j.FireAsync(context.Background(), login); !errors.Is(err, ErrLost) || login.Result == 0 {
		t.Error("a login went through after the end of the host:", err)
	}
	e := &event.BlockBreak{}
	if j.Fire(e); !e.Cancelled || j.Alive() {
		t.Error("an event went through after the end of the host")
	}
}
