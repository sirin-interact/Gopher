package building

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { layouts["jigsaw"] = readJigsaw }

// jigsaw is a structure that grows from one piece to the next at the jigsaw blocks that the pieces have: villages, ancient cities, trial
// chambers and most of the newer ones.
type jigsaw struct {
	start        *pool
	anchor       int32 // the name of the joint of the first piece that comes to the place, or noAnchor
	steps        int32 // from the first piece to the last one that others come to
	height       height
	onGround     bool // the height counts from the ground,
	floor        bool // or from the ground below the water
	roomy        bool // small pieces make room for what comes into them
	wide, high   int32
	padded       bool  // the first piece has to lie in the world less
	below, above int32 // these blocks
	aliases      []alias
	liquids      string
}

const (
	noAnchor  = -2
	unlimited = math.MaxInt32 / 4
)

func readJigsaw(p *Planner, raw json.RawMessage) (layout, error) {
	var f struct {
		Start   string            `json:"start_pool"`
		Anchor  string            `json:"start_jigsaw_name"`
		Steps   int32             `json:"size"`
		Height  json.RawMessage   `json:"start_height"`
		Map     string            `json:"project_start_to_heightmap"`
		Roomy   bool              `json:"use_expansion_hack"`
		Far     json.RawMessage   `json:"max_distance_from_center"`
		Aliases []json.RawMessage `json:"pool_aliases"`
		Padding json.RawMessage   `json:"dimension_padding"`
		Liquids string            `json:"liquid_settings"`
	}
	err := json.Unmarshal(raw, &f)
	if err != nil {
		return nil, err
	}
	j := &jigsaw{anchor: noAnchor, steps: f.Steps, roomy: f.Roomy, liquids: f.Liquids}
	if f.Anchor != "" {
		j.anchor = p.word(f.Anchor)
	}
	if j.height, err = readHeight(f.Height); err != nil {
		return nil, err
	}
	switch f.Map {
	case "":
	case "WORLD_SURFACE_WG":
		j.onGround = true
	case "OCEAN_FLOOR_WG":
		j.onGround, j.floor = true, true
	default:
		return nil, fmt.Errorf("%w: a start on %s", ErrUnsupported, f.Map)
	}
	if j.wide, j.high, err = pair(f.Far, "horizontal", "vertical", unlimited); err != nil {
		return nil, err
	}
	if len(f.Padding) > 0 {
		if j.below, j.above, err = pair(f.Padding, "bottom", "top", 0); err != nil {
			return nil, err
		}
		j.padded = j.below != 0 || j.above != 0
	}
	if j.start, err = p.pool(f.Start); err != nil {
		return nil, err
	}
	if len(j.start.cards) == 0 {
		return nil, fmt.Errorf("there is nothing in the pool %s", f.Start)
	}
	for _, raw := range f.Aliases {
		a, err := p.alias(raw)
		if err != nil {
			return nil, err
		}
		j.aliases = append(j.aliases, a)
	}
	p.settle()
	return j, nil
}

// pair reads one number for both, or two with names of which the second may be missing.
func pair(raw json.RawMessage, first, second string, missing int32) (a, b int32, err error) {
	if json.Unmarshal(raw, &a) == nil {
		return a, a, nil
	}
	both := map[string]int32{second: missing}
	if err := json.Unmarshal(raw, &both); err != nil {
		return 0, 0, err
	}
	return both[first], both[second], nil
}

