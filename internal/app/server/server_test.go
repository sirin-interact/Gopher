package server

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

var fullStart = []string{"assemble", "open level", "load", "enable start-up", "open worlds", "enable", "listen", "accept logins"}

var fullStop = []string{
	"refuse logins", "save players", "save worlds", "save level.dat",
	"disable", "host closed", "disconnect: closed", "listener closed",
	"save players", "save worlds",
	"close worlds", "save level.dat", "release lock",
}

func TestStartAndStop(t *testing.T) {
	var prepared atomic.Int32
	both := make(chan struct{})
	meet := func(context.Context) error {
		if prepared.Add(1) == 2 {
			close(both)
		}
		select {
		case <-both:
			return nil
		case <-time.After(10 * time.Second):
			return errors.New("the preparations did not run in parallel")
		}
	}
	r := newRig(t, func(o *Options) { o.Prepare = []func(context.Context) error{meet, meet} })
	r.run()
	r.until("Done", func() bool { return strings.Contains(r.log.String(), "Done (") })
	r.wantJournal(fullStart...)
	if !strings.Contains(r.log.String(), `s)! For help, type "help"`) {
		t.Errorf("no ready line in %s", r.log)
	}
	r.clear()
	r.host.onDisable = func(context.Context) error {
		r.until("the first save", func() bool { return r.count("worlds written") == 1 })
		if !r.Stopping() {
			t.Error("Stopping is false while plugins shut down")
		}
		return nil
	}
	r.Stop(Command)
	r.wantCode(ExitOK)
	if n := r.count("worlds written"); n != 2 {
		t.Errorf("the worlds were written %d times", n)
	}
	if got := r.foreground(); !slices.Equal(got, fullStop) {
		t.Errorf("journal\n got %q\nwant %q", got, fullStop)
	}
	r.wantLockReleased()
}

func TestServerWithoutPlugins(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Host = nil })
	r.runUntilDone()
	r.onTick(func() {
		e := &blockBreak{}
		r.Plugins().Fire(e)
		if e.Cancelled || r.Plugins().Wants(1) {
			t.Error("events are not free without plugins")
		}
	})
	r.Stop(Command)
	r.wantCode(ExitOK)
}

func TestMessagesAtTheEnd(t *testing.T) {
	for cause, want := range map[Cause]string{Command: "disconnect: Good night", Restart: "disconnect: Back soon"} {
		r := newRig(t, func(o *Options) { o.Closed, o.Restarted = text.Plain("Good night"), text.Plain("Back soon") })
		r.runUntilDone()
		r.Stop(cause)
		r.wantCode(ExitOK)
		if got := r.foreground(); !slices.Contains(got, want) {
			t.Errorf("%s: journal %q", cause, got)
		}
	}
}

func TestFailedStart(t *testing.T) {
	broken := errors.New("broken")
	for name, c := range map[string]struct {
		change func(*rig)
		want   []string
	}{
		"preparation": {
			func(r *rig) {
				r.opt.Prepare = []func(context.Context) error{func(context.Context) error { return broken }}
			},
			[]string{"host closed"},
		},
		"preparation panics": {
			func(r *rig) {
				r.opt.Prepare = []func(context.Context) error{func(context.Context) error { panic(broken) }}
			},
			[]string{"host closed"},
		},
		"world in use": {
			func(r *rig) { r.levels.Levels.Open(context.Background()) },
			[]string{"assemble", "open level", "host closed", "disconnect: closed"},
		},
		"plugins": {
			func(r *rig) { r.host.loadErr = broken; r.host.dead = make(chan struct{}) },
			[]string{"assemble", "open level", "load", "host closed", "disconnect: closed", "release lock"},
		},
		"host dies while plugins are enabled": {
			func(r *rig) {
				r.host.onEnable = func(context.Context, bool) error {
					r.host.Kill()
					r.Plugins().Fire(&blockBreak{})
					return nil
				}
			},
			[]string{"assemble", "open level", "load", "enable start-up", "host killed", "plugins lost", "host closed", "disconnect: closed", "release lock"},
		},
		"worlds": {
			func(r *rig) { r.worlds.openErr = broken },
			append(slices.Clone(fullStart[:5]), "save players", "save worlds", "save level.dat", "disable", "host closed", "disconnect: closed",
				"save players", "save worlds", "close worlds", "save level.dat", "release lock"),
		},
		"port in use": {
			func(r *rig) { r.listenErr = broken },
			append(slices.Clone(fullStart[:7]), "save players", "save worlds", "save level.dat", "disable", "host closed", "disconnect: closed",
				"save players", "save worlds", "close worlds", "save level.dat", "release lock"),
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, nil)
			c.change(r)
			r.run()
			r.wantCode(ExitFailed)
			if got := r.foreground(); !slices.Equal(got, c.want) {
				t.Errorf("journal\n got %q\nwant %q", got, c.want)
			}
			if strings.Contains(r.log.String(), "Done (") || !strings.Contains(r.log.String(), "could not start") {
				t.Errorf("log: %s", r.log)
			}
		})
	}
}

