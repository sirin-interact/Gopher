// Package building makes structures: where they begin, of which pieces they are, and what each piece puts into a chunk.
package building

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// ErrUnsupported is what every error about something wraps that this package does not know, such as a new type of structure.
var ErrUnsupported = errors.New("not supported")

const biomeKey key.Key = "minecraft:worldgen/biome"

// Files finds the files of data packs. The kind is a folder below worldgen, ids have a namespace.
type Files interface {
	JSON(kind, id string) ([]byte, error)
	Structure(id string) ([]byte, error) // the file with the blocks
}

// Land is what a structure asks about the land before there is any.
type Land interface {
	// Biome returns the biome of a cell of four blocks.
	Biome(x, y, z int32) uint16
	// Squares returns what writes the biomes of a square of cells at the height 0 from a corner on, by z and then x, as a search finds them that looks at one cell after the other. It has
	// memory of its own, so that several goroutines can have one each.
	Squares() func(x, z, wide int32, out []uint16)
	// Free returns the first height above the ground of a column. With floor water counts as nothing.
	Free(x, z int32, floor bool) int32
	// At returns what will be at a place before the surface and the caves are made.
	At(x, y, z int32) Matter
	// Cold reports whether it snows at a place.
	Cold(x, y, z int32) bool
}

// Matter is what the land has at a place.
type Matter uint8

const (
	Air Matter = iota
	Fluid
	Ground
)

// Piece is a part of a structure.
type Piece interface {
	Box() Box
	Save() *nbt.Compound // as chunks have it
}

// Start is a structure with all its pieces, in the chunk where it begins.
type Start struct {
	ID     string
	Number int32 // of the kind among all of its step
	X, Z   int32 // the chunk
	Pieces []Piece
	Box    Box // around all pieces, and what the land changes for them

	kind *kind
}

func (s *Start) adapts() bool { return s.kind.adapts != "" && s.kind.adapts != "none" }

// Touches reports whether a chunk has something of the structure.
func (s *Start) Touches(cx, cz int32) bool {
	return s.Box.X1 >= cx<<4 && s.Box.X0 <= cx<<4+15 && s.Box.Z1 >= cz<<4 && s.Box.Z0 <= cz<<4+15
}

// Save returns the structure as the chunk in which it begins has it.
func (s *Start) Save() *nbt.Compound {
	pieces := nbt.NewList(nbt.CompoundKind)
	for _, p := range s.Pieces {
		pieces.Append(p.Save())
	}
	return nbt.NewCompound().Put("ChunkX", s.X).Put("ChunkZ", s.Z).Put("references", int32(0)).Put("Children", pieces)
}

// Options describes a dimension.
type Options struct {
	Seed           int64
	Data           *registry.Data
	Files          Files
	Book           *feature.Book
	Bottom, Height int32
	Deep           int32 // how high the ground can be at most, from the bottom
	SeaLevel       int32
	Biomes         func(uint16) bool // whether the dimension has a biome
	Unfinished     bool              // also takes structures that are not the same as in the game yet
}

// Planner finds the structures of a dimension. It does not change, so many goroutines may use it.
type Planner struct {
	Options
	seed      int64
	book      *feature.Book
	sets      []*set
	pools     map[string]*pool
	templates map[string]*template
	rough     string // the kinds that are not finished, with what is wrong
	lone      bool   // see Rough
	lists     map[string][]processor
	words     map[string]int32 // the numbers of the names of joints
	fresh     []*element       // of pools, until all pools behind them are read

	gates *gateKind // once a portal was read

	data map[string]*nbt.Compound // of the blocks of files, until all are read
	room []byte                   // for what they say

	steps                       []([]string) // the names of the structures of each step of the decoration, by their numbers
	known                       palette      // the blocks that the structures place by name
	jigsaws, containers, chests *feature.Set
	mayWet                      []bool       // by state: the block may hold water
	wettable                    []uint16     // by state: what it becomes when water is put on it
	soft                        *feature.Set // what structures may replace on their way down
	falls                       *feature.Set
	restless                    *feature.Restless
	sinks                       *feature.Set // what an ocean ruin sinks through: air, all that holds water, and ice
	rocks                       *feature.Set // where a buried chest comes to rest
	unsure                      *feature.Set // blocks that fit themselves to their neighbours when the chunk is done
	mines                       mineBlocks
	void                        uint16
	lot                         int64     // the first number of the seed of the world, which goes into the streams of places
	looking                     [6]uint16 // chests, by the side to which they look
	noMarkers, noAir            processor
	marked, airOnly             []processor // the two above, each as a list of its own
}