// alias is a name that stands for another pool in each structure. It has either pools or groups of more aliases.
type alias struct {
	of     *pool
	to     []*pool // each as often as its weight says
	groups [][]alias
	sure   bool // there is nothing to choose, and no number is drawn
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
	add := func(name string, weight int) error {
		to, err := p.pool(name)
		for range weight {
			a.to = append(a.to, to)
		}
		return err
	}
	switch f.Type {
	case "minecraft:direct":
		a.sure = true
		err = add(f.Target, 1)
	case "minecraft:random":
		for _, t := range f.Targets {
			err = errors.Join(err, add(t.Data, t.Weight))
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
		err = fmt.Errorf("%w: the alias %q", ErrUnsupported, f.Type)
	}
	if err == nil && len(a.to)+len(a.groups) == 0 {
		err = errors.New("an alias that stands for nothing")
	}
	if err != nil {
		return a, err
	}
	if len(a.to) > 0 {
		a.of, err = p.pool(f.Alias)
	}
	return a, err
}

// aliases says which pools stand for others in one structure.
type aliases [][2]*pool

func (l aliases) pool(p *pool) *pool {
	for _, a := range l {
		if a[0] == p {
			return a[1]
		}
	}
	return p
}

// choose adds what an alias stands for.
func (l aliases) choose(a *alias, r random.Source) aliases {
	if a.groups != nil {
		g := a.groups[r.IntN(int32(len(a.groups)))]
		for i := range g {
			l = l.choose(&g[i], r)
		}
		return l
	}
	k := int32(0)
	if !a.sure {
		k = r.IntN(int32(len(a.to)))
	}
	return append(l, [2]*pool{a.of, a.to[k]})
}

// jigsawPiece is a piece of such a structure.
type jigsawPiece struct {
	element *element
	at      geom.BlockPos // of the corner that the turn goes around
	turn    structure.Turn
	box     Box
	ground  int32 // how high above its corner the ground is that it was made for
	meets   []junction
	liquids string
	step    int32 // from the first piece
	room    int32 // in which it lies
}

// junction is where two pieces meet, as each of them keeps it. The land fits itself to them.
type junction struct {
	x, y, z int32 // a place beside the piece and the ground there
	up      int32 // from the bottom of the piece to that of the other one
	rigid   bool  // the other one
}

func (p *jigsawPiece) Box() Box { return p.box }

func (p *jigsawPiece) Save() *nbt.Compound {
	l := nbt.NewList(nbt.CompoundKind)
	for _, j := range p.meets {
		to := "terrain_matching"
		if j.rigid {
			to = "rigid"
		}
		l.Items = append(l.Items, nbt.NewCompound().Put("source_x", j.x).Put("source_ground_y", j.y).Put("source_z", j.z).Put("delta_y", j.up).Put("dest_proj", to))
	}
	c := nbt.NewCompound().Put("id", "minecraft:jigsaw").Put("BB", p.box.save()).Put("O", int32(-1)).Put("GD", int32(0)).
		Put("PosX", p.at.X).Put("PosY", p.at.Y).Put("PosZ", p.at.Z).Put("ground_level_delta", p.ground).Put("pool_element", p.element.saved.Copy()).
		Put("rotation", turnNames[p.turn]).Put("junctions", l)
	if p.liquids != "" && p.liquids != "apply_waterlogging" {
		c.Put("liquid_settings", p.liquids)
	}
	return c
}

// room holds pieces that may not meet: the one outside of all, and one inside each piece that others come into.
type room struct {
	box   Box
	taken []Box
}

func (r *room) fits(b *Box) bool {
	if !r.box.holds(*b) {
		return false
	}
	for i := range r.taken {
		if r.taken[i].meets(*b) {
			return false
		}
	}
	return true
}

// growth is a structure while it grows.
type growth struct {
	of     *jigsaw
	r      *random.Legacy
	land   Land
	names  aliases
	pieces []*jigsawPiece
	rooms  []room
	wait   []waiting // in the order in which they go on
	cards  []*element
	order  [2][]int16 // of the joints of the piece that grows, and of the one that is tried
	fit    []bool     // by joint of the one that is tried
}

type waiting struct {
	piece int32
	soon  int32
}

func (j *jigsaw) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	if j.steps == 0 {
		return geom.BlockPos{}, nil, false // the game makes nothing of it, not even the first piece
	}
	g := &growth{of: j, r: s.stream(), land: s.land}
	r := g.r
	at := geom.BlockPos{X: s.x << 4, Y: j.height.draw(r, s.Bottom, s.Bottom+s.Deep), Z: s.z << 4}
	return j.from(g, s, at)
}

