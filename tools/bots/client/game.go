// Package client is a protocol bot: it joins a server like a vanilla client of its version, plays, and ends with an error as soon as
// the server sends something that a client could not read, did not expect or knows to be wrong.
package client

import (
	"hash/maphash"
	"runtime"
	"sync"
	"weak"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

const compressionLevel = 1

// Game holds what all bots of a process share. It is safe for concurrent use.
type Game struct {
	version  *layout.Version
	data     *registry.Data
	habits   habits
	frames   *frame.Encoder
	handlers []handler
	chunks   chunkCache
	limits   []int32 // largest stack by item
}

// NewGame takes the data of the version that the server runs.
func NewGame(d *registry.Data) (*Game, error) {
	v, err := layout.Bind(d)
	if err != nil {
		return nil, err
	}
	frames, err := frame.NewEncoder(compressionLevel)
	if err != nil {
		return nil, err
	}
	g := &Game{version: v, data: d, habits: habitsOf(d.Version.Protocol), frames: frames}
	for _, name := range v.Names(layout.Play) {
		g.handlers = append(g.handlers, handlers[name])
	}
	g.limits = stackLimits(d)
	return g, nil
}

const defaultStackLimit = 1

func stackLimits(d *registry.Data) []int32 {
	component := d.ID("minecraft:data_component_type", "minecraft:max_stack_size")
	limits := make([]int32, len(d.Reg["minecraft:item"].Keys))
	for i := range limits {
		limits[i] = defaultStackLimit
		if i >= len(d.Items) {
			continue
		}
		for _, c := range d.Items[i].Components {
			if c.Type == component && len(c.Wire) == 1 {
				limits[i] = int32(c.Wire[0])
			}
		}
	}
	return limits
}

// chunkCache lets bots that see the same chunk share it. A server with a thousand bots in one place sends each chunk a thousand times.
type chunkCache struct {
	mu    sync.Mutex
	known map[chunkKey]weak.Pointer[layout.Chunk]
}

type chunkKey struct {
	hash uint64
	size int
	dim  layout.Dimension
}

var chunkSeed = maphash.MakeSeed()

// read returns the chunk in the rest of a packet, behind the position.
func (c *chunkCache) read(r *layout.Reader, dim layout.Dimension) (*layout.Chunk, error) {
	body := r.Rest()
	k := chunkKey{maphash.Bytes(chunkSeed, body), len(body), dim}
	c.mu.Lock()
	known := c.known[k].Value()
	c.mu.Unlock()
	if known != nil {
		return known, nil
	}
	r.Reset(body)
	chunk, err := r.ReadChunk(dim)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.known == nil {
		c.known = map[chunkKey]weak.Pointer[layout.Chunk]{}
	}
	c.known[k] = weak.Make(chunk)
	runtime.AddCleanup(chunk, c.forget, k)
	return chunk, nil
}

func (c *chunkCache) forget(k chunkKey) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.known[k].Value() == nil {
		delete(c.known, k)
	}
}
