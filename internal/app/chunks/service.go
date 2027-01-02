// Package chunks keeps the chunks that tickets ask for loaded, lit and saved.
package chunks

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/light"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// Entities moves the entities of a chunk between the level and their saved form. Tick goroutine only, and it must not fire events.
type Entities interface {
	// AddLevel sets the entity store of a level that the engine has just got.
	AddLevel(*tick.Level)
	Load(l *tick.Level, p geom.ChunkPos, saved []*nbt.Compound)
	// Freeze returns everything that has to be saved with the chunk. The result is written in the background and must not change.
	Freeze(l *tick.Level, p geom.ChunkPos) []*nbt.Compound
	// Unload takes everything but the players out, and returns what Freeze would, as each entity was when it left.
	Unload(l *tick.Level, p geom.ChunkPos) []*nbt.Compound
	// Hold keeps all entities from going to another level, because the files of theirs have them already, or lets them go again.
	Hold(l *tick.Level, on bool)
	// Stale calls f for the chunks that have to be saved because an entity has gone from one to the other and the file of one of them says so
	// already, and forgets them.
	Stale(f func(level int16, p geom.ChunkPos))
}

// Listener passes events on to plugins. It is called on the tick goroutine and hears nothing of unfinished chunks.
type Listener interface {
	// WorldAdded comes before the first chunk of a world, WorldLoaded after its spawn chunks.
	WorldAdded(*tick.Level)
	WorldLoaded(*tick.Level)
	ChunkLoaded(l *tick.Level, p geom.ChunkPos, fresh bool)
	// ChunkUnloading is told whether there is something to save, and may return false to discard that.
	ChunkUnloading(l *tick.Level, p geom.ChunkPos, save bool) bool
}

type Options struct {
	Engine     *tick.Engine
	Pool       work.Pool
	Background work.Background
	Workers    int // of Background
	Clock      func() time.Duration
	Log        tick.Logger
	Data       *registry.Data
	Slots      world.Slots
	// Memory is what the slots in use take, and their limit. Counting what Slots has from the system would keep loading paused long
	// after chunks have gone. Nil for no limit.
	Memory func() (used, limit int64)
	// Narrow is told how far anybody may see from now on, or 0 when that is for everybody to choose again. Nil keeps the views as they are when memory is short.
	Narrow func(view int32)
	Store  port.ChunkStore
	Levels port.LevelStore
	// Generator returns what makes the new chunks of a dimension, or why it gets none.
	Generator func(*world.Dimension) (port.Generator, error)
	Entities  Entities
	// Settle does what a generator has left for the time when a finished chunk and all around it are in the world: fluids at these places
	// begin to flow, and blocks take the form that their neighbours give them. Tick goroutine only. Nil leaves everything as it was made.
	Settle   func(l *tick.Level, places []geom.BlockPos)
	Listener Listener // nil without plugins
	// Linger is how many ticks a chunk stays after its last ticket. Nil stands for ten seconds.
	Linger func(*world.Dimension) int
	// AutoSave is the number of ticks between two saves of a chunk, 0 for never.
	AutoSave func(*world.Dimension) int
	// Blame names who is at work on the tick goroutine. It may be nil.
	Blame func() string
}

// Service implements server.Worlds. Its methods belong to the tick goroutine unless they say otherwise.
type Service struct {
	opt    Options
	engine *tick.Engine
	post   func(func()) // of the engine
	log    tick.Logger
	states *world.States
	rules  *light.Rules
	lights []*light.Worker // by worker of the pool
	jobs   []lightJob
	levels []*level // by index, gone in place of those that are closed
	open   []*level
	gone   *level
	main   *level // the overworld
	info   *port.LevelInfo

	loads  *loader
	writes *writer
	inbox  inbox

	now       uint64        // ticks since the start
	quota     int           // chunks that may still join the world before the next light phase
	held      bool          // the inbox waits for the end of the tick
	joined    int           // chunks since the last light phase
	joinCost  time.Duration // of the light phase for each of them
	litFrom   time.Duration
	loading   int // chunks in state loading
	failed    fifo[deadline]
	unloads   fifo[spot] // asked for by plugins
	stale     fifo[spot] // to be saved before others
	aged      func(level int16, p geom.ChunkPos)
	leaving   *level     // whose entities leave with their chunk at the moment
	raw       fifo[spot] // chunks to settle
	stalled   bool       // nobody makes or upgrades chunks at the moment
	worked    uint64     // when the last answer came that proves the opposite
	refused   uint64     // and when the last one that says so
	arrival   *arrival   // of the spawn area, nil when it is there
	ready     bool       // the first world has its spawn
	pressed   bool       // memory is nearly full
	empty     bool       // there is none left at all
	viewers   []*Viewers // whose tickets get a place to stand on all the same
	sight     sight      // how far anybody may see since it was
	overdue   [2]bool    // the last one who waited for a chunk of the disk, or of another process, has given up
	warned    uint64
	stuck     []*write         // images of unloaded chunks that could not be written
	failing   map[fileKey]bool // region files whose last write failed
	probeAt   uint64
	reported  uint64 // tick of the last warning, 0 after it is over
	healed    uint64 // tick in which the last file could be written again
	manual    bool   // automatic saving is off
	flushes   []*flush
	orders    uint64 // for the store to put what it has kept aside into the files
	waits     []Wait
	scratch   []byte
	cancelAll context.CancelFunc
}

