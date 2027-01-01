package chunks

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// TestShelf puts chunks away and takes them back, into memory that had something else in it.
func TestShelf(t *testing.T) {
	r := rand.New(rand.NewPCG(8, 1))
	const size = 384 << 8
	s := &shelf{size: size}
	var away rest
	for round := range 40 {
		states, biomes := make([]uint16, size), make([]uint16, size)
		switch round % 4 {
		case 0: // nothing like its neighbour, which takes the most room
			for i := range states {
				states[i] = uint16(r.Uint32())
			}
		case 1: // layers
			for i := range states {
				states[i], biomes[i] = uint16(i>>12), uint16(i>>14)
			}
		case 2: // a few blocks in between
			for range 3000 {
				states[r.IntN(size)] = uint16(r.Uint32())
			}
		} // and only zeros
		c := &feature.Chunk{States: slices.Clone(states), Biomes: biomes, Plain: round%3 == 0}
		if !c.Plain {
			c.Biomes = slices.Clone(biomes)
		}
		s.lay(&away, c)
		if c.States != nil || !c.Plain && c.Biomes != nil {
			t.Fatal("the chunk still has its blocks")
		}
		if b := s.take(); round%2 == 0 {
			for i := range b {
				b[i] = 0xABCD
			}
			s.give(b)
		}
		s.fetch(&away, c)
		if !slices.Equal(c.States, states) || !slices.Equal(c.Biomes, biomes) {
			t.Fatalf("round %d: another chunk comes back", round)
		}
		if len(away.states.pages)+len(away.biomes.pages) > 0 {
			t.Fatal("it is still there after it was taken back")
		}
		if round%5 == 0 {
			s.lay(&away, c)
		}
		s.free(&away, c)
		if len(away.states.pages)+len(away.biomes.pages) > 0 || c.States != nil {
			t.Fatal("something is left of a chunk that is gone")
		}
	}
	s.free(&away, nil)
}

// BenchmarkShelf puts a chunk away and takes it back: layers of stone with caves and ores, water and air.
func BenchmarkShelf(b *testing.B) {
	r := rand.New(rand.NewPCG(2, 2))
	s := &shelf{size: 384 << 8}
	c := &feature.Chunk{States: make([]uint16, s.size), Biomes: make([]uint16, s.size)}
	for i := range 130 << 8 {
		if c.States[i] = 1; r.IntN(40) == 0 {
			c.States[i] = uint16(r.IntN(9))
		}
	}
	var away rest
	b.ReportAllocs()
	for b.Loop() {
		s.lay(&away, c)
		s.fetch(&away, c)
	}
}

// Packed returns how many cells of a land have their blocks at hand, how many are packed, and the bytes of these.
func (l *Land) Packed() (ready, away, bytes int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, c := range l.cells {
		switch {
		case c.chunk == nil:
		case c.chunk.States != nil:
			ready++
		default:
			away++
			n := len(c.rest.states.pages) + len(c.rest.biomes.pages)
			bytes += n*int(unsafe.Sizeof(page{})) + 8*(len(c.rest.states.other)+len(c.rest.biomes.other))
		}
	}
	done, gone := 0, 0
	for _, c := range l.cells {
		if c.gone {
			gone++
		} else if c.done() {
			done++
		}
	}
	if ready != len(l.ready) || done != l.done || gone != l.gone {
		panic(fmt.Sprintf("%d chunks are ready, %d done and %d gone, and it thinks %d, %d and %d", ready, done, gone, len(l.ready), l.done, l.gone))
	}
	return ready, away, bytes
}

// Made returns how often a ground was made.
func (l *Land) Made() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.made
}

// KeepReady never packs a chunk.
func (l *Land) KeepReady() { l.atHand = 1 << 30 }
