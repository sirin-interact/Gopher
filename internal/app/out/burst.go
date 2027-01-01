package out

import (
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Burst is an Explosion that looks and sounds as a data pack says.
type Burst struct {
	Explosion
	Options any   // of its particle, as in Particles
	Tone    *Tone // takes the place of Sound, nil for the usual one
	Pieces  []Piece
}

// Look is what clients draw of an explosion.
type Look struct {
	Type    registry.ID // None for no particle
	Options any
	Pieces  []Piece
	Alone   bool // clients are told of no blocks, so that they draw no pieces
}

// Piece is a particle that flies where blocks were. Clients draw one for each place, those with more weight more often.
type Piece struct {
	Type           registry.ID
	Options        any
	Scaling, Speed float32
	Weight         int32
}

// Tone is a sound by its name, which may be one that only the resource packs of the clients know.
type Tone struct {
	Name  key.Key // empty for none
	Range float32 // blocks in which it is heard, 0 for the usual ones
}
