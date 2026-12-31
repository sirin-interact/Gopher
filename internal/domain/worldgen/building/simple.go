package building

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	fixed := func(l layout) func(*Planner, json.RawMessage) (layout, error) {
		return func(*Planner, json.RawMessage) (layout, error) { return l, nil }
	}
	drawn := func(t temple) func(*Planner, json.RawMessage) (layout, error) {
		return func(p *Planner, _ json.RawMessage) (layout, error) {
			shapes, err := p.draw("temples")
			if l := shapes[t.id]; len(l) > 0 {
				t.shape = l[0]
			}
			return t, err
		}
	}
	layouts["buried_treasure"] = fixed(treasure{})
	layouts["swamp_hut"] = drawn(temple{id: "minecraft:tesh", wide: 7, tall: 7, deep: 9, saves: []string{"Witch", "Cat"}})
	layouts["desert_pyramid"] = drawn(temple{id: "minecraft:tedp", wide: 21, tall: 15, deep: 21, dry: true, saves: []string{"hasPlacedChest0", "hasPlacedChest1", "hasPlacedChest2", "hasPlacedChest3"}})
	layouts["jungle_temple"] = drawn(temple{id: "minecraft:tejp", wide: 12, tall: 10, deep: 15, dry: true, saves: []string{"placedMainChest", "placedHiddenChest", "placedTrap1", "placedTrap2"}})
	layouts["igloo"] = readIgloo
	layouts["shipwreck"] = readShipwreck
	layouts["nether_fossil"] = readFossil
	layouts["ocean_ruin"] = readRuin
	layouts["ruined_portal"] = readPortal
	layouts["ocean_monument"] = readMonument
}

// center returns the place on top of the middle of the chunk, where most structures ask for their biome.
func (s *site) center(floor bool) geom.BlockPos {
	x, z := s.x<<4+8, s.z<<4+8
	return geom.BlockPos{X: x, Y: s.land.Free(x, z, floor) - 1, Z: z}
}

// lowest returns the lowest ground at the corners of a rectangle.
func (s *site) lowest(x, z, wide, deep int32) int32 {
	l := s.land
	return min(l.Free(x, z, false), l.Free(x, z+deep, false), l.Free(x+wide, z, false), l.Free(x+wide, z+deep, false)) - 1
}

func (s *site) corner(y int32) geom.BlockPos { return geom.BlockPos{X: s.x << 4, Y: y, Z: s.z << 4} }

// side draws one of the horizontal directions, clockwise from north.
func side(r random.Source) geom.Face {
	return [4]geom.Face{geom.North, geom.East, geom.South, geom.West}[r.IntN(4)]
}

// quarter is a horizontal direction as pieces save it.
func quarter(f geom.Face) int32 { return [6]int32{0, 0, 2, 0, 1, 3}[f] }

// chooser reads the files of which one is taken.
func (p *Planner) files(prefix string, names ...string) ([]*template, error) {
	var l []*template
	for _, n := range names {
		t, err := p.template(prefix + n)
		if err != nil {
			return nil, err
		}
		l = append(l, t)
	}
	return l, nil
}

func count(prefix string, n int) (l []string) {
	for i := range n {
		l = append(l, prefix+strconv.Itoa(i+1))
	}
	return l
}

// treasure is a chest in the ground of a beach.
type treasure struct{}

type treasurePiece struct{ at geom.BlockPos }

func (p treasurePiece) Box() Box { return Box{p.at.X, p.at.Y, p.at.Z, p.at.X, p.at.Y, p.at.Z} }

func (p treasurePiece) Save() *nbt.Compound {
	return nbt.NewCompound().Put("id", "minecraft:btp").Put("BB", p.Box().save()).Put("O", int32(-1)).Put("GD", int32(0))
}

func (treasure) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	return s.center(true), func() []Piece { return []Piece{treasurePiece{geom.BlockPos{X: s.x<<4 + 9, Y: 90, Z: s.z<<4 + 9}}} }, true
}

// temple is one building of a fixed size.
type temple struct {
	id               string
	wide, tall, deep int32
	dry              bool // not where a corner would be under water
	saves            []string
	shape            *shape // or nil when its blocks are not known
}

