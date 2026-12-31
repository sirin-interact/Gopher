package building

import (
	"embed"
	"fmt"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

//go:embed shapes/*.txt
var drawings embed.FS

// shape is a piece that always looks the same. It comes from a drawing that was measured from chunks of the game and is ready to be copied
// into a chunk in each of the four directions.
type shape struct {
	views [4]view     // by quarter
	rows  []shapeRow  // that end where a number drawn from the seed of the piece says
	row   uint16      // what they are made of
	chest *shapeChest // or nil
}

type view struct {
	wide, tall, deep int32
	cells            []uint16   // by y, z and x
	below            [][2]int32 // where columns go down to the ground, by x and z
	column           uint16
	fits             [][3]int32 // blocks that fit themselves to their neighbours when the chunk is done
	wet              [][3]int32 // fluids that want to flow
	cages            [][3]int32 // spawners
}

type shapeRow struct {
	x, y  int32
	bound int32
}

type shapeChest struct {
	at    [3]int32
	flag  string // the piece has a chest when this field says so
	table string
}

// spot returns where a place of a drawing is in the box of a piece that looks into another direction.
func spot(way int, wide, deep, x, z int32) (int32, int32) {
	switch way {
	case 1:
		return deep - 1 - z, x
	case 2:
		return x, deep - 1 - z
	case 3:
		return z, x
	}
	return x, z
}

// poses turn the states of a drawing into each direction.
var poses = [4]structure.Pose{1: {Turn: structure.Clockwise}, 2: {Mirror: structure.LeftRight}, 3: {Mirror: structure.LeftRight, Turn: structure.Clockwise}}

// draw reads the drawings of a kind of structure.
func (p *Planner) draw(kind string) (map[string]*shape, error) {
	raw, err := drawings.ReadFile("shapes/" + kind + ".txt")
	if err != nil {
		return nil, err
	}
	all := map[string]*shape{}
	for _, text := range strings.Split(string(raw), "\npiece ")[1:] {
		id, s, err := p.shape(strings.Split(strings.TrimRight(text, "\n"), "\n"))
		if err != nil {
			return nil, fmt.Errorf("drawing of %s: %w", id, err)
		}
		all["minecraft:"+id] = s
	}
	return all, nil
}

func (p *Planner) shape(lines []string) (string, *shape, error) {
	var id string
	var wide, tall, deep int32
	if _, err := fmt.Sscan(lines[0], &id, &wide, &tall, &deep); err != nil {
		return id, nil, err
	}
	s := &shape{}
	marks := [256]uint16{'_': p.book.Air, '.': feature.Hole}
	cells := make([]uint16, 0, wide*tall*deep)
	var column uint16
	var below []string
	for i := 1; i < len(lines); i++ {
		word, rest, _ := strings.Cut(lines[i], " ")
		switch word {
		case "layer":
			for _, l := range lines[i+1 : i+1+int(deep)] {
				for k := range l {
					cells = append(cells, marks[l[k]])
				}
			}
			i += int(deep)
		case "below":
			state, err := p.book.Parse("minecraft:" + rest)
			if err != nil {
				return id, nil, err
			}
			column, below = state, lines[i+1:i+1+int(deep)]
			i += int(deep)
		case "rows":
			var err error
			if s.row, err = p.book.Parse("minecraft:" + rest); err != nil {
				return id, nil, err
			}
		case "row":
			var r shapeRow
			if _, err := fmt.Sscan(rest, &r.x, &r.y, &r.bound); err != nil {
				return id, nil, err
			}
			s.rows = append(s.rows, r)
		case "chest":
			c := &shapeChest{}
			if _, err := fmt.Sscan(rest, &c.at[0], &c.at[1], &c.at[2], &c.flag, &c.table); err != nil {
				return id, nil, err
			}
			s.chest = c
		default:
			state, err := p.book.Parse("minecraft:" + rest)
			if err != nil {
				return id, nil, err
			}
			marks[word[0]] = state
		}
	}
	if len(cells) != int(wide*tall*deep) {
		return id, nil, fmt.Errorf("%d places instead of %d", len(cells), wide*tall*deep)
	}
	for way := range s.views {
		s.views[way] = p.view(way, wide, tall, deep, cells, column, below)
	}
	return id, s, nil
}

// view turns a drawing.
func (p *Planner) view(way int, wide, tall, deep int32, cells []uint16, column uint16, below []string) view {
	v := view{wide: wide, tall: tall, deep: deep, cells: make([]uint16, len(cells)), column: column}
	if way&1 != 0 {
		v.wide, v.deep = deep, wide
	}
	for i, c := range cells {
		x, z, y := int32(i)%wide, int32(i)/wide%deep, int32(i)/(wide*deep)
		x, z = spot(way, wide, deep, x, z)
		if c != feature.Hole {
			c = uint16(poses[way].State(&p.Data.Turns, registry.State(c)))
			at := [3]int32{x, y, z}
			if p.unsure.Has(c) {
				v.fits = append(v.fits, at)
			}
			if p.book.Fluid(c).Amount > 0 {
				v.wet = append(v.wet, at)
			}
			if p.Data.Blocks[p.book.Block(c)].Key == "minecraft:spawner" {
				v.cages = append(v.cages, at)
			}
		}
		v.cells[(y*v.deep+z)*v.wide+x] = c
	}
	for z, l := range below {
		for x := range l {
			if l[x] == '#' {
				px, pz := spot(way, wide, deep, int32(x), int32(z))
				v.below = append(v.below, [2]int32{px, pz})
			}
		}
	}
	return v
}

// drawn is a piece with a shape.
type drawn struct {
	*hall
	shape *shape
	mob   string // of its spawner
}

func (d drawn) place(j *job) {
	a, b := j.a, &d.box
	way := quarter(d.facing)
	v := &d.shape.views[way]
	a.Lay(b.X0, b.Y0, b.Z0, v.wide, v.tall, v.deep, v.cells)
	for _, c := range v.below {
		a.Pillar(b.X0+c[0], b.Y0-1, b.Z0+c[1], v.column, j.p.soft)
	}
	here := func(c [3]int32) (int32, int32, int32, bool) {
		x, y, z := b.X0+c[0], b.Y0+c[1], b.Z0+c[2]
		return x, y, z, j.box.has(x, y, z)
	}
	for _, c := range v.fits {
		if x, y, z, ok := here(c); ok {
			a.FitLater(x, y, z)
		}
	}
	for _, c := range v.wet {
		if x, y, z, ok := here(c); ok {
			a.Later(x, y, z, true, a.Fluid(a.Get(x, y, z)).Fluid, 0)
		}
	}
	for _, c := range v.cages {
		if x, y, z, ok := here(c); ok {
			a.PutTile(x, y, z, cage(d.mob))
		}
	}
	if d.shape.rows != nil {
		d.broken(j, way)
	}
	if c := d.shape.chest; c != nil && d.has(c.flag) {
		at := c.at
		wide, deep := v.wide, v.deep
		if way&1 != 0 {
			wide, deep = deep, wide
		}
		at[0], at[2] = spot(int(way), wide, deep, at[0], at[2])
		if x, y, z, ok := here(at); ok {
			a.Set(x, y, z, j.chestFor(x, y, z))
			j.loot(geom.BlockPos{X: x, Y: y, Z: z}, c.table)
		}
	}
}

// broken puts rows that all begin at the near side and end somewhere.
func (d drawn) broken(j *job, way int32) {
	v := &d.shape.views[way]
	wide, deep := v.wide, v.deep
	if way&1 != 0 {
		wide, deep = deep, wide
	}
	var room [512]uint16
	cells := room[:len(v.cells)]
	for i := range cells {
		cells[i] = feature.Hole
	}
	seed, _ := d.value("Seed").(int32)
	r := random.NewLegacy(int64(seed))
	for _, row := range d.shape.rows {
		for z := r.IntN(row.bound); z >= 0; z-- {
			x, z := spot(int(way), wide, deep, row.x, z)
			cells[(row.y*v.deep+z)*v.wide+x] = d.shape.row
		}
	}
	j.a.Lay(d.box.X0, d.box.Y0, d.box.Z0, v.wide, v.tall, v.deep, cells)
}

// cage is what a spawner for a kind of mob holds.
func cage(mob string) *nbt.Compound {
	return nbt.NewCompound().Put("id", "minecraft:mob_spawner").
		Put("SpawnData", nbt.NewCompound().Put("entity", nbt.NewCompound().Put("id", "minecraft:"+mob))).
		Put("Delay", int16(20)).Put("MinSpawnDelay", int16(200)).Put("MaxSpawnDelay", int16(800)).Put("SpawnCount", int16(4)).Put("MaxNearbyEntities", int16(6)).
		Put("RequiredPlayerRange", int16(16)).Put("SpawnRange", int16(4))
}

// chestLooks says where a chest looks by the solid blocks around it: bit 0 for one to the south, then west, north and east. Beside a single
// wall it looks away from it, and otherwise to the first free side of north, south, west and east. That holds for all chests that were
// measured.
var chestLooks = func() (l [16]geom.Face) {
	sides := [4]geom.Face{geom.South, geom.West, geom.North, geom.East}
	for walls := range l {
		l[walls] = geom.North
		for _, k := range [4]int{3, 1, 0, 2} {
			if walls>>k&1 == 0 {
				l[walls] = sides[k]
			}
		}
		for k := range sides {
			if walls == 1<<k {
				l[walls] = sides[(k+2)&3]
			}
		}
	}
	return l
}()

// chestFor returns a chest that looks to where it can be opened.
func (j *job) chestFor(x, y, z int32) uint16 {
	walls := 0
	for i, d := range [4][2]int32{{0, 1}, {-1, 0}, {0, -1}, {1, 0}} {
		if j.a.Is(j.a.Get(x+d[0], y, z+d[1]), registry.SolidRender) {
			walls |= 1 << i
		}
	}
	return j.p.looking[chestLooks[walls]]
}
