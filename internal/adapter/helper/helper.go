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
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/proc"
)

var (
	// ErrEULA means that the operator has not accepted the Minecraft EULA.
	ErrEULA = errors.New("the Minecraft EULA is not accepted")
	// ErrClosed means that the helper was closed.
	ErrClosed = fmt.Errorf("the helper is closed: %w", port.ErrStops)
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
	grudge      = 10 * time.Minute // against a request that crashed the JVM twice
	mostCalls   = 256              // at once
	afterLack   = 4                // the same after the JVM ran out of memory
	mostLacks   = 3                // in a row, each of which leaves the next JVM a quarter less for land at once
	calm        = time.Hour        // of a run, after which its lack of memory is no longer one in a row

	overworld = key.Key("minecraft:overworld")
	landFile  = "land" // is there when this run of the server has made some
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
	Dir          string       // for our own files, .gopher/helper in the server folder
	Threads      int          // that make terrain; default: half of the processors, from two to eight
	Heap         func() int64 // of the JVM in bytes, asked at every start; default 768 MiB, which is enough for eight threads
	Small        bool         // save memory at the cost of speed
	Plain        bool         // without the datapacks of the worlds
	Output       io.Writer
	Log          *slog.Logger
	Running      func(bool) // is told when a JVM starts and when it has ended, may be nil
	Cache        string     // folder for what makes later starts faster, which servers may share; empty for none
	Preparing    func(bool) // is told the same about the JVMs that make it, may be nil
	// Encode returns a chunk in the form of the files, for Grow.
	Encode func(*world.Column) ([]byte, error)

	Idle    time.Duration // after which the JVM is stopped, default five minutes
	Silence time.Duration // without any answer, after which it is given up, default ten minutes
}

// World tells where a world is and how its terrain is made.
type World struct {
	Dir      string               // folder of the level
	Folder   func(key.Key) string // of a dimension, in which its region folder is
	Settings *nbt.Compound        // saved data minecraft:world_gen_settings
	Level    *nbt.Compound        // level.dat
	Seeds    func(key.Key) Seeds  // of a dimension, may be nil
	Shallow  func(key.Key) bool   // whether chunks from before 1.18 stay as high as they were, may be nil
	Changed  func(key.Key) bool   // whether somebody changes what Generate has made for a dimension, may be nil

	Without port.Parts // what its new land does not get

	// Name is empty for the level itself. Any other world has one dimension, which the server calls so, and Kind is its name in Settings.
	Name, Kind key.Key
}

// Seeds are those of the owner's choice. Everything else takes the seed of the world.
type Seeds struct {
	Structures map[string]int64 // by the names of structure sets
	Features   map[string]int64
}

// Helper implements port.Generator, port.Upgrader and anvil.EntityUpgrader. All methods may be called from any goroutine except the tick goroutine.
type Helper struct {
	o        Options
	packs    string // a folder with datapacks instead of the one of the level
	farewell time.Duration
	grudge   time.Duration
	room     chan struct{} // holds a value for each call, and as many as fit for one that may have crashed the JVM before
	filling  chan struct{} // holds a value while somebody fills room
	names    *names
	twins    twins
	trims    sync.Mutex // held while a world is opened again with other parts
	shapes   shapes
	fixed    *archive                  // to be used in any case
	flags    func(dir string) []string // more of them for the JVM, which runs in dir

	mu      sync.Mutex
	places  map[key.Key]*opened      // the worlds by the names of their dimensions
	edition int                      // grows with every change of places
	last    chan struct{}            // closed when the world that was opened last is ready
	ending  map[string]chan struct{} // folders with begun chunks of dropped worlds that a JVM may still write to
	session *session
	leaving *session // the last one that was stopped, which may still write
	useless int      // runs in a row
	lacks   int      // runs in a row that ended for lack of memory
	warned  bool     // that a run ended, since the last useful one
	calls   int
	idle    *time.Timer
	closed  bool
	refused map[[sha256.Size]byte]refusal // requests that crashed the JVM twice

	rehearsal *rehearsal
	prepared  bool // or there is no use in trying
	spurned   bool // the archive does not work
	asked     bool // somebody else has ended a JVM
	first     *time.Timer

	hungry  bool // the last run of the server has made land
	expects sync.Once
	made    sync.Once
}

type refusal struct {
	err   error
	until time.Time // because the system may have ended the JVM both times, such as when memory is short
}

var (
	_ port.Generator = (*Helper)(nil)
	_ port.Upgrader  = (*Helper)(nil)
)