type templePiece struct {
	of     *temple
	box    Box
	facing geom.Face
	settled
}

func (p *templePiece) Box() Box { return p.box }

// place finds the height once, from the ground where the building is met first.
func (p *templePiece) place(j *job) {
	s := p.of.shape
	if s == nil {
		return
	}
	b := p.box
	y := p.settled.at(func() int32 {
		sum, n, lowest := int32(0), int32(0), j.a.Top
		for z := b.Z0; z <= b.Z1; z++ {
			for x := b.X0; x <= b.X1; x++ {
				h := j.a.Height(feature.Blocking, x, z)
				sum, n, lowest = sum+h, n+1, min(lowest, h)
			}
		}
		if s.settle.mean {
			return int32(math.Floor(float64(sum) / float64(n)))
		}
		if s.settle.deeper > 1 {
			lowest -= j.r.IntN(s.settle.deeper)
		}
		return lowest
	})
	d := drawn{hall: &hall{id: p.of.id, box: b.move(0, y-b.Y0, 0), facing: p.facing}, shape: s, way: quarter(p.facing)}
	d.place(j)
}

func (p *templePiece) Save() *nbt.Compound {
	c := nbt.NewCompound().Put("id", p.of.id).Put("BB", p.box.save()).Put("O", quarter(p.facing)).Put("GD", int32(0)).
		Put("Width", p.of.wide).Put("Height", p.of.tall).Put("Depth", p.of.deep).Put("HPos", int32(-1))
	for _, n := range p.of.saves {
		c.Put(n, int8(0))
	}
	return c
}

func (t temple) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	if t.dry && s.lowest(s.x<<4, s.z<<4, t.wide, t.deep) < s.SeaLevel {
		return geom.BlockPos{}, nil, false
	}
	return s.center(false), func() []Piece {
		p := &templePiece{of: &t, facing: side(s.r)}
		x, z, wide, deep := s.x<<4, s.z<<4, t.wide, t.deep
		if p.facing >= geom.West {
			wide, deep = deep, wide
		}
		p.box = Box{x, 64, z, x + wide - 1, 64 + t.tall - 1, z + deep - 1}
		return []Piece{p}
	}, true
}

type igloo struct{ top, middle, bottom *template }

func readIgloo(p *Planner, _ json.RawMessage) (layout, error) {
	l, err := p.files("minecraft:igloo/", "top", "middle", "bottom")
	if err != nil {
		return nil, err
	}
	return &igloo{l[0], l[1], l[2]}, nil
}

func (i *igloo) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	return s.center(false), func() []Piece {
		at, turn := s.corner(90), structure.Turn(s.r.IntN(4))
		piece := func(t *template, offset, pivot geom.BlockPos, down int32) Piece {
			return &filePiece{
				posture: posture{structure.Pose{Turn: turn}, pivot}, kind: "minecraft:iglu", name: t.id, t: t,
				at: geom.BlockPos{X: at.X + offset.X, Y: at.Y + offset.Y - down, Z: at.Z + offset.Z}, more: []field{{"Rot", turnNames[turn]}},
			}
		}
		var l []Piece
		if s.r.Double() < 0.5 {
			n := s.r.IntN(8) + 4
			l = append(l, piece(i.bottom, geom.BlockPos{Y: -3, Z: -2}, geom.BlockPos{X: 3, Y: 6, Z: 7}, n*3))
			for k := range n - 1 {
				l = append(l, piece(i.middle, geom.BlockPos{X: 2, Y: -3, Z: 4}, geom.BlockPos{X: 1, Y: 3, Z: 1}, k*3))
			}
		}
		return append(l, piece(i.top, geom.BlockPos{}, geom.BlockPos{X: 3, Y: 5, Z: 5}, 0))
	}, true
}

type shipwreck struct {
	beached bool
	files   []*template
}

