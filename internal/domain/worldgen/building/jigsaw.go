package building

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { layouts["jigsaw"] = readJigsaw }

// jigsaw puts pieces together at the jigsaw blocks they have: villages, ancient cities, trial chambers and most of the newer structures.
type jigsaw struct {
	start       *pool
	joint       string // of the first piece, which comes to the place
	size        int32  // how many pieces follow each other
	height      height
	project     string // the height map that the start follows
	hack        bool   // room for the pieces that small ones lead to
	far, rise   int32  // from the middle
	aliases     []alias
	below, over int32 // blocks to keep free at the bottom and the top of the world
	liquids     string
}

func readJigsaw(p *Planner, raw json.RawMessage) (layout, error) {
	var f struct {
		Start   string `json:"start_pool"`
		Joint   string `json:"start_jigsaw_name"`
		Size    int32
		Height  json.RawMessage   `json:"start_height"`
		Project string            `json:"project_start_to_heightmap"`
		Hack    bool              `json:"use_expansion_hack"`
		Far     json.RawMessage   `json:"max_distance_from_center"`
		Aliases []json.RawMessage `json:"pool_aliases"`
		Padding json.RawMessage   `json:"dimension_padding"`
		Liquids string            `json:"liquid_settings"`
	}
	err := json.Unmarshal(raw, &f)
	if err != nil {
		return nil, err
	}
	j := &jigsaw{joint: f.Joint, size: f.Size, project: f.Project, hack: f.Hack, far: 80, rise: 80, liquids: f.Liquids}
	if j.start, err = p.pool(f.Start); err != nil {
		return nil, err
	}
	if j.start == nil {
		return nil, fmt.Errorf("there is no pool %s", f.Start)
	}
	if j.height, err = readHeight(f.Height); err != nil {
		return nil, err
	}
	if len(f.Far) > 0 && json.Unmarshal(f.Far, &j.far) != nil {
		var two struct{ Horizontal, Vertical *int32 }
		if err := json.Unmarshal(f.Far, &two); err != nil {
			return nil, err
		}
		j.far, j.rise = *two.Horizontal, math.MaxInt32/4
		if two.Vertical != nil {
			j.rise = *two.Vertical
		}
	} else if len(f.Far) > 0 {
		j.rise = j.far
	}
	if len(f.Padding) > 0 && json.Unmarshal(f.Padding, &j.below) == nil {
		j.over = j.below
	} else if len(f.Padding) > 0 {
		var two struct{ Bottom, Top int32 }
		if err := json.Unmarshal(f.Padding, &two); err != nil {
			return nil, err
		}
		j.below, j.over = two.Bottom, two.Top
	}
	for _, raw := range f.Aliases {
		a, err := p.alias(raw)
		if err != nil {
			return nil, err
		}
		j.aliases = append(j.aliases, a)
	}
	return j, nil
}

// alias gives a pool another name in each structure.
type alias struct {
	name    string
	targets []string // each as often as its weight says
	groups  [][]alias
}

