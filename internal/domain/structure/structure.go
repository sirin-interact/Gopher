// Package structure reads and writes structures: blocks and entities in files that can be put down anywhere.
package structure

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// shortStates is the data version from which on saved states are written as id and properties.
const shortStates = 5006

const (
	largest   = 256 << 20 // bytes of an unpacked file
	mostCells = 1 << 24
)

// Structure never changes once somebody else has it.
type Structure struct {
	Size     geom.BlockPos
	Cells    []Cell
	Palettes [][]registry.State // one is chosen by chance
	Bodies   []Body
	Unknown  int // entries of the palettes that this version does not know, which are air
	Renamed  int // entries that were called something else in an earlier version
}

// renamed has the blocks of 1.13 and later that got another name and nothing else.
var renamed = map[key.Key]key.Key{
	"minecraft:grass": "minecraft:short_grass", "minecraft:grass_path": "minecraft:dirt_path", "minecraft:chain": "minecraft:iron_chain",
}

// Cell is a block. Data belongs to its block entity and may be nil.
type Cell struct {
	At   geom.BlockPos
	Kind int32 // index into each palette
	Data *nbt.Compound
}

// Body is an entity.
type Body struct {
	At   geom.Vec3
	Data *nbt.Compound
}

// HasData reports whether there is more in it than plain blocks.
func (s *Structure) HasData() bool {
	return len(s.Bodies) > 0 || slices.ContainsFunc(s.Cells, func(c Cell) bool { return c.Data != nil })
}

// Unpack reads the file of a structure, packed or not.
func Unpack(file []byte) (*nbt.Compound, error) {
	file, err := gunzip(file)
	if err != nil {
		return nil, err
	}
	_, c, err := nbt.Decode(file)
	return c, err
}

// Load is Unpack and Read in one. It does not make a value of its own for each of the thousands of blocks, as long as they are written as the game does.
func Load(d *registry.Data, file []byte) (*Structure, error) {
	file, err := gunzip(file)
	if err != nil {
		return nil, err
	}
	if rest, cells, ok := plainCells(file); ok {
		return read(d, rest, cells)
	}
	_, c, err := nbt.Decode(file)
	if err != nil {
		return nil, err
	}
	return Read(d, c)
}

// plainCells reads the blocks of a file, and everything else as it is. It gives up when one is written in another way than the game does, and for a damaged file.
func plainCells(file []byte) (rest *nbt.Compound, cells []Cell, ok bool) {
	r := nbt.NewReader(file)
	if k, _ := r.Next(); k != nbt.CompoundKind {
		return nil, nil, false
	}
	rest = nbt.NewCompound()
	for k, name := r.Next(); k != nbt.End; k, name = r.Next() {
		if name != "blocks" {
			v := r.Value(k)
			if r.Err() != nil {
				return nil, nil, false
			}
			rest.Put(name, v)
			continue
		}
		if k != nbt.ListKind || cells != nil {
			return nil, nil, false
		}
		of, n := r.ListHeader()
		if of != nbt.CompoundKind && n > 0 || n > mostCells {
			return nil, nil, false
		}
		cells = make([]Cell, 0, min(n, r.Remaining()/8))
		for range n {
			c, fine := plainCell(r)
			if !fine {
				return nil, nil, false
			}
			cells = append(cells, c)
		}
	}
	return rest, cells, r.Err() == nil && cells != nil
}

func plainCell(r *nbt.Reader) (c Cell, ok bool) {
	const at, kind, data = 1, 2, 4
	had := 0
	for k, name := r.NextKey(); k != nbt.End; k, name = r.NextKey() {
		part := 0
		switch string(name) {
		case "pos":
			if k != nbt.ListKind {
				return c, false
			}
			if of, n := r.ListHeader(); of != nbt.Int || n != 3 {
				return c, false
			}
			part, c.At = at, geom.BlockPos{X: r.Int(), Y: r.Int(), Z: r.Int()}
		case "state":
			if k != nbt.Int {
				return c, false
			}
			part, c.Kind = kind, r.Int()
		case "nbt":
			if k != nbt.CompoundKind {
				return c, false
			}
			c.Data, _ = r.Value(k).(*nbt.Compound)
			part = data
		}
		if part == 0 || had&part != 0 {
			return c, false
		}
		had |= part
	}
	return c, had&(at|kind) == at|kind && r.Err() == nil
}