type spot struct {
	level *level
	pos   geom.ChunkPos
}

// deadline is a tick at which something happens to a chunk, unless its own deadline has moved since.
type deadline struct {
	spot
	at uint64
}

type level struct {
	*tick.Level
	world     *world.World
	generator port.Generator
	parallel  int   // chunks that a remote generator makes at once, 0 for one that needs workers
	refusal   error // why there is no generator
	chunks    map[geom.ChunkPos]*chunk
	loaded    []*chunk
	regions   map[tick.RegionKey]*region
	busy      []*region
	islands   light.Islands
	unsaved   []geom.ChunkPos // what the running round of saving has not looked at
	manual    bool            // it is not saved by itself
	owes      uint64          // tick in which its files are to get once more what was kept aside, 0 for never
	roundEnds uint64
	said      map[string]bool // why chunks could not be made or upgraded, so that nobody reads it twice

	forced       map[geom.ChunkPos]*Ticket // by commands and plugins, also after a restart
	passed       map[geom.ChunkPos]*passed // behind portals that something has gone through, also after a restart
	otherTickets []any                     // in the file, which this server does not know
	keepsTickets bool                      // there is a file, or has to be
	resting      bool                      // nothing in it runs
	leaving      fifo[deadline]            // chunks without tickets
	filling      int                       // chunks whose entities are coming in at the moment

	closed atomic.Bool // nothing is read or made for it any more
	ctx    context.Context
	cancel context.CancelFunc
}