func (p *Planner) alias(raw json.RawMessage) (a alias, err error) {
	var f struct {
		Type          string
		Alias, Target string
		Targets       []struct {
			Data   string
			Weight int
		}
		Groups []struct {
			Data   []json.RawMessage
			Weight int
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return a, err
	}
	a.name = f.Alias
	switch f.Type {
	case "minecraft:direct":
		a.targets = []string{f.Target}
	case "minecraft:random":
		for _, t := range f.Targets {
			for range t.Weight {
				a.targets = append(a.targets, t.Data)
			}
		}
	case "minecraft:random_group":
		for _, g := range f.Groups {
			var l []alias
			for _, raw := range g.Data {
				one, err := p.alias(raw)
				if err != nil {
					return a, err
				}
				l = append(l, one)
			}
			for range g.Weight {
				a.groups = append(a.groups, l)
			}
		}
	default:
		return a, fmt.Errorf("%w: the alias %q", ErrUnsupported, f.Type)
	}
	for _, t := range a.targets {
		if _, err := p.pool(t); err != nil {
			return a, err
		}
	}
	return a, nil
}

// resolve chooses the pools. A single one is no choice and takes no number.
func (a *alias) resolve(r random.Source, direct bool, into map[string]string) {
	if a.groups != nil {
		g := a.groups[r.IntN(int32(len(a.groups)))]
		for i := range g {
			g[i].resolve(r, false, into)
		}
		return
	}
	k := int32(0)
	if len(a.targets) > 1 {
		k = r.IntN(int32(len(a.targets)))
	}
	into[a.name] = a.targets[k]
}

// jigsawPiece is a piece of a pool.
type jigsawPiece struct {
	element *element
	at      geom.BlockPos
	turn    structure.Turn
	box     Box
	delta   int32 // from its lowest block to the ground
	meets   []junction
	liquids string
}

// junction is where the ground has to fit to a piece.
type junction struct {
	x, y, z, delta int32
	rigid          bool
}

func (p *jigsawPiece) Box() Box { return p.box }

func (p *jigsawPiece) Save() *nbt.Compound {
	l := nbt.NewList(nbt.CompoundKind)
	for _, j := range p.meets {
		to := "terrain_matching"
		if j.rigid {
			to = "rigid"
		}
		l.Items = append(l.Items, nbt.NewCompound().Put("source_x", j.x).Put("source_ground_y", j.y).Put("source_z", j.z).Put("delta_y", j.delta).Put("dest_proj", to))
	}
	c := nbt.NewCompound().Put("id", "minecraft:jigsaw").Put("BB", p.box.save()).Put("O", int32(-1)).Put("GD", int32(0)).
		Put("PosX", p.at.X).Put("PosY", p.at.Y).Put("PosZ", p.at.Z).Put("ground_level_delta", p.delta).Put("pool_element", p.element.save()).
		Put("rotation", turnNames[p.turn]).Put("junctions", l)
	if p.liquids != "" && p.liquids != "apply_waterlogging" {
		c.Put("liquid_settings", p.liquids)
	}
	return c
}

// room is where pieces may still go: a box without some others.
type room struct {
	outer Box
	taken []Box
}

func (r *room) fits(b Box) bool {
	if !r.outer.holds(b) {
		return false
	}
	for i := range r.taken {
		if r.taken[i].meets(b) {
			return false
		}
	}
	return true
}

func (j *jigsaw) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	r := s.r
	at := geom.BlockPos{X: s.x << 4, Y: j.height.draw(r, s.Bottom, s.Bottom+s.Height), Z: s.z << 4}
	names := map[string]string{}
	if len(j.aliases) > 0 {
		d := random.NewLegacy(s.seed).ForkPositional().At(at.X, at.Y, at.Z)
		for i := range j.aliases {
			j.aliases[i].resolve(d, false, names)
		}
	}
	turn := structure.Turn(r.IntN(4))
	start := j.start
	if n, ok := names[start.id]; ok {
		start = s.pools[n]
	}
	if len(start.all) == 0 {
		return at, nil, false
	}
	e := start.all[r.IntN(int32(len(start.all)))]
	if e.kind == "empty" {
		return at, nil, false
	}
	anchor := geom.BlockPos{}
	if j.joint != "" {
		found := false
		for _, one := range e.shuffled(r, turn, nil) {
			if one.name == j.joint {
				anchor, found = one.at, true
				break
			}
		}
		if !found {
			return at, nil, false
		}
	}
	first := &jigsawPiece{element: e, turn: turn, at: geom.BlockPos{X: at.X - anchor.X, Y: at.Y - anchor.Y, Z: at.Z - anchor.Z}, delta: 1, liquids: j.liquids}
	first.box = e.box(turn, first.at)
	mx, mz := (first.box.X0+first.box.X1)/2, (first.box.Z0+first.box.Z1)/2
	y := first.at.Y
	if j.project != "" {
		y = at.Y + s.land.Free(mx, mz, j.project == "OCEAN_FLOOR_WG")
	}
	up := y - (first.box.Y0 + first.delta)
	first.at.Y += up
	first.box = first.box.move(0, up, 0)
	if (j.below != 0 || j.over != 0) && (first.box.Y0 < s.Bottom+j.below || first.box.Y1 > s.Bottom+s.Height-1-j.over) {
		return at, nil, false
	}
	middle := y + anchor.Y
	return geom.BlockPos{X: mx, Y: middle, Z: mz}, func() []Piece {
		a := &assembly{site: s, of: j, names: names, pieces: []Piece{first}}
		if j.size > 0 {
			outer := Box{mx - j.far, max(middle-j.rise, s.Bottom+j.below), mz - j.far, mx + j.far, min(middle+j.rise, s.Bottom+s.Height-1-j.over), mz + j.far}
			a.grow(first, &room{outer: outer, taken: []Box{first.box}}, 0)
			for {
				n, ok := a.next()
				if !ok {
					break
				}
				a.grow(n.piece, n.room, n.depth)
			}
		}
		return a.pieces
	}, true
}

// assembly is a structure while its pieces are put together.
type assembly struct {
	*site
	of     *jigsaw
	names  map[string]string
	pieces []Piece
	wait   []waiting
	one    []joint // scratch
	two    []joint
	list   []*element
}

