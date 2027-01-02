//go:build endtoend

package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/helper"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost"
	"github.com/sirin-interact/gopher/internal/adapter/rawpipe"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

// needsEULA is false so that tests run without anybody's agreement. Nothing is fetched from Mojang without it.
const needsEULA = false

// sessionVariable holds the address of the session service of the tests.
const sessionVariable = "GOPHER_SESSION_SERVICE"

// watchdogVariable is how long a plugin may take before its host is ended.
const watchdogVariable = "GOPHER_WATCHDOG"

func watchdog(limit time.Duration) server.Watchdog {
	if own, err := time.ParseDuration(os.Getenv(watchdogVariable)); err == nil {
		limit = own
	}
	return server.Watchdog{Warn: limit / 6, Every: limit / 12, Timeout: limit}
}

type redirect struct{ to *url.URL }

func (r redirect) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.URL.Scheme, request.URL.Host, request.Host = r.to.Scheme, r.to.Host, ""
	return http.DefaultTransport.RoundTrip(request)
}

func sessionClient(usual *http.Client) *http.Client {
	to, err := url.Parse(os.Getenv(sessionVariable))
	if err != nil || to.Host == "" {
		return usual
	}
	return &http.Client{Transport: redirect{to}, Timeout: 10 * time.Second}
}

// landVariable is a file that gets the places of new chunks in the order in which they are asked for.
const landVariable = "GOPHER_LAND"

// slowLand is how long new land takes while the server folder has a file named slow.
const slowLand = 10 * time.Second

// diary writes down what the helper makes. Trees and ores depend on the order.
type diary struct {
	*helper.Helper
	mu    sync.Mutex
	pages io.Writer
}

func (d *diary) Generate(ctx context.Context, dim *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	d.mu.Lock()
	_, _ = fmt.Fprintln(d.pages, dim.Key, p.X, p.Z)
	d.mu.Unlock()
	if _, err := os.Stat("slow"); err == nil {
		time.Sleep(slowLand)
	}
	return d.Helper.Generate(ctx, dim, p)
}

// endFile in the server folder ends the plugins, as ending their process does where they have one.
const endFile = "end-the-plugins"

func mayEnd(h *pluginhost.Host) {
	go func() {
		for range time.Tick(50 * time.Millisecond) {
			if os.Remove(endFile) == nil {
				h.Kill()
			}
		}
	}()
}

func watchLand(h *helper.Helper) port.Generator {
	f, err := os.OpenFile(os.Getenv(landVariable), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return h
	}
	return &diary{Helper: h, pages: f}
}

const windowTicks = 6000

// stopwatch notes how long every tick takes, without the calls that wait before it.
type stopwatch struct {
	engine *tick.Engine
	logger log.Logger
	took   []time.Duration
	before tick.Stats // of the tick before the last one, as long as nothing was late
	late   time.Duration
}

func (*stopwatch) Name() string { return "stopwatch" }

func (w *stopwatch) Run(t *tick.Tick) {
	took, now := clock.Now()-t.Start, w.engine.Stats()
	if w.late > 0 {
		w.blame(now)
	}
	w.before, w.late = now, 0
	if took > tick.Period {
		w.late = took
	}
	w.took = append(w.took, took)
	if len(w.took) == windowTicks {
		w.report()
	}
}

// blame names the phase that has made the last tick late, by what it did to the averages.
func (w *stopwatch) blame(now tick.Stats) {
	worst := 0
	for i := range now.Phase {
		if now.Phase[i]-w.before.Phase[i] > now.Phase[worst]-w.before.Phase[worst] {
			worst = i
		}
	}
	w.logger.Infof("A tick took %v, most of it for %s", w.late.Round(time.Millisecond), tick.Phase(worst))
}

func (w *stopwatch) report() {
	if len(w.took) == 0 {
		return
	}
	slices.Sort(w.took)
	at := func(part float64) time.Duration {
		return w.took[int(part*float64(len(w.took)-1))].Round(time.Microsecond)
	}
	over, _ := slices.BinarySearch(w.took, tick.Period)
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	w.logger.Infof("Measured %d ticks: p50 %v, p99 %v, max %v, over 50 ms %d. Go heap %d MiB, from the system %d MiB, %d goroutines",
		len(w.took), at(0.5), at(0.99), at(1), len(w.took)-over, m.HeapAlloc>>20, m.Sys>>20, runtime.NumGoroutine())
	phases, stats := "", w.engine.Stats()
	for i, d := range stats.Phase[:tick.PhaseIdle] {
		phases += fmt.Sprintf(" %s %v", tick.Phase(i), d.Round(time.Microsecond))
	}
	w.logger.Infof("The last 5 s on average:%s", phases)
	w.took = w.took[:0]
}

func measure(e *tick.Engine, logger log.Logger) (report func()) {
	w := &stopwatch{engine: e, logger: logger, took: make([]time.Duration, 0, windowTicks)}
	e.AddEnd(w)
	switch os.Getenv(crashVariable) {
	case "tick":
		e.AddSerial(crashing{})
	case "worker":
		e.AddPublish(crashingWorker{})
	}
	return func() {
		w.report()
		grants, echoes, payload := rawpipe.ChunkCounts()
		logger.Infof("Chunk grants %d, echoes %d, echo bytes %d", grants, echoes, payload)
	}
}

// crashVariable says where the server panics as soon as its folder has a file named crash: "tick" or "worker".
const crashVariable = "GOPHER_CRASH"

type crashing struct{}

func (crashing) Name() string { return "crashing" }

func (crashing) Run(*tick.Tick) {
	if _, err := os.Stat("crash"); err == nil {
		panic("wanted by the test")
	}
}

type crashingWorker struct{ crashing }

func (crashingWorker) Items(*tick.Tick) int         { return 2 }
func (w crashingWorker) Run(t *tick.Tick, _, _ int) { w.crashing.Run(t) }