func readShipwreck(p *Planner, raw json.RawMessage) (layout, error) {
	var f struct {
		Beached bool `json:"is_beached"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	parts := func(l []string, ways ...string) []string {
		for _, w := range ways {
			l = append(l, w+"_full", w+"_fronthalf", w+"_backhalf")
		}
		return l
	}
	names := parts([]string{"with_mast"}, "upsidedown", "sideways", "rightsideup")
	if f.Beached {
		names = parts([]string{"with_mast"}, "sideways", "rightsideup")
	}
	n := len(names)
	for _, whole := range names[:n] {
		if !f.Beached || whole[:4] != "side" {
			names = append(names, whole+"_degraded")
		}
	}
	l, err := p.files("minecraft:shipwreck/", names...)
	return &shipwreck{f.Beached, l}, err
}

func (w *shipwreck) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	return s.center(!w.beached), func() []Piece {
		turn := structure.Turn(s.r.IntN(4))
		t := w.files[s.r.IntN(int32(len(w.files)))]
		return []Piece{&filePiece{
			posture: posture{structure.Pose{Turn: turn}, geom.BlockPos{X: 4, Z: 15}}, kind: "minecraft:shipwreck", name: t.id, t: t, at: s.corner(90),
			more: []field{{"Rot", turnNames[turn]}, {"isBeached", flag(w.beached)}, {"height_adjusted", int8(0)}},
		}}
	}, true
}

type fossil struct {
	height height
	files  []*template
}

func readFossil(p *Planner, raw json.RawMessage) (layout, error) {
	var f struct{ Height json.RawMessage }
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	h, err := readHeight(f.Height)
	if err != nil {
		return nil, err
	}
	l, err := p.files("minecraft:nether_fossils/", count("fossil_", 14)...)
	return &fossil{h, l}, err
}

func (f *fossil) find(s *site) (at geom.BlockPos, build func() []Piece, ok bool) {
	at = s.corner(0)
	at.X += s.r.IntN(16)
	at.Z += s.r.IntN(16)
	at.Y = f.height.draw(s.r, s.Bottom, s.Bottom+s.Deep)
	for ; at.Y > s.SeaLevel; at.Y-- {
		if s.land.At(at.X, at.Y, at.Z) == Air && s.land.At(at.X, at.Y-1, at.Z) == Ground {
			at.Y--
			break
		}
	}
	if at.Y <= s.SeaLevel {
		return at, nil, false
	}
	return at, func() []Piece {
		turn := structure.Turn(s.r.IntN(4))
		t := f.files[s.r.IntN(int32(len(f.files)))]
		return []Piece{&filePiece{posture: posture{Pose: structure.Pose{Turn: turn}}, kind: "minecraft:nefos", name: t.id, t: t, at: at, more: []field{{"Rot", turnNames[turn]}}}}
	}, true
}

// ruin is one building under water, or a village of them.
type ruin struct {
	warm           bool
	large, cluster float32
	small, big     [][]*template // the layers of each
}

func readRuin(p *Planner, raw json.RawMessage) (layout, error) {
	var f struct {
		Climate string  `json:"biome_temp"`
		Cluster float32 `json:"cluster_probability"`
		Large   float32 `json:"large_probability"`
	}
	err := json.Unmarshal(raw, &f)
	if err != nil {
		return nil, err
	}
	r := &ruin{warm: f.Climate == "warm", large: f.Large, cluster: f.Cluster}
	small, big := []string{"brick_", "cracked_", "mossy_"}, []int{1, 2, 3, 8}
	if r.warm {
		small, big = []string{"warm_"}, []int{4, 5, 6, 7}
	}
	for _, kind := range small {
		l, err := p.files("minecraft:underwater_ruin/", count(kind, 8)...)
		if err != nil {
			return nil, err
		}
		r.small = append(r.small, l)
		var names []string
		for _, n := range big {
			names = append(names, "big_"+kind+strconv.Itoa(n))
		}
		if l, err = p.files("minecraft:underwater_ruin/", names...); err != nil {
			return nil, err
		}
		r.big = append(r.big, l)
	}
	return r, nil
}

func (u *ruin) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	return s.center(true), func() []Piece {
		r, at, turn := s.r, s.corner(90), structure.Turn(s.r.IntN(4))
		var l []Piece
		put := func(at geom.BlockPos, turn structure.Turn, large bool, whole float32) {
			layers, climate := u.small, "COLD"
			if large {
				layers = u.big
			}
			if u.warm {
				climate = "WARM"
			}
			k := r.IntN(int32(len(layers[0])))
			for i, files := range layers {
				t := files[k]
				l = append(l, &filePiece{
					posture: posture{Pose: structure.Pose{Turn: turn}}, kind: "minecraft:orp", name: t.id, t: t, at: at,
					more: []field{{"Rot", turnNames[turn]}, {"Integrity", [3]float32{whole, 0.7, 0.5}[i]}, {"BiomeType", climate}, {"IsLarge", flag(large)}},
				})
			}
		}
		large := r.Float() <= u.large
		whole := float32(0.8)
		if large {
			whole = 0.9
		}
		put(at, turn, large, whole)
		if !large || r.Float() > u.cluster {
			return l
		}
		own := posture{Pose: structure.Pose{Turn: turn}}.box(geom.BlockPos{X: 16, Y: 1, Z: 16}, at)
		between := func(a, b int32) int32 { return random.Between(r, a, b) }
		var places []geom.BlockPos
		for _, p := range [8][2][3]int32{ // a corner beside the first building, and how far from it at least and at most
			{{-16, 1, 8}, {16, 1, 7}}, {{-16, 1, 8}, {0, 1, 7}}, {{-16, 1, 8}, {-16, 4, 8}}, {{0, 1, 7}, {16, 1, 7}},
			{{0, 1, 7}, {-16, 4, 6}}, {{16, 1, 7}, {16, 3, 8}}, {{16, 1, 7}, {0, 1, 7}}, {{16, 1, 7}, {-16, 4, 8}},
		} {
			x := own.X0 + p[0][0] + between(p[0][1], p[0][2])
			places = append(places, geom.BlockPos{X: x, Y: at.Y, Z: own.Z0 + p[1][0] + between(p[1][1], p[1][2])})
		}
		for n := between(4, 8); n > 0; n-- {
			if len(places) == 0 {
				break
			}
			k := r.IntN(int32(len(places)))
			to := places[k]
			places = append(places[:k], places[k+1:]...)
			turn := structure.Turn(r.IntN(4))
			if !(posture{Pose: structure.Pose{Turn: turn}}).box(geom.BlockPos{X: 6, Y: 1, Z: 7}, to).meets(own) {
				put(to, turn, false, 0.8)
			}
		}
		return l
	}, true
}

// portal is a broken gate to the nether.
type portal struct {
	setups      []portalSetup
	sum         float32
	many, giant []*template
}

type portalSetup struct {
	Pocket     float32 `json:"air_pocket_probability"`
	Moss       float32 `json:"mossiness"`
	Overgrown  bool    `json:"overgrown"`
	Vines      bool    `json:"vines"`
	Cold       bool    `json:"can_be_cold"`
	Blackstone bool    `json:"replace_with_blackstone"`
	Where      string  `json:"placement"`
	Weight     float32 `json:"weight"`
}

func readPortal(p *Planner, raw json.RawMessage) (layout, error) {
	var f struct{ Setups []portalSetup }
	err := json.Unmarshal(raw, &f)
	if err == nil && len(f.Setups) == 0 {
		err = fmt.Errorf("a ruined portal without setups")
	}
	if err != nil {
		return nil, err
	}
	l := &portal{setups: f.Setups}
	for _, s := range f.Setups {
		l.sum += s.Weight
	}
	if l.many, err = p.files("minecraft:ruined_portal/", count("portal_", 10)...); err != nil {
		return nil, err
	}
	l.giant, err = p.files("minecraft:ruined_portal/", count("giant_portal_", 3)...)
	return l, err
}

func (p *portal) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	r, of := s.r, &p.setups[0]
	if len(p.setups) > 1 {
		k := r.Float()
		for i := range p.setups {
			if k -= p.setups[i].Weight / p.sum; k < 0 {
				of = &p.setups[i]
				break
			}
		}
	}
	pocket := of.Pocket == 1
	if of.Pocket > 0 && of.Pocket < 1 {
		pocket = r.Float() < of.Pocket
	}
	files := p.many
	if r.Float() < 0.05 {
		files = p.giant
	}
	t := files[r.IntN(int32(len(files)))]
	how := posture{structure.Pose{Turn: structure.Turn(r.IntN(4))}, geom.BlockPos{X: t.Size.X / 2, Z: t.Size.Z / 2}}
	mirror := "NONE"
	if r.Float() >= 0.5 {
		how.Mirror, mirror = structure.FrontBack, "FRONT_BACK"
	}
	at := s.corner(0)
	box := how.box(t.Size, at)
	floor := of.Where == "on_ocean_floor"
	top := s.land.Free(box.X0+(box.X1-box.X0+1)/2, box.Z0+(box.Z1-box.Z0+1)/2, floor) - 1
	at.Y = p.height(s, of.Where, pocket, top, box, floor)
	return at, func() []Piece {
		return []Piece{&filePiece{
			posture: how, kind: "minecraft:rupo", name: t.id, t: t, at: at,
			more: []field{{"Rotation", turnNames[how.Turn]}, {"Mirror", mirror}, {"VerticalPlacement", of.Where}, {"Properties", nbt.NewCompound().
				Put("cold", flag(of.Cold && s.land.Cold(at.X, at.Y, at.Z))).Put("mossiness", of.Moss).Put("air_pocket", flag(pocket)).
				Put("overgrown", flag(of.Overgrown)).Put("vines", flag(of.Vines)).Put("replace_with_blackstone", flag(of.Blackstone))}},
		}}
	}, true
}

// height finds where the portal stands: at a drawn height, and from there down to where three of its corners have ground.
func (p *portal) height(s *site, where string, pocket bool, top int32, box Box, floor bool) int32 {
	r, y := s.r, top
	within := func(low, high int32) int32 {
		if low < high {
			return random.Between(r, low, high)
		}
		return high
	}
	switch where {
	case "in_nether":
		switch {
		case pocket:
			y = random.Between(r, 32, 100)
		case r.Float() < 0.5:
			y = random.Between(r, 27, 29)
		default:
			y = random.Between(r, 29, 100)
		}
	case "in_mountain":
		y = within(70, top-box.tall())
	case "underground":
		y = within(s.Bottom+15, top-box.tall())
	case "partly_buried":
		y = top - box.tall() + random.Between(r, 2, 8)
	}
	for ; y > s.Bottom+15; y-- {
		n := 0
		for _, c := range [4][2]int32{{box.X0, box.Z0}, {box.X1, box.Z0}, {box.X0, box.Z1}, {box.X1, box.Z1}} {
			if k := s.land.At(c[0], y, c[1]); k == Ground || k == Fluid && !floor {
				n++
			}
		}
		if n >= 3 {
			break
		}
	}
	return y
}

// monument is the temple of the guardians.
type monument struct{ around []bool }

type monumentPiece struct {
	box    Box
	facing geom.Face
}

func (p *monumentPiece) Box() Box { return p.box }

func (p *monumentPiece) Save() *nbt.Compound {
	return nbt.NewCompound().Put("id", "minecraft:omb").Put("BB", p.box.save()).Put("O", quarter(p.facing)).Put("GD", int32(0))
}

func readMonument(p *Planner, _ json.RawMessage) (layout, error) {
	of, err := p.biomes(json.RawMessage(`"#minecraft:required_ocean_monument_surrounding"`))
	return &monument{of}, err
}

func (m *monument) find(s *site) (geom.BlockPos, func() []Piece, bool) {
	const reach = 29
	x, z := s.x<<4+9, s.z<<4+9
	for i := (x - reach) >> 2; i <= (x+reach)>>2; i++ {
		for k := (z - reach) >> 2; k <= (z+reach)>>2; k++ {
			for y := (s.SeaLevel - reach) >> 2; y <= (s.SeaLevel+reach)>>2; y++ {
				if !m.around[s.land.Biome(i, y, k)] {
					return geom.BlockPos{}, nil, false
				}
			}
		}
	}
	return s.center(true), func() []Piece {
		x, z := s.x<<4-reach, s.z<<4-reach
		return []Piece{&monumentPiece{Box{x, 39, z, x + 57, 61, z + 57}, side(s.r)}}
	}, true
}
