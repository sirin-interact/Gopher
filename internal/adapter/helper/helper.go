// Package helper has Mojang's own code make terrain and upgrade old worlds, in a JVM that runs only while it is needed.
package helper

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

var (
	// ErrEULA means that the operator has not accepted the Minecraft EULA.
	ErrEULA = errors.New("the Minecraft EULA is not accepted")
	// ErrClosed means that the helper was closed.
	ErrClosed = errors.New("the helper is closed")
	// ErrNoWorld means that terrain was asked for before Open.
	ErrNoWorld = errors.New("no world is open")
)

const (
	defaultHeap    = 768 << 20
	defaultIdle    = 5 * time.Minute
	defaultSilence = 10 * time.Minute
	farewell       = 25 * time.Second // for writing the chunks that are only begun

	uselessRuns = 2 // in a row, without a single answer, after which starting has to pause
	pause       = 30 * time.Second
	mostRefused = 1 << 16
	mostCalls   = 256 // at once
)

// Runtime is what the helper runs on.
type Runtime struct {
	Java      string   // executable of version 25 or newer
	Major     int      // its version
	ClassPath []string // of the official server, with official names
}

// Options configures a Helper. Runtime, Data and Dir are required.
type Options struct {
	EULAAccepted bool // by the operator; nothing is run otherwise
	Runtime      func(context.Context) (Runtime, error)
	Data         *registry.Data
	Dir          string // for our own files, .gopher/helper in the server folder
	Threads      int    // that make terrain; default: half of the processors, from two to eight
	Heap         int64  // of the JVM in bytes, default 768 MiB, which is enough for eight threads
	Output       io.Writer
	Log          *slog.Logger
	Running      func(bool) // is told when a JVM starts and when it has ended, may be nil

	Idle    time.Duration // after which the JVM is stopped, default five minutes
	Silence time.Duration // without any answer, after which it is given up, default ten minutes
}

// World tells where a world is and how its terrain is made.
type World struct {
	Dir      string               // folder of the level
	Folder   func(key.Key) string // of a dimension, in which its region folder is
	Settings *nbt.Compound        // saved data minecraft:world_gen_settings
	Level    *nbt.Compound        // level.dat

	// Name is empty for the level itself. Any other world has one dimension, which the server calls so, and Kind is its name in Settings.
	Name, Kind key.Key
}

// Helper implements port.Generator, port.Upgrader and anvil.EntityUpgrader. All methods may be called from any goroutine except the tick goroutine.
type Helper struct {
	o        Options
	farewell time.Duration
	room     chan struct{} // holds a value for each call, and as many as fit for one that may have crashed the JVM before
	filling  chan struct{} // holds a value while somebody fills room

	mu      sync.Mutex
	places  map[key.Key]*opened // the worlds by the names of their dimensions
	edition int                 // grows with every change of places
	session *session
	leaving *session // the last one that was stopped, which may still write
	useless int      // runs in a row
	warned  bool     // that a run ended, since the last useful one
	calls   int
	idle    *time.Timer
	closed  bool
	refused map[[sha256.Size]byte]error // requests that crashed the JVM twice
}

var (
	_ port.Generator = (*Helper)(nil)
	_ port.Upgrader  = (*Helper)(nil)
)

// New starts nothing yet.
func New(o Options) *Helper {
	o.Threads = cmp.Or(o.Threads, min(max(runtime.GOMAXPROCS(0)/2, 2), 8))
	o.Heap = cmp.Or(o.Heap, defaultHeap)
	o.Idle = cmp.Or(o.Idle, defaultIdle)
	o.Silence = cmp.Or(o.Silence, defaultSilence)
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Running == nil {
		o.Running = func(bool) {}
	}
	return &Helper{
		o: o, places: map[key.Key]*opened{}, farewell: farewell, room: make(chan struct{}, mostCalls), filling: make(chan struct{}, 1), refused: map[[sha256.Size]byte]error{},
	}
}

