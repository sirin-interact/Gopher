package publish

import (
	"crypto/rand"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// AntiXray says which blocks of a level clients do not learn about. The names and numbers are those of the configuration.
type AntiXray struct {
	Enabled      bool
	Mode         int // 1 hides ores, 2 and 3 mix in false ones
	Hidden       []string
	Replacements []string
	NearLava     bool // hide blocks next to lava too
	MaxHeight    int
	UpdateRadius int
	Permission   bool // Options.Trusted tells who sees everything
}

// What a block state means for hiding.
const (
	covers uint8 = 1 << iota // nothing behind it can be seen
	secret                   // clients do not get it while it is covered on all sides
	solid                    // covers, and unlike lava nobody can dig through it
)

const (
	mostReach  = 2   // the largest update radius
	maxTouched = 256 // blocks per tick and level
)

// veil is the form of AntiXray for one level.
type veil struct {
	blocks     world.Blocks
	kinds      []uint8         // by state
	lowest     int32           // height of the lowest block
	top        int             // the highest section in which blocks are hidden, counted like Column.Sec
	reach      []geom.BlockPos // what an opening uncovers, from its place
	fill       [2]uint16       // mode 1: below height 0 and from there on
	mixed      []uint16        // modes 2 and 3: a block that is listed twice comes twice as often
	layers     bool            // one pick for all blocks of a height
	permission bool
	seed       [32]byte        // the end is overwritten with the place
	touched    []geom.BlockPos // blocks that players began to dig since the last publish
}

// veilOf returns nil when nothing is hidden in a level.
func (p *Publisher) veilOf(l *tick.Level) *veil {
	if p.antiXray == nil {
		return nil
	}
	o := p.antiXray(l)
	top := min(max(o.MaxHeight>>4-int(l.Dim.MinY>>4), 0), int(l.Dim.Sections))
	if !o.Enabled || top == 0 {
		return nil
	}
	v := &veil{blocks: l.Blocks, kinds: make([]uint8, len(p.data.States)), lowest: l.Dim.MinY, top: top, layers: o.Mode > 2, permission: o.Permission}
	hidden := p.named(l, o.Hidden)
	if o.Mode > 1 {
		hidden = slices.DeleteFunc(hidden, func(b *registry.Block) bool { return b.Entity != registry.None })
		if len(hidden) == 0 {
			hidden = p.named(l, []string{"diamond_ore"})
		}
		for _, b := range hidden {
			v.mixed = append(v.mixed, uint16(b.Default))
		}
		hidden = append(hidden, p.named(l, o.Replacements)...)
	} else {
		v.fill = p.ground(l)
	}
	hides := false
	for _, b := range hidden {
		if p.data.States[b.Default].Flags&registry.Air == 0 {
			v.mark(b, secret)
			hides = true
		}
	}
	if !hides || o.Mode > 1 && len(v.mixed) == 0 {
		return nil
	}
	for s := range v.kinds {
		if p.data.States[s].Flags&registry.SolidRender != 0 {
			v.kinds[s] |= covers | solid
		}
	}
	if o.NearLava {
		for _, b := range p.named(l, []string{"lava"}) {
			v.mark(b, covers)
		}
	}
	r := int32(min(max(o.UpdateRadius, 0), mostReach))
	for y := -r; y <= r; y++ {
		for z := -r; z <= r; z++ {
			for x := -r; x <= r; x++ {
				if abs(x)+abs(y)+abs(z) <= r {
					v.reach = append(v.reach, geom.BlockPos{X: x, Y: y, Z: z})
				}
			}
		}
	}
	rand.Read(v.seed[:])
	return v
}

func (v *veil) mark(b *registry.Block, kind uint8) {
	for s := b.First; s < b.First+b.Count(); s++ {
		v.kinds[s] |= kind
	}
}

// named finds the blocks of a list from the configuration.
func (p *Publisher) named(l *tick.Level, names []string) (list []*registry.Block) {
	for _, name := range names {
		k := key.Key(name)
		if !strings.Contains(name, ":") {
			k = key.MC(name)
		}
		if id := p.data.ID("minecraft:block", k); id != registry.None {
			list = append(list, &p.data.Blocks[id])
		} else {
			p.log.Warnf("Anti-xray of %s names the unknown block %s", l.Dim.Key, name)
		}
	}
	return list
}

// ground returns what a level mostly consists of, below height 0 and from there on.
func (p *Publisher) ground(l *tick.Level) [2]uint16 {
	names := [2]string{"deepslate", "stone"}
	switch p.data.Reg["minecraft:dimension_type"].Key(l.Dim.Type) {
	case "minecraft:the_nether":
		names = [2]string{"netherrack", "netherrack"}
	case "minecraft:the_end":
		names = [2]string{"end_stone", "end_stone"}
	}
	var fill [2]uint16
	for i, name := range names {
		if s, err := p.data.ParseState(name); err == nil {
			fill[i] = uint16(s)
		} else if s, err = p.data.ParseState("stone"); err == nil {
			fill[i] = uint16(s)
		}
	}
	return fill
}

// full returns a chunk whose blocks are known.
func (v *veil) full(p geom.ChunkPos) *world.Column {
	if c := v.blocks.Column(p); c != nil && c.Status == world.Full {
		return c
	}
	return nil
}

// covered reports whether blocks of a kind are on all sides of a place. Chunks that are not loaded count as such.
func (v *veil) covered(p geom.BlockPos, kind uint8) bool {
	for _, d := range [6]geom.BlockPos{{Y: -1}, {Y: 1}, {Z: -1}, {Z: 1}, {X: -1}, {X: 1}} {
		at := geom.BlockPos{X: p.X + d.X, Y: p.Y + d.Y, Z: p.Z + d.Z}
		if c := v.full(at.Chunk()); c != nil && v.kinds[c.Get(at.X, at.Y, at.Z)]&kind == 0 {
			return false
		}
	}
	return true
}

// Conceals reports whether a place is covered, whatever the block there: silence about ores alone would give them away.
func (p *Publisher) Conceals(l *tick.Level, at geom.BlockPos) bool {
	v := p.levelOf(l).veil
	return v != nil && at.Y < v.lowest+int32(v.top)<<4 && v.covered(at, covers)
}

// trusts reports whether a viewer gets chunks with nothing hidden.
func (p *Publisher) trusts(v *Viewer) bool {
	return v.level.veil != nil && v.level.veil.permission && p.trusted != nil && p.trusted(v.body)
}
