package feature

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

func init() {
	kinds["huge_red_mushroom"] = (*Book).mushroom
	kinds["huge_brown_mushroom"] = (*Book).mushroom
}

// mushroom is a stem with a cap. 196 of each kind on a meadow and 2500 of each among scattered stones told what it looks like and how much room
// it needs.
type mushroom struct {
	ground predicate
	stem   State
	cap    []capBlock
	flat   bool // the brown one, whose cap needs a whole square from the fifth block on
	free   *Set // what is not in its way
	gives  *Set // what it takes the place of
}

// capBlock lies so far from the top of the stem.
type capBlock struct {
	dx, down, dz int32
	state        State
}

func (b *Book) mushroom(o *object) (Feature, error) {
	m := &mushroom{ground: b.predicateOf(o, "can_place_on", nil), flat: o.kind == "huge_brown_mushroom"}
	usual := int32(2)
	if m.flat {
		usual = 3
	}
	if o.integer("foliage_radius", usual) != usual {
		o.fail(o.unknown("other foliage_radius"))
	}
	stem, ok := b.providerOf(o, "stem_provider").(single)
	cap, also := b.providerOf(o, "cap_provider").(single)
	if o.err == nil && (!ok || !also) {
		o.fail(o.unknown("mixed blocks"))
	}
	var err error
	m.free, err = b.Named("air", "cave_air", "void_air")
	o.fail(err)
	if o.err != nil {
		return nil, o.err
	}
	or := func(p, q uint64) uint64 { return p | q }
	m.gives = b.merge(m.free, b.Tag("minecraft:replaceable_by_mushrooms"), or)
	m.free = b.merge(m.free, b.Tag("minecraft:leaves"), or)
	m.stem = State(stem)
	for down := int32(0); down <= 3; down++ {
		for dx := int32(-3); dx <= 3; dx++ {
			for dz := int32(-3); dz <= 3; dz++ {
				if s, ok := m.at(b, State(cap), dx, down, dz); ok {
					m.cap = append(m.cap, capBlock{dx, down, dz, s})
				}
			}
		}
	}
	return m, o.end()
}

// at returns the block of the cap at a place, if there is one. Its outer sides have a skin.
func (m *mushroom) at(b *Book, s State, dx, down, dz int32) (State, bool) {
	wide, deep := max(dx, -dx), max(dz, -dz)
	side := func(name string, is bool) {
		if !is {
			s = b.With(s, name, "false")
		}
	}
	if m.flat {
		if down > 0 || wide == 3 && deep == 3 {
			return 0, false
		}
		side("west", dx == -3 || deep == 3 && dx == -2)
		side("east", dx == 3 || deep == 3 && dx == 2)
		side("north", dz == -3 || wide == 3 && dz == -2)
		side("south", dz == 3 || wide == 3 && dz == 2)
		return s, true
	}
	if down == 0 && (wide > 1 || deep > 1) || down > 0 && (max(wide, deep) != 2 || wide == deep) {
		return 0, false
	}
	side("west", dx < 0)
	side("east", dx > 0)
	side("north", dz < 0)
	side("south", dz > 0)
	side("up", down < 2)
	return s, true
}

func (m *mushroom) local() {}

func (m *mushroom) Place(a *Area, r random.Source, x, y, z int32) bool {
	height := 4 + r.IntN(3)
	if r.IntN(12) == 0 {
		height *= 2
	}
	if y < a.Bottom+1 || y+height+1 > a.Top {
		a.Beyond = true
		return false
	}
	if !m.ground.test(a, x, y-1, z) || !m.fits(a, x, y, z, height) {
		return false
	}
	for i := range m.cap {
		c := &m.cap[i]
		if p := a.Get(x+c.dx, y+height-c.down, z+c.dz); m.gives.Has(p) {
			a.Set(x+c.dx, y+height-c.down, z+c.dz, c.state)
		}
	}
	for h := range height {
		a.Set(x, y+h, z, m.stem)
	}
	return true
}

func (m *mushroom) fits(a *Area, x, y, z, height int32) bool {
	for h := range height + 1 {
		wide := int32(0)
		if m.flat && h > 3 {
			wide = 3
		}
		for dx := -wide; dx <= wide; dx++ {
			for dz := -wide; dz <= wide; dz++ {
				if !m.free.Has(a.Get(x+dx, y+h, z+dz)) {
					return false
				}
			}
		}
	}
	return true
}
