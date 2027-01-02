package server

import (
	"cmp"
	"math"
	"sync"
	"time"
)

// Watchdog limits how long one plugin handler, or the server itself, may hold up the tick. A Timeout of 0 turns it off.
type Watchdog struct {
	Warn    time.Duration // 10 s if 0, negative for never
	Every   time.Duration // 5 s if 0
	Timeout time.Duration
}

const (
	watchEvery = 500 * time.Millisecond
	// patience is how many times longer a plugin may take while the server itself works for it, as when new land is made.
	patience = 5
)

func (s *Server) startWatchdog() (stop func()) {
	if s.opt.Watchdog.Timeout <= 0 {
		return func() {}
	}
	s.watching.Store(true)
	quit := make(chan struct{})
	var done sync.WaitGroup
	done.Go(func() {
		w := watcher{Watchdog: s.opt.Watchdog, s: s}
		w.Warn, w.Every = cmp.Or(w.Warn, 10*time.Second), cmp.Or(w.Every, 5*time.Second)
		if w.Warn < 0 {
			w.Warn = math.MaxInt64
		}
		w.run(quit, max(min(watchEvery, w.Warn/4, w.Timeout/4), time.Millisecond))
	})
	return func() {
		close(quit)
		done.Wait()
	}
}

type watcher struct {
	Watchdog
	s *Server

	handler, packets hang

	progress uint64
	stuck    time.Duration // time without progress of the server itself
	dumped   bool
}

// hang is a thread of the plugin host that does not get on.
type hang struct {
	watched time.Duration
	lastFor time.Duration // what the host said about it last
	warnAt  time.Duration
	killed  bool
}

func (w *watcher) run(quit <-chan struct{}, poll time.Duration) {
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	last := w.s.opt.Clock.Now()
	for {
		select {
		case <-quit:
			return
		case <-ticker.C:
		}
		now := w.s.opt.Clock.Now()
		passed := min(now-last, 2*poll) // a machine that was suspended is not a hang
		last = now
		if !w.s.watching.Load() {
			*w = watcher{Watchdog: w.Watchdog, s: w.s}
			continue
		}
		w.watchServer(passed, w.watchPlugins(passed))
	}
}

// watchPlugins reports whether a plugin explains why the tick does not get on.
func (w *watcher) watchPlugins(passed time.Duration) bool {
	h := w.s.host.Health()
	w.check(&w.packets, h.Stalled > 0, h.Stalled, "A plugin that looks at packets", passed)
	switch {
	case w.s.engine.WaitsLong():
		passed = 0
	case w.s.engine.Waiting():
		passed /= patience
	}
	return w.check(&w.handler, h.Baton, h.For, h.Where, passed)
}

func (w *watcher) check(t *hang, busy bool, since time.Duration, who string, passed time.Duration) bool {
	if !busy || since < t.lastFor || t.watched == 0 {
		t.watched, t.warnAt, t.killed = 0, w.Warn, false
	}
	t.lastFor = since
	if !busy || t.killed {
		return false
	}
	t.watched += passed
	switch d := min(t.watched, since); {
	case d >= w.Timeout:
		t.killed = true
		w.s.log.Errorf("%s has not returned for %.0f seconds. Ending the plugin host", who, d.Seconds())
		w.s.host.Kill()
	case d >= t.warnAt:
		t.warnAt += w.Every
		w.s.log.Warnf("%s has not returned for %.0f seconds", who, d.Seconds())
		w.s.host.Dump()
	}
	return true
}

func (w *watcher) watchServer(passed time.Duration, pluginBusy bool) {
	if p := w.s.engine.Progress(); p != w.progress || pluginBusy {
		w.progress, w.stuck, w.dumped = p, 0, false
		return
	}
	w.stuck += passed
	where := w.s.engine.Where()
	switch {
	case w.stuck >= w.Timeout:
		w.s.log.Errorf("The server has been stuck in %s for %.0f seconds. Giving up", where, w.stuck.Seconds())
		w.s.dump("stuck in " + where)
		w.s.opt.Exit(ExitCrashed)
		w.stuck = 0
	case w.stuck >= w.Warn && !w.dumped:
		w.dumped = true
		w.s.log.Warnf("The server has been stuck in %s for %.0f seconds", where, w.stuck.Seconds())
		w.s.dump("stuck in " + where)
	}
}