func TestStopDuringStart(t *testing.T) {
	r := newRig(t, nil)
	r.host.onEnable = func(ctx context.Context, postWorld bool) error {
		r.Stop(Signal)
		<-ctx.Done()
		return ctx.Err()
	}
	r.run()
	r.wantCode(ExitOK)
	if r.count("listen") != 0 || r.count("release lock") != 1 {
		t.Errorf("journal: %q", r.list())
	}
	r.wantLockReleased()
}

func TestSecondSignalSkipsThePlugins(t *testing.T) {
	r := newRig(t, nil)
	r.runUntilDone()
	entered := make(chan struct{})
	r.host.onDisable = func(context.Context) error {
		close(entered)
		<-r.host.gone()
		return ErrHostLost
	}
	r.Stop(Signal)
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("plugins were not disabled")
	}
	r.Stop(Signal)
	r.wantCode(ExitOK)
	if r.count("save worlds") != 2 || r.count("save players") != 2 || r.count("host killed") != 1 {
		t.Errorf("journal: %q", r.list())
	}
	r.wantLockReleased()
}

func TestPluginsGetLimitedTimeToShutDown(t *testing.T) {
	for name, change := range map[string]func(*rig) Cause{
		"stop command":   func(r *rig) Cause { r.limits.disable = 20 * time.Millisecond; return Command },
		"console closed": func(r *rig) Cause { r.limits.disableOnClose = 20 * time.Millisecond; return ConsoleClosed },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, nil)
			cause := change(r)
			r.host.onDisable = func(ctx context.Context) error { <-r.host.gone(); return ErrHostLost }
			r.runUntilDone()
			r.Stop(cause)
			r.wantCode(ExitOK)
			if r.count("save worlds") != 2 || r.count("host killed") != 1 || r.count("plugins lost") != 1 {
				t.Errorf("journal: %q", r.list())
			}
		})
	}
}

func TestLandIsGivenUpWhenThePluginsAreGone(t *testing.T) {
	for name, c := range map[string]struct {
		plugins bool
		before  string
	}{"with plugins": {true, "host closed"}, "without": {false, ""}} {
		t.Run(name, func(t *testing.T) {
			var r *rig
			r = newRig(t, func(o *Options) {
				assemble := o.Assemble
				o.Assemble = func(ctx context.Context, s *Server) (*Game, error) {
					g, err := assemble(ctx, s)
					g.NoLand = func() { r.add("no land") }
					return g, err
				}
				if !c.plugins {
					o.Host = nil
				}
			})
			r.runUntilDone()
			r.Stop(Command)
			r.wantCode(ExitOK)
			list := r.foreground()
			i := slices.Index(list, "no land")
			if i < 1 || c.before != "" && list[i-1] != c.before || !slices.Contains(list[i:], "save worlds") {
				t.Errorf("journal: %q", list)
			}
		})
	}
}

func TestOperatorsHearWhatTheStopWaitsFor(t *testing.T) {
	r := newRig(t, nil)
	r.limits.pluginWord = time.Millisecond
	r.host.health.Store(&port.HostHealth{Running: true, Where: "Slow in disable"})
	r.host.onDisable = func(ctx context.Context) error {
		for !strings.Contains(r.log.String(), "finish: Slow in disable") {
			if ctx.Err() != nil {
				t.Error("nobody is told")
				return ctx.Err()
			}
			time.Sleep(time.Millisecond)
		}
		return nil
	}
	r.runUntilDone()
	r.Stop(Command)
	r.wantCode(ExitOK)
}

