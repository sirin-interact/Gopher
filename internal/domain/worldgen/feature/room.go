package feature

// Measured with src/measure/sto_ro2.py to sto_ro8.py of the oracle (the whole rule is in sto_rolib.py): 9,216 places in rock with doors, among every block of the game,
// among many blocks that must not be replaced with three tags for them, over holes and at both ends of the world, 6,954 rooms. Blocks, chests, mobs and the count of
// numbers are all the same. not measured: a tag features_cannot_replace with a kind of air in it.

import (
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["monster_room"] = (*Book).monsterRoom }

// roomTall is how many blocks there are between the floor and the ceiling.
const roomTall = 4

// monsterRoom is a small room of cobblestone that opens into a cave, with a spawner in the middle and up to two chests.
type monsterRoom struct {
	air, solid, full *Set
	hard             *Set // what stays whatever a room wants there
	chest, spawners  *Set
	kept             *Set // what stays inside of a room
	cobble, mossy    State
	spawner          State
	chests           [4]State         // by the side of compass that they look to
	mobs             [4]*nbt.Compound // of the spawner. Every room shares them, so nobody may change them
}

func (b *Book) monsterRoom(o *object) (Feature, error) {
	flag := func(f registry.StateFlag) *Set {
		return b.Where(func(s *registry.StateInfo) bool { return s.Flags&f != 0 })
	}
	one := func(name string) State {
		s, err := b.Parse(name)
		o.fail(err)
		return s
	}
	m := &monsterRoom{air: flag(registry.Air), solid: flag(registry.Solid), full: flag(registry.SolidRender), hard: b.Tag("minecraft:features_cannot_replace"),
		cobble: one("minecraft:cobblestone"), mossy: one("minecraft:mossy_cobblestone"), spawner: one("minecraft:spawner")}
	var err error
	m.chest, err = b.Named("chest")
	o.fail(err)
	m.spawners, err = b.Named("spawner")
	o.fail(err)
	if o.err != nil {
		return nil, o.end()
	}
	both := func(p, q uint64) uint64 { return p | q }
	m.kept = b.merge(b.merge(m.hard, m.chest, both), m.spawners, both)
	for i, side := range [4]string{"north", "east", "south", "west"} {
		m.chests[i] = one("minecraft:chest[facing=" + side + "]")
	}
	for i, mob := range [4]string{"skeleton", "zombie", "zombie", "spider"} {
		m.mobs[i] = nbt.NewCompound().Put("id", "minecraft:mob_spawner").Put("Delay", int16(20)).Put("MinSpawnDelay", int16(200)).Put("MaxSpawnDelay", int16(800)).
			Put("SpawnCount", int16(4)).Put("MaxNearbyEntities", int16(6)).Put("RequiredPlayerRange", int16(16)).Put("SpawnRange", int16(4)).
			Put("SpawnData", nbt.NewCompound().Put("entity", nbt.NewCompound().Put("id", "minecraft:"+mob))).Put("SpawnPotentials", nbt.NewList(nbt.CompoundKind))
	}
	return m, o.end()
}

func (m *monsterRoom) Place(a *Area, r random.Source, x, y, z int32) bool {
	wide, deep := 3+r.IntN(2), 3+r.IntN(2) // from the middle to the walls
	// Nearly no place will do. Two blocks tell it in the open, and the doors in the rock.
	if !m.solid.Has(a.Get(x, y-1, z)) || !m.solid.Has(a.Get(x, y+roomTall, z)) || !m.opens(a, x, y, z, wide, deep) || !m.holds(a, x, y-1, z, wide, deep) || !m.holds(a, x, y+roomTall, z, wide, deep) {
		return false
	}
	// From the top down, as a block of a wall asks what was below it.
	for px := x - wide; px <= x+wide; px++ {
		for py := y + roomTall - 1; py >= y-1; py-- {
			for pz := z - deep; pz <= z+deep; pz++ {
				was := a.Get(px, py, pz)
				switch {
				case py >= y && px != x-wide && px != x+wide && pz != z-deep && pz != z+deep:
					if !m.kept.Has(was) {
						a.Set(px, py, pz, a.CaveAir)
					}
				case !m.solid.Has(a.Get(px, py-1, pz)):
					a.Set(px, py, pz, a.CaveAir)
				case m.solid.Has(was) && !m.chest.Has(was):
					stone := m.cobble
					if py < y && r.IntN(4) != 0 {
						stone = m.mossy
					}
					if !m.hard.Has(was) {
						a.Set(px, py, pz, stone)
					}
				}
			}
		}
	}
	middle := false // a chest stands there
	for range 2 {
		middle = m.putChest(a, r, x, y, z, wide-1, deep-1) || middle
	}
	if !m.hard.Has(a.Get(x, y, z)) {
		holds := a.Tile(x, y, z)
		a.Set(x, y, z, m.spawner)
		if middle {
			a.PutTile(x, y, z, holds) // the spawner keeps what the chest held
		}
	}
	if !middle && m.spawners.Has(a.Get(x, y, z)) {
		a.PutTile(x, y, z, m.mobs[r.IntN(4)])
	}
	return true
}

// opens reports whether there are one to five places in the walls where two blocks of air stand on the level of the floor.
func (m *monsterRoom) opens(a *Area, x, y, z, wide, deep int32) bool {
	doors := 0
	for px := x - wide; px <= x+wide; px++ {
		step := 2 * deep
		if px == x-wide || px == x+wide {
			step = 1
		}
		for pz := z - deep; pz <= z+deep; pz += step {
			if m.air.Has(a.Get(px, y, pz)) && m.air.Has(a.Get(px, y+1, pz)) {
				if doors++; doors > 5 {
					return false
				}
			}
		}
	}
	return doors > 0
}

// holds reports whether a layer is solid from wall to wall.
func (m *monsterRoom) holds(a *Area, x, y, z, wide, deep int32) bool {
	for pz := z - deep; pz <= z+deep; pz++ {
		for px := x - wide; px <= x+wide; px++ {
			if !m.solid.Has(a.Get(px, y, pz)) {
				return false
			}
		}
	}
	return true
}

// putChest tries three places for a chest, which has to have exactly one solid block at its sides. It reports whether the chest is in the middle.
func (m *monsterRoom) putChest(a *Area, r random.Source, x, y, z, wide, deep int32) bool {
	for range 3 {
		px := x + random.Between(r, -wide, wide)
		pz := z + random.Between(r, -deep, deep)
		if !m.air.Has(a.Get(px, y, pz)) {
			continue
		}
		solid, look := 0, 0
		for side, d := range compass {
			if s := a.Get(px+d[0], y, pz+d[1]); m.solid.Has(s) {
				if solid++; m.full.Has(s) {
					look = side ^ 2 // away from a wall, and to the north beside another chest
				}
			}
		}
		if solid != 1 {
			continue
		}
		a.Set(px, y, pz, m.chests[look])
		a.PutTile(px, y, pz, nbt.NewCompound().Put("id", "minecraft:chest").Put("LootTable", "minecraft:chests/simple_dungeon").Put("LootTableSeed", r.Long()))
		return px == x && pz == z
	}
	return false
}