// set is a group of structures of which one comes at each place.
type set struct {
	id        string
	placement placement
	entries   []setEntry
	total     int32
}

type setEntry struct {
	kind   *kind
	weight int32
}

// kind is one file of a structure.
type kind struct {
	id     string
	biomes []bool // where it may be
	step   string
	adapts string // how the land fits itself to it
	layout layout // nil when it is in none of the biomes of the dimension
}

// layout finds the pieces of one type of structure.
type layout interface {
	// find returns the place where the biome counts and what makes the pieces after that, or false for no structure.
	find(s *site) (at geom.BlockPos, build func() []Piece, ok bool)
}

// site is a chunk where a structure is about to begin.
type site struct {
	*Planner
	land Land
	r    *random.WorldGen
	x, z int32 // the chunk
}

// layouts has a reader for each type of structure.
var layouts = map[string]func(p *Planner, raw json.RawMessage) (layout, error){}

// NewPlanner reads the sets of structures with these names, in the order in which the game has them.
func NewPlanner(o Options, sets []string) (*Planner, error) {
	p := &Planner{Options: o, seed: o.Seed, pools: map[string]*pool{}, templates: map[string]*template{}, words: map[string]int32{}, lists: map[string][]processor{}, book: o.Book}
	p.lot = random.NewLegacy(o.Seed).Long()
	if err := p.learn(); err != nil {
		return nil, err
	}
	kinds := map[string]*kind{}
	byID := map[string]*set{}
	var ids []string // of those that the dimension can have
	for _, id := range sets {
		raw, err := o.Files.JSON("structure_set", id)
		if err != nil {
			return nil, err
		}
		var f struct {
			Placement  json.RawMessage
			Structures []struct {
				Structure string
				Weight    int32
			}
		}
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		s := &set{id: id}
		if s.placement, err = p.placement(f.Placement); err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		byID[id] = s
		somewhere := false
		for _, e := range f.Structures {
			k := kinds[e.Structure]
			if k == nil {
				if k, err = p.kind(e.Structure, false); err != nil {
					return nil, err
				}
				kinds[e.Structure] = k
			}
			s.entries = append(s.entries, setEntry{k, e.Weight})
			s.total += e.Weight
			if k.layout != nil {
				ids, somewhere = append(ids, k.id), true
			}
		}
		if somewhere {
			p.sets = append(p.sets, s)
		}
	}
	if p.rough, p.lone = rough(ids); p.rough != "" && !o.Unfinished {
		return nil, fmt.Errorf("%w: structures that are not the same as in the game yet: %s", feature.ErrUnsupported, p.rough)
	}
	for _, s := range byID {
		if at, ok := s.placement.(*spread); ok && at.exclusion != nil {
			other := byID[at.exclusion.set]
			if other == nil {
				return nil, fmt.Errorf("%s keeps away from %s, which is not there", s.id, at.exclusion.set)
			}
			at.exclusion.other = other.placement
		}
	}
	p.data, p.room, p.templates = nil, nil, map[string]*template{} // what is left belongs to the structures
	return p, nil
}

// Structure reads one file of a structure and gives the biomes that it may be in, by number in the registry of the biomes of the data.
// An error that wraps ErrUnsupported says what this package does not know about it.
func (p *Planner) Structure(id string) ([]bool, error) {
	k, err := p.kind(id, true)
	if err != nil {
		return nil, err
	}
	return k.biomes, nil
}