func TestHangingHandlerDoesNotPreventTheStop(t *testing.T) {
	for name, stop := range map[string]func(*rig){
		"second signal": func(r *rig) { r.Stop(Signal); r.Stop(Signal) },
		"console closed": func(r *rig) {
			r.limits.disableOnClose = 20 * time.Millisecond
			r.Stop(ConsoleClosed)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, nil)
			r.runUntilDone()
			entered := make(chan struct{})
			r.host.On(breakKind, func(event.Event) { close(entered); <-r.host.gone() })
			r.Engine().Post(func() { r.Plugins().Fire(&blockBreak{kind: breakKind}) })
			<-entered
			stop(r)
			r.wantCode(ExitOK)
			if r.count("save worlds") != 2 || r.count("load") != 0 {
				t.Errorf("journal: %q", r.list())
			}
			r.wantLockReleased()
		})
	}
}

func TestPluginThreadsAreServedWhileDisabling(t *testing.T) {
	r := newRig(t, nil)
	r.host.onDisable = func(ctx context.Context) error {
		answered := make(chan struct{})
		go r.Engine().Reenter(func() { close(answered) })
		return r.Engine().Wait(ctx, answered)
	}
	r.runUntilDone()
	r.Stop(Command)
	r.wantCode(ExitOK)
	if strings.Contains(r.log.String(), "Not all plugins") {
		t.Errorf("log: %s", r.log)
	}
}

func TestUnsavedWorldIsAFailure(t *testing.T) {
	r := newRig(t, nil)
	r.worlds.saveErr = errDisk
	r.runUntilDone()
	r.Stop(Command)
	r.wantCode(ExitFailed)
	if !strings.Contains(r.log.String(), errDisk.Error()) {
		t.Errorf("log: %s", r.log)
	}
	r.wantLockReleased()
}

func TestSecondSaveMakesUpForTheFirst(t *testing.T) {
	r := newRig(t, nil)
	r.worlds.saveErr = errDisk
	r.host.onDisable = func(context.Context) error {
		r.until("the first save", func() bool { return r.count("worlds written") == 1 })
		r.worlds.saveErr = nil
		return nil
	}
	r.runUntilDone()
	r.Stop(Command)
	r.wantCode(ExitOK)
}

func TestListenerFailureStopsTheServer(t *testing.T) {
	r := newRig(t, nil)
	r.runUntilDone()
	r.serveErr <- errors.New("socket is gone")
	r.wantCode(ExitFailed)
	if r.count("save worlds") != 2 {
		t.Errorf("journal: %q", r.list())
	}
}

const breakKind event.Kind = 6

func TestHostLostDuringFire(t *testing.T) {
	r := newRig(t, nil)
	r.runUntilDone()
	r.host.On(breakKind, func(e event.Event) {
		if e.(*blockBreak).kind == breakKind {
			r.host.Kill()
		}
	})
	var current, next blockBreak
	var player login
	r.worlds.onSave = func() {
		e := &blockBreak{}
		if err := r.Plugins().FireAsync(t.Context(), e); !errors.Is(err, ErrHostLost) || !e.Cancelled {
			t.Errorf("FireAsync while the host is lost = %v, cancelled %v", err, e.Cancelled)
		}
		if !r.Plugins().Wants(99) {
			t.Error("Wants is false while the host is lost, so protected actions would go through")
		}
	}
	later := false
	r.onTick(func() {
		r.Engine().AddCommit(tick.Entities, systemFunc{"late", func(*tick.Tick) { later = true }})
		r.Engine().AddSerial(systemFunc{"break", func(tk *tick.Tick) {
			if current.kind != 0 {
				return
			}
			later = false
			current.kind, next.kind = breakKind, 7
			r.Plugins().Fire(&current)
			r.Plugins().Fire(&next)
			r.Plugins().Fire(&player)
			r.add("tick goes on")
		}})
	})
	r.until("the server to accept players again", func() bool { return r.count("accept logins") == 1 })
	r.onTick(func() { r.worlds.onSave = nil })
	if !current.Cancelled || !next.Cancelled || !player.denied {
		t.Errorf("events were let through: current %v, next %v, login %v", !current.Cancelled, !next.Cancelled, !player.denied)
	}
	want := []string{
		"host killed", "plugins lost", "tick goes on",
		"save players", "save worlds", "save level.dat",
		"refuse logins", "disconnect: " + restartMessage.Value.(string),
		"load", "enable start-up", "announce worlds", "enable",
		"accept logins",
	}
	if got := r.foreground(); !slices.Equal(got, want) {
		t.Errorf("journal\n got %q\nwant %q", got, want)
	}
	if got := r.list(); slices.Index(got, "refuse logins") < slices.Index(got, "worlds written") || r.count("worlds written") != 1 {
		t.Errorf("it did not wait for the worlds: %q", got)
	}
	r.until("the simulation to go on", func() (on bool) { // what the test asks for comes before the first tick, or at its beginning
		r.onTick(func() { on = later })
		return on
	})
	r.onTick(func() {
		e := &blockBreak{kind: 7}
		if r.Plugins().Fire(e); e.Cancelled {
			t.Error("events are still denied")
		}
	})
	r.Stop(Command)
	r.wantCode(ExitOK)
}

