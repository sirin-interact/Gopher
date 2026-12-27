package server

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
)

var ErrHostLost = errors.New("the plugin host is gone")

const (
	hostUp         = iota
	hostRestarting // the plugins see events of the tick goroutine, but not all of them are enabled
	hostLost
	hostClosed
)

// guard stands between the game and the plugin host. While the host is lost it denies every event,
// so that nobody gets past plugins that protect the world or check logins.
type guard struct {
	port.Plugins
	host   Host
	engine *tick.Engine
	now    func() time.Duration
	lost   func()
	state  atomic.Uint32
	depth  int
}

var _ port.Plugins = (*guard)(nil)

func (g *guard) Wants(k event.Kind) bool {
	switch g.state.Load() {
	case hostUp:
		return g.host.Wants(k)
	case hostRestarting, hostLost:
		return true
	}
	return false
}

func (g *guard) Fire(e event.Event) {
	if g.engine.InParallel() {
		panic("server: event fired while workers are running")
	}
	switch g.state.Load() {
	case hostUp, hostRestarting:
		g.timed(func() { g.host.Fire(e) })
		if g.state.Load() == hostLost {
			deny(e)
		}
	case hostLost:
		deny(e)
	}
}

func deny(e event.Event) {
	if d, ok := e.(interface{ Deny() }); ok {
		d.Deny()
	}
}

func (g *guard) FireAsync(ctx context.Context, e event.Event) error {
	if g.state.Load() != hostUp {
		return ErrHostLost
	}
	return g.host.FireAsync(ctx, e)
}

func (g *guard) Prewake() {
	if g.state.Load() == hostUp {
		g.host.Prewake()
	}
}

func (g *guard) Heartbeat(n uint64) {
	if g.state.Load() == hostUp {
		g.timed(func() { g.host.Heartbeat(n) })
	}
}

// timed runs a call into the host, counts the time the outermost one takes and notices when the host was lost.
func (g *guard) timed(call func()) {
	start := g.now()
	g.depth++
	call()
	g.depth--
	if g.depth == 0 {
		g.engine.AddPluginWait(g.now() - start)
	}
	if g.state.Load() < hostLost && !g.host.Alive() {
		g.state.Store(hostLost)
		g.lost()
	}
}

// noHost is the plugin host of a server without plugins.
type noHost struct{}

func (noHost) Wants(event.Kind) bool                        { return false }
func (noHost) Fire(event.Event)                             {}
func (noHost) FireAsync(context.Context, event.Event) error { return nil }
func (noHost) Prewake()                                     {}
func (noHost) Heartbeat(uint64)                             {}
func (noHost) Load(context.Context, port.Boot) error        { return nil }
func (noHost) Enable(context.Context, bool) error           { return nil }
func (noHost) Disable(context.Context) error                { return nil }
func (noHost) Health() port.HostHealth                      { return port.HostHealth{} }
func (noHost) Alive() bool                                  { return true }
func (noHost) Dump()                                        {}
func (noHost) Kill()                                        {}
func (noHost) Close(context.Context) error                  { return nil }
