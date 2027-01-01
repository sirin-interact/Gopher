package building

// Ruined portals, measured with src/measure/tem_port*.py of the oracle.
//   - The start: 5 788 starts of seven kinds say which number is what (tem_port1.py), and every way to come to the height is right for all of them
//     (tem_port4.py to tem_port7.py; of the next best readings 41 to 1 103 are wrong).
//   - Age: every choice has a number of its own of the place (tem_port9.py, tem_port10.py). Which blocks age, and what is black instead of grey,
//     was asked for all blocks of the game (tem_port11.py, tem_port32.py).
//   - What lies around: the stream of the chunk in which the middle lies, read off portals of a single block (tem_port17.py to tem_port30.py).

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { layouts["ruined_portal"] = readGates }

// gates are portals that fell apart.
type gates struct {
	*gateKind
	setups []gateSetup
	total  float32 // of the weights
}

// gateKind is what all portals have in common.
type gateKind struct {
	small, giant []*gateFile
	blocks       gateBlocks
}

// gateSetup is one way in which a portal may stand, as the data has it.
type gateSetup struct {
	Pocket    float32 `json:"air_pocket_probability"`
	Cold      bool    `json:"can_be_cold"`
	Moss      float32 `json:"mossiness"`
	Overgrown bool    `json:"overgrown"`
	Placement string  `json:"placement"`
	Black     bool    `json:"replace_with_blackstone"`
	Vines     bool    `json:"vines"`
	Weight    float32 `json:"weight"`
}

// gateFile is a file, with and without the air in it.
type gateFile struct {
	bare, hollow *sheet
	fates        []fate // by kind of its blocks
}

// fate says which blocks of a file change with the years, and how.
type fate uint8

const (
	lasting fate = iota
	gold
	lava
	rack
	obsidian
	brick
	stair
	slab
	wall
)

// gateBlocks are the blocks that a file does not have.
type gateBlocks struct {
	magma, netherrack, crying, lava         uint16
	cracked, mossyBricks                    uint16
	stoneSlab, brickSlab, mossySlab, leaves uint16
	vines                                   [6]uint16       // by the side on which the block is that carries them
	plain, mossy                            [8][4][2]uint16 // the stairs that bricks turn into: by the way the file lies, by the side and by the half
	mossyStairs, mossySlabs, mossyWalls     []uint16        // by state, with the same properties
	black                                   []uint16        // by state, what it is in blackstone
	spared                                  [2]*feature.Set // that netherrack does not cover, and the same in the nether
	lasts                                   *feature.Set    // that a portal does not replace
	deep                                    bool            // netherrack that drips takes the place of everything
}

// ring is the chance that the ground turns to netherrack, by how far it is from the middle.
var ring = [14]float64{1, 1, 1, 1, 1, 1, 1, 0.9, 0.9, 0.8, 0.7, 0.6, 0.4, 0.2}

func readGates(p *Planner, raw json.RawMessage) (layout, error) {
	g := &gates{}
	var f struct{ Setups []gateSetup }
	err := json.Unmarshal(raw, &f)
	if err != nil {
		return nil, err
	}
	if g.setups = f.Setups; len(g.setups) == 0 {
		return nil, fmt.Errorf("%w: a portal without setups", ErrUnsupported)
	}
	for _, s := range g.setups {
		g.total += s.Weight
		switch s.Placement {
		case "on_land_surface", "on_ocean_floor", "partly_buried", "underground", "in_mountain", "in_nether":
		default:
			return nil, fmt.Errorf("%w: a portal that is %q", ErrUnsupported, s.Placement)
		}
	}
	// The seven kinds of portals have the same files and the same blocks.
	if p.gates == nil {
		k := &gateKind{}
		if k.blocks, err = p.gateBlocks(); err != nil {
			return nil, err
		}
		for n := 1; n <= 10; n++ {
			if err := p.gateFile(&k.small, "portal_"+strconv.Itoa(n)); err != nil {
				return nil, err
			}
		}
		for n := 1; n <= 3; n++ {
			if err := p.gateFile(&k.giant, "giant_portal_"+strconv.Itoa(n)); err != nil {
				return nil, err
			}
		}
		p.gates = k
	}
	g.gateKind = p.gates
	return g, nil
}