func TestLoginsAreDeniedUntilThePluginsAreBack(t *testing.T) {
	r := newRig(t, nil)
	r.runUntilDone()
	seen := 0
	r.onTick(func() {
		r.host.On(breakKind, func(event.Event) { seen++ })
		r.host.onEnable = func(context.Context, bool) error {
			if err := r.Plugins().FireAsync(t.Context(), &blockBreak{}); !errors.Is(err, ErrHostLost) {
				t.Errorf("FireAsync before all plugins are enabled = %v", err)
			}
			if !r.Plugins().Wants(99) {
				t.Error("Wants is false before the plugins had a chance to register")
			}
			e := &blockBreak{kind: breakKind}
			if r.Plugins().Fire(e); e.Cancelled {
				t.Error("a plugin does not see its own events while it is enabled")
			}
			return nil
		}
	})
	r.host.Kill()
	r.until("the restart", func() bool { return r.count("accept logins") == 1 })
	r.onTick(func() {
		if seen != 2 {
			t.Errorf("%d events seen while enabling, want 2", seen)
		}
		if err := r.Plugins().FireAsync(t.Context(), &blockBreak{}); err != nil || r.Plugins().Wants(99) {
			t.Errorf("after the restart: FireAsync = %v, Wants = %v", err, r.Plugins().Wants(99))
		}
	})
	r.Stop(Command)
	r.wantCode(ExitOK)
}

// TestNewLandWaitsOnceThePluginsHaveGone: it would lack what they add to it, and the next run makes it anyway.
func TestNewLandWaitsOnceThePluginsHaveGone(t *testing.T) {
	r := newRig(t, nil)
	r.runUntilDone()
	r.Stop(Command)
	r.wantCode(ExitOK)
	if p := r.Plugins(); !p.Wants(event.KindChunkGenerate) || p.Wants(99) {
		t.Errorf("new land is wanted: %v, another event: %v", p.Wants(event.KindChunkGenerate), p.Wants(99))
	}
	if err := r.Plugins().FireAsync(t.Context(), &blockBreak{}); !errors.Is(err, port.ErrHostGone) {
		t.Errorf("FireAsync after the end = %v", err)
	}
}

func TestHostLostJustBeforeTheFirstTick(t *testing.T) {
	r := newRig(t, nil)
	r.onListen = func() {
		r.host.Kill()
		r.Plugins().Fire(&blockBreak{})
	}
	r.run()
	r.until("the restart", func() bool { return r.count("load") == 2 && r.count("accept logins") == 2 })
	r.Stop(Command)
	r.wantCode(ExitOK)
}

func TestNothingIsSimulatedAfterTheLoss(t *testing.T) {
	r := newRig(t, nil)
	r.runUntilDone()
	dead := false
	r.onTick(func() {
		r.host.onBeat = func() { r.host.onBeat = nil; dead = true; r.host.Kill() }
		r.Engine().AddSerial(systemFunc{"simulation", func(*tick.Tick) {
			if dead && !r.host.Alive() {
				t.Error("simulated without plugins")
			}
		}})
	})
	r.until("the restart", func() bool { return r.count("accept logins") == 1 })
	r.Stop(Command)
	r.wantCode(ExitOK)
}

func TestHostLostTooOften(t *testing.T) {
	r := newRig(t, nil)
	r.runUntilDone()
	for i := range maxLosses {
		r.host.Kill()
		if i < maxLosses-1 {
			r.until("a restart", func() bool { return r.count("accept logins") == i+1 })
		}
	}
	r.wantCode(ExitCrashed)
	if r.count("load") != maxLosses-1 {
		t.Errorf("journal: %q", r.list())
	}
	r.wantLockReleased()
}