// New starts nothing yet.
func New(o Options) *Helper {
	o.Threads = cmp.Or(o.Threads, min(max(runtime.GOMAXPROCS(0)/2, 2), 8))
	if o.Heap == nil {
		o.Heap = func() int64 { return defaultHeap }
	}
	o.Idle = cmp.Or(o.Idle, defaultIdle)
	o.Silence = cmp.Or(o.Silence, defaultSilence)
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Cache != "" {
		if cache, err := filepath.Abs(o.Cache); err == nil {
			o.Cache = cache
		}
	}
	if o.Running == nil {
		o.Running = func(bool) {}
	}
	if o.Preparing == nil {
		o.Preparing = func(bool) {}
	}
	return &Helper{
		names: newNames(o.Dir, o.Data), o: o, places: map[key.Key]*opened{}, ending: map[string]chan struct{}{}, farewell: farewell, room: make(chan struct{}, mostCalls),
		filling: make(chan struct{}, 1), refused: map[[sha256.Size]byte]refusal{}, grudge: grudge,
	}
}

// Renew takes over other data of the same version, and the folder with the datapacks that it came from, "" for the one of
// the level. It must come before the first Open.
func (h *Helper) Renew(d *registry.Data, packs string) { h.o.Data, h.packs = d, packs }

// Open lets Generate and Chunk work for a world. Only for the level it waits until everything is ready. For all others the calls that need
// the world do so, because whoever makes a world may hold up the whole server.
func (h *Helper) Open(w World) error { return h.open(w, nil) }

// open may put a world in the place of another one.
func (h *Helper) open(w World, instead *opened) error {
	made, err := h.describe(w)
	if err != nil {
		return fmt.Errorf("open world %s for the helper: %w", w.Dir, err)
	}
	before, err := h.register(made, instead)
	if err != nil {
		return err
	}
	if w.Name != "" {
		go func() {
			if h.makeReady(made, before); made.err != nil {
				h.o.Log.Warn("Minecraft's own code cannot make land for a world", "world", w.Name, "error", made.err)
			}
		}()
		return nil
	}
	if h.makeReady(made, before); made.err != nil {
		h.mu.Lock()
		defer h.mu.Unlock()
		for name := range made.names {
			delete(h.places, name)
		}
		return fmt.Errorf("open world %s for the helper: %w", w.Dir, made.err)
	}
	old, _ := filepath.Glob(filepath.Join(h.o.Dir, jarPattern))
	hungry := os.Remove(filepath.Join(h.o.Dir, landFile)) == nil
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hungry = hungry
	if h.o.Cache != "" && len(old) > 0 && !h.closed { // the JVM was needed before
		h.first = time.AfterFunc(afterStart, h.prepare)
	}
	return nil
}

// Expect starts the JVM ahead of its first work, if the last run of the server has made land and there is enough memory. Whoever knows that
// players come calls it, and does not wait.
func (h *Helper) Expect() {
	h.mu.Lock()
	hungry := h.hungry && !h.o.Small
	h.mu.Unlock()
	if !hungry {
		return
	}
	h.expects.Do(func() {
		go func() {
			if h.await(context.Background(), overworld) == nil {
				_ = h.ask(context.Background(), listRegistries, appendText(nil, string(overworld)), func(context.Context, *session, []byte) error { return nil })
			}
		}()
	})
}

// register returns what is closed when the world before this one is ready, nil for the first one.
func (h *Helper) register(made, instead *opened) (before <-chan struct{}, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, ErrClosed
	}
	for name := range made.names {
		if now := h.places[name]; now == nil && instead != nil { // somebody has closed it meanwhile
			return nil, ErrNoWorld
		} else if now != instead {
			return nil, fmt.Errorf("the helper has the world %s already", name)
		}
	}
	for name := range made.names {
		h.drop(name)
		h.places[name] = made
	}
	before, h.last = h.last, made.ready
	return before, nil
}

// Drop ends the work for a dimension. What is only begun is written in the background.
func (h *Helper) Drop(name key.Key) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.drop(name)
}

func (h *Helper) drop(name key.Key) {
	w := h.places[name]
	if w == nil {
		return
	}
	delete(h.places, name)
	h.shapes.forget(w)
	h.edition++
	clear(h.refused) // the next world of this name may be another one
	s := h.session
	if s == nil {
		s = h.leaving
	}
	if s == nil {
		return
	}
	before, done := h.ending[w.begun], make(chan struct{})
	h.ending[w.begun] = done
	go func() {
		if before != nil {
			<-before
		}
		s.awaitClosed(name)
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.ending[w.begun] == done {
			delete(h.ending, w.begun)
		}
		close(done)
	}()
}