// gateFile reads a file and finds out what its blocks will go through.
func (p *Planner) gateFile(l *[]*gateFile, name string) error {
	t, err := p.template("minecraft:ruined_portal/" + name)
	if err != nil {
		return err
	}
	markers, err := p.Book.Named("structure_block")
	if err != nil {
		return err
	}
	absent, err := p.Book.Named("structure_block", "air")
	if err != nil {
		return err
	}
	f := &gateFile{bare: p.sheet(t, absent), hollow: p.sheet(t, markers)}
	if len(t.Palettes) > 0 {
		stairs, slabs, walls := p.Book.Tag("minecraft:stairs"), p.Book.Tag("minecraft:slabs"), p.Book.Tag("minecraft:walls")
		f.fates = make([]fate, len(f.bare.looks[0][0]))
		for i, k := range t.Palettes[0] {
			s := uint16(k)
			switch name := strings.TrimPrefix(string(p.Data.Blocks[p.Book.Block(s)].Key), "minecraft:"); {
			case name == "gold_block":
				f.fates[i] = gold
			case name == "lava":
				f.fates[i] = lava
			case name == "netherrack":
				f.fates[i] = rack
			case name == "obsidian":
				f.fates[i] = obsidian
			case name == "stone" || name == "stone_bricks" || name == "chiseled_stone_bricks":
				f.fates[i] = brick
			case stairs.Has(s):
				f.fates[i] = stair
			case slabs.Has(s):
				f.fates[i] = slab
			case walls.Has(s):
				f.fates[i] = wall
			}
		}
	}
	*l = append(*l, f)
	return nil
}

// blackstone says what stands for which blocks where portals are black. All stairs, slabs and the like keep their properties.
var blackstone = [][2]string{
	{"stone", "polished_blackstone"}, {"stone_slab", "polished_blackstone_slab"}, {"smooth_stone_slab", "polished_blackstone_slab"}, {"stone_stairs", "polished_blackstone_stairs"},
	{"stone_bricks", "polished_blackstone_bricks"}, {"mossy_stone_bricks", "polished_blackstone_bricks"},
	{"cracked_stone_bricks", "cracked_polished_blackstone_bricks"}, {"chiseled_stone_bricks", "chiseled_polished_blackstone"},
	{"stone_brick_stairs", "polished_blackstone_brick_stairs"}, {"mossy_stone_brick_stairs", "polished_blackstone_brick_stairs"},
	{"stone_brick_slab", "polished_blackstone_brick_slab"}, {"mossy_stone_brick_slab", "polished_blackstone_brick_slab"},
	{"stone_brick_wall", "polished_blackstone_brick_wall"}, {"mossy_stone_brick_wall", "polished_blackstone_brick_wall"},
	{"cobblestone", "blackstone"}, {"mossy_cobblestone", "blackstone"}, {"cobblestone_stairs", "blackstone_stairs"}, {"mossy_cobblestone_stairs", "blackstone_stairs"},
	{"cobblestone_slab", "blackstone_slab"}, {"mossy_cobblestone_slab", "blackstone_slab"}, {"cobblestone_wall", "blackstone_wall"}, {"mossy_cobblestone_wall", "blackstone_wall"},
	{"iron_bars", "iron_chain"},
}