func TestOldLossesAreForgotten(t *testing.T) {
	r := newRig(t, nil)
	r.limits.lossWindow = 0
	r.runUntilDone()
	for i := range maxLosses + 2 {
		r.host.Kill()
		r.until("a restart", func() bool { return r.count("accept logins") == i+1 })
	}
	r.Stop(Command)
	r.wantCode(ExitOK)
}

func TestHostLostEndsTheServer(t *testing.T) {
	for name, change := range map[string]func(*rig){
		"by configuration": func(r *rig) { r.opt.StopWhenHostLost = true },
		"because the restart fails": func(r *rig) {
			r.host.onEnable = func(context.Context, bool) error {
				r.host.loadErr = errors.New("no memory")
				return nil
			}
		},
		"because a plugin hangs in the restart": func(r *rig) {
			r.limits.restart = 20 * time.Millisecond
			r.host.onEnable = func(context.Context, bool) error {
				if r.count("disconnect: "+restartMessage.Value.(string)) > 0 {
					<-r.host.gone()
				}
				return nil
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, nil)
			change(r)
			r.runUntilDone()
			r.host.Kill()
			r.wantCode(ExitCrashed)
			got := r.list()
			if r.count("disable") != 0 || r.count("accept logins") != 0 || got[len(got)-1] != "release lock" {
				t.Errorf("journal: %q", got)
			}
		})
	}
}

func TestGuardDoesNotAllocate(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Host = nil })
	e := &blockBreak{}
	if n := testing.AllocsPerRun(1000, func() {
		if !r.Plugins().Wants(1) {
			r.Plugins().Fire(e)
		}
		r.Plugins().Heartbeat(1)
	}); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func TestFireInsideAParallelPhaseIsRefused(t *testing.T) {
	r := newRig(t, nil)
	r.runUntilDone()
	r.onTick(func() { r.Engine().AddPublish(fireInBatch{r.Server}) })
	r.wantCode(ExitCrashed)
	if !strings.Contains(r.log.String(), "event fired while workers are running") {
		t.Errorf("log: %s", r.log)
	}
}

type fireInBatch struct{ s *Server }

func (fireInBatch) Name() string               { return "publish" }
func (fireInBatch) Items(*tick.Tick) int       { return 10 }
func (f fireInBatch) Run(*tick.Tick, int, int) { f.s.Plugins().Fire(&blockBreak{}) }

func TestCrash(t *testing.T) {
	for name, breakThings := range map[string]func(r *rig){
		"system":        func(r *rig) {},
		"save as well":  func(r *rig) { r.players.onSave = func() { panic("players are broken too") } },
		"world as well": func(r *rig) { r.worlds.onSave = func() { panic("worlds are broken too") } },
		"plugins hang": func(r *rig) {
			r.limits.disableOnCrash = 20 * time.Millisecond
			r.host.onDisable = func(context.Context) error { <-r.host.gone(); return ErrHostLost }
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, nil)
			breakThings(r)
			r.runUntilDone()
			r.onTick(func() {
				r.Engine().AddSerial(systemFunc{"redstone", func(*tick.Tick) { panic("no such block") }})
			})
			r.wantCode(ExitCrashed)
			// What players take along or leave behind when they go is saved after that, too.
			for _, step := range []string{"disable", "host closed", "refuse logins", "save players", "save worlds", "close worlds", "save level.dat", "release lock"} {
				want := 1
				if strings.HasPrefix(step, "save ") && step != "save level.dat" {
					want = 2
				}
				if r.count(step) != want {
					t.Errorf("%q ran %d times\njournal: %q", step, r.count(step), r.list())
				}
			}
			reports := r.crashReports()
			if len(reports) != 1 {
				t.Fatalf("%d crash reports", len(reports))
			}
			for _, want := range []string{"no such block", "in redstone", "TestCrash", "goroutine "} {
				if !strings.Contains(reports[0], want) {
					t.Errorf("the report does not mention %q", want)
				}
			}
		})
	}
}

func TestCrashDuringShutdownStillSaves(t *testing.T) {
	r := newRig(t, nil)
	r.host.onDisable = func(context.Context) error { panic("broken answer") }
	r.runUntilDone()
	r.Stop(Command)
	r.wantCode(ExitCrashed)
	r.wantLockReleased()
	if r.count("save worlds") != 3 {
		t.Errorf("journal: %q", r.list())
	}
}

