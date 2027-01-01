package chunks

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

var (
	// ErrAway means that the game refuses a painting, too, because a chunk is not there that it asks for: the eight around a feature, whatever that
	// reaches, and those that the box of a structure touches (measured with src/dra/ask1.txt of the oracle).
	ErrAway = errors.New("a chunk is not there")
	// ErrBeside means that a structure looked at a block in the chunks around its box, and not all of them are there.
	ErrBeside = errors.New("a chunk beside is not there")
)

// Sight is land that is there already, as one painting sees and changes it.
type Sight interface {
	// Want says which chunks come next, from the first to the last one in each direction, and how much of them: the blocks from the height low
	// to below high, whole sections of 16. Everything is as it was before the painting then, in those that were there already too, unless they
	// have all of their blocks.
	Want(x0, z0, x1, z1, low, high int32) error
	// At returns such a chunk, always the same one for a place, or nil when nobody has it. Its heights are those of a living chunk (see
	// feature.Chunk.Living).
	At(x, z int32) *feature.Chunk
}

// What a feature around its place gets to see at first, if it says that it stays there.
const (
	aside = 7 // blocks to each side, which is enough for all but the largest trees
	above = 20
	below = 4
)

// Drawer puts single features and structures into land that is there already. Many goroutines may use it.
type Drawer struct {
	o    building.Options
	area func(around [9]*feature.Chunk) *feature.Area // over chunks of the land

	known   sync.Map          // the features that somebody asked for, by name
	reads   sync.Mutex        // of the book, which the files of structures need too
	singles *building.Singles // made on first use
}

// Drawer returns what draws into land of this generator.
func (g *Generator) Drawer() *Drawer { return g.drawer }

// Feature puts a single feature down, which a file of the version names, and reports whether it found room.
func (d *Drawer) Feature(name string, seed int64, at geom.BlockPos, sight Sight) (bool, error) {
	f, err := d.feature(name)
	if err != nil {
		return false, err
	}
	x, z, bottom, top := at.X>>4, at.Z>>4, d.o.Bottom, d.o.Bottom+d.o.Height
	if feature.IsLocal(f) && at.Y >= bottom && at.Y < top {
		low, high := max(at.Y-below-bottom, 0)&^15+bottom, min((at.Y+above-bottom)|15+1+bottom, top)
		if err := sight.Want((at.X-aside)>>4, (at.Z-aside)>>4, (at.X+aside)>>4, (at.Z+aside)>>4, low, high); err != nil {
			return false, err
		}
		if around := nine(x, z, sight); around[4] != nil {
			a := d.area(around)
			a.Bottom, a.Top = low, high
			if done := f.Place(a, random.NewLegacy(seed), at.X, at.Y, at.Z); !a.Beyond {
				return done, nil
			}
		}
	}
	if err := sight.Want(x-1, z-1, x+1, z+1, bottom, top); err != nil {
		return false, err
	}
	around := nine(x, z, sight)
	if slices.Contains(around[:], nil) {
		return false, ErrAway
	}
	return f.Place(d.area(around), random.NewLegacy(seed), at.X, at.Y, at.Z), nil
}

// Structure puts a single structure down, which begins in the chunk of a place, whatever biome that has. It reports whether there can be one.
// The land says how high the ground was made, and is for one goroutine at a time.
func (d *Drawer) Structure(land building.Land, name string, seed int64, at geom.BlockPos, sight Sight) (bool, error) {
	k, err := d.single(func(l *building.Singles) (*building.Single, error) { return l.Structure(name) })
	if err != nil {
		return false, err
	}
	s, err := k.Start(land, at.X>>4, at.Z>>4)
	if s == nil {
		return false, err
	}
	if err := d.want(sight, &s.Box); err != nil {
		return false, err
	}
	r := random.NewLegacy(seed)
	return true, d.each(&s.Box, sight, func(a *feature.Area) { k.Put(a, s, r) })
}

// Jigsaw puts a piece of a pool down whose jigsaw with the name of the target comes to a place, and lets others grow from it, so many steps
// far. It reports whether there is such a piece.
func (d *Drawer) Jigsaw(land building.Land, pool, target string, steps int32, keeps bool, seed int64, at geom.BlockPos, sight Sight) (bool, error) {
	k, err := d.single(func(l *building.Singles) (*building.Single, error) { return l.Jigsaw(pool, target, steps, at) })
	if err != nil {
		return false, err
	}
	s, err := k.Start(land, at.X>>4, at.Z>>4)
	if s == nil {
		return false, err
	}
	if err := d.want(sight, &s.Box); err != nil {
		return false, err
	}
	r := random.NewLegacy(seed)
	for _, piece := range s.Pieces {
		box := piece.Box()
		if err := d.each(&box, sight, func(a *feature.Area) { k.PutPiece(a, s, piece, r, keeps) }); err != nil {
			return false, err
		}
	}
	return true, nil
}

// want asks for the chunks of a box, all of which have to be there, and for those around them.
func (d *Drawer) want(sight Sight, b *building.Box) error {
	if err := sight.Want(b.X0>>4-1, b.Z0>>4-1, b.X1>>4+1, b.Z1>>4+1, d.o.Bottom, d.o.Bottom+d.o.Height); err != nil {
		return err
	}
	for x := b.X0 >> 4; x <= b.X1>>4; x++ {
		for z := b.Z0 >> 4; z <= b.Z1>>4; z++ {
			if sight.At(x, z) == nil {
				return ErrAway
			}
		}
	}
	return nil
}

// each goes through the chunks of a box in the order of the game.
func (d *Drawer) each(box *building.Box, sight Sight, do func(a *feature.Area)) error {
	for x := box.X0 >> 4; x <= box.X1>>4; x++ {
		for z := box.Z0 >> 4; z <= box.Z1>>4; z++ {
			around := nine(x, z, sight)
			a := d.area(around)
			if do(a); a.Beyond && slices.Contains(around[:], nil) {
				return ErrBeside
			}
		}
	}
	return nil
}

// single reads a structure or a pool, which is for one goroutine at a time.
func (d *Drawer) single(read func(*building.Singles) (*building.Single, error)) (*building.Single, error) {
	d.reads.Lock()
	defer d.reads.Unlock()
	if d.singles == nil {
		l, err := building.NewSingles(d.o)
		if err != nil {
			return nil, err
		}
		d.singles = l
	}
	return read(d.singles)
}

// feature reads a feature once. Nobody waits for one that is known, also while somebody else reads a large structure.
func (d *Drawer) feature(name string) (feature.Feature, error) {
	if f, ok := d.known.Load(name); ok {
		return f.(feature.Feature), nil
	}
	d.reads.Lock()
	defer d.reads.Unlock()
	f, err := d.o.Book.Feature(json.RawMessage(strconv.Quote(name)))
	if err == nil {
		d.known.Store(name, f)
	}
	return f, err
}

// nine returns a chunk with those around it, nil for each that is not there.
func nine(x, z int32, sight Sight) (all [9]*feature.Chunk) {
	for i := range all {
		all[i] = sight.At(x+int32(i%3)-1, z+int32(i/3)-1)
	}
	return all
}
