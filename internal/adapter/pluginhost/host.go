// Package pluginhost runs the JVM that holds the plugins and connects it with the core.
package pluginhost

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/gen"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/shm"
)

// Loop is what the bridge needs from the tick engine.
type Loop interface {
	// TryReenter queues f for the next safe point of the tick goroutine. It reports false when too many calls wait.
	TryReenter(f func()) bool
	// Pending, Serve and Signal let the tick goroutine run that queue while it waits for the host.
	Pending() bool
	Serve()
	Signal() <-chan struct{}
}

// Options configures a Host. Java, ClassPath, Main, Core and Loop are required.
type Options struct {
	Java      string // the executable below the home directory of a JDK 25 or newer
	ClassPath string
	Main      string
	RunDir    string // emptied at every start, .gopher/run below the server directory when empty

	Core  plugapi.Core // serves the server thread
	Async plugapi.Core // serves other plugin threads and must not wait on the tick goroutine, see plugapi.Retry; Core when nil
	Loop  Loop

	Data      func(port.Boot) ([]byte, error)    // the version pack the host boots from
	Component func(id registry.ID, disk any) any // turns the disk form of an item component into the one of package item
	Output    io.Writer                          // standard output and error of the host
	Log       *slog.Logger

	StartTimeout time.Duration // until the host connects, 60 s
	StopTimeout  time.Duration // between asking the host to exit and killing it, 3 s
	HangWarn     time.Duration // one handler running this long is reported, 10 s
	HangRepeat   time.Duration // and again after this time, 5 s
	HangKill     time.Duration // and ends the host after this time, 60 s; negative never
}

// Host implements port.Plugins with a JVM. Unless noted otherwise its methods belong to the tick goroutine.
type Host struct {
	o        Options
	current  atomic.Pointer[session]
	running  atomic.Bool
	restarts atomic.Int64
	loaded   bool
	shelved  *shm.Region
}

var _ port.Plugins = (*Host)(nil)

