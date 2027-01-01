// Package fake holds in-memory ports for tests.
package fake

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

var ErrClosed = errors.New("fake: closed")

// Plugins is an event bus with Go handlers and no JVM.
type Plugins struct {
	mu       sync.RWMutex
	handlers map[event.Kind][]func(event.Event)

	Beats    atomic.Uint64
	Prewakes atomic.Uint64
	State    atomic.Pointer[port.HostHealth]
}

var _ port.Plugins = (*Plugins)(nil)

func (p *Plugins) On(k event.Kind, f func(event.Event)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.handlers == nil {
		p.handlers = map[event.Kind][]func(event.Event){}
	}
	p.handlers[k] = append(p.handlers[k], f)
}

func (p *Plugins) listeners(k event.Kind) []func(event.Event) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return slices.Clone(p.handlers[k])
}

func (p *Plugins) Wants(k event.Kind) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.handlers[k]) > 0
}

func (p *Plugins) Fire(e event.Event) {
	for _, f := range p.listeners(e.Kind()) {
		f(e)
	}
}

func (p *Plugins) FireAsync(ctx context.Context, e event.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.Fire(e)
	return nil
}

func (p *Plugins) Prewake()                              { p.Prewakes.Add(1) }
func (p *Plugins) Heartbeat(uint64)                      { p.Beats.Add(1) }
func (p *Plugins) Load(context.Context, port.Boot) error { return nil }
func (p *Plugins) Enable(context.Context, bool) error    { return nil }
func (p *Plugins) Disable(context.Context) error         { return nil }

func (p *Plugins) Health() port.HostHealth {
	if h := p.State.Load(); h != nil {
		return *h
	}
	return port.HostHealth{}
}

// Link records what was queued on it.
type Link struct {
	Num  uint32
	Addr netip.AddrPort

	Injected atomic.Int32 // frames that did not wait for their turn

	mu     sync.Mutex
	frames [][]byte
	reason *text.Text
}

var _ port.Link = (*Link)(nil)

func (l *Link) ID() uint32                                { return l.Num }
func (l *Link) Remote() netip.AddrPort                    { return l.Addr }
func (l *Link) Queue(f *buf.Frame)                        { l.QueueOwn(f.B) }
func (l *Link) QueueChat(f *buf.Frame, _ *signed.Message) { l.QueueOwn(f.B) }
func (l *Link) Inject(b []byte)                           { l.Injected.Add(1); l.QueueOwn(b) }
func (l *Link) Pending() int                              { return 0 }

func (l *Link) QueueOwn(b []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.reason == nil {
		l.frames = append(l.frames, bytes.Clone(b))
	}
}

func (l *Link) Close(reason text.Text) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.reason == nil {
		l.reason = &reason
	}
}

// Closed returns the reason passed to Close.
func (l *Link) Closed() (text.Text, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.reason == nil {
		return text.Text{}, false
	}
	return *l.reason, true
}

// Take returns the recorded frames and forgets them.
func (l *Link) Take() [][]byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.frames
	l.frames = nil
	return f
}

type chunkKey struct {
	dim key.Key
	pos geom.ChunkPos
}

type savedChunk struct {
	col  *world.Column
	ents []*nbt.Compound
}

// Chunks keeps columns by reference. Freeze and Save only count.
type Chunks struct {
	mu     sync.Mutex
	chunks map[chunkKey]savedChunk

	Saves atomic.Uint64
	Err   error
}

var _ port.ChunkStore = (*Chunks)(nil)

func (c *Chunks) Put(d *world.Dimension, col *world.Column, ents ...*nbt.Compound) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.chunks == nil {
		c.chunks = map[chunkKey]savedChunk{}
	}
	c.chunks[chunkKey{d.Key, col.Pos}] = savedChunk{col, ents}
}

func (c *Chunks) Load(_ context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.chunks[chunkKey{d.Key, p}]
	return s.col, s.ents, c.Err
}