func (p *Planner) gateBlocks() (g gateBlocks, err error) {
	b := p.Book
	g.deep = b.Coded()
	name := func(dst *uint16, n string) {
		if err == nil {
			*dst, err = b.Parse("minecraft:" + n)
		}
	}
	name(&g.magma, "magma_block")
	name(&g.netherrack, "netherrack")
	name(&g.crying, "crying_obsidian")
	name(&g.lava, "lava")
	name(&g.cracked, "cracked_stone_bricks")
	name(&g.mossyBricks, "mossy_stone_bricks")
	name(&g.stoneSlab, "stone_slab")
	name(&g.brickSlab, "stone_brick_slab")
	name(&g.mossySlab, "mossy_stone_brick_slab")
	name(&g.leaves, "jungle_leaves[persistent=true]")
	for f, side := range map[geom.Face]string{geom.North: "north", geom.East: "east", geom.South: "south", geom.West: "west"} {
		name(&g.vines[f], "vine["+side+"=true]")
	}
	var plain, mossy, mossyWall uint16
	name(&plain, "stone_brick_stairs")
	name(&mossy, "mossy_stone_brick_stairs")
	name(&mossyWall, "mossy_stone_brick_wall")
	if err != nil {
		return g, err
	}
	for way := range g.plain {
		how := structure.Pose{Turn: structure.Turn(way & 3)}
		if way > 3 {
			how.Mirror = structure.FrontBack
		}
		for i, side := range [4]string{"north", "east", "south", "west"} {
			for k, half := range [2]string{"bottom", "top"} {
				of := func(s uint16) uint16 {
					return uint16(how.State(&p.Data.Turns, registry.State(b.With(b.With(s, "facing", side), "half", half))))
				}
				g.plain[way][i][k], g.mossy[way][i][k] = of(plain), of(mossy)
			}
		}
	}
	g.mossyStairs, g.mossySlabs = p.same(b.Tag("minecraft:stairs"), mossy, nil), p.same(b.Tag("minecraft:slabs"), g.mossySlab, nil)
	g.mossyWalls = p.same(b.Tag("minecraft:walls"), mossyWall, nil)
	for _, pair := range blackstone {
		from, err := b.Named(pair[0])
		if err != nil {
			return g, err
		}
		to, err := b.Parse("minecraft:" + pair[1])
		if err != nil {
			if to, err = b.Parse("minecraft:" + strings.TrimPrefix(pair[1], "iron_")); err != nil { // older versions have but one chain
				return g, err
			}
		}
		g.black = p.same(from, to, g.black)
	}
	g.lasts = b.Tag("minecraft:features_cannot_replace")
	// of 1 013 kinds that lay in the way (tem_port33.py), and the lava of the nether by itself (tem_port36.py)
	if g.spared[0], err = b.Named("air", "obsidian", "lava", "#minecraft:features_cannot_replace"); err != nil {
		return g, err
	}
	g.spared[1], err = b.Named("air", "obsidian", "#minecraft:features_cannot_replace")
	return g, err
}

// same makes the states of a set into those of another block that have the same properties, by state. All others stay as they are in the table
// that is given, or as themselves.
func (p *Planner) same(from *feature.Set, to uint16, in []uint16) []uint16 {
	if in == nil {
		in = make([]uint16, len(p.Data.States))
		for i := range in {
			in[i] = uint16(i)
		}
	}
	for i := range in {
		if s := uint16(i); from.Has(s) {
			of := to
			for _, k := range p.Data.BlockOf(registry.State(s)).Props {
				of = p.Book.With(of, k.Name, p.Book.Value(s, k.Name))
			}
			in[i] = of
		}
	}
	return in
}

func (g *gates) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	r, setup := s.r, &g.setups[0]
	if len(g.setups) > 1 {
		f := r.Float()
		for i := range g.setups {
			setup = &g.setups[i]
			if f -= setup.Weight / g.total; f < 0 {
				break
			}
		}
	}
	p := &gatePiece{of: g, setup: setup, pocket: setup.Pocket >= 1 || setup.Pocket > 0 && r.Float() < setup.Pocket}
	files := g.small
	if r.Float() < 0.05 {
		files = g.giant
	}
	p.file = files[r.IntN(int32(len(files)))]
	size := p.file.bare.t.Size
	p.how = posture{Pose: turned(structure.Turn(r.IntN(4))), pivot: geom.BlockPos{X: size.X / 2, Z: size.Z / 2}}
	if r.Float() >= 0.5 {
		p.how.Mirror = structure.FrontBack
	}
	p.at = geom.BlockPos{X: s.x << 4, Z: s.z << 4}
	p.at.Y = p.rest(s)
	p.box = p.how.box(size, p.at)
	return p.at, func() []Piece {
		p.cold = setup.Cold && s.land.Cold(p.at.X, p.at.Y, p.at.Z)
		return []Piece{p}
	}, true
}