// from grows the structure from a place. The random numbers go on where those of the height ended.
func (j *jigsaw) from(g *growth, s *site, at geom.BlockPos) (geom.BlockPos, func() []Piece, bool) {
	r := g.r
	if len(j.aliases) > 0 {
		of := random.NewLegacy(s.seed).ForkPositional().At(at.X, at.Y, at.Z)
		for i := range j.aliases {
			g.names = g.names.choose(&j.aliases[i], of)
		}
	}
	turn := structure.Turn(r.IntN(4))
	cards := g.names.pool(j.start).cards
	e := cards[r.IntN(int32(len(cards)))]
	if e.kind == "empty" {
		return at, nil, false
	}
	side := &e.sides[turn]
	hang := geom.BlockPos{}
	if j.anchor != noAnchor {
		found := false
		for _, i := range g.mix(0, side) {
			if found = side.joints[i].name == j.anchor; found {
				hang = side.joints[i].at
				break
			}
		}
		if !found {
			return at, nil, false
		}
	}
	first := &jigsawPiece{element: e, turn: turn, at: geom.BlockPos{X: at.X - hang.X, Z: at.Z - hang.Z}, ground: 1, liquids: j.liquids}
	// The middle is rounded towards zero, not down.
	mx, mz := (side.box.X0+side.box.X1+2*first.at.X)/2, (side.box.Z0+side.box.Z1+2*first.at.Z)/2
	// On the ground the piece stands on the height. Otherwise its anchor comes there.
	if j.onGround {
		first.at.Y = at.Y + s.land.Free(mx, mz, j.floor) - first.ground
		at.Y = first.at.Y + first.ground + hang.Y
	} else {
		first.at.Y = at.Y - hang.Y - first.ground
	}
	first.box = side.box.move(first.at.X, first.at.Y, first.at.Z)
	low, high := s.Bottom+j.below, s.Bottom+s.Height-1-j.above
	if j.padded && (first.box.Y0 < low || first.box.Y1 > high) {
		return at, nil, false
	}
	return geom.BlockPos{X: mx, Y: at.Y, Z: mz}, func() []Piece {
		g.rooms = []room{{box: Box{mx - j.wide, max(low, at.Y-j.high), mz - j.wide, mx + j.wide, min(high, at.Y+j.high), mz + j.wide}}}
		g.add(first, 0)
		for len(g.wait) > 0 {
			p := g.pieces[g.wait[0].piece]
			g.wait = g.wait[1:]
			g.grow(p)
		}
		l := make([]Piece, len(g.pieces))
		for i, p := range g.pieces {
			l[i] = p
		}
		return l
	}, true
}

// add takes over a piece that has found its place, and lets it wait for its turn to grow: behind those that are as soon.
func (g *growth) add(p *jigsawPiece, soon int32) {
	g.pieces = append(g.pieces, p)
	g.rooms[p.room].taken = append(g.rooms[p.room].taken, p.box)
	if p.step > g.of.steps {
		return
	}
	i := len(g.wait)
	for i > 0 && g.wait[i-1].soon < soon {
		i--
	}
	g.wait = slices.Insert(g.wait, i, waiting{int32(len(g.pieces) - 1), soon})
}

// mix returns the numbers of the joints of a side in the order in which they get their turn. It keeps that in one of two places.
func (g *growth) mix(k int, s *posed) []int16 {
	l := g.order[k][:0]
	for i := range s.joints {
		l = append(l, int16(i))
	}
	random.Shuffle(g.r, l)
	if s.ranked {
		slices.SortStableFunc(l, func(a, b int16) int { return int(s.joints[b].first) - int(s.joints[a].first) })
	}
	g.order[k] = l
	return l
}

// grow puts a piece to each joint of another.
func (g *growth) grow(p *jigsawPiece) {
	s := &p.element.sides[p.turn]
	inside := int32(-1) // the room in the piece
	for _, i := range g.mix(0, s) {
		j := &s.joints[i]
		of := g.names.pool(j.pool)
		if of.dead {
			continue
		}
		k := seam{parent: p, joint: j, from: geom.BlockPos{X: p.at.X + j.at.X, Y: p.at.Y + j.at.Y, Z: p.at.Z + j.at.Z}, room: p.room}
		k.to = block.Next(k.from, j.front)
		if p.box.has(k.to.X, k.to.Y, k.to.Z) {
			if inside < 0 {
				inside = int32(len(g.rooms))
				g.rooms = append(g.rooms, room{box: p.box})
			}
			k.room = inside
		}
		g.draw(p, of)
		if made := g.join(&k); made != nil {
			g.add(made, j.soon)
		}
	}
}

// draw mixes the cards of a pool and those that come after them. Pieces at the end of the way get only the latter.
func (g *growth) draw(p *jigsawPiece, of *pool) {
	g.cards = g.cards[:0]
	if p.step < g.of.steps {
		g.cards = append(g.cards, of.cards...)
		random.Shuffle(g.r, g.cards)
	}
	n := len(g.cards)
	g.cards = append(g.cards, of.then.cards...)
	random.Shuffle(g.r, g.cards[n:])
}