func (c *Chunks) Freeze(col *world.Column, _ []*nbt.Compound) *world.Image {
	return &world.Image{Pos: col.Pos, Dim: col.Dim, Rev: col.Rev}
}

func (c *Chunks) Save(_ context.Context, images []*world.Image) error {
	c.Saves.Add(uint64(len(images)))
	return c.Err
}

func (c *Chunks) Sync(context.Context, *world.Dimension) error         { return c.Err }
func (c *Chunks) Hold(*world.Dimension, bool)                          {}
func (c *Chunks) Return(context.Context, *world.Dimension, bool) error { return c.Err }
func (c *Chunks) Abandon(*world.Dimension)                             {}
func (c *Chunks) Close() error                                         { return nil }

// GeneratorFunc adapts a function to port.Generator.
type GeneratorFunc func(context.Context, *world.Dimension, geom.ChunkPos) (*world.Column, []*nbt.Compound, error)

func (f GeneratorFunc) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	return f(ctx, d, p)
}

// Players keeps player data in memory.
type Players struct {
	mu   sync.Mutex
	data map[[16]byte]*nbt.Compound
	List map[[16]byte]string
}

var _ port.PlayerStore = (*Players)(nil)

func (p *Players) Load(_ context.Context, id [16]byte) (*nbt.Compound, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.data[id].Clone(), nil
}

func (p *Players) Save(_ context.Context, id [16]byte, data *nbt.Compound) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.data == nil {
		p.data = map[[16]byte]*nbt.Compound{}
	}
	p.data[id] = data.Clone()
	return nil
}

func (p *Players) Names(context.Context) (map[[16]byte]string, error) { return maps.Clone(p.List), nil }

type savedKey struct{ dim, name key.Key }

// Levels keeps level data in memory.
type Levels struct {
	Info port.LevelInfo

	mu    sync.Mutex
	saved map[savedKey]*nbt.Compound
	files map[key.Key][]byte // of structures
	open  bool
}

var (
	_ port.LevelStore     = (*Levels)(nil)
	_ port.StructureStore = (*Levels)(nil)
)

func (l *Levels) ReadStructure(name key.Key) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.files[name], nil
}

func (l *Levels) WriteStructure(name key.Key, file []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.files == nil {
		l.files = map[key.Key][]byte{}
	}
	l.files[name] = file
	return nil
}

func (l *Levels) Structures() []key.Key {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Sorted(maps.Keys(l.files))
}

func (l *Levels) Open(context.Context) (*port.LevelInfo, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.open {
		return nil, errors.New("fake: world is locked")
	}
	l.open = true
	info := l.Info
	return &info, nil
}

func (l *Levels) Saved(d *world.Dimension, name key.Key) (*nbt.Compound, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.saved[savedKey{d.Key, name}].Clone(), nil
}

func (l *Levels) PutSaved(d *world.Dimension, name key.Key, data *nbt.Compound) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.open {
		return ErrClosed
	}
	if l.saved == nil {
		l.saved = map[savedKey]*nbt.Compound{}
	}
	l.saved[savedKey{d.Key, name}] = data.Clone()
	return nil
}

func (l *Levels) Save(info *port.LevelInfo) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.open {
		return ErrClosed
	}
	l.Info = *info
	return nil
}

func (l *Levels) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.open = false
	return nil
}

// Access is an unsaved access list.
type Access struct {
	mu   sync.Mutex
	list map[string]port.Access
}

var _ port.AccessList = (*Access)(nil)

func (a *Access) Get(id string) (port.Access, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	v, ok := a.list[id]
	return v, ok
}

func (a *Access) Put(v port.Access) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.list == nil {
		a.list = map[string]port.Access{}
	}
	a.list[v.ID] = v
	return nil
}

func (a *Access) Remove(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.list, id)
	return nil
}

func (a *Access) Empty() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.list) == 0
}

func (a *Access) All() []port.Access {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.SortedFunc(maps.Values(a.list), func(x, y port.Access) int { return bytes.Compare([]byte(x.ID), []byte(y.ID)) })
}