// gatePiece is a portal.
type gatePiece struct {
	of           *gates
	setup        *gateSetup
	file         *gateFile
	how          posture
	at           geom.BlockPos
	box          Box
	pocket, cold bool
}

// middle returns the column in the middle of a box.
func middle(b Box) (x, z int32) { return b.X0 + (b.X1-b.X0+1)/2, b.Z0 + (b.Z1-b.Z0+1)/2 }

// rest finds the height of a portal. It begins at a height that hangs on the way it stands, and goes down until three of its corners have
// something.
func (p *gatePiece) rest(s *site) int32 {
	b, l, tall := p.how.box(p.file.bare.t.Size, p.at), s.land, p.file.bare.t.Size.Y
	mx, mz := middle(b)
	lowest := s.Bottom + 15
	between := func(low, high int32) int32 {
		if high <= low {
			return high
		}
		return random.Between(s.r, low, high)
	}
	y, floor := int32(0), false
	switch p.setup.Placement {
	case "on_land_surface":
		y = l.Free(mx, mz, false) - 1
	case "on_ocean_floor":
		y, floor = l.Free(mx, mz, true)-1, true
	case "partly_buried":
		y = l.Free(mx, mz, false) - tall + 1 + s.r.IntN(7)
	case "underground":
		y = between(lowest, l.Free(mx, mz, false)-1-tall)
	case "in_mountain":
		y = between(70, l.Free(mx, mz, false)-1-tall)
	case "in_nether":
		switch {
		case p.pocket: // the files of the game have it before 26.3 only; 26.4.1 does the same with such a file (ost_port.py)
			y = between(32, 100)
		case s.r.Float() < 0.5:
			y = 27 + s.r.IntN(3)
		default:
			y = between(29, 100)
		}
	}
	for ; y > lowest; y-- {
		n := 0
		for _, c := range [4][2]int32{{b.X0, b.Z0}, {b.X1, b.Z0}, {b.X0, b.Z1}, {b.X1, b.Z1}} {
			if m := l.At(c[0], y, c[1]); m == Ground || m == Fluid && !floor {
				n++
			}
		}
		if n >= 3 {
			break
		}
	}
	return y
}

func (p *gatePiece) Box() Box { return p.box }

func (p *gatePiece) Save() *nbt.Compound {
	mirror := "NONE"
	if p.how.Mirror != structure.Unmirrored {
		mirror = "FRONT_BACK"
	}
	of := nbt.NewCompound().Put("air_pocket", flag(p.pocket)).Put("cold", flag(p.cold)).Put("mossiness", p.setup.Moss).Put("overgrown", flag(p.setup.Overgrown)).
		Put("replace_with_blackstone", flag(p.setup.Black)).Put("vines", flag(p.setup.Vines))
	return nbt.NewCompound().Put("id", "minecraft:rupo").Put("BB", p.box.save()).Put("O", int32(2)).Put("GD", int32(0)).
		Put("TPX", p.at.X).Put("TPY", p.at.Y).Put("TPZ", p.at.Z).Put("Template", p.file.bare.t.id).
		Put("Rotation", turnNames[p.how.Turn]).Put("Mirror", mirror).Put("VerticalPlacement", p.setup.Placement).Put("Properties", of)
}

