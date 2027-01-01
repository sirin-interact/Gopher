package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the procedure; sizes and the order of the mossy floor were measured.
// It has to be derived from measurements anew, see README of the oracle.

import (
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["monster_room"] = (*Book).monsterRoom }

// monsterRoom is a room with a spawner and up to two chests beside a cave. It agrees with 900 rooms with one door that was dug before.
type monsterRoom struct {
	cobble, mossy, spawner State
	chests                 [4]State // by the side that they look to, in the order of compass
	chest, spawners        *Set
	keep                   *Set
}

const (
	roomTall  = 4 // from the floor to the ceiling
	fewDoors  = 1
	manyDoors = 5
)

func (b *Book) monsterRoom(o *object) (Feature, error) {
	m := &monsterRoom{keep: b.Tag("minecraft:features_cannot_replace")}
	for name, to := range map[string]*State{"minecraft:cobblestone": &m.cobble, "minecraft:mossy_cobblestone": &m.mossy, "minecraft:spawner": &m.spawner} {
		s, err := b.Parse(name)
		o.fail(err)
		*to = s
	}
	for i, side := range [4]string{"north", "east", "south", "west"} {
		s, err := b.Parse("minecraft:chest[facing=" + side + ",type=single,waterlogged=false]")
		o.fail(err)
		m.chests[i] = s
	}
	var err error
	m.chest, err = b.Named("chest")
	o.fail(err)
	m.spawners, err = b.Named("spawner")
	o.fail(err)
	return m, o.end()
}

func (m *monsterRoom) set(a *Area, x, y, z int32, s State) {
	if !m.keep.Has(a.Get(x, y, z)) {
		a.Set(x, y, z, s)
	}
}

func (m *monsterRoom) Place(a *Area, r random.Source, x, y, z int32) bool {
	wide := r.IntN(2) + 2
	deep := r.IntN(2) + 2
	if !m.fits(a, x, y, z, wide, deep) {
		return false
	}
	for dx := -wide - 1; dx <= wide+1; dx++ {
		for dy := int32(roomTall - 1); dy >= -1; dy-- {
			for dz := -deep - 1; dz <= deep+1; dz++ {
				px, py, pz := x+dx, y+dy, z+dz
				b := a.Get(px, py, pz)
				inside := dx > -wide-1 && dx < wide+1 && dz > -deep-1 && dz < deep+1 && dy > -1 && dy < roomTall
				switch {
				case inside:
					if !m.chest.Has(b) && !m.spawners.Has(b) {
						m.set(a, px, py, pz, a.CaveAir)
					}
				case py >= a.Bottom && !a.Is(a.Get(px, py-1, pz), registry.Solid):
					a.Set(px, py, pz, a.CaveAir)
				case a.Is(b, registry.Solid) && !m.chest.Has(b):
					if dy == -1 && r.IntN(4) != 0 {
						m.set(a, px, py, pz, m.mossy)
					} else {
						m.set(a, px, py, pz, m.cobble)
					}
				}
			}
		}
	}
	for range 2 {
		for range 3 {
			px := x + r.IntN(wide*2+1) - wide
			pz := z + r.IntN(deep*2+1) - deep
			if !a.IsAir(a.Get(px, y, pz)) {
				continue
			}
			walls, wall, other := 0, 0, false
			for i, c := range compass {
				b := a.Get(px+c[0], y, pz+c[1])
				other = other || m.chest.Has(b)
				if a.Is(b, registry.Solid) {
					walls++
					wall = i
				}
			}
			if walls != 1 {
				continue
			}
			look := (wall + 2) % 4
			if other {
				look = 0 // not measured: a chest right beside another
			}
			m.set(a, px, y, pz, m.chests[look])
			a.PutTile(px, y, pz, nbt.NewCompound().Put("id", "minecraft:chest").Put("LootTable", "minecraft:chests/simple_dungeon").Put("LootTableSeed", r.Long()))
			break
		}
	}
	m.set(a, x, y, z, m.spawner)
	kind := [4]string{"minecraft:skeleton", "minecraft:zombie", "minecraft:zombie", "minecraft:spider"}[r.IntN(4)]
	a.PutTile(x, y, z, nbt.NewCompound().Put("id", "minecraft:mob_spawner").Put("Delay", int16(20)).Put("MinSpawnDelay", int16(200)).Put("MaxSpawnDelay", int16(800)).
		Put("SpawnCount", int16(4)).Put("MaxNearbyEntities", int16(6)).Put("RequiredPlayerRange", int16(16)).Put("SpawnRange", int16(4)).
		Put("SpawnData", nbt.NewCompound().Put("entity", nbt.NewCompound().Put("id", kind))).Put("SpawnPotentials", nbt.NewList(nbt.CompoundKind)))
	return true
}

// fits reports whether the floor and the ceiling are whole and there are one to five doors, two blocks high, in the walls.
func (m *monsterRoom) fits(a *Area, x, y, z, wide, deep int32) bool {
	doors := 0
	for dx := -wide - 1; dx <= wide+1; dx++ {
		for dz := -deep - 1; dz <= deep+1; dz++ {
			if !a.Is(a.Get(x+dx, y-1, z+dz), registry.Solid) || !a.Is(a.Get(x+dx, y+roomTall, z+dz), registry.Solid) {
				return false
			}
			if (dx == -wide-1 || dx == wide+1 || dz == -deep-1 || dz == deep+1) && a.IsAir(a.Get(x+dx, y, z+dz)) && a.IsAir(a.Get(x+dx, y+1, z+dz)) {
				doors++
			}
		}
	}
	return doors >= fewDoors && doors <= manyDoors
}
