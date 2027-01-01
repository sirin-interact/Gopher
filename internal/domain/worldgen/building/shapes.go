package building

import (
	"embed"
	"fmt"
	"strconv"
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

// shape is a piece as it looks in the game. It comes from a drawing that was measured from chunks of the game and is ready to be copied
// into a chunk in each of the four directions.
type shape struct {
	wide, tall, deep int32
	from             int32   // how far above the bottom of the box the drawing begins, below 0 for one that goes further down
	deeper           int32   // how far below the box its columns begin
	settle           settle  // how the height of a building is found that comes to the ground
	guests           []guest // mobs that wait in it
	views            [4]view // by quarter
	passes           []pass  // what random numbers of the chunk decide, in the order in which they are drawn
	whens            []when  // what comes over it when a field of the piece says so
	rows             []shapeRow
	row              uint16 // what the rows are made of
	chests           []shapeChest
	painted          bool // some of its blocks are not always the same
}

type view struct {
	wide, deep int32
	cells      []uint16   // by y, z and x
	below      [][2]int32 // where columns go down to the ground, by x and z
	column     uint16
	fits       [][3]int32 // blocks that fit themselves to their neighbours when the chunk is done
	wet        [][3]int32 // fluids that want to flow
	cages      [][3]int32 // spawners
}

// pass draws one number for each of its places.
type pass struct {
	places [4][]spotted // by quarter
	bricks *bricks      // the number says which one comes, or nil
	limit  float32      // the state of the place comes for numbers below it
	above  bool         // or for those above it
	solid  bool         // places without a block, or outside of the chunk, draw nothing
	skip   int32        // so many numbers decide nothing that can be seen
	loot   *shapeChest  // or the numbers fill this one
}

// settle finds the height of a building from the ground below its box.
type settle struct {
	mean   bool  // the middle of all heights, or else the lowest one
	deeper int32 // and as many blocks less as a number below this says
}

type guest struct {
	name    string
	x, y, z int32
}

// bricks are blocks of which a number between 0 and 1 chooses one: the first with a limit above it.
type bricks struct {
	limits []float32
	states []uint16
}

// spotted is a place of a drawing, turned, with a block.
type spotted struct {
	x, y, z  int32
	cell     int32 // its number, or -1 for a place outside of the box
	state    uint16
	fit, wet bool
}

type when struct {
	field, value string
	places       [4][]spotted
}

// shapeRow begins at the near side and ends where a number drawn from the seed of the piece says.
type shapeRow struct{ x, y, bound int32 }

type shapeChest struct {
	at           [3]int32
	field, value string // the piece has it when its field is so, or always without a field
	table        string
	turns        bool // it is put here, and not by the drawing
	number       int  // among those that are filled between other numbers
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

// draw reads the drawings of a kind of structure. Some pieces have one for each of their sizes.
func (p *Planner) draw(kind string) (map[string][]*shape, error) {
	raw, err := drawings.ReadFile("shapes/" + kind + ".txt")
	if err != nil {
		return nil, err
	}
	all := map[string][]*shape{}
	for _, text := range strings.Split(string(raw), "\npiece ")[1:] {
		r := &drawing{p: p, lines: strings.Split(strings.TrimRight(text, "\n"), "\n")}
		if err := r.read(); err != nil {
			return nil, fmt.Errorf("drawing of %s, line %d: %w", r.id, r.at+1, err)
		}
		all["minecraft:"+r.id] = append(all["minecraft:"+r.id], r.shape)
	}
	return all, nil
}

// drawing is one that is being read.
type drawing struct {
	p      *Planner
	lines  []string
	at     int
	id     string
	shape  *shape
	marks  [256]uint16
	cells  []uint16
	column uint16
	below  []string
	brick  *bricks
	row    bool // the line before was a brick
	when   *when
}

func (r *drawing) read() error {
	s := &shape{}
	r.shape = s
	if _, err := fmt.Sscan(r.lines[0], &r.id, &s.wide, &s.tall, &s.deep); err != nil {
		return err
	}
	for i := range r.marks {
		r.marks[i] = unknown
	}
	r.marks['_'], r.marks['.'], r.marks['~'] = r.p.book.Air, feature.Hole, feature.Hollow
	for r.at = 1; r.at < len(r.lines); r.at++ {
		word, rest, _ := strings.Cut(r.lines[r.at], " ")
		if err := r.line(word, rest); err != nil {
			return err
		}
		r.row = word == "brick"
	}
	if len(r.cells) != int(s.wide*s.tall*s.deep) {
		return fmt.Errorf("%d places instead of %d", len(r.cells), s.wide*s.tall*s.deep)
	}
	for way := range s.views {
		s.views[way] = r.view(way)
	}
	s.painted = len(s.whens)+len(s.rows) > 0
	for i := range s.passes {
		s.painted = s.painted || s.passes[i].places[0] != nil
	}
	if s.painted && len(r.cells) > most {
		return fmt.Errorf("the piece is too large for its numbers")
	}
	return nil
}

// unknown is a mark that the drawing does not explain.
const unknown uint16 = 0xFFFD

// block takes the lines of a layer.
func (r *drawing) block() ([]string, error) {
	from := r.at + 1
	r.at += int(r.shape.deep)
	if r.at >= len(r.lines) {
		return nil, fmt.Errorf("lines are missing")
	}
	for _, l := range r.lines[from : r.at+1] {
		if len(l) != int(r.shape.wide) {
			return nil, fmt.Errorf("%q is not %d places wide", l, r.shape.wide)
		}
	}
	return r.lines[from : r.at+1], nil
}

func (r *drawing) line(word, rest string) (err error) {
	s := r.shape
	var x, y, z int32
	var name string
	switch word {
	case "layer":
		rows, err := r.block()
		if err != nil {
			return err
		}
		for _, l := range rows {
			for k := range l {
				if r.marks[l[k]] == unknown {
					return fmt.Errorf("nothing says what %q is", l[k])
				}
				r.cells = append(r.cells, r.marks[l[k]])
			}
		}
	case "below":
		if r.column, err = r.p.book.Parse("minecraft:" + rest); err == nil {
			r.below, err = r.block()
		}
	case "rows":
		s.row, err = r.p.book.Parse("minecraft:" + rest)
	case "row":
		var w shapeRow
		if _, err = fmt.Sscan(rest, &w.x, &w.y, &w.bound); err == nil && (w.bound < 1 || w.bound > s.deep || w.x < 0 || w.x >= s.wide || w.y < 0 || w.y >= s.tall) {
			err = fmt.Errorf("the row leaves the box")
		}
		s.rows = append(s.rows, w)
	case "chest":
		var c shapeChest
		if _, err = fmt.Sscan(rest, &c.at[0], &c.at[1], &c.at[2], &name, &c.table); err == nil && name != "-" {
			c.field, c.value, _ = strings.Cut(name, "=")
		}
		s.chests = append(s.chests, c)
	case "bricks":
		f := strings.Fields(rest)
		if len(f) == 0 || len(f)&1 != 0 {
			return fmt.Errorf("%d words for bricks", len(f))
		}
		b := &bricks{make([]float32, len(f)/2), make([]uint16, len(f)/2)}
		for i := range b.limits {
			v, err := strconv.ParseFloat(f[2*i], 32)
			if err != nil {
				return err
			}
			b.limits[i] = float32(v)
			if b.states[i], err = r.p.book.Parse("minecraft:" + f[2*i+1]); err != nil {
				return err
			}
		}
		r.brick = b
	case "shell":
		k := pass{bricks: r.brick, solid: rest == "solid"}
		for y := range s.tall {
			for x := range s.wide {
				for z := range s.deep {
					if y == 0 || y == s.tall-1 || x == 0 || x == s.wide-1 || z == 0 || z == s.deep-1 {
						r.spot(&k.places, x, y, z, 0)
					}
				}
			}
		}
		s.passes = append(s.passes, k)
	case "brick": // a row of places from north to south; those that follow each other are one pass
		n := int32(1)
		if len(strings.Fields(rest)) > 3 {
			_, err = fmt.Sscan(rest, &x, &y, &z, &n)
		} else {
			_, err = fmt.Sscan(rest, &x, &y, &z)
		}
		if err != nil {
			return err
		}
		if !r.row {
			s.passes = append(s.passes, pass{bricks: r.brick})
		}
		for ; n > 0; n-- {
			r.spot(&s.passes[len(s.passes)-1].places, x, y, z, 0)
			z++
		}
	case "skip":
		k := pass{skip: 1}
		if rest != "" {
			_, err = fmt.Sscan(rest, &k.skip)
		}
		s.passes = append(s.passes, k)
	case "loot": // a holder that is there already, or a chest, which looks to where there is room
		c := &shapeChest{}
		if _, err = fmt.Sscan(rest, &c.at[0], &c.at[1], &c.at[2], &name, &c.table); err != nil {
			return err
		}
		for _, q := range s.passes {
			if q.loot != nil {
				c.number++
			}
		}
		if c.number > 7 {
			return fmt.Errorf("too much loot")
		}
		c.turns = name == "minecraft:chest"
		s.passes = append(s.passes, pass{loot: c})
	case "from":
		_, err = fmt.Sscan(rest, &s.from)
	case "deeper":
		_, err = fmt.Sscan(rest, &s.deeper)
	case "height":
		s.settle.mean = rest == "mean"
		if !s.settle.mean {
			_, err = fmt.Sscan(rest, &name, &s.settle.deeper)
		}
	case "guest":
		var g guest
		_, err = fmt.Sscan(rest, &g.name, &g.x, &g.y, &g.z)
		s.guests = append(s.guests, g)
	case "under", "over":
		k := pass{above: word == "over"}
		if _, err = fmt.Sscan(rest, &k.limit, &x, &y, &z, &name); err != nil {
			return err
		}
		state, err := r.p.book.Parse("minecraft:" + name)
		if err != nil {
			return err
		}
		r.spot(&k.places, x, y, z, state)
		s.passes = append(s.passes, k)
	case "box":
		var x1, y1, z1 int32
		var k pass
		if _, err = fmt.Sscan(rest, &x, &y, &z, &x1, &y1, &z1, &k.limit, &name); err != nil {
			return err
		}
		state, err := r.p.book.Parse("minecraft:" + name)
		if err != nil {
			return err
		}
		for h := y; h <= y1; h++ {
			for w := x; w <= x1; w++ {
				for d := z; d <= z1; d++ {
					r.spot(&k.places, w, h, d, state)
				}
			}
		}
		s.passes = append(s.passes, k)
	case "when":
		s.whens = append(s.whens, when{})
		r.when = &s.whens[len(s.whens)-1]
		r.when.field, r.when.value, _ = strings.Cut(rest, "=")
	case "+":
		if _, err = fmt.Sscan(rest, &x, &y, &z, &name); err != nil {
			return err
		}
		if r.when == nil {
			return fmt.Errorf("a place without a condition")
		}
		switch name {
		case "air":
			r.spot(&r.when.places, x, y, z, r.p.book.Air)
			return nil
		case "~":
			r.spot(&r.when.places, x, y, z, feature.Hollow)
			return nil
		}
		state, err := r.p.book.Parse("minecraft:" + name)
		if err != nil {
			return err
		}
		r.spot(&r.when.places, x, y, z, state)
	default:
		if len(word) != 1 {
			return fmt.Errorf("unknown word %q", word)
		}
		r.marks[word[0]], err = r.p.book.Parse("minecraft:" + rest)
	}
	return err
}

// spot adds a place to a list for each direction.
func (r *drawing) spot(l *[4][]spotted, x, y, z int32, state uint16) {
	s := r.shape
	for way := range l {
		wide, deep := s.wide, s.deep
		px, pz := spot(way, wide, deep, x, z)
		if way&1 != 0 {
			wide, deep = deep, wide
		}
		c := spotted{x: px, y: y, z: pz, cell: -1, state: state}
		if state < unknown {
			c.state = uint16(poses[way].State(&r.p.Data.Turns, registry.State(state)))
		}
		if px >= 0 && px < wide && pz >= 0 && pz < deep && y >= 0 && y < s.tall {
			c.cell = (y*deep+pz)*wide + px
		}
		c.fit, c.wet = state < unknown && r.p.unsure.Has(c.state), state < unknown && r.p.book.Fluid(c.state).Amount > 0
		l[way] = append(l[way], c)
	}
}

// view turns the drawing.
func (r *drawing) view(way int) view {
	p, s := r.p, r.shape
	v := view{wide: s.wide, deep: s.deep, cells: make([]uint16, len(r.cells)), column: r.column}
	if way&1 != 0 {
		v.wide, v.deep = s.deep, s.wide
	}
	for i, c := range r.cells {
		x, z, y := int32(i)%s.wide, int32(i)/s.wide%s.deep, int32(i)/(s.wide*s.deep)
		x, z = spot(way, s.wide, s.deep, x, z)
		if c < unknown {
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
	for z, l := range r.below {
		for x := range l {
			if l[x] == '#' {
				px, pz := spot(way, s.wide, s.deep, int32(x), int32(z))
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
	way   int32
	over  []*when // those that hold for it
	loot  []*shapeChest
	mob   string // of its spawner
}

// dress finds the shapes of pieces. A piece without one stays as it is.
func dress(shapes map[string][]*shape, l []*hall, mob string) []Piece {
	all := make([]Piece, len(l))
	for i, h := range l {
		all[i] = h
		way := quarter(h.facing)
		wide, deep := h.box.X1-h.box.X0+1, h.box.Z1-h.box.Z0+1
		if way&1 != 0 {
			wide, deep = deep, wide
		}
		var s *shape
		for _, c := range shapes[h.id] {
			if c.wide == wide && c.deep == deep && (s == nil || c.tall == h.box.tall()) {
				s = c
			}
		}
		if s == nil {
			continue
		}
		d := &drawn{hall: h, shape: s, way: way, mob: mob}
		holds := func(field, value string) bool {
			if field == "O" {
				return value == strconv.Itoa(int(way))
			}
			return field == "" || fmt.Sprint(h.value(field)) == value
		}
		for k := range s.whens {
			if w := &s.whens[k]; holds(w.field, w.value) {
				d.over = append(d.over, w)
			}
		}
		for k := range s.chests {
			if c := &s.chests[k]; holds(c.field, c.value) {
				d.loot = append(d.loot, c)
			}
		}
		all[i] = d
	}
	return all
}

// most is how many places the largest piece with numbers has.
const most = 3700

func (d *drawn) place(j *job) {
	a, b, v := j.a, &d.box, &d.shape.views[d.way]
	cells := v.cells
	low := b.Y0 + d.shape.from
	for _, c := range v.below {
		a.Pillar(b.X0+c[0], b.Y0-1-d.shape.deeper, b.Z0+c[1], v.column, j.p.soft)
	}
	var seeds [8]int64 // of what holds loot, in the order of the passes
	if !d.shape.painted {
		for i := range d.shape.passes {
			d.draw(j, &d.shape.passes[i], v, nil, &seeds)
		}
	} else {
		var room [most]uint16
		cells = room[:len(v.cells)]
		copy(cells, v.cells)
		first := 0
		if l := d.shape.passes; len(l) > 0 && l[0].bricks != nil { // the walls, then the doors, then what stands in the room
			d.draw(j, &l[0], v, cells, &seeds)
			first = 1
		}
		for _, w := range d.over {
			for _, c := range w.places[d.way] {
				if c.cell >= 0 {
					cells[c.cell] = c.state
				}
			}
		}
		for i := range d.shape.passes[first:] {
			d.draw(j, &d.shape.passes[first+i], v, cells, &seeds)
		}
		d.broken(v, cells)
	}
	a.Lay(b.X0, low, b.Z0, v.wide, d.shape.tall, v.deep, cells)
	d.finish(j, v, low, &seeds)
}

// draw makes the numbers of a pass. What the drawing says for a place anyway stays.
func (d *drawn) draw(j *job, s *pass, v *view, cells []uint16, seeds *[8]int64) {
	a, b := j.a, &d.box
	low := b.Y0 + d.shape.from
	if s.skip > 0 {
		for range s.skip {
			j.r.Int()
		}
		return
	}
	if c := s.loot; c != nil {
		if x, y, z := d.at(c); j.box.has(x, y, z) {
			seeds[c.number&7] = j.r.Long()
		}
		return
	}
	c := a.Chunks[4]
	x0, z0 := b.X0-c.X<<4, b.Z0-c.Z<<4
	for i := range s.places[d.way] {
		q := &s.places[d.way][i]
		if s.solid {
			x, y, z := uint32(x0+q.x), low+q.y, uint32(z0+q.z)
			if x > 15 || z > 15 || y <= a.Bottom || y >= a.Top || a.IsAir(c.States[(y-a.Bottom)<<8|int32(z<<4|x)]) {
				continue
			}
		}
		f, state := j.r.Float(), q.state
		if s.bricks != nil {
			k := 0
			for k < len(s.bricks.limits)-1 && f >= s.bricks.limits[k] {
				k++
			}
			state = s.bricks.states[k]
		} else if f < s.limit == s.above {
			continue
		}
		if q.cell < 0 {
			continue
		}
		// a wall never covers what the drawing says; the rest comes into hollow places, or over a state that is there without it
		if now := v.cells[q.cell]; now == feature.Hole || s.bricks == nil && (now == feature.Hollow || s.above) {
			cells[q.cell] = state
			if q.fit {
				d.fit(j, q)
			}
		}
	}
}

func (d *drawn) fit(j *job, q *spotted) {
	if x, y, z := d.box.X0+q.x, d.box.Y0+d.shape.from+q.y, d.box.Z0+q.z; j.box.has(x, y, z) {
		j.a.FitLater(x, y, z)
	}
}

// broken puts the rows.
func (d *drawn) broken(v *view, cells []uint16) {
	if d.shape.rows == nil {
		return
	}
	seed, _ := d.value("Seed").(int32)
	r := random.NewLegacy(int64(seed))
	for _, row := range d.shape.rows {
		for z := r.IntN(row.bound); z >= 0; z-- {
			x, z := spot(int(d.way), d.shape.wide, d.shape.deep, row.x, z)
			cells[(row.y*v.deep+z)*v.wide+x] = d.shape.row
		}
	}
}

// finish does what blocks need besides being there.
// at returns where a chest of the drawing is in the world.
func (d *drawn) at(c *shapeChest) (x, y, z int32) {
	x, z = spot(int(d.way), d.shape.wide, d.shape.deep, c.at[0], c.at[2])
	return d.box.X0 + x, d.box.Y0 + d.shape.from + c.at[1], d.box.Z0 + z
}

func (d *drawn) finish(j *job, v *view, low int32, seeds *[8]int64) {
	a, b := j.a, &d.box
	flow := func(x, y, z int32) { a.Later(x, y, z, true, a.Fluid(a.Get(x, y, z)).Fluid, 0) }
	for _, c := range v.fits {
		if x, y, z := b.X0+c[0], low+c[1], b.Z0+c[2]; j.box.has(x, y, z) {
			a.FitLater(x, y, z)
		}
	}
	for _, c := range v.wet {
		if x, y, z := b.X0+c[0], low+c[1], b.Z0+c[2]; j.box.has(x, y, z) {
			flow(x, y, z)
		}
	}
	for _, c := range v.cages {
		if x, y, z := b.X0+c[0], low+c[1], b.Z0+c[2]; j.box.has(x, y, z) {
			a.PutTile(x, y, z, cage(d.mob))
		}
	}
	for _, w := range d.over {
		for i := range w.places[d.way] {
			q := &w.places[d.way][i]
			if x, y, z := b.X0+q.x, low+q.y, b.Z0+q.z; (q.cell < 0 || q.fit || q.wet) && j.box.has(x, y, z) {
				if q.cell < 0 {
					a.Set(x, y, z, q.state)
				}
				if q.fit {
					a.FitLater(x, y, z)
				}
				if q.wet {
					flow(x, y, z)
				}
			}
		}
	}
	for _, c := range d.loot {
		if x, y, z := d.at(c); j.box.has(x, y, z) {
			a.Set(x, y, z, j.chestFor(x, y, z))
			j.loot(geom.BlockPos{X: x, Y: y, Z: z}, c.table)
		}
	}
	for i := range d.shape.passes {
		c := d.shape.passes[i].loot
		if c == nil {
			continue
		}
		if x, y, z := d.at(c); j.box.has(x, y, z) {
			if c.turns {
				a.Set(x, y, z, j.chestFor(x, y, z))
			}
			j.fill(geom.BlockPos{X: x, Y: y, Z: z}, c.table, seeds[c.number&7])
		}
	}
	for _, g := range d.shape.guests {
		x, z := spot(int(d.way), d.shape.wide, d.shape.deep, g.x, g.z)
		if x, y, z := b.X0+x, low+g.y, b.Z0+z; j.box.has(x, y, z) {
			j.being(g.name, geom.BlockPos{X: x, Y: y, Z: z}, true)
		}
	}
}

// cage is what a spawner for a kind of mob holds.
func cage(mob string) *nbt.Compound {
	return nbt.NewCompound().Put("id", "minecraft:mob_spawner").
		Put("SpawnData", nbt.NewCompound().Put("entity", nbt.NewCompound().Put("id", "minecraft:"+mob))).
		Put("Delay", int16(20)).Put("MinSpawnDelay", int16(200)).Put("MaxSpawnDelay", int16(800)).Put("SpawnCount", int16(4)).Put("MaxNearbyEntities", int16(6)).
		Put("RequiredPlayerRange", int16(16)).Put("SpawnRange", int16(4))
}

// chestLooks says where a chest looks by the solid blocks around it: bit 0 for one to the south, then west, north and east. Beside a single
// wall it looks away from it, and otherwise to the first free side of north, south, west and east, or to the last of them when none is free.
// That holds for all chests that were measured.
var chestLooks = func() (l [16]geom.Face) {
	sides := [4]geom.Face{geom.South, geom.West, geom.North, geom.East}
	for walls := range l {
		l[walls] = geom.East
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