func gunzip(file []byte) ([]byte, error) {
	if bytes.HasPrefix(file, []byte{0x1F, 0x8B}) {
		z, err := gzip.NewReader(bytes.NewReader(file))
		if err != nil {
			return nil, err
		}
		if file, err = io.ReadAll(io.LimitReader(z, largest+1)); err != nil {
			return nil, err
		}
		if len(file) > largest {
			return nil, errors.New("the file is too large")
		}
	}
	return file, nil
}

// Version returns the data version a structure was saved with. Very old files have none.
func Version(c *nbt.Compound) int32 {
	v, _ := c.Int32("DataVersion")
	return v
}

func ints(c *nbt.Compound, name string) (p geom.BlockPos, ok bool) {
	v, _ := c.Get(name)
	switch l := nbt.Unwrap(v).(type) {
	case []int32:
		if ok = len(l) == 3; ok {
			p = geom.BlockPos{X: l[0], Y: l[1], Z: l[2]}
		}
	case *nbt.List:
		if ok = l.Len() == 3; ok {
			for i, to := range [...]*int32{&p.X, &p.Y, &p.Z} {
				n, is := nbt.AsInt64(l.Items[i])
				*to, ok = int32(n), ok && is
			}
		}
	}
	return p, ok
}

// Read understands every spelling of states. Blocks it does not know become air.
func Read(d *registry.Data, c *nbt.Compound) (*Structure, error) { return read(d, c, nil) }

// read takes the blocks from cells, if they have been read already.
func read(d *registry.Data, c *nbt.Compound, known []Cell) (*Structure, error) {
	s := &Structure{}
	size, ok := ints(c, "size")
	if !ok || size.X < 0 || size.Y < 0 || size.Z < 0 {
		return nil, errors.New("it has no valid size")
	}
	s.Size = size
	var palettes []*nbt.List
	if many, _ := c.List("palettes"); many.Len() > 0 {
		for _, v := range many.Items {
			if l, ok := nbt.Unwrap(v).(*nbt.List); ok {
				palettes = append(palettes, l)
			}
		}
	} else if one, ok := c.List("palette"); ok {
		palettes = append(palettes, one)
	}
	kinds := math.MaxInt32
	for _, p := range palettes {
		states := make([]registry.State, p.Len())
		for i, v := range p.Items {
			known, old := false, false
			if states[i], known, old = readState(d, nbt.Unwrap(v)); !known {
				s.Unknown++
			} else if old {
				s.Renamed++
			}
		}
		s.Palettes = append(s.Palettes, states)
		kinds = min(kinds, len(states))
	}
	if len(known) > 0 && len(s.Palettes) == 0 {
		return nil, errors.New("it has blocks but no palette")
	}
	for i := range known {
		if k := known[i].Kind; k < 0 || int(k) >= kinds {
			return nil, fmt.Errorf("block %d is damaged", i)
		}
	}
	cells, _ := c.List("blocks")
	if cells.Len() > 0 && len(s.Palettes) == 0 {
		return nil, errors.New("it has blocks but no palette")
	}
	if cells.Len() > mostCells {
		return nil, fmt.Errorf("it has %d blocks, more than %d", cells.Len(), mostCells)
	}
	if s.Cells = known; known == nil {
		s.Cells = make([]Cell, 0, cells.Len())
	}
	for i := range cells.Len() {
		v, _ := nbt.Unwrap(cells.Items[i]).(*nbt.Compound)
		at, ok := ints(v, "pos")
		kind, _ := v.Int32("state")
		if !ok || kind < 0 || int(kind) >= kinds {
			return nil, fmt.Errorf("block %d is damaged", i)
		}
		data, _ := v.Compound("nbt")
		s.Cells = append(s.Cells, Cell{at, kind, data})
	}
	bodies, _ := c.List("entities")
	for i := range bodies.Len() {
		v, _ := nbt.Unwrap(bodies.Items[i]).(*nbt.Compound)
		at, _ := v.List("pos")
		data, ok := v.Compound("nbt")
		if at.Len() != 3 || !ok {
			continue
		}
		b := Body{Data: data}
		for i, to := range [...]*float64{&b.At.X, &b.At.Y, &b.At.Z} {
			*to, _ = nbt.AsFloat64(at.Items[i])
		}
		s.Bodies = append(s.Bodies, b)
	}
	return s, nil
}

