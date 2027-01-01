package feature

// Measured with src/measure/e_tower1.py to e_tower4.py, e_cage.py, e_crystal.py, e_ring.py and e_order.py of the oracle: 211 towers with one value of the
// JSON changed at a time, in end stone, among 30 kinds of blocks and in the overworld, and the ring of 57 worlds, 12 of which only judged. Of 17 million
// ways to come from a seed to the order of the sizes only this one agrees with all of them.
// not measured: a radius above 28, numbers in the JSON that are not whole.

import (
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["end_spike"] = (*Book).towers }

// tower is one pillar of obsidian with a crystal on it.
type tower struct {
	x, z, radius, height int32
	caged                bool
}

// ring are the places of the ten towers around the middle of the end, which are the same in every world.
var ring = [10][2]int32{{42, 0}, {33, 24}, {12, 39}, {-13, 39}, {-34, 24}, {-42, -1}, {-34, -25}, {-13, -40}, {12, -40}, {33, -25}}

// ringReach is the farthest chunk from the middle that one of them is in, to either side.
const ringReach = 3

// towerSize returns the i-th of the ten sizes, from the lowest tower to the highest.
func towerSize(i int32) (radius, height int32, caged bool) {
	return 2 + i/3, 76 + 3*i, i == 1 || i == 2
}

// towerOrder says which size each place of the ring has in a world.
func towerOrder(seed int64) (sizes [10]int32) {
	for i := range sizes {
		sizes[i] = int32(i)
	}
	random.Shuffle(random.NewLegacy(random.NewLegacy(seed).Long()&0xFFFF), sizes[:])
	return sizes
}

const (
	towerSky   = 66 // from here on the square around a tower becomes air
	towerClear = 11 // up to below this height over its obsidian
	cageWide   = 2  // steps from the crystal to the bars
	cageTall   = 4
)

// bar is one of the iron bars around a crystal, by its place from the block below the crystal.
type bar struct {
	dx, dy, dz int32
	state      State
}

type towers struct {
	own                     []tower // or none for the ring of the world
	obsidian, bedrock, fire State
	cage                    []bar
	hard                    bool    // the crystals cannot be hurt
	beam                    []int32 // where they point to, or nil
}

func (b *Book) towers(o *object) (Feature, error) {
	f := &towers{obsidian: o.parse(b, "minecraft:obsidian"), bedrock: o.parse(b, "minecraft:bedrock"), fire: o.parse(b, "minecraft:fire"), hard: o.flag("crystal_invulnerable", false)}
	for _, raw := range o.list("spikes") {
		s := open(raw, "")
		f.own = append(f.own, tower{s.integer("centerX", 0), s.integer("centerZ", 0), s.integer("radius", 0), s.integer("height", 0), s.flag("guarded", false)})
		o.fail(s.end())
	}
	if o.has("crystal_beam_target") {
		p := o.place("crystal_beam_target")
		f.beam = p[:]
	}
	post := o.parse(b, "minecraft:iron_bars")
	if o.err != nil {
		return nil, o.err
	}
	// Four walls with a roof. Each bar has an arm to every bar beside it.
	in := func(dx, dy, dz int32) bool {
		return max(dx, -dx, dz, -dz) <= cageWide && (dy == cageTall-1 || max(dx, -dx, dz, -dz) == cageWide)
	}
	for dy := range int32(cageTall) {
		for dz := int32(-cageWide); dz <= cageWide; dz++ {
			for dx := int32(-cageWide); dx <= cageWide; dx++ {
				if !in(dx, dy, dz) {
					continue
				}
				s := post
				for i, side := range [4]string{"north", "east", "south", "west"} {
					if in(dx+compass[i][0], dy, dz+compass[i][1]) {
						s = b.With(s, side, "true")
					}
				}
				f.cage = append(f.cage, bar{dx, dy, dz, s})
			}
		}
	}
	return f, o.end()
}

// Place builds the towers whose middle lies in the chunk of the place.
func (f *towers) Place(a *Area, r random.Source, x, _, z int32) bool {
	cx, cz := x>>4, z>>4
	for i := range f.own {
		if t := &f.own[i]; t.x>>4 == cx && t.z>>4 == cz {
			f.build(a, r, t)
		}
	}
	if len(f.own) > 0 || max(cx, -cx, cz, -cz) > ringReach {
		return true
	}
	for i, p := range ring {
		if p[0]>>4 == cx && p[1]>>4 == cz {
			t := tower{x: p[0], z: p[1]}
			t.radius, t.height, t.caged = towerSize(towerOrder(a.Seed)[i])
			f.build(a, r, &t)
		}
	}
	return true
}

func (f *towers) build(a *Area, r random.Source, t *tower) {
	wide := int64(max(t.radius, -t.radius))
	disc, clear := wide*wide+1, int32(min(int64(t.height)+towerClear, int64(a.Top)))
	// what lies outside of the nine chunks is left out at once, however wide the tower is
	left, right := max(int64(t.x)-wide, int64(a.X-1)<<4), min(int64(t.x)+wide, int64(a.X+2)<<4-1)
	back, front := max(int64(t.z)-wide, int64(a.Z-1)<<4), min(int64(t.z)+wide, int64(a.Z+2)<<4-1)
	for z := back; z <= front; z++ {
		for x := left; x <= right; x++ {
			sky := int32(towerSky)
			if dx, dz := x-int64(t.x), z-int64(t.z); dx*dx+dz*dz <= disc {
				a.Stack(int32(x), int32(z), a.Bottom, t.height, f.obsidian)
				sky = max(sky, t.height)
			}
			a.Stack(int32(x), int32(z), sky, clear, a.Air)
		}
	}
	if t.caged {
		for _, b := range f.cage {
			a.Set(t.x+b.dx, t.height+b.dy, t.z+b.dz, b.state)
		}
	}
	at, look := nbt.NewList(nbt.Double), nbt.NewList(nbt.Float)
	at.Items = append(at.Items, float64(t.x)+0.5, float64(t.height)+1, float64(t.z)+0.5)
	look.Items = append(look.Items, r.Float()*360, float32(0))
	crystal := nbt.NewCompound().Put("id", "minecraft:end_crystal").Put("Pos", at).Put("Rotation", look).PutBool("ShowBottom", true)
	if f.hard {
		crystal.PutBool("Invulnerable", true)
	}
	if f.beam != nil {
		crystal.Put("beam_target", f.beam)
	}
	a.PutBody(float64(t.x), float64(t.z), crystal)
	a.Set(t.x, t.height, t.z, f.bedrock)
	a.Set(t.x, t.height+1, t.z, f.fire)
}