// New registers the systems that advance the time, light the world and save it. Create it before the other systems of the game,
// because time has to move before anything is scheduled. Publishing ends the record of changes with ClearChanges.
func New(o Options) (*Service, error) {
	states, err := world.NewStates(o.Data)
	if err != nil {
		return nil, err
	}
	rules, err := light.NewRules(o.Data)
	if err != nil {
		return nil, err
	}
	if o.Listener == nil {
		o.Listener = silence{}
	}
	if o.Linger == nil {
		o.Linger = func(*world.Dimension) int { return unloadDelay }
	}
	if o.Memory == nil {
		o.Memory = func() (int64, int64) { return 0, 1 }
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{
		opt: o, engine: o.Engine, post: o.Engine.Post, log: o.Log, states: states, rules: rules,
		lights: make([]*light.Worker, o.Pool.Workers()), quota: mostJoins, joinCost: joinLight / mostJoins,
		failing: map[fileKey]bool{}, cancelAll: cancel, gone: &level{},
	}
	s.gone.closed.Store(true)
	s.aged = s.ages
	s.inbox.post = func() { s.post(s.receive) }
	s.loads = newLoader(ctx, o, rules, s.inbox.addLoad)
	s.writes = newWriter(o, s.inbox.addWrite)
	s.engine.AddSerial(system{"time", s.startTick})
	s.engine.AddLight(lighting{s})
	s.engine.AddEnd(system{"chunks", s.endTick})
	return s, nil
}

// Open adds the dimensions to the engine and returns when the chunks around the spawn are there.
func (s *Service) Open(ctx context.Context, info *port.LevelInfo) error {
	s.info = info
	if len(info.Dimensions) == 0 {
		return errors.New("the level has no dimensions")
	}
	for _, d := range info.Dimensions {
		if _, err := s.addLevel(d); err != nil {
			return err
		}
	}
	for _, lv := range s.open {
		if err := s.restoreForced(ctx, lv); err != nil {
			return fmt.Errorf("read the forced chunks of %s: %w", lv.Dim.Key, err)
		}
	}
	if err := s.loadSpawn(ctx); err != nil {
		return fmt.Errorf("load the spawn: %w", err)
	}
	for _, lv := range s.open {
		s.opt.Listener.WorldLoaded(lv.Level)
	}
	return nil
}

func (s *Service) addLevel(d *world.Dimension) (*level, error) {
	if err := d.Bind(s.opt.Slots, s.states); err != nil {
		return nil, err
	}
	lv := &level{
		world:   world.New(d),
		chunks:  map[geom.ChunkPos]*chunk{},
		regions: map[tick.RegionKey]*region{},
		said:    map[string]bool{},
		manual:  s.manual,
	}
	lv.ctx, lv.cancel = context.WithCancel(context.Background())
	lv.world.Time = s.info.GameTime
	lv.Level = &tick.Level{Dim: d, Blocks: lv.world}
	if lv.generator, lv.refusal = s.opt.Generator(d); lv.refusal != nil {
		s.log.Warnf("%s gets no new chunks: %v", d.Key, lv.refusal)
	} else if r, ok := lv.generator.(Remote); ok {
		lv.parallel = max(r.Parallel(), 1)
	}
	s.engine.AddLevel(lv.Level)
	if int(lv.Index) != len(s.levels) {
		return nil, fmt.Errorf("the engine has levels that the chunk service does not know, so %s has the wrong number", d.Key)
	}
	s.opt.Entities.AddLevel(lv.Level)
	s.levels, s.open = append(s.levels, lv), append(s.open, lv)
	s.opt.Store.Hold(d, lv.manual)
	s.giveBack(lv) // what a server has left that was killed
	if s.main == nil || d.Key == key.MC("overworld") {
		s.main = lv
	}
	s.opt.Listener.WorldAdded(lv.Level)
	return lv, nil
}

// restoreForced holds the chunks that a player or plugin asked vanilla to keep loaded, and for a while those behind portals.
func (s *Service) restoreForced(ctx context.Context, lv *level) error {
	var saved *nbt.Compound
	if err := s.offTick(ctx, func() (err error) {
		saved, err = s.opt.Levels.Saved(lv.Dim, key.MC("chunk_tickets"))
		return err
	}); err != nil {
		return err
	}
	list, _ := saved.List("tickets")
	if list == nil {
		return nil
	}
	lv.keepsTickets = true
	for _, item := range list.Items {
		ticket, ok := item.(*nbt.Compound)
		if !ok {
			continue
		}
		kind, _ := ticket.String("type")
		at, _ := ticket.Get("chunk_pos")
		pos, ok := at.([]int32)
		switch ok = ok && len(pos) == 2; {
		case ok && kind == forcedTicket:
			s.Force(lv.Level, geom.ChunkPos{X: pos[0], Z: pos[1]}, true)
		case ok && kind == portalTicket:
			left, _ := ticket.Int64("ticks_left")
			s.holdPassed(lv, geom.ChunkPos{X: pos[0], Z: pos[1]}, left)
		default:
			lv.otherTickets = append(lv.otherTickets, ticket)
		}
	}
	return nil
}

// Force keeps a chunk running whoever is near, or lets it go. It reports false when that was so already.
func (s *Service) Force(l *tick.Level, at geom.ChunkPos, on bool) bool {
	lv := s.of(l)
	t := lv.forced[at]
	if (t != nil) == on {
		return false
	}
	if on {
		if lv.forced == nil {
			lv.forced = map[geom.ChunkPos]*Ticket{}
		}
		lv.forced[at], lv.keepsTickets = s.Ticket(l, at, 1, 0), true
		return true
	}
	delete(lv.forced, at)
	t.Release()
	return true
}

const (
	forcedTicket = "minecraft:forced"
	portalTicket = "minecraft:portal"
	passedFor    = 300 // ticks
)

// passed keeps the land behind a portal running.
type passed struct {
	ticket *Ticket
	left   int64 // ticks
}

// Passed keeps the chunks around a place running for a while, because something has come there through a portal.
func (s *Service) Passed(l *tick.Level, at geom.ChunkPos) { s.holdPassed(s.of(l), at, passedFor) }

func (s *Service) holdPassed(lv *level, at geom.ChunkPos, left int64) {
	if x := lv.passed[at]; x != nil {
		x.left = max(x.left, left)
		return
	}
	if lv.passed == nil {
		lv.passed = map[geom.ChunkPos]*passed{}
	}
	lv.passed[at], lv.keepsTickets = &passed{s.Ticket(lv.Level, at, 2, 1), left}, true
}

// agePassed lets go of the land behind portals. The time of a chunk begins when it is there.
func (s *Service) agePassed() {
	for _, lv := range s.open {
		for at, x := range lv.passed {
			if c := lv.chunks[at]; c.state == vacant || c.state == loading {
				continue
			}
			if x.left--; x.left <= 0 {
				delete(lv.passed, at)
				x.ticket.Release()
			}
		}
	}
}

// Forced lists the chunks that Force keeps.
// IsForced reports whether Force keeps the chunk loaded.
func (s *Service) IsForced(l *tick.Level, at geom.ChunkPos) bool { return s.of(l).forced[at] != nil }

func (s *Service) Forced(l *tick.Level) []geom.ChunkPos {
	return slices.Collect(maps.Keys(s.of(l).forced))
}

// SaveForced returns the forced chunks as the game keeps them in a file, with the tickets that it keeps for other reasons, or nil as long as
// there were none.
func (s *Service) SaveForced(l *tick.Level) *nbt.Compound {
	// The levels at which everything in a chunk moves, and in those beside it too.
	const level, wider = 31, 30
	lv := s.of(l)
	if !lv.keepsTickets {
		return nil
	}
	list := &nbt.List{}
	byPlace := func(a, b geom.ChunkPos) int { return cmp.Or(cmp.Compare(a.X, b.X), cmp.Compare(a.Z, b.Z)) }
	for _, at := range slices.SortedFunc(maps.Keys(lv.forced), byPlace) {
		list.Append(nbt.NewCompound().Put("type", forcedTicket).Put("level", int32(level)).Put("chunk_pos", []int32{at.X, at.Z}))
	}
	for _, at := range slices.SortedFunc(maps.Keys(lv.passed), byPlace) {
		list.Append(nbt.NewCompound().Put("type", portalTicket).Put("level", int32(wider)).Put("ticks_left", lv.passed[at].left).Put("chunk_pos", []int32{at.X, at.Z}))
	}
	for _, t := range lv.otherTickets {
		list.Append(t)
	}
	return nbt.NewCompound().Put("tickets", list)
}

// Announce tells a new plugin host about the open worlds.
func (s *Service) Announce() {
	for _, lv := range s.open {
		s.opt.Listener.WorldAdded(lv.Level)
	}
	for _, lv := range s.open {
		s.opt.Listener.WorldLoaded(lv.Level)
	}
}

// Close waits for what is under way and closes the store. Save first.
func (s *Service) Close() error {
	s.cancelAll()
	ctx := context.Background()
	_ = s.engine.Wait(ctx, s.loads.stop())
	_ = s.engine.Wait(ctx, s.writes.below(0))
	return s.offTick(ctx, func() error {
		var errs []error
		for _, lv := range s.open {
			errs = append(errs, s.opt.Store.Sync(ctx, lv.Dim))
		}
		return errors.Join(append(errs, s.opt.Store.Close())...)
	})
}

// offTick runs f in the background while plugin threads are still served.
func (s *Service) offTick(ctx context.Context, f func() error) error {
	done, result := make(chan struct{}), error(errAborted)
	s.opt.Background.Go(context.Background(), urgent, func(context.Context, func()) {
		defer close(done)
		result = f()
	})
	if err := s.engine.Wait(ctx, done); err != nil {
		return err
	}
	return result
}

// World returns the blocks of a level together with its queues of scheduled ticks.
func (s *Service) World(l *tick.Level) *world.World { return s.of(l).world }

func (s *Service) of(l *tick.Level) *level { return s.levels[l.Index] }

type silence struct{}

func (silence) WorldAdded(*tick.Level)                                               {}
func (silence) WorldLoaded(*tick.Level)                                              {}
func (silence) ChunkLoaded(*tick.Level, geom.ChunkPos, bool)                         {}
func (silence) ChunkUnloading(_ *tick.Level, _ geom.ChunkPos, save bool) (keep bool) { return save }