// seam is a joint that looks for a piece.
type seam struct {
	parent   *jigsawPiece
	joint    *joint
	from, to geom.BlockPos // the joint, and the place where that of the other piece comes
	room     int32
	ground   int32 // the first free height at the joint, once it is known
	known    bool
}

func (k *seam) free(land Land) int32 {
	if !k.known {
		k.ground, k.known = land.Free(k.from.X, k.from.Z, false), true
	}
	return k.ground
}

// join tries the cards that were drawn, each in every turn, until one fits.
func (g *growth) join(k *seam) *jigsawPiece {
	target := bit(k.joint.target)
	for _, e := range g.cards {
		if e.kind == "empty" {
			return nil
		}
		turns := [4]structure.Turn{0, 1, 2, 3}
		random.Shuffle(g.r, turns[:])
		for _, turn := range turns {
			s := &e.sides[turn]
			// Most cards do not fit. Then only the numbers are passed over that would have mixed their joints.
			if e.takes&target == 0 || !g.tries(k, e, s) {
				g.r.PassShuffle(len(s.joints))
				continue
			}
			for _, i := range g.mix(1, s) {
				if g.fit[i] {
					return g.place(k, e, turn, &s.joints[i])
				}
			}
		}
	}
	return nil
}

// tries reports whether any joint of an element fits to a seam with room for its piece, and keeps in fit which ones do.
func (g *growth) tries(k *seam, e *element, s *posed) bool {
	g.fit = g.fit[:0]
	any := false
	for i := range s.joints {
		o := &s.joints[i]
		ok := false
		if k.joint.takesAt(o) && g.reaches(k, s, o) {
			box := g.box(k, e, s, o)
			ok = g.rooms[k.room].fits(&box)
			any = any || ok
		}
		g.fit = append(g.fit, ok)
	}
	return any
}

// reaches reports whether a piece would stay in its room to the sides. Nobody has to ask for the height of the land, which costs more than all else,
// for one that would not.
func (g *growth) reaches(k *seam, s *posed, o *joint) bool {
	in, x, z := &g.rooms[k.room].box, k.to.X-o.at.X, k.to.Z-o.at.Z
	return s.box.X0+x >= in.X0 && s.box.X1+x <= in.X1 && s.box.Z0+z >= in.Z0 && s.box.Z1+z <= in.Z1
}

// corner returns where an element comes with one of its joints at a seam. Two pieces that keep their heights meet at their joints. Else the
// joint of the new one comes to the ground below the joint of the other one.
func (g *growth) corner(k *seam, e *element, o *joint) geom.BlockPos {
	at := geom.BlockPos{X: k.to.X - o.at.X, Y: k.to.Y - o.at.Y, Z: k.to.Z - o.at.Z}
	if !k.parent.element.rigid || !e.rigid {
		at.Y = k.free(g.land) - o.at.Y
	}
	return at
}

func (g *growth) box(k *seam, e *element, s *posed, o *joint) Box {
	at := g.corner(k, e, o)
	b := s.box.move(at.X, at.Y, at.Z)
	if g.of.roomy {
		tall := e.tall
		if len(g.names) > 0 {
			tall = e.stretched(g.names)
		}
		b.Y1 = b.Y0 + tall - 1
	}
	return b
}

// place makes the piece and writes down where the two meet.
func (g *growth) place(k *seam, e *element, turn structure.Turn, o *joint) *jigsawPiece {
	p := k.parent
	made := &jigsawPiece{element: e, turn: turn, at: g.corner(k, e, o), box: g.box(k, e, &e.sides[turn], o), ground: 1, liquids: g.of.liquids, step: p.step + 1, room: k.room}
	step := k.to.Y - k.from.Y
	up := k.joint.at.Y + step - o.at.Y
	if e.rigid {
		made.ground = p.ground - up
	}
	y := p.at.Y + p.ground
	if !p.element.rigid {
		y = k.free(g.land) - k.joint.at.Y + p.ground
		if !e.rigid {
			y += up / 2
		}
	}
	p.meets = append(p.meets, junction{k.to.X, y, k.to.Z, up, e.rigid})
	made.meets = append(made.meets, junction{k.from.X, y + up - step - p.ground + made.ground, k.from.Z, -up, p.element.rigid})
	return made
}