// Open lets Generate and Chunk work for a world.
func (h *Helper) Open(w World) error {
	made, err := h.describe(w)
	if err != nil {
		return fmt.Errorf("open world %s for the helper: %w", w.Dir, err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return ErrClosed
	}
	for name := range made.names {
		if h.places[name] != nil {
			return fmt.Errorf("the helper has the world %s already", name)
		}
	}
	for name := range made.names {
		h.places[name] = made
	}
	h.edition++
	return nil
}

// Drop ends the work for a dimension and waits until everything that belongs to it is written.
func (h *Helper) Drop(ctx context.Context, name key.Key) error {
	h.mu.Lock()
	s, leaving := h.session, h.leaving
	if h.places[name] == nil {
		h.mu.Unlock()
		return nil
	}
	delete(h.places, name)
	h.edition++
	clear(h.refused) // the next world of this name may be another one
	h.mu.Unlock()
	if s == nil {
		if s = leaving; s == nil {
			return nil
		}
		select {
		case <-s.ended:
			return nil
		case <-ctx.Done():
			return context.Cause(ctx)
		}
	}
	select {
	case <-s.ready:
	default:
		return nil // it will never hear of this world
	}
	if _, err := s.call(ctx, closeWorld, appendText(nil, string(name))); err != nil && !errors.Is(err, errLost) {
		return fmt.Errorf("close the world %s in the helper: %w", name, err)
	}
	return nil
}

// Parallel is how many chunks Generate makes at once without a loss of speed.
func (h *Helper) Parallel() int { return 4 * h.o.Threads }

// Generate finishes a chunk that is new or only begun. It reads the chunks around it from the disk but never changes them.
func (h *Helper) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if !h.has(d.Key) {
		return nil, nil, ErrNoWorld
	}
	request := appendText(nil, string(d.Key))
	request = binary.BigEndian.AppendUint32(request, uint32(p.X))
	request = binary.BigEndian.AppendUint32(request, uint32(p.Z))
	var c *world.Column
	var entities []*nbt.Compound
	err := h.ask(ctx, makeChunk, request, func(ctx context.Context, s *session, answer []byte) error {
		names, err := s.numbers(ctx, h.o.Data, d.Key)
		if err != nil {
			return err
		}
		c, entities, err = names.column(answer, d, p)
		return err
	})
	if err != nil {
		return nil, nil, fmt.Errorf("terrain of Minecraft: %w", err)
	}
	return c, entities, nil
}

func (h *Helper) has(name key.Key) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.places[name] != nil
}

// Origin returns the chunk around which the game looks for the spawn of a new world.
func (h *Helper) Origin(ctx context.Context, d *world.Dimension) (p geom.ChunkPos, err error) {
	if !h.has(d.Key) {
		return p, ErrNoWorld
	}
	err = h.ask(ctx, findOrigin, appendText(nil, string(d.Key)), func(_ context.Context, _ *session, answer []byte) error {
		r := reader{b: answer}
		p = geom.ChunkPos{X: int32(r.u32()), Z: int32(r.u32())}
		if r.failed {
			return errShort
		}
		return nil
	})
	if err != nil {
		return p, fmt.Errorf("spawn of Minecraft: %w", err)
	}
	return p, nil
}

// Chunk upgrades a chunk of an older version. A chunk that was finished comes back finished. When its version lacks steps of the generator,
// this needs an open world and takes the chunk from its files.
func (h *Helper) Chunk(ctx context.Context, dim key.Key, from int32, data []byte) ([]byte, error) {
	request := binary.BigEndian.AppendUint32(appendText(nil, string(dim)), uint32(from))
	return h.upgrade(ctx, upgradeChunk, append(request, data...))
}

// Player upgrades the file of a player.
func (h *Helper) Player(ctx context.Context, from int32, data []byte) ([]byte, error) {
	return h.upgrade(ctx, upgradePlayer, append(binary.BigEndian.AppendUint32(nil, uint32(from)), data...))
}

// Entities upgrades the entities of a chunk.
func (h *Helper) Entities(ctx context.Context, from int32, data []byte) ([]byte, error) {
	return h.upgrade(ctx, upgradeEntities, append(binary.BigEndian.AppendUint32(nil, uint32(from)), data...))
}

// Folder upgrades a level folder that nobody has open: where its files are, level.dat and the saved data, but no chunks and no players.
// Saved data that cannot be read stays as it is, with a warning in the log.
func (h *Helper) Folder(ctx context.Context, dir string) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	broken, err := h.upgrade(ctx, upgradeFolder, []byte(dir))
	for line := range strings.Lines(string(broken)) {
		h.o.Log.Warn("Cannot upgrade saved data", "file", strings.TrimSpace(line))
	}
	return err
}