// ended waits until no JVM writes to a folder with begun chunks any more.
func (h *Helper) ended(begun string) {
	h.mu.Lock()
	done := h.ending[begun]
	h.mu.Unlock()
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(h.farewell):
		h.o.Log.Warn("The helper still writes to the begun chunks of a world that is closed", "folder", begun)
	}
}

// Parallel is how many chunks Generate makes at once without a loss of speed.
func (h *Helper) Parallel() int { return 4 * h.o.Threads }

// Generate finishes a chunk that is new or only begun. It reads the chunks around it from the disk but never changes them.
func (h *Helper) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	return h.generate(ctx, d.Key, d, p, nil)
}

// generate takes the shapes of chunks as Grow writes them, or nothing.
func (h *Helper) generate(ctx context.Context, place key.Key, d *world.Dimension, p geom.ChunkPos, shapes []byte) (*world.Column, []*nbt.Compound, error) {
	if err := h.await(ctx, place); err != nil {
		return nil, nil, err
	}
	var c *world.Column
	var entities []*nbt.Compound
	err := h.ask(ctx, makeChunk, append(chunkRequest(place, p), shapes...), func(ctx context.Context, s *session, answer []byte) error {
		names, err := s.numbers(ctx, h.o.Data, place)
		if err != nil {
			return err
		}
		c, entities, err = names.column(answer, d, p)
		return err
	})
	if err != nil {
		return nil, nil, fmt.Errorf("terrain of Minecraft: %w", err)
	}
	h.made.Do(h.noteLand)
	return c, entities, nil
}

func (h *Helper) noteLand() { _ = os.WriteFile(filepath.Join(h.o.Dir, landFile), nil, 0o644) } // without it, the next run waits for its first land

func chunkRequest(place key.Key, p geom.ChunkPos) []byte {
	request := binary.BigEndian.AppendUint32(appendText(nil, string(place)), uint32(p.X))
	return binary.BigEndian.AppendUint32(request, uint32(p.Z))
}