func TestCrashInsideAHandlerLeavesThePluginsAlone(t *testing.T) {
	r := newRig(t, nil)
	r.runUntilDone()
	r.host.On(breakKind, func(event.Event) {
		r.host.health.Store(&port.HostHealth{Running: true, Baton: true})
		panic("an operation of the plugin broke the core")
	})
	r.Engine().Post(func() { r.Plugins().Fire(&blockBreak{kind: breakKind}) })
	r.wantCode(ExitCrashed)
	if r.count("disable") != 0 || r.count("save worlds") != 2 {
		t.Errorf("journal: %q", r.list())
	}
	r.wantLockReleased()
}

func TestCrashThatCannotSaveStillEnds(t *testing.T) {
	r := newRig(t, nil)
	r.limits.crash = 50 * time.Millisecond
	var broken sync.Mutex
	r.players.onSave = func() { broken.Lock(); broken.Unlock() }
	r.runUntilDone()
	r.onTick(func() {
		r.Engine().AddSerial(systemFunc{"players", func(*tick.Tick) {
			broken.Lock()
			panic("died with the lock held")
		}})
	})
	select {
	case code := <-r.exits:
		if code != ExitCrashed {
			t.Errorf("exit code %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("the crashed server hangs\nlog:\n%s", r.log)
	}
	broken.Unlock()
	r.wantCode(ExitCrashed)
}

func fastWatchdog(o *Options) {
	o.Watchdog = Watchdog{Warn: 200 * time.Millisecond, Every: 50 * time.Millisecond, Timeout: 500 * time.Millisecond}
}

func TestWatchdogEndsAHangingHandler(t *testing.T) {
	r := newRig(t, fastWatchdog)
	r.runUntilDone()
	r.host.On(breakKind, func(event.Event) {
		since := time.Now()
		for r.host.Alive() {
			r.host.health.Store(&port.HostHealth{Running: true, Baton: true, For: time.Since(since), Where: "SlowPlugin in BlockBreakEvent"})
			time.Sleep(time.Millisecond)
		}
		r.host.health.Store(nil)
	})
	var e *blockBreak
	r.onTick(func() {
		e = &blockBreak{kind: breakKind}
		r.Plugins().Fire(e)
	})
	r.until("the restart", func() bool { return r.count("accept logins") == 1 })
	if !e.Cancelled {
		t.Error("the event went through")
	}
	log := r.log.String()
	if n := strings.Count(log, "WARN: SlowPlugin in BlockBreakEvent has not returned"); n < 2 {
		t.Errorf("%d warnings, want one after 200 ms and then every 50 ms\n%s", n, log)
	}
	if !strings.Contains(log, "Ending the plugin host") || r.count("host dump") < 2 {
		t.Errorf("journal: %q\nlog: %s", r.list(), log)
	}
	r.Stop(Command)
	r.wantCode(ExitOK)
}

// TestWatchdogIsPatientWithLongWork: a plugin opens an old world, and the server makes a backup of it first.
func TestWatchdogIsPatientWithLongWork(t *testing.T) {
	r := newRig(t, fastWatchdog)
	r.runUntilDone()
	r.host.On(breakKind, func(event.Event) {
		since, done, over := time.Now(), make(chan struct{}), make(chan struct{})
		go func() {
			defer close(over)
			for time.Since(since) < 3*time.Second {
				r.host.health.Store(&port.HostHealth{Running: true, Baton: true, For: time.Since(since), Where: "a plugin with worlds"})
				time.Sleep(time.Millisecond)
			}
			close(done)
		}()
		if err := r.Engine().WaitLong(context.Background(), done); err != nil {
			t.Error(err)
		}
		<-over
		r.host.health.Store(nil)
	})
	r.onTick(func() { r.Plugins().Fire(&blockBreak{kind: breakKind}) })
	if log := r.log.String(); strings.Contains(log, "Ending the plugin host") {
		t.Errorf("the watchdog has ended it\n%s", log)
	}
	r.Stop(Command)
	r.wantCode(ExitOK)
}

// TestWatchdogEndsAHostThatTakesNoPackets: its server thread is fine, but no player hears anything.
func TestWatchdogEndsAHostThatTakesNoPackets(t *testing.T) {
	r := newRig(t, fastWatchdog)
	r.runUntilDone()
	since, dead, over := time.Now(), r.host.gone(), make(chan struct{})
	go func() {
		defer close(over)
		defer r.host.health.Store(nil)
		for {
			select {
			case <-dead: // the next host may be there already
				return
			case <-time.After(time.Millisecond):
				r.host.health.Store(&port.HostHealth{Running: true, Stalled: time.Since(since)})
			}
		}
	}()
	r.until("the restart", func() bool { return r.count("accept logins") == 1 })
	<-over
	if log := r.log.String(); strings.Count(log, "A plugin that looks at packets has not returned") < 3 || r.count("host dump") < 2 {
		t.Errorf("journal: %q\nlog: %s", r.list(), log)
	}
	r.Stop(Command)
	r.wantCode(ExitOK)
}

func TestWatchdogWithOnlyATimeoutIsNotNoisy(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Watchdog.Timeout = time.Minute })
	r.runUntilDone()
	r.host.On(breakKind, func(event.Event) {
		since := time.Now()
		for time.Since(since) < 100*time.Millisecond {
			r.host.health.Store(&port.HostHealth{Running: true, Baton: true, For: time.Since(since), Where: "SlowPlugin"})
			time.Sleep(time.Millisecond)
		}
		r.host.health.Store(nil)
	})
	r.onTick(func() { r.Plugins().Fire(&blockBreak{kind: breakKind}) })
	if log := r.log.String(); strings.Contains(log, "not returned") {
		t.Errorf("warned at once: %.300s", log)
	}
	r.Stop(Command)
	r.wantCode(ExitOK)
}

