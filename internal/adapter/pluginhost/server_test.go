package pluginhost

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

var _ server.Host = (*Host)(nil)

type noSlots struct{ world.Slots }

func (noSlots) Reclaim() {}

type noWorlds struct{}

func (noWorlds) Open(context.Context, *port.LevelInfo) error { return nil }
func (noWorlds) Announce()                                   {}
func (noWorlds) Save(done func(error))                       { done(nil) }
func (noWorlds) Close() error                                { return nil }

type noPlayers struct{ accepted chan bool }

func (p noPlayers) Accept(on bool)      { p.accepted <- on }
func (noPlayers) Online() int           { return 1 }
func (noPlayers) Save(done func(error)) { done(nil) }
func (noPlayers) Disconnect(text.Text)  {}

type serverLog struct{ *buffer }

func (l serverLog) Infof(format string, args ...any)  { fmt.Fprintf(l, "INFO "+format+"\n", args...) }
func (l serverLog) Warnf(format string, args ...any)  { fmt.Fprintf(l, "WARN "+format+"\n", args...) }
func (l serverLog) Errorf(format string, args ...any) { fmt.Fprintf(l, "ERROR "+format+"\n", args...) }

// served is a real server with a real tick engine and a JVM behind it.
type served struct {
	*server.Server
	j      *jvm
	t      *testing.T
	player noPlayers
	code   chan int
	exits  chan int
}

func serve(t *testing.T, core plugapi.Core, change ...func(*server.Options)) *served {
	t.Helper()
	j, o := peerOptions(t, core)
	j.Host = New(o)
	t.Cleanup(j.stop)
	r := &served{j: j, t: t, player: noPlayers{make(chan bool, 100)}, code: make(chan int, 1), exits: make(chan int, 10)}
	pool := work.NewPool(2)
	t.Cleanup(pool.Close)
	so := server.Options{
		Clock:    tick.Clock{Now: clock.Now, Pause: runtime.Gosched},
		Pool:     pool,
		Slots:    noSlots{},
		Host:     j.Host,
		Log:      serverLog{j.log},
		CrashDir: filepath.Join(t.TempDir(), "crash"),
		Exit:     func(code int) { r.exits <- code },
		Assemble: func(_ context.Context, s *server.Server) (*server.Game, error) {
			j.Attach(Game{Core: core, Loop: s.Engine()})
			return &server.Game{
				Boot: j.boot, Levels: &fake.Levels{}, Worlds: noWorlds{}, Players: r.player,
				Listen: func(context.Context) error { return nil },
				Serve:  func(ctx context.Context) error { <-ctx.Done(); return nil },
			}, nil
		},
	}
	for _, f := range change {
		f(&so)
	}
	r.Server = server.New(so)
	go func() { r.code <- r.Run(context.Background()) }()
	r.accepts()
	return r
}

// accepts waits until players may join.
func (r *served) accepts() {
	r.t.Helper()
	for {
		select {
		case on := <-r.player.accepted:
			if on {
				return
			}
		case code := <-r.code:
			r.t.Fatalf("the server ended with %d\n%s\n%s", code, r.j.log, r.j.out)
		case <-time.After(30 * time.Second):
			r.t.Fatalf("players may not join\n%s\n%s", r.j.log, r.j.out)
		}
	}
}

func (r *served) onTick(f func()) {
	r.t.Helper()
	if err := r.Engine().Ask(r.t.Context(), f); err != nil {
		r.t.Fatal(err)
	}
}

func (r *served) ends(want int) {
	r.t.Helper()
	select {
	case code := <-r.code:
		if code != want {
			r.t.Fatalf("exit code %d, not %d\n%s\n%s", code, want, r.j.log, r.j.out)
		}
	case <-time.After(30 * time.Second):
		r.t.Fatalf("the server does not end\n%s\n%s", r.j.log, r.j.out)
	}
}

func watchdog(o *server.Options) {
	o.Watchdog = server.Watchdog{Warn: time.Second, Every: time.Second, Timeout: 4 * time.Second}
}