// kind reads the file of a structure. What it is made of, which may be hundreds of files, is left out when no biome of the dimension has it and nobody wants it anyway.
func (p *Planner) kind(id string, anyway bool) (*kind, error) {
	raw, err := p.Files.JSON("structure", id)
	if err != nil {
		return nil, err
	}
	var f struct {
		Type   string
		Biomes json.RawMessage
		Step   string
		Adapts string `json:"terrain_adaptation"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	k := &kind{id: id, step: f.Step, adapts: f.Adapts}
	if k.biomes, err = p.biomes(f.Biomes); err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	here := anyway
	for b, in := range k.biomes {
		here = here || in && p.Options.Biomes(uint16(b))
	}
	if !here {
		return k, nil
	}
	read := layouts[strings.TrimPrefix(f.Type, "minecraft:")]
	if read == nil {
		return nil, fmt.Errorf("%w: %s is a %s", ErrUnsupported, id, f.Type)
	}
	if k.layout, err = read(p, raw); err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	return k, nil
}

// step returns the step of the decoration in which a structure comes.
func (p *Planner) step(id string) (int, error) {
	raw, err := p.Files.JSON("structure", id)
	if err != nil {
		return 0, err
	}
	var f struct{ Step string }
	if err := json.Unmarshal(raw, &f); err != nil {
		return 0, fmt.Errorf("%s: %w", id, err)
	}
	n, ok := stepNames[f.Step]
	if !ok {
		return 0, fmt.Errorf("%w: %s comes with %q", ErrUnsupported, id, f.Step)
	}
	return n, nil
}

// biomes reads one biome, a list of them or a tag.
func (p *Planner) biomes(raw json.RawMessage) ([]bool, error) {
	reg := p.Data.Reg[biomeKey]
	if reg == nil {
		return nil, errors.New("there are no biomes")
	}
	of := make([]bool, len(reg.Keys))
	var names []string
	var one string
	if json.Unmarshal(raw, &one) == nil {
		names = []string{one}
	} else if err := json.Unmarshal(raw, &names); err != nil {
		return nil, err
	}
	for _, n := range names {
		if strings.HasPrefix(n, "#") {
			ids, ok := p.Data.TagsOf(biomeKey)[key.Key(n[1:])]
			if !ok {
				return nil, fmt.Errorf("there is no tag %s", n)
			}
			for _, id := range ids {
				of[id] = true
			}
			continue
		}
		id := reg.ID(key.Key(n))
		if id == registry.None {
			return nil, fmt.Errorf("there is no biome %s", n)
		}
		of[id] = true
	}
	return of, nil
}

// Prepare finds the places that depend on the biomes of the whole world. It has to be called once before Starts.
func (p *Planner) Prepare(land Land) {
	for _, s := range p.sets {
		if r, ok := s.placement.(*rings); ok {
			r.measure(land)
		}
	}
}

// Starts returns the structures that begin in a chunk.
func (p *Planner) Starts(land Land, x, z int32) []*Start {
	var l []*Start
	for _, s := range p.sets {
		if s.placement.begins(x, z) {
			if made := p.begin(s, land, x, z); made != nil {
				l = append(l, made)
			}
		}
	}
	return l
}

// begin tries the structures of a set until one fits.
func (p *Planner) begin(s *set, land Land, x, z int32) (made *Start) {
	p.choose(s, x, z, func(k *kind) bool {
		made = p.try(k, land, x, z)
		return made != nil
	})
	return made
}

// named returns the name of what begin would make, without putting its pieces together where it is sure that there are some.
func (p *Planner) named(s *set, land Land, x, z int32) (id string, ok bool) {
	p.choose(s, x, z, func(k *kind) bool {
		build, fits := p.fits(k, land, x, z)
		if _, sure := k.layout.(*jigsaw); fits && (sure || len(build()) > 0) {
			id, ok = k.id, true
		}
		return ok
	})
	return id, ok
}

// choose goes through the structures of a set in the order of chance until one fits.
func (p *Planner) choose(s *set, x, z int32, fits func(*kind) bool) {
	if len(s.entries) == 1 {
		fits(s.entries[0].kind)
		return
	}
	r := random.NewWorldGen(random.NewLegacy(0))
	r.SetLargeFeatureSeed(p.seed, x, z)
	left, total := append([]setEntry(nil), s.entries...), s.total
	for len(left) > 0 {
		k, i := r.IntN(total), 0
		for ; i < len(left)-1; i++ {
			if k -= left[i].weight; k < 0 {
				break
			}
		}
		if fits(left[i].kind) {
			return
		}
		total -= left[i].weight
		left = append(left[:i], left[i+1:]...)
	}
}

// fits returns what makes the pieces of a structure when it may begin in a chunk.
func (p *Planner) fits(k *kind, land Land, x, z int32) (build func() []Piece, ok bool) {
	if k.layout == nil {
		return nil, false
	}
	s := &site{Planner: p, land: land, r: random.NewWorldGen(random.NewLegacy(0)), x: x, z: z}
	s.r.SetLargeFeatureSeed(p.seed, x, z)
	at, build, ok := k.layout.find(s)
	return build, ok && k.biomes[land.Biome(at.X>>2, at.Y>>2, at.Z>>2)]
}

func (p *Planner) try(k *kind, land Land, x, z int32) *Start {
	build, ok := p.fits(k, land, x, z)
	if !ok {
		return nil
	}
	return start(k, build(), x, z)
}

// start makes a structure of its pieces, or nil when there are none.
func start(k *kind, pieces []Piece, x, z int32) *Start {
	if len(pieces) == 0 {
		return nil
	}
	made := &Start{ID: k.id, X: x, Z: z, Pieces: pieces, Box: encase(pieces), kind: k}
	if made.adapts() {
		b := &made.Box
		*b = Box{b.X0 - near, b.Y0 - near, b.Z0 - near, b.X1 + near, b.Y1 + near, b.Z1 + near}
	}
	return made
}

// stream returns the random numbers of the structures that begin in the chunk, from the first one on.
func (s *site) stream() *random.Legacy {
	r := random.NewLegacy(s.seed)
	a, b := r.Long(), r.Long()
	r.SetSeed(int64(s.x)*a ^ int64(s.z)*b ^ s.seed)
	return r
}

// template is a file with blocks, which many pieces share. It does not change once it is read.
type template struct {
	Size     geom.BlockPos
	Palettes [][]registry.State // one is chosen by chance
	Bodies   []structure.Body
	cells    blockList

	id      string
	jigsaws []jigsawCell // the jigsaw blocks with the states that they put in their place
	marks   []marked     // the cells that stand for something else, with what they are called
}

// marked is a block of a template that stands for something else when it is put down, with the name of it.
type marked struct {
	cell int32  // in the cells of the template
	name string // of what it stands for
}

// template reads a file once.
func (p *Planner) template(id string) (*template, error) {
	if t := p.templates[id]; t != nil {
		return t, nil
	}
	raw, err := p.Files.Structure(id)
	if errors.Is(err, fs.ErrNotExist) { // the game has pools with files that are not there, and goes on with nothing
		t := &template{id: id}
		p.templates[id] = t
		return t, nil
	}
	if err != nil {
		return nil, err
	}
	s, err := structure.Load(p.Data, raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	if len(s.Palettes) > 0 {
		arrange(s, p.Data)
	}
	t := &template{Size: s.Size, Palettes: s.Palettes, Bodies: s.Bodies, id: id, jigsaws: p.jigsawsOf(s), marks: marksOf(s)}
	if t.cells, err = p.cellsOf(s); err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	p.templates[id] = t
	return t, nil
}

// box returns what the template covers when it is turned and put to a place.
func (t *template) box(turn structure.Turn, at geom.BlockPos) Box {
	low, high := structure.Pose{Turn: turn}.Box(t.Size)
	return Box{at.X + low.X, at.Y + low.Y, at.Z + low.Z, at.X + high.X, at.Y + high.Y, at.Z + high.Z}
}

// jigsawsOf finds the jigsaw blocks of a template, with the state that each one puts in its place, which is read here and not while the
// blocks are put down.
func (p *Planner) jigsawsOf(s *structure.Structure) []jigsawCell {
	var l []jigsawCell
	for i := range s.Cells {
		c := &s.Cells[i]
		if c.Data == nil || !p.jigsaws.Has(uint16(s.Palettes[0][c.Kind])) {
			continue
		}
		one := jigsawCell{cell: int32(i), state: p.book.Facts.Air}
		if name, ok := c.Data.String("final_state"); ok {
			if k, err := p.finalState(name); err == nil {
				one.state = k
			}
		}
		l = append(l, one)
	}
	return l
}

// finalState reads what a jigsaw block puts in its place. The game does not look behind the first ]: a lamp of savannas has two of them up to 26.2, and the fence comes (7 of 7).
func (p *Planner) finalState(text string) (uint16, error) {
	if i := strings.IndexByte(text, ']'); i >= 0 {
		text = text[:i+1]
	}
	return p.book.Parse(text)
}

// marksOf finds the cells of a template that hold a name of something else, such as a chest or a mob.
func marksOf(s *structure.Structure) []marked {
	var l []marked
	for i := range s.Cells {
		if c := &s.Cells[i]; c.Data != nil {
			if name, ok := c.Data.String("metadata"); ok {
				l = append(l, marked{int32(i), name})
			}
		}
	}
	return l
}

func turned(t structure.Turn) structure.Pose { return structure.Pose{Turn: t} }

var turnNames = [4]string{"NONE", "CLOCKWISE_90", "CLOCKWISE_180", "COUNTERCLOCKWISE_90"}
