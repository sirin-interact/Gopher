package chunks

import (
	"math/bits"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// shelf keeps the memory of chunks that are gone for those that come. What is in it goes when nobody takes it for a while.
type shelf struct {
	size  int       // blocks of a chunk
	full  sync.Pool // *[]uint16, of that size
	pages sync.Pool // *page
}

// four blocks of a row are compared and copied at once.
type four = [4]uint16

type page [1024]four

// take lends room for one number for each block of a chunk. Anything may be in it.
func (s *shelf) take() []uint16 {
	if b, _ := s.full.Get().(*[]uint16); b != nil {
		return *b
	}
	return make([]uint16, s.size)
}

func (s *shelf) give(b []uint16) {
	if len(b) == s.size {
		s.full.Put(&b)
	}
}

// packed holds a number for each block of a chunk in much less room: four of a row that are the same as the four below them are left out.
type packed struct {
	other []uint64 // a bit for each four that are not
	pages []*page  // and these, one after the other
}

const layer = 256

// pack writes down all of from.
func (s *shelf) pack(p *packed, from []uint16) {
	if n := len(from) / layer; len(p.other) != n {
		p.other = make([]uint64, n)
	}
	on, n := (*page)(nil), len(page{})
	below := &nothing
	for i := range p.other {
		now := (*[layer]uint16)(from[i*layer:])
		p.other[i] = 0
		if *now == *below { // as the air above the land, and nearly all biomes
			continue
		}
		var mask uint64
		for j := range 64 {
			k := j * 4 & (layer - 1)
			v := *(*four)(now[k:])
			if v == *(*four)(below[k:]) {
				continue
			}
			mask |= 1 << j
			if n == len(page{}) {
				if on, _ = s.pages.Get().(*page); on == nil {
					on = new(page)
				}
				p.pages = append(p.pages, on)
				n = 0
			}
			on[n&(len(page{})-1)] = v
			n++
		}
		p.other[i], below = mask, now
	}
}

// nothing is what lies below the lowest layer.
var nothing [layer]uint16

// unpack writes it back into to, and gives up the pages.
func (s *shelf) unpack(p *packed, to []uint16) {
	on, n, next := (*page)(nil), len(page{}), 0
	below := &nothing
	for i, mask := range p.other {
		now := (*[layer]uint16)(to[i*layer:])
		*now = *below
		for below = now; mask != 0; mask &= mask - 1 {
			if n == len(page{}) {
				on, n = p.pages[next], 0
				next++
			}
			*(*four)(now[bits.TrailingZeros64(mask)*4&(layer-1):]) = on[n&(len(page{})-1)]
			n++
		}
	}
	s.drop(p)
}

func (s *shelf) drop(p *packed) {
	for i, on := range p.pages {
		s.pages.Put(on)
		p.pages[i] = nil
	}
	p.pages = p.pages[:0]
}

// rest is a chunk that nobody uses for the moment.
type rest struct{ states, biomes packed }

// lay puts the blocks and biomes of a chunk away.
func (s *shelf) lay(r *rest, c *feature.Chunk) {
	s.pack(&r.states, c.States)
	s.give(c.States)
	c.States = nil
	if !c.Plain { // others have the same slice
		s.pack(&r.biomes, c.Biomes)
		s.give(c.Biomes)
		c.Biomes = nil
	}
}

// fetch brings them back.
func (s *shelf) fetch(r *rest, c *feature.Chunk) {
	c.States = s.take()
	s.unpack(&r.states, c.States)
	if !c.Plain {
		c.Biomes = s.take()
		s.unpack(&r.biomes, c.Biomes)
	}
}

// free takes everything from a chunk that nobody will ask for again.
func (s *shelf) free(r *rest, c *feature.Chunk) {
	if c == nil {
		return
	}
	if c.States == nil {
		s.drop(&r.states)
		s.drop(&r.biomes)
		return
	}
	s.give(c.States)
	if !c.Plain {
		s.give(c.Biomes)
	}
	c.States, c.Biomes = nil, nil
}
