package chunks

import (
	"context"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// forts makes land with a fortress that begins in chunk 0,0 and goes on to chunk 5,0.
type forts struct{ port.Generator }

func (g forts) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	c, entities, err := g.Generator.Generate(ctx, d, p)
	if err == nil {
		saved := nbt.NewCompound().Put("References", nbt.NewCompound().Put("fort", []int64{0}))
		if p == at(0, 0) {
			pieces := nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("BB", []int32{80, 50, 0, 89, 60, 9}))
			saved.Put("starts", nbt.NewCompound().Put("fort", nbt.NewCompound().Put("Children", pieces)))
		}
		c.Extra = nbt.NewCompound().Put("structures", saved)
	}
	return c, entities, err
}

// TestNewLandKnowsWhereItsStructuresBegin: the generator hands over single chunks, and nobody may ever come to the one of the start.
func TestNewLandKnowsWhereItsStructuresBegin(t *testing.T) {
	f := open(t, func(f *fixture) { f.generator = forts{f.generator} })
	l := f.level(0)
	ticket := f.Ticket(l, at(5, 0), 1, 0)
	defer ticket.Release()
	f.until("the far end", func() bool { return f.in(at(5, 0)) })
	f.ticks(20)
	if f.in(at(0, 0)) {
		t.Fatal("the start was loaded although nobody has asked")
	}
	known := func() bool { return len(world.RuinsAt(l.Blocks, geom.BlockPos{X: 85, Y: 55, Z: 5}, nil)) == 1 }
	f.until("the fortress", known)
	f.ticks(unloadDelay + 1)
	if f.in(at(0, 0)) || !known() {
		t.Errorf("start loaded: %v, known: %v", f.in(at(0, 0)), known())
	}
	if n := f.heard.count("load 0 0"); n != 1 {
		t.Errorf("the start was loaded %d times", n)
	}
}