// place lets the chunk in which the middle lies put the whole portal down, with all that is around it.
func (p *gatePiece) place(j *job) {
	mx, mz := middle(p.box)
	if mx>>4 != j.a.X || mz>>4 != j.a.Z {
		return
	}
	own := j.box
	j.box.X0, j.box.Z0, j.box.X1, j.box.Z1 = own.X0-16, own.Z0-16, own.X1+16, own.Z1+16
	s := p.file.bare
	if p.pocket {
		s = p.file.hollow
	}
	way := int(p.how.Turn)
	if p.how.Mirror != structure.Unmirrored {
		way += 4
	}
	j.ink.years = years{p: p, j: j, way: way, floor: p.setup.Placement == "on_ocean_floor"}
	j.press(s, p.how, p.at, 1, nil, &j.ink.years)
	p.spread(j, mx, mz)
	p.sink(j)
	p.cover(j)
	j.box = own
}

// years is what time does to the blocks of a portal.
type years struct {
	p     *gatePiece
	j     *job
	way   int
	floor bool // below the sea there is no lava
}

// change returns what a block of the file has become. In lava nothing comes but full blocks (tem_port37.py: 250 others left the lava, 3 169
// full ones came).
func (o *years) change(x, y, z int32, kind uint16, as inkedAs) (inkedAs, bool) {
	p, b := o.p, &o.p.of.blocks
	if int(kind) >= len(p.file.bare.t.Palettes[0]) { // what a jigsaw block leaves
		return as, true
	}
	here := o.j.a.Get(x, y, z)
	if b.lasts.Has(here) { // bedrock stayed 25 893 times, and the chest of a portal that was there before 69 times of 69
		return as, false
	}
	to, moss := as.state, p.setup.Moss
	r := &o.j.ink.rng
	r.SetSeed(random.BlockSeed(x, y, z))
	switch p.file.fates[kind] {
	case gold:
		if r.Float() < 0.3 {
			to = o.j.a.Air
		}
	case lava:
		switch {
		case o.floor:
			to = b.magma
		case p.cold:
			to = b.netherrack
		case r.Float() < 0.2:
			to = b.magma
		}
	case rack:
		if !p.cold && r.Float() < 0.07 {
			to = b.magma
		}
	case obsidian:
		if r.Float() < 0.15 {
			to = b.crying
		}
	case brick:
		if r.Float() >= 0.5 {
			break
		}
		half := func() int {
			if r.Float() < 0.5 {
				return 1
			}
			return 0
		}
		plain := b.plain[o.way][r.IntN(4)][half()]
		mossy := b.mossy[o.way][r.IntN(4)][half()]
		switch old, first := r.Float() < moss, r.Float() < 0.5; {
		case old && first:
			to = b.mossyBricks
		case old:
			to = mossy
		case first:
			to = b.cracked
		default:
			to = plain
		}
	case stair:
		if r.Float() >= 0.5 {
			break
		}
		switch old, first := r.Float() < moss, r.Float() < 0.5; {
		case old && first:
			to = b.mossyStairs[to]
		case old:
			to = b.mossySlab
		case first:
			to = b.stoneSlab
		default:
			to = b.brickSlab
		}
	case slab:
		if r.Float() < moss {
			to = b.mossySlabs[to]
		}
	case wall:
		if r.Float() < moss {
			to = b.mossyWalls[to]
		}
	}
	if p.setup.Black {
		to = b.black[to]
	}
	if o.j.p.Data.States[to].Flags&registry.FullCollision == 0 && o.j.a.Table.Liquid(o.j.a.Fluid(here).Block) == block.Lava {
		to = b.lava // put down anew, as the game looks at it again
	}
	if to == as.state {
		return as, true
	}
	return o.j.p.inkedAs(to), true
}

// spread turns the ground around the middle to netherrack, the less the farther away it is.
func (p *gatePiece) spread(j *job, mx, mz int32) {
	r := j.r
	near := r.IntN(max(1, 8-((p.box.X1-p.box.X0+1)+(p.box.Z1-p.box.Z0+1))/2/2))
	for x := mx - int32(len(ring)); x <= mx+int32(len(ring)); x++ {
		for z := mz - int32(len(ring)); z <= mz+int32(len(ring)); z++ {
			d := max(x-mx, mx-x) + max(z-mz, mz-z) + near
			if int(d) >= len(ring) || r.Double() >= ring[d] {
				continue
			}
			y := j.a.Height(feature.SurfaceOfGround, x, z) - 1
			switch p.setup.Placement {
			case "on_land_surface":
			case "on_ocean_floor":
				y = j.a.Height(feature.FloorOfGround, x, z) - 1
			default:
				y = min(y, p.box.Y0)
			}
			if y-p.box.Y0 > 3 || p.box.Y0-y > 3 || p.spares(j.a.Get(x, y, z)) {
				continue
			}
			p.rack(j, x, y, z)
			if p.setup.Overgrown {
				p.leaf(j, x, y, z)
			}
			p.drip(j, x, y-1, z)
		}
	}
}