// Origin returns the chunk around which the game looks for the spawn of a new world.
func (h *Helper) Origin(ctx context.Context, d *world.Dimension) (p geom.ChunkPos, err error) {
	if err := h.await(ctx, d.Key); err != nil {
		return p, err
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

// Treasure finds the nearest structure for a map that leads there.
func (h *Helper) Treasure(ctx context.Context, d *world.Dimension, w port.Treasure) (found *port.Found, err error) {
	if err := h.await(ctx, d.Key); err != nil {
		return nil, err
	}
	request := appendText(nil, string(d.Key))
	for _, n := range [...]int32{w.From.X, w.From.Y, w.From.Z, w.Radius} {
		request = binary.BigEndian.AppendUint32(request, uint32(n))
	}
	fresh := byte(0)
	if w.Fresh {
		fresh = 1
	}
	request = appendText(append(request, fresh, w.Zoom), w.Destination)
	err = h.ask(ctx, findTreasure, request, func(_ context.Context, _ *session, answer []byte) error {
		if len(answer) == 0 {
			return nil
		}
		r := reader{b: answer}
		found = &port.Found{}
		for _, n := range [...]*int32{&found.At.X, &found.At.Z, &found.X, &found.Z} {
			*n = int32(r.u32())
		}
		found.Pixels = r.b
		if r.failed || len(r.b) != chart.Side*chart.Side {
			return errShort
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("structures of Minecraft: %w", err)
	}
	return found, nil
}

// Locate finds the nearest structure or biome. It returns nil when there is none near enough.
func (h *Helper) Locate(ctx context.Context, d *world.Dimension, s port.Search) (found *port.Spot, err error) {
	if err := h.await(ctx, d.Key); err != nil {
		return nil, err
	}
	request := appendText(nil, string(d.Key))
	for _, n := range [...]int32{s.From.X, s.From.Y, s.From.Z} {
		request = binary.BigEndian.AppendUint32(request, uint32(n))
	}
	biome := byte(0)
	if s.Biome {
		biome = 1
	}
	request = appendText(append(request, biome), s.Name)
	err = h.ask(ctx, findPlace, request, func(_ context.Context, _ *session, answer []byte) error {
		if len(answer) == 0 {
			return nil
		}
		r := reader{b: answer}
		found = &port.Spot{}
		for _, n := range [...]*int32{&found.At.X, &found.At.Y, &found.At.Z} {
			*n = int32(r.u32())
		}
		if found.Name = key.Key(r.b); r.failed {
			return errShort
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("land of Minecraft: %w", err)
	}
	return found, nil
}

// Paint tells what would be different if something were put into the world, whose chunks have to be on the disk.
func (h *Helper) Paint(ctx context.Context, d *world.Dimension, o port.Painting) (painted *port.Painted, err error) {
	if err := h.await(ctx, d.Key); err != nil {
		return nil, err
	}
	request := appendText(append(appendText(nil, string(d.Key)), byte(o.Kind)), string(o.Name))
	for _, n := range [...]int32{o.At.X, o.At.Y, o.At.Z} {
		request = binary.BigEndian.AppendUint32(request, uint32(n))
	}
	request = appendText(binary.BigEndian.AppendUint64(request, uint64(o.Seed)), string(o.Target))
	keeps := byte(0)
	if o.Keeps {
		keeps = 1
	}
	request = append(binary.BigEndian.AppendUint32(request, uint32(o.Depth)), keeps)
	if o.Written != nil {
		request = nbt.Encode(request, "", o.Written)
	}
	const (
		failed = iota
		done
		unloaded
		misread
	)
	err = h.ask(ctx, paint, request, func(_ context.Context, _ *session, answer []byte) error {
		if len(answer) == 0 {
			return errShort
		}
		switch answer[0] {
		case failed:
			return nil
		case unloaded:
			return port.ErrUnsaved
		case misread:
			return port.ErrWritten(answer[1:])
		}
		r := reader{b: answer[1:]}
		n := int(r.u32())
		if n < 0 || n*16 > len(r.b) {
			return errShort
		}
		painted = &port.Painted{Blocks: make([]port.PaintedBlock, n)}
		for i := range painted.Blocks {
			b := &painted.Blocks[i]
			b.At = geom.BlockPos{X: int32(r.u32()), Y: int32(r.u32()), Z: int32(r.u32())}
			if b.State = registry.State(r.u32()); int(b.State) >= len(h.o.Data.States) {
				return fmt.Errorf("there is no block state %d", b.State)
			}
		}
		_, rest, err := nbt.Decode(r.b)
		if err != nil {
			return err
		}
		for name, to := range map[string]*[]*nbt.Compound{"tiles": &painted.Tiles, "entities": &painted.Bodies} {
			list, _ := rest.List(name)
			for i := range list.Len() {
				if c, ok := nbt.Unwrap(list.Items[i]).(*nbt.Compound); ok {
					*to = append(*to, c)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("features of Minecraft: %w", err)
	}
	return painted, nil
}

// Chunk upgrades a chunk of an older version. A chunk that was finished comes back finished. When its version lacks steps of the generator,
// this needs an open world and takes the chunk from its files, unless the world wants to stay without them.
func (h *Helper) Chunk(ctx context.Context, dim key.Key, from int32, data []byte) ([]byte, error) {
	_ = h.await(ctx, dim) // most chunks can be upgraded without the world
	request := binary.BigEndian.AppendUint32(appendText(nil, string(dim)), uint32(from))
	if h.shallow(dim) {
		request = append(request, 1)
	} else {
		request = append(request, 0)
	}
	return h.upgrade(ctx, upgradeChunk, append(request, data...))
}

func (h *Helper) shallow(dim key.Key) bool {
	h.mu.Lock()
	w := h.places[dim]
	h.mu.Unlock()
	return w != nil && w.world.Shallow != nil && w.world.Shallow(dim)
}

// Player upgrades the file of a player.
func (h *Helper) Player(ctx context.Context, from int32, data []byte) ([]byte, error) {
	return h.upgrade(ctx, upgradePlayer, append(binary.BigEndian.AppendUint32(nil, uint32(from)), data...))
}

// Entities upgrades the entities of a chunk.
func (h *Helper) Entities(ctx context.Context, from int32, data []byte) ([]byte, error) {
	return h.upgrade(ctx, upgradeEntities, append(binary.BigEndian.AppendUint32(nil, uint32(from)), data...))
}

// Structure upgrades the file of a structure.
func (h *Helper) Structure(ctx context.Context, from int32, data []byte) ([]byte, error) {
	return h.upgrade(ctx, upgradeStructure, append(binary.BigEndian.AppendUint32(nil, uint32(from)), data...))
}

// Fix upgrades one thing that is not in a file of its own. The names of blocks, items and biomes are looked up only once.
func (h *Helper) Fix(ctx context.Context, kind port.OldKind, from int32, thing []byte) ([]byte, error) {
	named := kind <= port.OldBiome
	if named {
		if now, ok := h.names.find(kind, from, string(thing)); ok {
			return []byte(now), nil
		}
	}
	data, err := h.upgrade(ctx, upgradeThing, append(binary.BigEndian.AppendUint32([]byte{byte(kind)}, uint32(from)), thing...))
	if err == nil && named {
		if err := h.names.add(kind, from, string(thing), string(data)); err != nil {
			h.o.Log.Warn("Cannot keep the names of older versions", "error", err)
		}
	}
	return data, err
}

// Statistics upgrades the file with the statistics of a player, which is JSON.
func (h *Helper) Statistics(ctx context.Context, from int32, data []byte) ([]byte, error) {
	return h.upgrade(ctx, upgradeStatistics, append(binary.BigEndian.AppendUint32(nil, uint32(from)), data...))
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

// ask sends a request once more when the JVM ended meanwhile. The second time it runs alone, so that nobody else is blamed. When memory was
// short, all that were lost would wait for each other for minutes, so there is a try with fewer at once before that.
func (h *Helper) ask(ctx context.Context, kind byte, request []byte, use func(context.Context, *session, []byte) error) error {
	if err := h.refusal(kind, request); err != nil {
		return err
	}
	err := h.try(ctx, 1, kind, request, use)
	if errors.Is(err, errFull) && ctx.Err() == nil {
		err = h.try(ctx, mostCalls/afterLack, kind, request, use)
	}
	if !errors.Is(err, errLost) || ctx.Err() != nil {
		return err
	}
	if err = h.try(ctx, mostCalls, kind, request, use); errors.Is(err, errLost) && ctx.Err() == nil {
		h.mu.Lock()
		defer h.mu.Unlock()
		if len(h.refused) < mostRefused {
			h.refused[nameOf(kind, request)] = refusal{err, time.Now().Add(h.grudge)}
		}
	}
	return err
}

func nameOf(kind byte, request []byte) [sha256.Size]byte {
	return sha256.Sum256(append([]byte{kind}, request...))
}

// refusal returns what happened to a request that crashed the JVM twice, until it may try again.
func (h *Helper) refusal(kind byte, request []byte) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.refused) == 0 {
		return nil
	}
	name := nameOf(kind, request)
	no := h.refused[name]
	if no.err != nil && !time.Now().Before(no.until) {
		delete(h.refused, name)
		return nil
	}
	return no.err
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

// Usage is what the JVM takes, nothing while there is none.
func (h *Helper) Usage() proc.Usage {
	h.mu.Lock()
	s := h.session
	h.mu.Unlock()
	if s == nil {
		return proc.Usage{}
	}
	select {
	case <-s.ready:
	default:
		return proc.Usage{}
	}
	if s.child == nil {
		return proc.Usage{}
	}
	u, _ := s.child.Usage() // it may just have ended
	return u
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
	h.blame(s, s.err)
	h.asked = h.asked || s.child != nil && s.child.Exit().Asked()
	switch {
	case s.useful:
		h.useless = 0
	case h.useless+1 < uselessRuns:
		h.useless++
	case time.Since(s.end) < pause:
		return port.Unavailable{Reason: fmt.Errorf("%v", s.err)} // which nobody takes for the end of his own run
	}
	h.session = nil
	if errors.Is(s.err, errFull) {
		if s.end.Sub(s.since) > calm {
			h.lacks = 0
		}
		h.lacks = min(h.lacks+1, mostLacks)
	}
	return nil
}

// report says once that runs end by themselves, until one of them has been useful again.
func (h *Helper) report(s *session) {
	<-s.ended
	h.o.Running(false)
	h.hearRefusal(s)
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
	h.session, h.leaving, h.lacks = nil, s, 0
	h.mu.Unlock()
	s.stop()
	h.prepare()
}

// Writes reports whether Close waits for a JVM that writes land.
func (h *Helper) Writes() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.closed && h.leaving != nil && !h.leaving.over()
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
	if h.first != nil {
		h.first.Stop()
	}
	ready, work := h.last, h.rehearsal
	h.mu.Unlock()
	if work != nil {
		work.stop()
		<-work.done
	}
	if last != nil {
		last.abort(ErrClosed)
		last.stop()
	}
	if ready != nil {
		<-ready // nobody touches the folder from now on
	}
	return nil
}