func TestServerLife(t *testing.T) {
	r := serve(t, &core{})
	r.onTick(func() {
		if got := r.j.ask("join"); got != "41" {
			t.Error("a plugin thread was not served inside a handler:", got)
		}
		if got := strings.Fields(r.j.ask("async 8 200")); got[0] != "0" {
			t.Error("wrong answers:", got)
		}
		if notes := r.j.ask("notes"); !strings.HasPrefix(notes, "enable false;enable true;") {
			t.Error(notes)
		}
	})
	time.Sleep(200 * time.Millisecond)
	r.onTick(func() {
		if notes := r.j.ask("notes"); !strings.Contains(notes, "tick ") {
			t.Error("no heartbeat arrived:", notes)
		}
	})
	child := r.j.current.Load().child
	r.Stop(server.Command)
	r.ends(server.ExitOK)
	if e := child.Exit(); e.Killed || e.Code != 0 || !r.j.out.contains("disabled") || r.j.log.contains("ERROR") || r.j.log.contains("WARN") {
		t.Fatalf("%v\n%s\n%s", e, r.j.log, r.j.out)
	}
}

func TestServerReplacesTheHost(t *testing.T) {
	for name, line := range map[string]string{"hanging handler": "hang spin", "ended process": "hang sleep"} {
		t.Run(name, func(t *testing.T) {
			var change []func(*server.Options)
			if line == "hang spin" {
				change = append(change, watchdog)
			}
			r := serve(t, &core{}, change...)
			child := r.j.current.Load().child
			if line == "hang sleep" {
				time.AfterFunc(100*time.Millisecond, func() { child.Kill() })
			}
			e, next, login := &event.PlayerCommandPreprocess{Line: line}, &event.BlockBreak{}, &event.PlayerLogin{}
			r.onTick(func() {
				r.Plugins().Fire(e)
				r.Plugins().Fire(next)
				r.Plugins().Fire(login)
			})
			if !e.Cancelled || !next.Cancelled || login.Result == 0 {
				t.Errorf("events went through: %+v %+v %+v", e, next, login)
			}
			r.accepts()
			r.onTick(func() {
				next.Cancelled = false
				if r.Plugins().Fire(next); next.Cancelled {
					t.Error("events are still refused")
				}
				r.j.healthy()
			})
			if line == "hang spin" {
				log := r.j.log.String()
				if n := strings.Count(log, "Ending the plugin host"); n != 1 || strings.Contains(log, "a plugin blocks the server") {
					t.Errorf("%d reports of the end, or two watchdogs\n%s", n, log)
				}
				if !strings.Contains(log, "Beta in PlayerCommandPreprocess has not returned") || !r.j.out.contains("gopher.peer.Peer.hang") {
					t.Errorf("no useful report\n%s\n%s", log, r.j.out)
				}
			}
			r.Stop(server.Command)
			r.ends(server.ExitOK)
		})
	}
}

// TestSecondSignal ends a server whose plugins never finish to shut down.
func TestSecondSignal(t *testing.T) {
	r := serve(t, &core{})
	r.onTick(func() { r.j.ask("stop") })
	r.Stop(server.Signal)
	if !r.j.eventually("disabled") {
		t.Fatal(r.j.out)
	}
	start := time.Now()
	r.Stop(server.Signal)
	r.ends(server.ExitOK)
	if d := time.Since(start); d > 5*time.Second {
		t.Fatal(d)
	}
}

// TestStuckOpEndsTheServer blocks the core inside a handler, where ending the host does not help.
func TestStuckOpEndsTheServer(t *testing.T) {
	release := make(chan struct{})
	r := serve(t, &core{locTouch: func(int32) float64 { <-release; return 0 }}, watchdog)
	r.Engine().Post(func() { r.j.API().Complete(0, "section both 1") })
	select {
	case code := <-r.exits:
		if code != server.ExitCrashed {
			t.Error(code)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("nobody noticed", r.j.log)
	}
	close(release)
	r.Stop(server.Command)
	r.ends(server.ExitOK)
}

// TestCrashInsideAnOp must not call the plugins again, because the handler that called the op still runs.
func TestCrashInsideAnOp(t *testing.T) {
	r := serve(t, &core{locTouch: func(int32) float64 { panic("on purpose") }})
	r.Engine().Post(func() { r.j.API().Complete(0, "section both 1") })
	r.ends(server.ExitCrashed)
	if !r.j.log.contains("on purpose") || r.j.out.contains("disabled") {
		t.Fatal(r.j.log, r.j.out)
	}
}