// spares reports whether netherrack does not cover a block.
func (p *gatePiece) spares(s uint16) bool {
	if p.setup.Placement == "in_nether" {
		return p.of.blocks.spared[1].Has(s)
	}
	return p.of.blocks.spared[0].Has(s)
}

// rack puts netherrack down, or sometimes magma.
func (p *gatePiece) rack(j *job, x, y, z int32) {
	s := p.of.blocks.netherrack
	if !p.cold && j.r.Float() < 0.07 {
		s = p.of.blocks.magma
	}
	j.a.Set(x, y, z, s)
}

// drip puts netherrack down and goes on below it, each time by one half, for eight blocks at most. Where something is spared no number is drawn for what would come there. Before 26.3
// nothing was spared, not even air: so all of 18 portals of the nether are right, and 13 otherwise (ost_gate.py).
func (p *gatePiece) drip(j *job, x, y, z int32) {
	for n := 8; ; n-- {
		if p.of.blocks.deep || !p.spares(j.a.Get(x, y, z)) {
			p.rack(j, x, y, z)
		}
		if n == 0 || j.r.Float() >= 0.5 {
			return
		}
		y--
	}
}

// sink lets what stands on netherrack inside of the portal go deeper.
func (p *gatePiece) sink(j *job) {
	b := p.box
	for x := b.X0 + 1; x < b.X1; x++ {
		for z := b.Z0 + 1; z < b.Z1; z++ {
			if j.a.Get(x, b.Y0, z) == p.of.blocks.netherrack {
				p.drip(j, x, b.Y0-1, z)
			}
		}
	}
}

// cover grows vines and leaves on all blocks of the portal.
func (p *gatePiece) cover(j *job) {
	b := p.box
	if !p.setup.Vines && !p.setup.Overgrown {
		return
	}
	for z := b.Z0; z <= b.Z1; z++ {
		for y := b.Y0; y <= b.Y1; y++ {
			for x := b.X0; x <= b.X1; x++ {
				if p.setup.Vines {
					p.vine(j, x, y, z)
				}
				if p.setup.Overgrown {
					p.leaf(j, x, y, z)
				}
			}
		}
	}
}

// leaf puts leaves on netherrack below air. The number is drawn for every block.
func (p *gatePiece) leaf(j *job, x, y, z int32) {
	if j.r.Float() < 0.5 && j.a.Get(x, y, z) == p.of.blocks.netherrack && j.a.Get(x, y+1, z) == j.a.Air {
		j.a.Set(x, y+1, z, p.of.blocks.leaves)
	}
}

// vine hangs vines on one side of a block, when they find a hold there and there is air. Leaves carry most of them.
func (p *gatePiece) vine(j *job, x, y, z int32) {
	s := j.a.Get(x, y, z)
	if j.a.IsAir(s) || j.a.Block(s) == j.a.Block(p.of.blocks.vines[geom.North]) {
		return
	}
	side := [4]geom.Face{geom.North, geom.East, geom.South, geom.West}[j.r.IntN(4)]
	at := block.Next(geom.BlockPos{X: x, Y: y, Z: z}, side)
	if j.a.IsAir(j.a.Get(at.X, at.Y, at.Z)) && j.a.Clings(at.X, at.Y, at.Z, block.Opposite(side)) {
		j.a.Set(at.X, at.Y, at.Z, p.of.blocks.vines[block.Opposite(side)])
	}
}