func New(o Options) *Host {
	if o.Async == nil {
		o.Async = o.Core
	}
	if o.Output == nil {
		o.Output = os.Stderr
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	o.StartTimeout = cmp.Or(o.StartTimeout, time.Minute)
	o.StopTimeout = cmp.Or(o.StopTimeout, 3*time.Second)
	o.HangWarn = cmp.Or(o.HangWarn, 10*time.Second)
	o.HangRepeat = cmp.Or(o.HangRepeat, 5*time.Second)
	o.HangKill = cmp.Or(o.HangKill, time.Minute)
	return &Host{o: o}
}

// Wants may be called from any goroutine. After a loss it keeps its answers, so that Fire can refuse what plugins guarded.
func (h *Host) Wants(k event.Kind) bool {
	s := h.current.Load()
	return s != nil && s.region.Wanted(uint16(k))
}

// Fire refuses e when the plugins could not see it: cancellable events are cancelled, logins denied.
func (h *Host) Fire(e event.Event) {
	s := h.current.Load()
	if s == nil {
		return
	}
	if err := s.main.fire(e); err != nil {
		refuse(e)
		if !errors.Is(err, ErrLost) {
			s.logCall(eventName(e.Kind()), err)
		}
	}
}

// FireAsync refuses e when it returns an error. Any goroutine except the tick goroutine.
func (h *Host) FireAsync(ctx context.Context, e event.Event) error {
	s := h.current.Load()
	if s == nil {
		return nil
	}
	err := s.async.fire(ctx, e)
	if err != nil {
		refuse(e)
	}
	return err
}

func eventName(k event.Kind) string {
	if e := gen.FindEvent(k); e != nil {
		return e.Name
	}
	return fmt.Sprint(uint16(k))
}

func refuse(e event.Event) {
	switch e := e.(type) {
	case interface{ SetCancelled(bool) }:
		e.SetCancelled(true)
	case interface{ Deny() }:
		e.Deny()
	}
}

func (h *Host) Prewake() {
	if s := h.current.Load(); s != nil {
		s.main.prewake()
	}
}

func (h *Host) Heartbeat(tick uint64) {
	s := h.current.Load()
	if s == nil {
		return
	}
	if err := (gen.Client{T: s.main}).Heartbeat(int64(tick)); err != nil && !errors.Is(err, ErrLost) {
		s.logCall("heartbeat", err)
	}
}

// API returns the calls and notes of the IDL. They fail with ErrLost while no host runs.
func (h *Host) API() plugapi.Host {
	if s := h.current.Load(); s != nil {
		return gen.Client{T: s.main}
	}
	return gen.Client{T: noTransport{}}
}

// Touch counts a change of a section and returns its new counter. Any goroutine may call it.
func (h *Host) Touch(world, x, y, z int32) uint32 {
	s := h.current.Load()
	if s == nil {
		return 0
	}
	return s.region.Touch(ring.SectionSlot(world, x, y, z))
}

// Dump asks the host to print the stacks of its threads. Any goroutine may call it.
func (h *Host) Dump() {
	if s := h.current.Load(); s != nil {
		s.dump()
	}
}

// Err returns why the host was lost, or nil. Any goroutine may call it.
func (h *Host) Err() error {
	if s := h.current.Load(); s != nil {
		if err := s.err(); err != errStopped {
			return err
		}
	}
	return nil
}

// Alive is false from the moment the host is lost, or Load has failed, until the next Load. Any goroutine may call it.
func (h *Host) Alive() bool {
	s := h.current.Load()
	return s == nil || s.err() == nil
}

// Kill ends the host at once, so that a waiting call returns. Any goroutine may call it.
func (h *Host) Kill() {
	if s := h.current.Load(); s != nil {
		s.lose(errKilled)
	}
}

// Health may be called from any goroutine.
func (h *Host) Health() port.HostHealth {
	out := port.HostHealth{Restarts: int(h.restarts.Load())}
	s := h.current.Load()
	if s == nil {
		return out
	}
	out.Running = h.running.Load() && s.err() == nil
	out.Baton = s.turn.Load() != 0
	out.For = s.busyFor()
	if out.Baton {
		out.Where = s.where()
	}
	return out
}

// within runs f and ends the session when ctx is done first.
func (s *session) within(ctx context.Context, f func() error) error {
	stop := context.AfterFunc(ctx, func() { s.lose(fmt.Errorf("%w: gave up waiting: %w", ErrLost, context.Cause(ctx))) })
	defer stop()
	return f()
}

// Load starts a host. After a loss it replaces the old one.
func (h *Host) Load(ctx context.Context, b port.Boot) error {
	if old := h.current.Load(); old != nil {
		if old.err() == nil {
			return errors.New("the plugin host is already running")
		}
		h.running.Store(false)
		old.close()
		if err := h.shelve(old); err != nil {
			return err
		}
	}
	if h.loaded {
		h.restarts.Add(1)
	}
	h.loaded = true
	var data []byte
	if h.o.Data != nil {
		var err error
		if data, err = h.o.Data(b); err != nil {
			return fmt.Errorf("data for the plugin host: %w", err)
		}
	}
	s, err := h.start(ctx, b)
	if err != nil {
		return fmt.Errorf("start plugin host: %w", err)
	}
	h.current.Store(s)
	err = s.within(ctx, func() error {
		api := gen.Client{T: s.main}
		if err := api.Boot(data, b.Dir, b.Version); err != nil {
			return err
		}
		plugins, err := api.Load()
		s.plugins.Store(&plugins)
		return err
	})
	if err != nil {
		s.close()
		return fmt.Errorf("load plugins: %w", err)
	}
	h.running.Store(true)
	return nil
}

func (h *Host) Enable(ctx context.Context, postWorld bool) error {
	s := h.current.Load()
	if s == nil {
		return ErrLost
	}
	err := s.within(ctx, func() error { return gen.Client{T: s.main}.Enable(postWorld) })
	if err == nil && postWorld {
		s.enabled.Store(true)
	}
	return err
}

// Disable disables the plugins and ends the host. It kills the host when ctx ends or the host does not exit.
func (h *Host) Disable(ctx context.Context) error {
	s := h.current.Load()
	if s == nil {
		return nil
	}
	h.running.Store(false)
	s.enabled.Store(false)
	err := s.within(ctx, func() error { return gen.Client{T: s.main}.Disable() })
	return errors.Join(err, h.Close(ctx))
}

// Close ends the host like Disable, but does not disable the plugins first. After Disable it does nothing.
func (h *Host) Close(ctx context.Context) error {
	s := h.current.Load()
	if s == nil {
		return nil
	}
	h.running.Store(false)
	var err error
	if s.err() == nil {
		err = s.exit(ctx, h.o.StopTimeout)
	}
	s.close()
	h.current.Store(nil)
	return errors.Join(err, h.shelve(s))
}

// exit asks the host to end and waits for it.
func (s *session) exit(ctx context.Context, limit time.Duration) error {
	s.stopping.Store(true)
	if s.child == nil {
		return nil
	}
	if err := s.child.CloseInput(); err != nil {
		return err
	}
	late := time.NewTimer(limit)
	defer late.Stop()
	select {
	case <-s.child.Done():
		return nil
	case <-ctx.Done():
		return fmt.Errorf("plugin host did not exit: %w", context.Cause(ctx))
	case <-late.C:
		return fmt.Errorf("plugin host did not exit within %v", limit)
	}
}

// shelve keeps the memory of an ended session mapped until the next one ends, because somebody may still be about to read it.
func (h *Host) shelve(s *session) error {
	old := h.shelved
	h.shelved = s.mem
	if old == nil || old == s.mem {
		return nil
	}
	return old.Close()
}
