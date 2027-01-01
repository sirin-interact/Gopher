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
	"slices"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/gen"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/proc"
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

// Game is what the plugins talk to.
type Game struct {
	Core  plugapi.Core // serves the server thread
	Async plugapi.Core // serves other plugin threads and must not wait on the tick goroutine, see plugapi.Retry; Core when nil
	Loop  Loop
}

// Options configures a Host. Java, ClassPath and Main are required, the first two by the time of the first Load.
type Options struct {
	Java      string // the executable below the home directory of a JDK 25 or newer
	ClassPath string
	Main      string
	RunDir    string // emptied at every start, .gopher/run below the server directory when empty

	Data      func(port.Boot) ([]byte, error)    // the version pack the host boots from
	Component func(id registry.ID, disk any) any // turns the disk form of an item component into the one of package item
	Output    io.Writer                          // standard output and error of the host
	Orders    func(Order)                        // hears what the plugins think about the log, may be nil; a Journal has them too
	Log       *slog.Logger
	Packets   Packets // for plugins that look at packets, may be nil

	// Worlds has the blocks of all worlds, see world.Directory. The host maps so many bytes of it for reading. It may be nil.
	Worlds     *os.File
	WorldsSize int64

	StartTimeout time.Duration // until the host connects, 60 s
}

// Host implements port.Plugins with a JVM. Unless noted otherwise its methods belong to the tick goroutine.
// It does not end a handler that hangs. Watch Health and call Kill for that.
type Host struct {
	o        Options
	game     Game
	current  atomic.Pointer[session]
	loading  atomic.Pointer[context.CancelCauseFunc]
	running  atomic.Bool
	restarts atomic.Int64
	loaded   bool
	early    *session             // has booted before there was a game, until Load
	blocks   []plugapi.AddedBlock // the mapping of ids cannot change if only the plugin host restarts
	items    []plugapi.AddedItem
	known    []plugapi.PackInfo // what Begin told the plugins, nil when it was not called
	shelved  *shm.Region
}

var _ port.Plugins = (*Host)(nil)