func TestWatchdogEndsAStuckServer(t *testing.T) {
	r := newRig(t, fastWatchdog)
	r.runUntilDone()
	release := make(chan struct{})
	r.Engine().Post(func() {
		r.Engine().AddSerial(systemFunc{"endless", func(*tick.Tick) { <-release }})
	})
	select {
	case code := <-r.exits:
		if code != ExitCrashed {
			t.Errorf("exit code %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a stuck server was left alone")
	}
	if reports := r.crashReports(); len(reports) != 2 || !strings.Contains(reports[0], "stuck in endless") {
		t.Errorf("%d reports: %.200q", len(reports), reports)
	}
	r.Stop(Command)
	close(release)
	r.wantCode(ExitOK)
}

// TestWatchdogSeesWhatArrives: a command forces many chunks of new land, which come one after the other.
func TestWatchdogSeesWhatArrives(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Watchdog = Watchdog{Warn: time.Second, Timeout: 2 * time.Second} })
	r.runUntilDone()
	r.onTick(func() {
		for range 12 {
			came := make(chan struct{})
			time.AfterFunc(200*time.Millisecond, func() { close(came) })
			if err := r.Engine().Wait(t.Context(), came); err != nil {
				t.Error(err)
			}
		}
	})
	r.Stop(Command)
	r.wantCode(ExitOK)
	if log := r.log.String(); strings.Contains(log, "stuck") || len(r.exits) > 0 || len(r.crashReports()) > 0 {
		t.Errorf("log: %s", log)
	}
}

func TestWatchdogWarnsNobodyWhoDoesNotWantIt(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Watchdog = Watchdog{Warn: -1, Timeout: 500 * time.Millisecond} })
	r.runUntilDone()
	release := make(chan struct{})
	r.Engine().Post(func() {
		r.Engine().AddSerial(systemFunc{"endless", func(*tick.Tick) { <-release }})
	})
	select {
	case <-r.exits:
	case <-time.After(10 * time.Second):
		t.Error("a stuck server was left alone")
	}
	if log := r.log.String(); strings.Contains(log, "WARN: The server has been stuck") || !strings.Contains(log, "Giving up") {
		t.Errorf("log: %s", log)
	}
	r.Stop(Command)
	close(release)
	r.wantCode(ExitOK)
}

func TestWatchdogLeavesAQuietServerAlone(t *testing.T) {
	r := newRig(t, func(o *Options) {
		o.Watchdog = Watchdog{Warn: 500 * time.Millisecond, Every: time.Second, Timeout: 700 * time.Millisecond}
	})
	r.runUntilDone()
	time.Sleep(time.Second)
	r.Stop(Command)
	r.wantCode(ExitOK)
	if log := r.log.String(); strings.Contains(log, "stuck") || strings.Contains(log, "not returned") {
		t.Errorf("log: %s", log)
	}
}