func (h *Helper) upgrade(ctx context.Context, kind byte, request []byte) (data []byte, err error) {
	err = h.ask(ctx, kind, request, func(_ context.Context, _ *session, answer []byte) error {
		data = answer
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("upgrade by Minecraft: %w", err)
	}
	return data, nil
}

// ask sends a request once more when the JVM ended meanwhile. The second time it runs alone, so that nobody else is blamed.
func (h *Helper) ask(ctx context.Context, kind byte, request []byte, use func(context.Context, *session, []byte) error) error {
	if err := h.refusal(kind, request); err != nil {
		return err
	}
	err := h.try(ctx, 1, kind, request, use)
	if !errors.Is(err, errLost) || ctx.Err() != nil {
		return err
	}
	if err = h.try(ctx, mostCalls, kind, request, use); errors.Is(err, errLost) && ctx.Err() == nil {
		h.mu.Lock()
		defer h.mu.Unlock()
		if len(h.refused) < mostRefused {
			h.refused[nameOf(kind, request)] = err
		}
	}
	return err
}

func nameOf(kind byte, request []byte) [sha256.Size]byte {
	return sha256.Sum256(append([]byte{kind}, request...))
}

// refusal returns what happened to a request that crashed the JVM twice.
func (h *Helper) refusal(kind byte, request []byte) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.refused) == 0 {
		return nil
	}
	return h.refused[nameOf(kind, request)]
}

// occupy takes the places of so many calls and returns what gives them back.
func (h *Helper) occupy(ctx context.Context, places int) (leave func(), err error) {
	taken := 0
	leave = func() {
		for range taken {
			<-h.room
		}
	}
	if places > 1 {
		select {
		case h.filling <- struct{}{}:
			defer func() { <-h.filling }()
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
	}
	for ; taken < places; taken++ {
		select {
		case h.room <- struct{}{}:
		case <-ctx.Done():
			leave()
			return nil, context.Cause(ctx)
		}
	}
	return leave, nil
}

func (h *Helper) try(ctx context.Context, places int, kind byte, request []byte, use func(context.Context, *session, []byte) error) error {
	leave, err := h.occupy(ctx, places)
	if err != nil {
		return err
	}
	defer leave()
	s, err := h.enter()
	if err != nil {
		return err
	}
	defer h.leave()
	answer, err := s.call(ctx, kind, request)
	if err == nil {
		err = use(ctx, s, answer)
	}
	if errors.Is(err, errLost) && h.isClosed() {
		return ErrClosed
	}
	return err
}

func (h *Helper) isClosed() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.closed
}

// enter returns a running JVM and keeps it from being stopped until leave.
func (h *Helper) enter() (*session, error) {
	if !h.o.EULAAccepted {
		return nil, port.Unavailable{Reason: ErrEULA}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, ErrClosed
	}
	if h.session != nil && h.session.over() {
		if err := h.bury(h.session); err != nil {
			return nil, err
		}
	}
	if h.session == nil {
		h.session = h.start()
	}
	if h.idle != nil {
		h.idle.Stop()
		h.idle = nil
	}
	h.calls++
	return h.session, nil
}

// bury forgets a run that has ended. When runs keep ending without an answer, the last one stays for a while and says why.
func (h *Helper) bury(s *session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.useful:
		h.useless = 0
	case h.useless+1 < uselessRuns:
		h.useless++
	case time.Since(s.end) < pause:
		return port.Unavailable{Reason: fmt.Errorf("%v", s.err)} // which nobody takes for the end of his own run
	}
	h.session = nil
	return nil
}

// report says once that runs end by themselves, until one of them has been useful again.
func (h *Helper) report(s *session) {
	<-s.ended
	h.o.Running(false)
	s.mu.Lock()
	useful, dismissed, err := s.useful, s.dismissed, s.err
	s.mu.Unlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	if dismissed || h.closed || h.warned && !useful {
		return
	}
	h.warned = true
	h.o.Log.Warn("Minecraft's code ended unexpectedly. It is started again when it is needed", "error", err)
}

func (h *Helper) leave() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls--
	if h.calls == 0 && !h.closed {
		h.idle = time.AfterFunc(h.o.Idle, h.rest)
	}
}

func (h *Helper) rest() {
	h.mu.Lock()
	s := h.session
	if h.calls > 0 || h.closed || s == nil {
		h.mu.Unlock()
		return
	}
	h.session, h.leaving = nil, s
	h.mu.Unlock()
	s.stop()
}

// Close ends the JVM after it has written the chunks that are only begun. Calls under way fail.
func (h *Helper) Close() error {
	h.mu.Lock()
	h.closed = true
	if h.session != nil {
		h.session, h.leaving = nil, h.session
	}
	last := h.leaving
	if h.idle != nil {
		h.idle.Stop()
	}
	h.mu.Unlock()
	if last != nil {
		last.abort(ErrClosed)
		last.stop()
	}
	return nil
}
