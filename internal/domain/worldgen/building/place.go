package building

import (
	"fmt"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// placer is a piece that knows how to put itself into a chunk.
type placer interface{ place(j *job) }

// Place puts what the middle chunk of an area has of its structures there, for one step of the decoration. The structures come in the order
// of their numbers, each with random numbers of its own. starts has them by x and z of the chunks where they begin.
func (p *Planner) Place(a *feature.Area, starts []*Start, step int, w *random.WorldGen, seed int64) {
	if step >= len(p.steps) {
		return
	}
	var few [32]*Start
	for number, id := range p.steps[step] {
		for i, s := range inTable(starts, id, few[:]) {
			if i == 0 {
				w.SetFeatureSeed(seed, int32(number), int32(step))
			}
			p.put(a, s, w)
		}
	}
}

// inTable returns the starts of one structure in the order in which the chunk of the game goes through them: they lie in a hash table by
// their chunks and come from its end. Where two mineshafts meet, that decides which of them takes the first random numbers, as 195 chunks
// told (mine_order2.py); nothing but this table of 32 places, filled by x and then z, has them all in their order. few is a table that is
// used again.
func inTable(starts []*Start, id string, few []*Start) []*Start {
	n := 0
	for _, s := range starts {
		if s.ID == id {
			n++
		}
	}
	if n == 0 {
		return nil
	}
	table := few[:32]
	for n > len(table)/4*3 { // not measured: no chunk had more than 24
		table = make([]*Start, 2*len(table))
	}
	clear(table)
	last := len(table) - 1
	for _, s := range starts {
		if s.ID != id {
			continue
		}
		h := (uint64(uint32(s.X)) | uint64(uint32(s.Z))<<32) * 0x9E3779B97F4A7C15
		h ^= h >> 32
		i := int(h^h>>16) & last
		for table[i] != nil {
			i = (i + 1) & last
		}
		table[i] = s
	}
	n = 0
	for i := last; i >= 0; i-- { // they gather at the end, the first one last, where nothing is overwritten that was not read yet
		if s := table[i]; s != nil {
			table[i] = nil
			table[last-n], n = s, n+1
		}
	}
	l := table[last+1-n:]
	slices.Reverse(l)
	return l
}

func (p *Planner) put(a *feature.Area, s *Start, r random.Source) {
	first := s.Pieces[0].Box()
	// The scratch of the pieces is in the job, so that a chunk of it has one and each of its pieces uses it again.
	j := &job{
		p: p, a: a, r: r, box: Box{a.X << 4, a.Bottom + 1, a.Z << 4, a.X<<4 + 15, a.Top - 1, a.Z<<4 + 15},
		middle: geom.BlockPos{X: first.X0 + (first.X1-first.X0+1)/2, Y: first.Y0, Z: first.Z0 + (first.Z1-first.Z0+1)/2},
	}
	for _, piece := range s.Pieces {
		if b := piece.Box(); b.X1 >= j.box.X0 && b.X0 <= j.box.X1 && b.Z1 >= j.box.Z0 && b.Z0 <= j.box.Z1 {
			if q, ok := piece.(placer); ok {
				q.place(j)
			}
		}
	}
	if q, ok := s.kind.layout.(finishing); ok {
		q.finish(j, s)
	}
}

// finishing is a layout that does something in each chunk after all pieces are there.
type finishing interface{ finish(j *job, s *Start) }

// learn prepares what the pieces need to know about blocks and the order of the structures.
func (p *Planner) learn() error {
	b := p.Book
	var err error
	if p.jigsaws, err = b.Named("jigsaw"); err != nil {
		return err
	}
	if p.void, err = b.Parse("minecraft:structure_void"); err != nil {
		return err
	}
	if p.known, err = newPalette(b); err != nil {
		return err
	}
	if p.blackOf, err = p.blacken(); err != nil {
		return err
	}
	if p.chests, err = b.Named("chest"); err != nil {
		return err
	}
	for f, name := range [6]string{geom.North: "north", geom.South: "south", geom.West: "west", geom.East: "east"} {
		if name != "" {
			if p.looking[f], err = b.Parse("minecraft:chest[facing=" + name + ",type=single,waterlogged=false]"); err != nil {
				return err
			}
		}
	}
	markers, err := b.Named("structure_block")
	if err != nil {
		return err
	}
	air, err := b.Named("structure_block", "air")
	if err != nil {
		return err
	}
	p.noMarkers, p.noAir = ignore{markers}, ignore{air}
	// The pieces that use one processor alone take the list from here, so that no place makes one.
	p.marked, p.airOnly = []processor{p.noMarkers}, []processor{p.noAir}
	p.containers = b.Classes("ChestBlock", "TrappedChestBlock", "CopperChestBlock", "WeatheringCopperChestBlock", "BarrelBlock", "DispenserBlock", "DropperBlock",
		"HopperBlock", "ShulkerBoxBlock", "CrafterBlock", "DecoratedPotBlock")
	p.falls = b.Classes("SandBlock", "ColoredFallingBlock", "ConcretePowderBlock", "GravelBlock", "FallingBlock", "AnvilBlock", "DragonEggBlock", "BrushableBlock")
	p.soft = b.Where(func(s *registry.StateInfo) bool {
		if s.Flags&(registry.Air|registry.Liquid) != 0 {
			return true
		}
		switch p.Data.Blocks[s.Block].Key {
		case "minecraft:glow_lichen", "minecraft:seagrass", "minecraft:tall_seagrass":
			return true
		}
		return false
	})
	p.restless = b.Restless()
	ice := b.Tag("minecraft:ice")
	p.sinks = b.Where(func(s *registry.StateInfo) bool {
		f := &p.Data.Fluids[s.Fluid]
		return s.Flags&registry.Air != 0 || f.Amount > 0 && b.Table.Liquid(f.Block) == block.Water || ice.Has(uint16(p.Data.Blocks[s.Block].First))
	})
	p.wettable, p.mayWet = waterStates(b.Facts)
	// the only blocks on which the game was seen to leave a buried chest, of 22 that were tried as the whole ground
	if p.rocks, err = b.Named("stone", "sandstone", "granite", "diorite", "andesite"); err != nil {
		return err
	}
	p.unsure = b.Where(func(s *registry.StateInfo) bool {
		switch p.Data.Blocks[s.Block].Key {
		case "minecraft:nether_brick_fence", "minecraft:torch", "minecraft:wall_torch", "minecraft:oak_fence", "minecraft:spruce_fence", "minecraft:dark_oak_fence",
			"minecraft:pale_oak_fence", "minecraft:acacia_fence", "minecraft:birch_fence", "minecraft:jungle_fence", "minecraft:ladder", "minecraft:iron_bars":
			return true
		}
		return false
	})
	if err = p.learnMines(); err != nil {
		return err
	}
	reg := p.Data.Reg["minecraft:worldgen/structure"]
	if reg == nil {
		return fmt.Errorf("the version has no list of its structures")
	}
	for _, k := range reg.Keys {
		step, err := p.step(string(k))
		if err != nil {
			return err
		}
		for len(p.steps) <= step {
			p.steps = append(p.steps, nil)
		}
		p.steps[step] = append(p.steps[step], string(k))
	}
	return nil
}

// waterStates returns, by state, the state that a block takes when water is put on it, and whether it takes water at all: a block that may
// hold water is one that has the property and is not a double slab. Both are read here, once, so that nothing is looked up while blocks are
// put down.
func waterStates(f *feature.Facts) (wettable []uint16, mayWet []bool) {
	t, n := f.Table, len(f.Data.States)
	wettable, mayWet = make([]uint16, n), make([]bool, n)
	for s := range n {
		st := registry.State(s)
		if t.Has(st, block.Waterlogged) && !(t.Has(st, block.Type) && t.Get(st, block.Type) == block.SlabDouble) {
			mayWet[s], wettable[s] = true, uint16(t.Put(st, block.Waterlogged, true))
		}
	}
	return wettable, mayWet
}

// stepNames are the steps of the decoration of a chunk.
var stepNames = map[string]int{
	"raw_generation": 0, "lakes": 1, "local_modifications": 2, "underground_structures": 3, "surface_structures": 4, "strongholds": 5, "underground_ores": 6,
	"underground_decoration": 7, "fluid_springs": 8, "vegetal_decoration": 9, "top_layer_modification": 10,
}

func (p *jigsawPiece) place(j *job) { p.element.place(j, p) }

func (e *element) place(j *job, p *jigsawPiece) {
	switch e.kind {
	case "list":
		for _, part := range e.parts {
			part.place(j, p)
		}
	case "feature":
		e.feature.Place(j.a, j.r, p.at.X, p.at.Y, p.at.Z)
	case "single", "legacy_single":
		liquids := p.liquids
		if e.liquids != "" {
			liquids = e.liquids
		}
		j.lay(e.template, posture{Pose: turned(p.turn)}, p.at, e.procs, liquids == "ignore_waterlogging", false)
	}
}

// nowhere stands for a feature that cannot be made yet.
type nowhere struct{}

func (nowhere) Place(*feature.Area, random.Source, int32, int32, int32) bool { return false }