func readState(d *registry.Data, v any) (s registry.State, known, old bool) {
	name, plain := v.(string)
	var props *nbt.Compound
	if !plain {
		c, _ := v.(*nbt.Compound)
		if name, plain = c.String("Name"); plain {
			props, _ = c.Compound("Properties")
		} else {
			name, _ = c.String("id")
			props, _ = c.Compound("properties")
		}
	}
	blocks := d.Reg["minecraft:block"]
	id := blocks.ID(key.Key(name))
	if id == registry.None {
		if id = blocks.ID(key.MC(name)); id == registry.None {
			if id = blocks.ID(renamed[key.Key(name)]); id == registry.None {
				return 0, false, false
			}
			old = true
		}
	}
	b := &d.Blocks[id]
	s = b.Default
	for name, v := range props.All() {
		if word, ok := v.(string); ok {
			s, _ = b.With(s, name, word)
		}
	}
	return s, true, old
}

func writeState(d *registry.Data, s registry.State) any {
	b := d.BlockOf(s)
	id, properties := "Name", "Properties"
	if d.Version.Data >= shortStates {
		if s == b.Default {
			return string(b.Key)
		}
		id, properties = "id", "properties"
	}
	c := nbt.NewCompound().Put(id, string(b.Key))
	if len(b.Props) > 0 {
		props := nbt.NewCompound()
		for i := range b.Props {
			props.Put(b.Props[i].Name, b.Props[i].Values[b.Index(s, i)])
		}
		c.Put(properties, props)
	}
	return c
}

// listOf makes a list of names and compounds, in which names have to be compounds as well when there are both.
func listOf(states []any) *nbt.List {
	mixed := slices.ContainsFunc(states, func(v any) bool { _, ok := v.(*nbt.Compound); return ok })
	if !mixed {
		return nbt.NewList(nbt.String, states...)
	}
	for i, v := range states {
		if _, ok := v.(string); ok {
			states[i] = nbt.NewCompound().Put("", v)
		}
	}
	return nbt.NewList(nbt.CompoundKind, states...)
}

func whole(p geom.BlockPos) *nbt.List { return nbt.NewList(nbt.Int, p.X, p.Y, p.Z) }

// Write returns the content of a file.
func Write(d *registry.Data, s *Structure, author string) *nbt.Compound {
	c := nbt.NewCompound().Put("DataVersion", d.Version.Data)
	if author != "" {
		c.Put("author", author)
	}
	c.Put("size", whole(s.Size))
	palettes := make([]any, len(s.Palettes))
	for i, p := range s.Palettes {
		states := make([]any, len(p))
		for i, state := range p {
			states[i] = writeState(d, state)
		}
		palettes[i] = listOf(states)
	}
	switch len(palettes) {
	case 0:
		c.Put("palette", nbt.NewList(nbt.CompoundKind))
	case 1:
		c.Put("palette", palettes[0])
	default:
		c.Put("palettes", nbt.NewList(nbt.ListKind, palettes...))
	}
	cells := make([]any, len(s.Cells))
	for i, x := range s.Cells {
		cell := nbt.NewCompound().Put("pos", whole(x.At)).Put("state", x.Kind)
		if x.Data != nil {
			cell.Put("nbt", x.Data)
		}
		cells[i] = cell
	}
	bodies := make([]any, len(s.Bodies))
	for i, x := range s.Bodies {
		in := geom.BlockPos{X: int32(math.Floor(x.At.X)), Y: int32(math.Floor(x.At.Y)), Z: int32(math.Floor(x.At.Z))}
		bodies[i] = nbt.NewCompound().Put("pos", nbt.NewList(nbt.Double, x.At.X, x.At.Y, x.At.Z)).Put("blockPos", whole(in)).Put("nbt", x.Data)
	}
	return c.Put("blocks", nbt.NewList(nbt.CompoundKind, cells...)).Put("entities", nbt.NewList(nbt.CompoundKind, bodies...))
}

// Pack makes the file of a structure.
func Pack(c *nbt.Compound) ([]byte, error) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if _, err := z.Write(nbt.Encode(nil, "", c)); err != nil {
		return nil, err
	}
	err := z.Close()
	return b.Bytes(), err
}