func New(o Options) *Host {
	if o.Output == nil {
		o.Output = os.Stderr
	}
	if o.Orders == nil {
		o.Orders = func(Order) {}
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	o.StartTimeout = cmp.Or(o.StartTimeout, time.Minute)
	return &Host{o: o}
}

// Attach must come before the first Load. The parts of g usually need the Host themselves, so New cannot ask for them.
// Begin only needs the Loop.
func (h *Host) Attach(g Game) {
	if g.Async == nil {
		g.Async = g.Core
	}
	h.game = g
	if h.early != nil {
		h.early.game.Store(&g)
	}
}

// SetProgram names the executable and the class path when they were not known to New. It must come before the first Load.
func (h *Host) SetProgram(java, classPath string) { h.o.Java, h.o.ClassPath = java, classPath }

// Wants may be called from any goroutine. After a loss it keeps its answers, so that Fire can refuse what plugins guarded.
func (h *Host) Wants(k event.Kind) bool {
	s := h.current.Load()
	return s != nil && s.region.Wanted(uint16(k))
}

// Fire refuses e when the plugins could not see it, also while no host runs: cancellable events are cancelled, logins denied.
func (h *Host) Fire(e event.Event) {
	s := h.current.Load()
	if s == nil {
		event.Refuse(e)
		return
	}
	if err := s.main.fire(e); err != nil {
		event.Refuse(e)
		if !errors.Is(err, ErrLost) {
			s.logCall(eventName(e.Kind()), err)
		}
	}
}

// FireAsync refuses e when it returns an error. Any goroutine except the tick goroutine.
func (h *Host) FireAsync(ctx context.Context, e event.Event) error {
	err := ErrLost
	if s := h.current.Load(); s != nil {
		err = s.async.fire(ctx, e)
	}
	if err != nil {
		event.Refuse(e)
	}
	return err
}

func eventName(k event.Kind) string {
	if e := gen.FindEvent(k); e != nil {
		return e.Name
	}
	return fmt.Sprint(uint16(k))
}

// The ids of players are chosen so that each has a row of its own, which only works while both sides agree on how many there are.
const _ = uint(ring.PlayerSlots-port.PlayerRows) + uint(port.PlayerRows-ring.PlayerSlots)

func (h *Host) reportChanges(r *ring.Region) {
	if src, ok := h.game.Core.(interface{ ReportPlayers(port.PlayerReports) }); ok {
		var reports port.PlayerReports
		if r != nil {
			reports.Latency = r.PublishLatency
			reports.World = r.PublishPlayerWorld
			reports.Inventory = r.PublishInventory
			reports.Attributes = r.PublishAttributes
			reports.Input = r.PublishInput
		}
		src.ReportPlayers(reports)
	}
	if src, ok := h.game.Core.(interface {
		ReportWorldCounts(func(int32, int32, int32))
	}); ok {
		var report func(int32, int32, int32)
		if r != nil {
			report = r.PublishWorldCounts
		}
		src.ReportWorldCounts(report)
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

// Alive reports whether a host runs. Any goroutine may call it.
func (h *Host) Alive() bool {
	s := h.current.Load()
	return s != nil && s.err() == nil
}

// Usage is what the process of the host takes, nothing while there is none. Any goroutine may call it.
func (h *Host) Usage() proc.Usage {
	s := h.current.Load()
	if s == nil || s.err() != nil {
		return proc.Usage{}
	}
	u, _ := s.child.Usage() // it may just have ended
	return u
}

// Doing names the plugin that has the server thread, and what for. It is empty when there is none. Any goroutine may call it.
func (h *Host) Doing() string {
	if s := h.current.Load(); s != nil && s.region.Status().Plugin != 0 {
		return s.where()
	}
	return ""
}

// Kill ends the host at once, so that a waiting call returns, Load and Close included. Any goroutine may call it.
func (h *Host) Kill() {
	if cancel := h.loading.Load(); cancel != nil {
		(*cancel)(errKilled)
	}
	if s := h.current.Load(); s != nil {
		s.lose(errKilled)
		s.kill()
	}
}

// Health may be called from any goroutine. For counts from the first Health that saw the current call, and includes the time
// the core spends on ops of the plugins, because a handler that never stops calling the core hangs as well.
func (h *Host) Health() port.HostHealth {
	out := port.HostHealth{Restarts: int(h.restarts.Load())}
	s := h.current.Load()
	if s == nil {
		return out
	}
	out.Running = h.running.Load() && s.err() == nil
	if out.For, out.Baton = s.busy(clock.Now()); out.Baton {
		out.Where = cmp.Or(s.where(), "the plugin host")
	}
	if c := s.packets.Load(); c != nil && s.err() == nil {
		now := clock.Now()
		out.Stalled = max(c.stalled(now), s.crew.stalled(s.region, now))
	}
	return out
}

// within runs f and ends the session when ctx is done first.
func (s *session) within(ctx context.Context, f func() error) error {
	stop := context.AfterFunc(ctx, func() { s.lose(fmt.Errorf("%w: gave up waiting: %w", ErrLost, context.Cause(ctx))) })
	defer stop()
	return f()
}

// Begin starts the host before there is a game, because bootstrappers of plugins may change the data that the game is made from.
// known are the datapacks that are there without the plugins. compose gets those that the plugins bring along, and returns the
// files that datapacks have changed then. Attach has to follow with the game. The result has what the plugins want to have different from that, in the form of versionpack.Bundle.
func (h *Host) Begin(ctx context.Context, b port.Boot, known []plugapi.PackInfo, compose func(plugapi.Discovery) ([]byte, error)) (changes []byte, err error) {
	h.game.Core, h.game.Async = plugapi.Unsupported{}, plugapi.Unsupported{}
	ctx, cancel := h.guardLoading(ctx)
	defer cancel(nil)
	defer h.loading.Store(nil)
	s, err := h.boot(ctx, b)
	if err != nil {
		return nil, err
	}
	h.early, h.known = s, slices.Clip(known)
	err = s.within(ctx, func() error {
		api := gen.Client{T: s.main}
		found, err := api.Discover(known)
		if err != nil {
			return err
		}
		h.blocks, h.items = found.Blocks, found.Items
		files, err := compose(found)
		if err != nil || !found.Changes && len(found.Packs)+len(found.Gone) == 0 {
			return err
		}
		changes, err = api.Compose(files, false)
		return err
	})
	if err != nil {
		err = fmt.Errorf("prepare the plugins: %w", err)
	}
	return changes, err
}

func (h *Host) guardLoading(ctx context.Context) (context.Context, context.CancelCauseFunc) {
	ctx, cancel := context.WithCancelCause(ctx)
	h.loading.Store(&cancel)
	return ctx, cancel
}

// Load starts a host, unless Begin has done so. After a loss it replaces the old one.
func (h *Host) Load(ctx context.Context, b port.Boot) error {
	if h.game.Core == nil || h.game.Loop == nil {
		return errors.New("start plugin host: no game is attached")
	}
	ctx, cancel := h.guardLoading(ctx)
	defer cancel(nil)
	defer h.loading.Store(nil)
	s := h.early
	if h.early = nil; s == nil {
		var err error
		if s, err = h.boot(ctx, b); err != nil {
			return err
		}
	} else if b.Data != nil {
		s.table.Limits(b.Data)
	}
	h.reportChanges(s.region)
	err := s.within(ctx, func() error {
		plugins, err := gen.Client{T: s.main}.Load()
		s.plugins.Store(&plugins)
		return err
	})
	if err != nil {
		h.reportChanges(nil)
		s.close()
		return fmt.Errorf("load plugins: %w", err)
	}
	h.running.Store(true)
	return nil
}

func (h *Host) sameRegistrations(d plugapi.Discovery) bool {
	return slices.Equal(h.items, d.Items) && slices.EqualFunc(h.blocks, d.Blocks, func(a, b plugapi.AddedBlock) bool {
		return a.Name == b.Name && a.First == b.First && a.Usual == b.Usual && slices.Equal(a.States, b.States) &&
			slices.EqualFunc(a.Properties, b.Properties, func(p, q plugapi.AddedProperty) bool {
				return p.Name == q.Name && slices.Equal(p.Values, q.Values)
			})
	})
}

func (h *Host) boot(ctx context.Context, b port.Boot) (*session, error) {
	if old := h.current.Load(); old != nil {
		if old.err() == nil {
			return nil, errors.New("the plugin host is already running")
		}
		h.running.Store(false)
		old.close()
		if err := h.shelve(old); err != nil {
			return nil, err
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
			return nil, fmt.Errorf("data for the plugin host: %w", err)
		}
	}
	s, err := h.start(ctx, b)
	if err != nil {
		return nil, fmt.Errorf("start plugin host: %w", err)
	}
	h.current.Store(s)
	err = s.within(ctx, func() error {
		api := gen.Client{T: s.main}
		if err := api.Boot(data, b.Dir, b.Version); err != nil || h.known == nil {
			return err
		}
		found, err := api.Discover(h.known)
		if err != nil {
			return err
		}
		if !h.sameRegistrations(found) {
			return errors.New("plugins registered different blocks or items, restart the whole server to change these registries")
		}
		_, err = api.Compose(nil, true)
		return err
	})
	if err != nil {
		s.close()
		return nil, fmt.Errorf("load plugins: %w", err)
	}
	return s, nil
}

func (h *Host) Enable(ctx context.Context, postWorld bool) error {
	s := h.current.Load()
	if s == nil {
		return ErrLost
	}
	return s.within(ctx, func() error { return gen.Client{T: s.main}.Enable(postWorld) })
}

// Disable disables the plugins and kills the host when ctx ends first. Otherwise the host stays until Close.
func (h *Host) Disable(ctx context.Context) error {
	s := h.current.Load()
	if s == nil {
		return nil
	}
	h.running.Store(false)
	return s.within(ctx, func() error { return gen.Client{T: s.main}.Disable() })
}

// Close asks the host to exit and kills it when ctx ends first.
func (h *Host) Close(ctx context.Context) error {
	s := h.current.Load()
	if s == nil {
		return nil
	}
	h.running.Store(false)
	var err error
	if s.err() == nil {
		err = s.exit(ctx)
	}
	s.close()
	h.current.Store(nil)
	return errors.Join(err, h.shelve(s))
}

// exit asks the host to end and waits for it.
func (s *session) exit(ctx context.Context) error {
	s.stopping.Store(true)
	if s.child == nil {
		return nil
	}
	s.letters.finish()
	select {
	case <-s.child.Done():
		return nil
	case <-ctx.Done():
		return fmt.Errorf("plugin host did not exit: %w", context.Cause(ctx))
	}
}

// shelve keeps the memory of an ended session mapped until the next one ends, because somebody may still be about to read it.
func (h *Host) shelve(s *session) error {
	h.reportChanges(nil)
	old := h.shelved
	h.shelved = s.mem
	if old == nil || old == s.mem {
		return nil
	}
	return old.Close()
}