// waiting is a piece whose joints have none yet.
type waiting struct {
	piece       *jigsawPiece
	room        *room
	depth, soon int32
}

// next returns the oldest of those that go on soonest.
func (a *assembly) next() (w waiting, ok bool) {
	if len(a.wait) == 0 {
		return w, false
	}
	k := 0
	for i := range a.wait {
		if a.wait[i].soon > a.wait[k].soon {
			k = i
		}
	}
	w = a.wait[k]
	a.wait = append(a.wait[:k], a.wait[k+1:]...)
	return w, true
}

func (a *assembly) pool(id string) *pool {
	if n, ok := a.names[id]; ok {
		id = n
	}
	return a.pools[id]
}

// grow puts a piece to each joint of another.
func (a *assembly) grow(p *jigsawPiece, free *room, depth int32) {
	r := a.r
	e, rigid := p.element, p.element.rigid
	inside := &room{outer: p.box}
	low := p.box.Y0
	a.one = e.shuffled(r, p.turn, a.one)
	for i := range a.one {
		j := &a.one[i]
		from := geom.BlockPos{X: j.at.X + p.at.X, Y: j.at.Y + p.at.Y, Z: j.at.Z + p.at.Z}
		to := block.Next(from, j.front)
		of := a.pool(j.pool)
		if of == nil || len(of.all) == 0 && of.id != emptyPool || len(of.fallback.all) == 0 && of.fallback.id != emptyPool {
			continue
		}
		space := free
		if p.box.has(to.X, to.Y, to.Z) {
			space = inside
		}
		a.list = a.list[:0]
		if depth != a.of.size {
			a.list = append(a.list, of.all...)
			random.Shuffle(r, a.list)
		}
		n := len(a.list)
		a.list = append(a.list, of.fallback.all...)
		random.Shuffle(r, a.list[n:])
		a.join(p, j, from, to, from.Y-low, rigid, space, depth)
	}
}

// join tries the pieces of the list in every direction until one fits to a joint.
func (a *assembly) join(p *jigsawPiece, j *joint, from, to geom.BlockPos, rise int32, rigid bool, space *room, depth int32) {
	r, ground, asked := a.r, int32(0), false
	free := func() int32 {
		if !asked {
			ground, asked = a.land.Free(from.X, from.Z, false), true
		}
		return ground
	}
	for _, e := range a.list {
		if e.kind == "empty" {
			return
		}
		turns := [4]structure.Turn{0, 1, 2, 3}
		random.Shuffle(r, turns[:])
		for _, turn := range turns {
			a.two = e.shuffled(r, turn, a.two)
			extra := int32(0)
			if own := e.box(turn, geom.BlockPos{}); a.of.hack && own.tall() <= 16 {
				for i := range a.two {
					k := &a.two[i]
					if at := block.Next(k.at, k.front); own.has(at.X, at.Y, at.Z) {
						if of := a.pool(k.pool); of != nil {
							extra = max(extra, of.tallest, of.fallback.tallest)
						}
					}
				}
			}
			for i := range a.two {
				k := &a.two[i]
				if !j.fits(k) {
					continue
				}
				at := geom.BlockPos{X: to.X - k.at.X, Y: to.Y - k.at.Y, Z: to.Z - k.at.Z}
				box := e.box(turn, at)
				step := int32(0)
				switch j.front {
				case geom.Up:
					step = 1
				case geom.Down:
					step = -1
				}
				between := rise - k.at.Y + step
				bottom := p.box.Y0 + between
				if !rigid || !e.rigid {
					bottom = free() - k.at.Y
				}
				up := bottom - box.Y0
				box = box.move(0, up, 0)
				at.Y += up
				if extra > 0 {
					box.Y1 = max(box.Y1, box.Y0+max(extra+1, box.Y1-box.Y0))
				}
				if !space.fits(box) {
					continue
				}
				space.taken = append(space.taken, box)
				delta := int32(1)
				if e.rigid {
					delta = p.delta - between
				}
				made := &jigsawPiece{element: e, at: at, turn: turn, box: box, delta: delta, liquids: a.of.liquids}
				var y int32
				switch {
				case rigid:
					y = p.box.Y0 + rise
				case e.rigid:
					y = bottom + k.at.Y
				default:
					y = free() + between/2
				}
				p.meets = append(p.meets, junction{to.X, y - rise + p.delta, to.Z, between, e.rigid})
				made.meets = append(made.meets, junction{from.X, y - k.at.Y + delta, from.Z, -between, rigid})
				a.pieces = append(a.pieces, made)
				if depth+1 <= a.of.size {
					a.wait = append(a.wait, waiting{made, space, depth + 1, j.soon})
				}
				return
			}
		}
	}
}
